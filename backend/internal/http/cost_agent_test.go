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

func TestCostAgentUsesLiveFIFOAndProfitEvidence(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	sku := p.SKUs[1].ID
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	receiveCost(t, r, base, p.ID, &sku, 4, 8000, "agent-receipt")
	customer := types.Customer{ShopID: shop.ID, Name: "成本助手顾客"}
	db.Create(&customer)
	costSale(t, r, base, customer.ID, p.ID, &sku, 1, "completed")
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in purchaseModelInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
			return
		}
		// Execution-budget messages and business instructions are separate system messages.
		system := ""
		for _, message := range in.Messages {
			if message.Role == "system" {
				system += message.Content + "\n"
			}
		}
		if !strings.Contains(system, "成本工具已接入") || !strings.Contains(system, fmt.Sprintf(`"sku_id":"%d"`, sku)) {
			t.Error("cost instructions or selected SKU context missing")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if in.Messages[len(in.Messages)-1].Role == "user" {
			tools := []any{}
			for i, name := range []string{"get_inventory_cost", "get_profit_analysis"} {
				tools = append(tools, map[string]any{"index": i, "id": fmt.Sprintf("cost-%d", i), "type": "function", "function": map[string]any{"name": name, "arguments": fmt.Sprintf(`{"product_id":%d,"sku_id":%d}`, p.ID, sku)}})
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": tools}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			var inventory struct{ Data types.ProductInventoryCost }
			var profit struct{ Data types.ProfitSummary }
			json.Unmarshal([]byte(in.Messages[len(in.Messages)-2].Content), &inventory)
			json.Unmarshal([]byte(in.Messages[len(in.Messages)-1].Content), &profit)
			if inventory.Data.Stock != 3 || inventory.Data.InventoryCost == nil || *inventory.Data.InventoryCost != 24000 || profit.Data.GrossProfit == nil || *profit.Data.GrossProfit != 7900 {
				t.Error("tool evidence did not use actual business costs")
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "本地模拟：该规格现货3件，FIFO库存成本240元；本期销售成本80元、销售毛利79元。毛利未扣费用税费，旧库存不能用最新进价回填。"}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-cost-only", Model: "local-cost", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
	response := call(t, r, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, c.ID), map[string]any{"message": "这个尺码成本和毛利是多少？", "client_request_id": "cost-agent-evidence", "context": map[string]any{"shop_id": shop.ID, "module": "products", "path": "/products", "selected_product_id": p.ID, "filters": map[string]string{"sku_id": fmt.Sprint(sku)}}}, "", 200)
	if !strings.Contains(response.Body.String(), `"type":"run_finished"`) || !strings.Contains(response.Body.String(), `"tool":"get_inventory_cost"`) || calls.Load() != 2 {
		t.Fatal("cost Eino flow failed", response.Body.String())
	}
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	if run.Status != "completed" || run.ModelRequests != 2 || run.ToolExecutions != 2 {
		t.Fatal("cost run not persisted", run)
	}
	var audits []types.AgentToolCall
	db.Where("run_id = ?", run.ID).Find(&audits)
	if len(audits) != 2 || audits[0].Status != "success" || !strings.Contains(audits[1].ResultJSON, `"gross_profit":7900`) {
		t.Fatal("cost audit evidence missing", audits)
	}
}
