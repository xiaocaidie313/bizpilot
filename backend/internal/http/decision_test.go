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

func TestDecisionApprovalExecutionAndFeedback(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	body := map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "problem": "验证通勤需求", "recommendation": "先核对客群，再验证少量采购", "risks": []string{"采购周期未确认"}, "expected_units": 1, "evaluation_days": 1, "quantity": 2, "unit_cost": 5000, "sale_price": 15900, "budget_max": 100000}
	created := call(t, r, "POST", base+"/decisions", body, "new-decision", 201)
	d := dataAs[types.DecisionRecord](t, created)
	path := fmt.Sprintf("%s/decisions/%d", base, d.ID)
	call(t, r, "GET", created.Header().Get("Location"), nil, "", 200)
	confirm := map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}
	call(t, r, "PATCH", path, confirm, "", 409)
	call(t, r, "PUT", base+"/profile", map[string]any{"version": 0, "available_cash": 200000, "minimum_cash_reserve": 0, "max_trial_budget": 100000}, "", 200)
	confirm["params_hash"] = "wrong"
	call(t, r, "PATCH", path, confirm, "", 409)
	confirm["params_hash"] = d.ParamsHash
	accepted := call(t, r, "PATCH", path, confirm, "accept-decision", 200)
	d = dataAs[types.DecisionRecord](t, accepted)
	call(t, r, "PATCH", path, map[string]any{"version": d.Version, "proposal": body}, "", 409)
	before := dataAs[types.ProductDetail](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	execution := map[string]any{"version": d.Version, "status": "executed", "params_hash": d.ParamsHash, "actual_action": map[string]any{"description": "店主登记已完成小额验证采购，未由系统下单", "quantity": 2, "unit_cost": 5000}}
	d = dataAs[types.DecisionRecord](t, call(t, r, "PATCH", path, execution, "record-action", 200))
	after := dataAs[types.ProductDetail](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	if before.Stock != after.Stock {
		t.Fatal("recording decision action changed inventory")
	}
	customer := types.Customer{ShopID: shop.ID, Name: "验证反馈顾客"}
	db.Create(&customer)
	order := dataAs[types.Order](t, call(t, r, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "completed", "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}}}, "", 201))
	interim := dataAs[types.DecisionFeedbackView](t, call(t, r, "POST", path+"/evaluate", map[string]any{"version": d.Version, "owner_notes": "同期没有对照组"}, "interim-feedback", 200))
	if !interim.Interim || !strings.Contains(string(interim.ActualOutcome), `"sales_units":1`) || !strings.Contains(string(interim.Evaluation), "没有对照组") {
		t.Fatal("interim feedback lost basis")
	}
	// Accelerated test clock: action starts two days ago, sale lies within the
	// one-day observation window, and evaluation happens after that window.
	start := time.Now().Add(-48 * time.Hour)
	due := start.Add(24 * time.Hour)
	sale := start.Add(12 * time.Hour)
	db.Model(&types.DecisionRecord{}).Where("id = ?", d.ID).Updates(map[string]any{"executed_at": start, "evaluation_due_at": due})
	db.Model(&types.Order{}).Where("id = ?", order.ID).Update("completed_at", sale)
	detail := dataAs[types.DecisionView](t, call(t, r, "GET", path, nil, "", 200))
	evaluateBody := map[string]any{"version": detail.Version, "owner_notes": "注意价格与季节性影响"}
	result := call(t, r, "POST", path+"/evaluate", evaluateBody, "final-feedback", 200)
	feedback := dataAs[types.DecisionFeedbackView](t, result)
	if feedback.Interim || !strings.Contains(string(feedback.Evaluation), `"outcome":"target_reached"`) || !strings.Contains(string(feedback.ActualOutcome), `"sales_gross_profit":null`) {
		t.Fatal("final observation fabricated profit or missed goal", result.Body.String())
	}
	if replay := call(t, r, "POST", path+"/evaluate", evaluateBody, "final-feedback", 200); replay.Body.String() != result.Body.String() {
		t.Fatal("feedback idempotency failed")
	}
	detail = dataAs[types.DecisionView](t, call(t, r, "GET", path, nil, "", 200))
	if detail.Status != "evaluated" || len(detail.Feedback) != 2 {
		t.Fatal("decision history incomplete")
	}
	call(t, r, "GET", fmt.Sprintf("%s/feedback/%d", path, feedback.ID), nil, "", 200)
	call(t, r, "GET", fmt.Sprintf("%s/revisions/%d", path, detail.Revisions[0].ID), nil, "", 200)
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/decisions/%d", foreign.ID, d.ID), nil, "", 404)
}

func TestAgentCreatesOnlyUnapprovedDraftAndMemoryCandidate(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	call(t, r, "PUT", base+"/profile", map[string]any{"version": 0, "available_cash": 200000, "minimum_cash_reserve": 0, "max_trial_budget": 100000}, "", 200)
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var in struct {
			Messages []struct {
				Role, Content string
				ToolCallID    string `json:"tool_call_id"`
			}
		}
		json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "text/event-stream")
		results := map[string]bool{}
		for _, m := range in.Messages {
			if m.Role == "tool" {
				results[m.ToolCallID] = true
			}
		}
		call := func(id, name, args string) map[string]any {
			return map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}
		}
		calls := []map[string]any{}
		if !results["history"] {
			calls = []map[string]any{call("product", "get_product", fmt.Sprintf(`{"product_id":%d}`, p.ID)), call("profile", "get_store_profile", `{}`), call("history", "get_decision_history", fmt.Sprintf(`{"product_id":%d}`, p.ID))}
		} else if !results["draft"] {
			calls = []map[string]any{call("draft", "create_decision_draft", fmt.Sprintf(`{"product_id":%d,"sku_id":%d,"problem":"通勤需求验证","recommendation":"补齐成本后由店主评审小额验证","risks":["实际进价和交付周期未知"],"expected_units":1,"evaluation_days":7,"quantity":2}`, p.ID, p.SKUs[0].ID)), call("memory", "propose_store_memory", `{"type":"preference","key":"选品风格","value":"偏好通勤简约"}`)}
		}
		if len(calls) > 0 {
			rows := []any{}
			for i, c := range calls {
				c["index"] = i
				rows = append(rows, c)
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": rows}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "已保存待审核建议及待确认偏好，成本与预算需店主补齐，尚未执行采购。"}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
	body := map[string]any{"message": "调查通勤需求并形成建议，也请记住我偏好通勤简约", "client_request_id": "draft-and-memory", "context": map[string]any{"shop_id": shop.ID, "module": "products", "path": "/products", "selected_product_id": p.ID}}
	path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
	result := call(t, r, "POST", path, body, "", 200)
	if !strings.Contains(result.Body.String(), `"type":"run_finished"`) {
		t.Fatal(result.Body.String())
	}
	call(t, r, "POST", path, body, "", 200)
	if requests.Load() != 3 {
		t.Fatal("draft replay made new provider calls", requests.Load())
	}
	var decisions []types.DecisionRecord
	db.Where("shop_id = ?", shop.ID).Find(&decisions)
	if len(decisions) != 1 || decisions[0].Status != "pending" || decisions[0].SourceRunID == nil || decisions[0].UnitCost != nil || decisions[0].BudgetMax != nil {
		t.Fatal("model bypassed owner financial review", decisions)
	}
	var memories []types.StoreMemory
	db.Where("shop_id = ?", shop.ID).Find(&memories)
	if len(memories) != 1 || memories[0].Status != "candidate" || memories[0].SourceMessageID == nil {
		t.Fatal("model auto-confirmed memory")
	}
	d := decisions[0]
	call(t, r, "PATCH", fmt.Sprintf("%s/decisions/%d", base, d.ID), map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}, "", 409)
	var stored types.Product
	db.First(&stored, p.ID)
	if stored.Stock != 5 {
		t.Fatal("agent draft changed inventory")
	}
}

func TestAnalysisToolsUseCohortRefundsAndUnknownProfit(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	customer := types.Customer{ShopID: shop.ID, Name: "退款分析顾客"}
	db.Create(&customer)
	var first types.Order
	for i := 0; i < 2; i++ {
		o := dataAs[types.Order](t, call(t, r, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "completed", "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}}}, "", 201))
		if i == 0 {
			first = o
		}
	}
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, first.ID), map[string]any{"amount": 5000, "reason": "店主记录部分退款", "restock": false}, "", 201)
	profit := call(t, r, "GET", base+"/analytics/profit", nil, "", 200)
	var money struct{ Data map[string]any }
	json.Unmarshal(profit.Body.Bytes(), &money)
	if money.Data["net_sales_amount"] != float64(26800) || money.Data["gross_profit"] != nil {
		t.Fatal("wrong refund basis or fabricated profit", profit.Body.String())
	}
	returns := call(t, r, "GET", base+"/analytics/returns", nil, "", 200)
	var rate struct{ Data map[string]any }
	json.Unmarshal(returns.Body.Bytes(), &rate)
	if rate.Data["order_refund_rate"] != .5 || rate.Data["item_return_rate"] != nil {
		t.Fatal("wrong order/quantity refund interpretation", returns.Body.String())
	}
	call(t, r, "GET", base+"/analytics/period-comparison", nil, "", 200)
}
