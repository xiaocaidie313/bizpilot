package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpportunityInvestigationToPromotionAndFeedback(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	opportunity := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", ProductID: &product.ID, SourceID: product.ID, Title: "工装需求待验证", Status: "discovered", Version: 1, SignalActive: true, MatchReasons: []string{"本店在售商品"}}
	if e := database.Create(&opportunity).Error; e != nil {
		t.Fatal(e)
	}
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var input struct {
			Messages []struct {
				Role, Content string
				ToolCallID    string `json:"tool_call_id"`
			}
		}
		if e := json.NewDecoder(r.Body).Decode(&input); e != nil {
			t.Error(e)
			return
		}
		seen := map[string]bool{}
		for _, m := range input.Messages {
			if m.Role == "tool" {
				seen[m.ToolCallID] = true
				if strings.Contains(m.Content, `"error"`) {
					t.Error("unexpected tool failure", m.Content)
				}
			}
		}
		call := func(id, name, args string) map[string]any {
			return map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": args}}
		}
		calls := []map[string]any{}
		switch {
		case !seen["plan"]:
			calls = []map[string]any{call("opportunity", "get_opportunity", fmt.Sprintf(`{"opportunity_id":%d}`, opportunity.ID)), call("plan", "plan_opportunity_investigation", fmt.Sprintf(`{"opportunity_id":%d,"hypothesis":"工装现货需求可小范围验证","questions":["库存和规格是否支持先推广现货？","能否核实曝光不足？"]}`, opportunity.ID))}
		case !seen["business"]:
			calls = []map[string]any{call("business", "get_opportunity_business_context", fmt.Sprintf(`{"opportunity_id":%d}`, opportunity.ID)), call("market", "search_external_events", `{"keyword":"工装"}`)}
		case !seen["draft"]:
			calls = []map[string]any{call("draft", "create_decision_draft", fmt.Sprintf(`{"opportunity_id":%d,"product_id":%d,"action_kind":"promote_existing","hypothesis":"现有工装可能匹配需求，仍需验证","problem":"先验证现货需求","recommendation":"先人工推广现货，观察实际成交","steps":["核对已建档规格","店主发布一组工装搭配内容"],"stop_conditions":["缺货时暂停","观察期结束后无改善则调整"],"risks":["没有曝光与访问数据，不能判断转化率"],"expected_units":1,"evaluation_days":1,"quantity":0}`, opportunity.ID, product.ID))}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if len(calls) > 0 {
			rows := []any{}
			for i, c := range calls {
				c["index"] = i
				rows = append(rows, c)
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": rows}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "库存可核对，曝光不足的假设仍未知。已保存待审核的推广现货方案，实际支出与预算待店主补齐。"}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, e := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "fixture", Model: "fixture", Timeout: 3 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	router = NewRouter(service.New(repo.New(database), client))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	conversation := dataAs[types.Conversation](t, call(t, router, "POST", base+"/conversations", map[string]any{}, "", 201))
	message := map[string]any{"message": "调查这条机会并形成经营方案", "client_request_id": "promotion-loop", "context": map[string]any{"shop_id": shop.ID, "module": "radar", "path": "/radar", "selected_opportunity_id": opportunity.ID}}
	stream := call(t, router, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, conversation.ID), message, "", 200)
	if !strings.Contains(stream.Body.String(), `"type":"run_finished"`) {
		t.Fatal(stream.Body.String())
	}
	var decisions []types.DecisionRecord
	database.Where("shop_id = ?", shop.ID).Find(&decisions)
	if len(decisions) != 1 {
		t.Fatal("expected one structured plan", len(decisions))
	}
	d := decisions[0]
	if requests.Load() != 4 || d.Status != "pending" || d.ActionKind != "promote_existing" || len(d.Steps) != 2 || d.PlannedSpend != nil || d.BudgetMax != nil || d.UnitCost != nil || d.SKUID != nil {
		t.Fatal("draft bypassed investigation or financial review", d)
	}
	path := fmt.Sprintf("%s/decisions/%d", base, d.ID)
	call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}, "", 409)
	zero := int64(0)
	d.PlannedSpend = &zero
	d.BudgetMax = &zero
	d = dataAs[types.DecisionRecord](t, call(t, router, "PATCH", path, map[string]any{"version": d.Version, "proposal": d.DecisionProposal}, "owner-zero-spend", 200))
	d = dataAs[types.DecisionRecord](t, call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}, "accept-promotion", 200))
	// Actual spend must be explicit, and a promotion cannot disguise a purchase.
	call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "executed", "params_hash": d.ParamsHash, "actual_action": map[string]any{"description": "已推广现货"}}, "", 400)
	call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "executed", "params_hash": d.ParamsHash, "actual_action": map[string]any{"description": "已推广现货", "spend": 0, "quantity": 1}}, "", 400)
	d = dataAs[types.DecisionRecord](t, call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "executed", "params_hash": d.ParamsHash, "actual_action": map[string]any{"description": "店主已发布搭配内容，无新增支出", "spend": 0}}, "record-promotion", 200))
	var unchanged types.Product
	database.First(&unchanged, product.ID)
	if unchanged.Stock != 5 {
		t.Fatal("promotion mutated stock")
	}
	customer := types.Customer{ShopID: shop.ID, Name: "行动观察顾客"}
	database.Create(&customer)
	order := dataAs[types.Order](t, createReceivedOrder(t, router, base, map[string]any{"customer_id": customer.ID, "status": "processing", "items": []any{map[string]any{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 1}}}, ""))
	start := time.Now().Add(-48 * time.Hour)
	due := start.Add(24 * time.Hour)
	database.Model(&types.DecisionRecord{}).Where("id = ?", d.ID).Updates(map[string]any{"executed_at": start, "evaluation_due_at": due})
	database.Model(&types.Order{}).Where("id = ?", order.ID).Update("completed_at", start.Add(12*time.Hour))
	input := map[string]any{"version": d.Version, "owner_notes": "没有对照组，不能证明推广导致增长"}
	feedback := dataAs[types.DecisionFeedbackView](t, call(t, router, "POST", path+"/evaluate", input, "promotion-review", 200))
	if feedback.Interim || !strings.Contains(string(feedback.Evaluation), `"outcome":"target_reached"`) || !strings.Contains(string(feedback.ActualOutcome), `"sales_gross_profit":null`) {
		t.Fatal("feedback lost observed outcome or fabricated profit", feedback)
	}
	call(t, router, "POST", path+"/evaluate", input, "promotion-review", 200)
	detail := dataAs[types.OpportunityDetail](t, call(t, router, "GET", fmt.Sprintf("%s/opportunities/%d", base, opportunity.ID), nil, "", 200))
	if len(detail.ActionPlans) != 1 || detail.ActionPlans[0].Status != "evaluated" {
		t.Fatal("opportunity lost action/review linkage")
	}
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/decisions/%d", foreign.ID, d.ID), nil, "", 404)
}

