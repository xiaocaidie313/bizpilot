package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type purchaseModelInput struct {
	Messages []struct {
		Role, Content string
		ToolCallID    string `json:"tool_call_id"`
	}
}

func purchaseToolReply(w http.ResponseWriter, name, id, args string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}}}, "finish_reason": "tool_calls"}}})
}
func purchaseAnswer(w http.ResponseWriter, answer string) {
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": answer}, "finish_reason": "stop"}}})
}

func TestPurchaseAgentFreshReadOnlyEvidence(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	for i := 0; i < 2; i++ {
		call(t, router, "POST", base+"/purchase-orders", purchaseBody(product), "", 201)
	}
	orders := dataAs[[]types.PurchaseOrder](t, call(t, router, "GET", base+"/purchase-orders", nil, "", 200))
	selected := orders[0]
	path := fmt.Sprintf("%s/purchase-orders/%d", base, selected.ID)
	call(t, router, "PATCH", path, map[string]any{"status": "ordered"}, "", 200)
	secret := types.PurchaseOrder{ShopID: foreign.ID, Supplier: "foreign-secret-supplier", Status: types.PurchaseDraft, TotalCost: 9999, TotalQuantity: 1, ItemCount: 1}
	if err := database.Create(&secret).Error; err != nil {
		t.Fatal(err)
	}
	var expected atomic.Value
	expected.Store(types.PurchaseOrdered)
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		var input purchaseModelInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		for _, message := range input.Messages {
			if strings.Contains(message.Content, secret.Supplier) {
				t.Error("foreign purchase leaked")
			}
		}
		if !strings.Contains(input.Messages[0].Content, "旧库存成本") || !strings.Contains(input.Messages[0].Content, "整单金额与件数") {
			t.Error("missing approved cost/scope instructions")
		}
		last := input.Messages[len(input.Messages)-1]
		if last.Role != "tool" {
			purchaseToolReply(w, "query_purchase_orders", "purchase-list", fmt.Sprintf(`{"sku_id":%d,"page_size":1}`, product.SKUs[0].ID))
			return
		}
		if last.ToolCallID == "purchase-list" {
			var result struct {
				Data       []types.PurchaseOrder
				Pagination types.Pagination
				Meta       types.Map
			}
			if err := json.Unmarshal([]byte(last.Content), &result); err != nil || len(result.Data) != 1 || result.Pagination.Total != 2 || result.Data[0].ID != selected.ID || result.Data[0].Items != nil || result.Meta["summary_scope"] != "whole_purchase_order" {
				t.Errorf("wrong filtered summary: %s", last.Content)
			}
			purchaseToolReply(w, "get_purchase_order", "purchase-detail", fmt.Sprintf(`{"purchase_id":%d}`, selected.ID))
			return
		}
		var result struct {
			Data types.PurchaseOrder
			Meta types.Map
		}
		if err := json.Unmarshal([]byte(last.Content), &result); err != nil || result.Data.Status != expected.Load().(types.PurchaseStatus) || len(result.Data.Items) != 2 || result.Data.Items[0].UnitCost != 8000 || result.Data.TotalCost != 41500 || result.Meta["inventory_cost_basis"] != "fifo_v1_for_new_receipts_unknown_opening_preserved" || result.Meta["payment_status"] != "not_recorded" {
			t.Errorf("wrong or stale cost facts: %s", last.Content)
		}
		if expected.Load().(types.PurchaseStatus) == types.PurchaseReceived && result.Data.Receipt == nil {
			t.Error("arrival proof missing")
		}
		purchaseAnswer(w, fmt.Sprintf("本地模拟：采购状态%s，整单采购金额415元；该SKU进价80元。实际付款、旧库存成本与销售毛利未知。", result.Data.Status))
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-test", Model: "local-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router = NewRouter(service.New(repo.New(database), client))
	chat := func() string {
		body := []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"查询采购与进价"}],"context":{"shop_id":%d,"module":"purchases","path":"/purchases"}}`, shop.ID))
		response := request(router, "POST", base+"/chat/stream", body, "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"tool":"query_purchase_orders"`) || !strings.Contains(response.Body.String(), `"tool":"get_purchase_order"`) || !strings.Contains(response.Body.String(), "data: [DONE]") {
			t.Fatal("procurement SSE failed", response.Body.String())
		}
		return response.Body.String()
	}
	chat()
	unchanged := dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, product.ID), nil, "", 200))
	if unchanged.Stock != 5 {
		t.Fatal("query modified inventory")
	}
	call(t, router, "POST", path+"/receipts", map[string]any{}, "human-receipt", 201)
	expected.Store(types.PurchaseReceived)
	chat()
	if requests.Load() != 6 {
		t.Fatal("unexpected model request count", requests.Load())
	}
	var receipts int64
	database.Model(&types.PurchaseReceipt{}).Where("shop_id = ?", shop.ID).Count(&receipts)
	if receipts != 1 {
		t.Fatal("Agent created receipts")
	}
}

func TestPurchaseAgentRejectsScopeAndWriteArguments(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	secret := types.PurchaseOrder{ShopID: foreign.ID, Supplier: "secret-outside-shop", Status: types.PurchaseDraft, TotalQuantity: 1, ItemCount: 1}
	if err := database.Create(&secret).Error; err != nil {
		t.Fatal(err)
	}
	var toolName, args, expectedCode string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var input purchaseModelInput
		_ = json.NewDecoder(r.Body).Decode(&input)
		last := input.Messages[len(input.Messages)-1]
		if last.Role != "tool" {
			purchaseToolReply(w, toolName, "invalid-procurement", args)
			return
		}
		if !strings.Contains(last.Content, expectedCode) || strings.Contains(last.Content, secret.Supplier) {
			t.Errorf("unsafe tool result: %s", last.Content)
		}
		purchaseAnswer(w, "查询未完成，不推断成本或到货。")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-test", Model: "local-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router = NewRouter(service.New(repo.New(database), client))
	for _, test := range []struct{ name, args, code string }{
		{"query_purchase_orders", `{"shop_id":1}`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `{"page_size":21}`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `{"sku_id":0}`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `{"page":0}`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `{"status":"paid"}`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `null`, "INVALID_ARGUMENT"},
		{"query_purchase_orders", `{} {}`, "INVALID_ARGUMENT"},
		{"get_purchase_order", fmt.Sprintf(`{"purchase_id":%d}`, secret.ID), "NOT_FOUND"},
		{"get_purchase_order", `{"purchase_id":0}`, "INVALID_ARGUMENT"},
		{"get_purchase_order", `{"purchase_id":1,"status":"received"}`, "INVALID_ARGUMENT"},
	} {
		toolName, args, expectedCode = test.name, test.args, test.code
		body := []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"查采购"}],"context":{"shop_id":%d,"module":"purchases","path":"/purchases"}}`, shop.ID))
		response := request(router, "POST", fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID), body, "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"type":"tool_error"`) {
			t.Fatal("invalid tool parameters escaped", response.Body.String())
		}
	}
	var stored types.Product
	if err := database.First(&stored, product.ID).Error; err != nil || stored.Stock != 5 {
		t.Fatal("tool errors changed stock")
	}
	var receipts int64
	database.Model(&types.PurchaseReceipt{}).Where("shop_id = ?", shop.ID).Count(&receipts)
	if receipts != 0 {
		t.Fatal("readonly tools wrote receipts")
	}
}
