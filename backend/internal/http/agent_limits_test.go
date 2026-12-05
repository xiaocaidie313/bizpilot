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

func TestOpportunityTruncatedDraftRecoversAfterFourthQuery(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", SourceID: p.ID, ProductID: &p.ID, Title: "观察现货与需求", Status: "discovered", Version: 1, SignalActive: true, MatchReasons: []string{"本店在售商品"}}
	if e := db.Create(&op).Error; e != nil {
		t.Fatal(e)
	}
	var requests atomic.Int32
	budgets := []int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := requests.Add(1)
		var input struct {
			MaxTokens int `json:"max_tokens"`
		}
		if e := json.NewDecoder(req.Body).Decode(&input); e != nil {
			t.Error(e)
		}
		budgets = append(budgets, input.MaxTokens)
		w.Header().Set("Content-Type", "text/event-stream")
		name, id, args := "", "", types.Map{}
		switch n {
		case 1:
			name = "get_opportunity"
			id = "op"
			args = types.Map{"opportunity_id": op.ID}
		case 2:
			name = "plan_opportunity_investigation"
			id = "plan"
			args = types.Map{"opportunity_id": op.ID, "hypothesis": "现有库存支持先观察", "questions": []string{"现货与真实成交是否支持继续观察？"}}
		case 3:
			name = "get_opportunity_business_context"
			id = "business"
			args = types.Map{"opportunity_id": op.ID}
		case 4:
			name = "search_external_events"
			id = "market"
			args = types.Map{"keyword": "工装"}
		case 5:
			// Reproduce the actual failure: a native draft request cut mid-JSON.
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "incomplete-draft", "type": "function", "function": map[string]any{"name": "create_decision_draft", "arguments": `{"action_kind":"observe","hypothesis":"`}}}}, nil)
			localStreamChunk(w, map[string]any{}, "length")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		case 6:
			name = "create_decision_draft"
			id = "complete-draft"
			args = types.Map{"opportunity_id": op.ID, "product_id": p.ID, "action_kind": "observe", "problem": "核对需求是否持续", "recommendation": "比较现货推广、继续观察与采购；先零新增投入观察现货，缺少预算和报价时不推进采购或付费推广。", "hypothesis": "现有库存可先承接需求，外部热度与本店真实成交仍需分别核对。", "steps": []string{"记录同期成交及规格库存基线", "观察真实成交、退款和规格库存", "观察期结束复盘"}, "stop_conditions": []string{"成交未达目标则停止追加并重新分析", "规格售罄或依据变化时重新评估"}, "risks": []string{"没有曝光数据，不能推断转化率", "预算和报价未知，金额留待店主补充"}, "expected_units": 1, "evaluation_days": 7, "quantity": 0}
		default:
			// A saved draft must survive a truncated closing explanation.
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "方案说明尚未完整输出"}, nil)
			localStreamChunk(w, map[string]any{}, "length")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		raw, _ := json.Marshal(args)
		localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": id, "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)}}}}, nil)
		localStreamChunk(w, map[string]any{}, "tool_calls")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, e := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "fixture", Model: "fixture", Timeout: 3 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	r = NewRouter(service.New(repo.New(db), client))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{}, "", 201))
	path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
	body := types.Map{"message": "动态调查机会并保存待审核方案，未知金额留待补充", "client_request_id": "long-investigation", "context": types.Map{"shop_id": shop.ID, "module": "radar", "path": "/radar", "selected_opportunity_id": op.ID}}
	for replay := 0; replay < 2; replay++ {
		response := call(t, r, "POST", path, body, "", 200)
		if !strings.Contains(response.Body.String(), `"type":"run_finished"`) || !strings.Contains(response.Body.String(), "待审核行动方案草稿已保存") {
			t.Fatal(response.Body.String())
		}
		if requests.Load() != 7 {
			t.Fatal("unexpected recovery or paid replay", requests.Load())
		}
	}
	if len(budgets) != 7 || budgets[0] != 8192 || budgets[4] != 8192 || budgets[5] != 16384 {
		t.Fatal("wrong provider output budget", budgets)
	}
	var drafts []types.DecisionRecord
	db.Where("shop_id = ?", shop.ID).Find(&drafts)
	if len(drafts) != 1 || drafts[0].Status != "pending" || drafts[0].ExecutedAt != nil || drafts[0].BudgetMax != nil || drafts[0].PlannedSpend != nil {
		t.Fatal("draft duplicated or executed", drafts)
	}
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	if run.Status != "completed" || run.ModelRequests != 7 || run.ToolExecutions != 5 || run.LeaseUntil.Sub(run.CreatedAt) < 3*time.Minute {
		t.Fatal("run limits or lease incorrect", run)
	}
	var incomplete types.AgentToolCall
	db.Where("run_id = ? AND provider_call_id = ?", run.ID, "incomplete-draft").First(&incomplete)
	if incomplete.Status != "stopped" || incomplete.ErrorCode != "MODEL_OUTPUT_TRUNCATED" {
		t.Fatal("truncated request not rejected", incomplete)
	}
	var purchases, executions int64
	db.Model(&types.PurchaseOrder{}).Where("shop_id = ?", shop.ID).Count(&purchases)
	db.Model(&types.BusinessExecution{}).Where("shop_id = ?", shop.ID).Count(&executions)
	if purchases != 0 || executions != 0 {
		t.Fatal("investigation executed a purchase or simulation")
	}
}

func TestAgentLimitConfigurationRejectsInvalidServerValues(t *testing.T) {
	_, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{}, "", 201))
	t.Setenv("BIZPILOT_AGENT_TIMEOUT", "unlimited")
	response := call(t, r, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, c.ID), types.Map{"message": "查库存", "client_request_id": "invalid-settings", "context": types.Map{"shop_id": shop.ID, "module": "products", "path": "/products"}}, "", 503)
	if !strings.Contains(response.Body.String(), "AGENT_LIMITS_INVALID") {
		t.Fatal(response.Body.String())
	}
}
