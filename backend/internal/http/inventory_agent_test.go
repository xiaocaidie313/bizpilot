package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
)

func checkInventoryAgentContract(t *testing.T, database *gorm.DB, shop, foreign types.Shop) {
	product := types.Product{ShopID: shop.ID, Title: "库存契约商品", Price: 1234, Stock: 3}
	secret := types.Product{ShopID: foreign.ID, Title: "其他店铺不可见商品", Price: 9999, Stock: 999}
	for _, p := range []*types.Product{&product, &secret} {
		if err := database.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	var phase atomic.Int32
	var scenario atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role, Content string
				ToolCallID    string `json:"tool_call_id"`
			}
			Tools []struct{ Function struct{ Name string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		expected := map[string]bool{"get_inventory_summary": true, "query_products": true, "get_product": true, "get_product_sales_rankings": true, "get_store_profile": true, "query_purchase_orders": true, "get_purchase_order": true, "get_product_metrics": true, "query_business_tasks": true, "get_business_task": true, "query_opportunities": true, "get_opportunity": true, "prepare_opportunity_simulation": true, "preview_opportunity_simulation": true, "get_radar_topic": true}
		if len(body.Tools) != len(expected) {
			t.Errorf("wrong readonly Eino tool set: got %d", len(body.Tools))
		}
		for _, definition := range body.Tools {
			if !expected[definition.Function.Name] {
				t.Errorf("unexpected tool %q", definition.Function.Name)
			}
			delete(expected, definition.Function.Name)
		}
		if len(expected) != 0 {
			t.Errorf("missing tools: %v", expected)
		}
		w.Header().Set("Content-Type", "application/json")
		if phase.Add(1)%2 == 1 {
			if scenario.Load() == 1 {
				_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"foreign","type":"function","function":{"name":"get_product","arguments":"{\"product_id\":%d}"}},{"id":"override","type":"function","function":{"name":"get_inventory_summary","arguments":"{\"shop_id\":%d}"}}]},"finish_reason":"tool_calls"}]}`, secret.ID, foreign.ID)
				return
			}
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"summary","type":"function","function":{"name":"get_inventory_summary","arguments":"{\"stock_lte\":5}"}},{"id":"products","type":"function","function":{"name":"query_products","arguments":"{\"stock_lte\":5}"}},{"id":"detail","type":"function","function":{"name":"get_product","arguments":"{\"product_id\":%d}"}},{"id":"ranking","type":"function","function":{"name":"get_product_sales_rankings","arguments":"{\"limit\":10}"}}]},"finish_reason":"tool_calls"}]}`, product.ID)
			return
		}
		results := map[string]json.RawMessage{}
		for _, m := range body.Messages {
			if m.Role == "tool" {
				results[m.ToolCallID] = json.RawMessage(m.Content)
			}
			if strings.Contains(m.Content, secret.Title) {
				t.Error("foreign shop data leaked into model context")
			}
		}
		if scenario.Load() == 1 {
			if !strings.Contains(string(results["foreign"]), "NOT_FOUND") || !strings.Contains(string(results["override"]), "INVALID_ARGUMENT") {
				t.Errorf("shop override not blocked: %v", results)
			}
		} else {
			if len(results) != 4 || !strings.Contains(string(results["products"]), product.Title) || !strings.Contains(string(results["detail"]), `"stock":3`) || !strings.Contains(string(results["ranking"]), `"timezone":"Asia/Shanghai"`) {
				t.Errorf("real business results not returned to Eino: %v", results)
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"查询完成：库存3件；缺少采购周期，不能预测断货日期。"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "test-key", Model: "test-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(service.New(repo.New(database), client))
	path := fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID)
	body := fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"哪些商品库存不足？"}],"context":{"shop_id":%d,"module":"products","path":"/products"}}`, shop.ID)
	for _, mode := range []int32{0, 1} {
		scenario.Store(mode)
		response := request(router, "POST", path, []byte(body), "")
		raw := response.Body.String()
		if response.Code != 200 || strings.Contains(raw, "event: error") || !strings.Contains(raw, `"type":"replace"`) || !strings.Contains(raw, "data: [DONE]") {
			t.Fatalf("agent failed: %d %s", response.Code, raw)
		}
		if mode == 0 && (strings.Count(raw, `"type":"tool_start"`) != 4 || strings.Count(raw, `"type":"tool_result"`) != 4) {
			t.Fatalf("missing evidence events: %s", raw)
		}
		if mode == 1 && strings.Count(raw, `"type":"tool_error"`) != 2 {
			t.Fatalf("scoped failures not visible: %s", raw)
		}
		if strings.Contains(raw, secret.Title) {
			t.Fatal("foreign data leaked to frontend")
		}
	}
	if phase.Load() != 4 {
		t.Fatalf("unexpected model requests: %d", phase.Load())
	}
	var unchanged types.Product
	if err := database.First(&unchanged, product.ID).Error; err != nil || unchanged.Stock != 3 {
		t.Fatal("readonly agent changed inventory")
	}
}