func TestRecordedActionIsReviewedOnceWhenDue(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	proposal := map[string]any{"product_id": p.ID, "action_kind": "observe", "hypothesis": "观察现货需求是否持续", "steps": []string{"保持商品记录可追溯"}, "stop_conditions": []string{"窗口结束后复查"}, "problem": "持续观察", "recommendation": "先观察不新增投入", "risks": []string{}, "expected_units": 1, "evaluation_days": 1, "quantity": 0, "planned_spend": 0, "budget_max": 0}
	d := dataAs[types.DecisionRecord](t, call(t, router, "POST", base+"/decisions", proposal, "", 201))
	path := fmt.Sprintf("%s/decisions/%d", base, d.ID)
	d = dataAs[types.DecisionRecord](t, call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}, "", 200))
	svc := service.New(repo.New(database))
	if n, e := svc.ProcessDueDecisionReviews(context.Background(), 10); e != nil || n != 0 {
		t.Fatal("unexecuted plan was reviewed", n, e)
	}
	d = dataAs[types.DecisionRecord](t, call(t, router, "PATCH", path, map[string]any{"version": d.Version, "status": "executed", "params_hash": d.ParamsHash, "actual_action": map[string]any{"description": "店主开始观察，零新增支出", "spend": 0}}, "", 200))
	if n, e := svc.ProcessDueDecisionReviews(context.Background(), 10); e != nil || n != 0 {
		t.Fatal("unfinished window was reviewed", n, e)
	}
	start := time.Now().Add(-48 * time.Hour)
	database.Model(&types.DecisionRecord{}).Where("id = ?", d.ID).Updates(map[string]any{"executed_at": start, "evaluation_due_at": start.Add(24 * time.Hour)})
	if n, e := svc.ProcessDueDecisionReviews(context.Background(), 10); e != nil || n != 1 {
		t.Fatal("due review missing", n, e)
	}
	if n, e := svc.ProcessDueDecisionReviews(context.Background(), 10); e != nil || n != 0 {
		t.Fatal("duplicate final review", n, e)
	}
	detail := dataAs[types.DecisionView](t, call(t, router, "GET", path, nil, "", 200))
	if detail.Status != "evaluated" || len(detail.Feedback) != 1 || detail.Feedback[0].Source != "scheduled" {
		t.Fatal("automatic review provenance lost", detail)
	}
}

func TestPromotionCannotBypassBudgetOrPurchaseValidation(t *testing.T) {
	_, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	plan := map[string]any{"product_id": p.ID, "action_kind": "promote_existing", "hypothesis": "验证现货需求", "steps": []string{"人工推广现货"}, "stop_conditions": []string{"库存不足暂停"}, "problem": "需求验证", "recommendation": "先观察现货", "risks": []string{}, "expected_units": 1, "evaluation_days": 7, "quantity": 0, "planned_spend": 100, "budget_max": 0}
	d := dataAs[types.DecisionRecord](t, call(t, router, "POST", base+"/decisions", plan, "", 201))
	call(t, router, "PATCH", fmt.Sprintf("%s/decisions/%d", base, d.ID), map[string]any{"version": d.Version, "status": "accepted", "params_hash": d.ParamsHash}, "", 409)
	plan["quantity"] = 2
	call(t, router, "POST", base+"/decisions", plan, "", 400)
	plan["quantity"] = 0
	plan["action_kind"] = "restock"
	call(t, router, "POST", base+"/decisions", plan, "", 400) // SKU still mandatory for purchase validation.
}
