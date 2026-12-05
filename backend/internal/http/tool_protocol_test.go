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

func TestMalformedProtocolRecoverySavesOnlyNativePendingDraft(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", SourceID: p.ID, ProductID: &p.ID, Title: "观察工装现货", Status: "discovered", Version: 1, SignalActive: true, MatchReasons: []string{"本店商品"}}
	if e := db.Create(&op).Error; e != nil {
		t.Fatal(e)
	}
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		n := requests.Add(1)
		var input purchaseModelInput
		if e := json.NewDecoder(req.Body).Decode(&input); e != nil {
			t.Error(e)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		call := func(id, name string, args types.Map) map[string]any {
			raw, _ := json.Marshal(args)
			return map[string]any{"id": id, "type": "function", "function": map[string]any{"name": name, "arguments": string(raw)}}
		}
		calls := []map[string]any{}
		switch n {
		case 1:
			for _, part := range []string{"现在保存草稿。", "<｜", "｜DSML｜｜ invoke name=\"create_decision_draft\">", "虚构字段 title / target_units"} {
				localStreamChunk(w, map[string]any{"role": "assistant", "content": part}, nil)
			}
			localStreamChunk(w, map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "rejected-native", "type": "function", "function": map[string]any{"name": "get_inventory_summary", "arguments": "{}"}}}}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		case 2:
			// Recovery must query evidence through real tools. Text is never executed.
			calls = []map[string]any{
				call("op", "get_opportunity", types.Map{"opportunity_id": op.ID}),
				call("plan", "plan_opportunity_investigation", types.Map{"opportunity_id": op.ID, "hypothesis": "现货可以先观察验证", "questions": []string{"现货和成交是否支持观察？"}}),
				call("context", "get_opportunity_business_context", types.Map{"opportunity_id": op.ID}),
			}
		case 3:
			last := input.Messages[len(input.Messages)-1]
			if !strings.Contains(last.Content, "sku_stock_summary") {
				t.Error("business context omitted SKU summary")
			}
			calls = []map[string]any{call("draft", "create_decision_draft", types.Map{"opportunity_id": op.ID, "product_id": p.ID, "action_kind": "observe", "problem": "核对现货需求", "recommendation": "观察7天真实成交，不新增采购或付费推广", "hypothesis": "现有库存支持先观察", "steps": []string{"核对同期成交和现货"}, "stop_conditions": []string{"观察期结束后复盘；规格售罄时重新评估"}, "risks": []string{"缺少推广因果证据"}, "expected_units": 1, "evaluation_days": 7, "quantity": 0})}
		default:
			last := input.Messages[len(input.Messages)-1]
			if last.Role != "tool" || !strings.Contains(last.Content, `"pending"`) {
				t.Error("confirmation without actual saved draft", last.Content)
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "观察方案草稿已保存，待店主审核；没有创建采购或付费推广。"}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		}
		if len(calls) > 0 {
			items := []any{}
			for i, c := range calls {
				c["index"] = i
				items = append(items, c)
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": items}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		}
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
	body := types.Map{"message": "调查并保存待审核观察草稿，不创建采购、不投推广", "client_request_id": "protocol-recovery", "context": types.Map{"shop_id": shop.ID, "module": "radar", "path": "/radar", "selected_opportunity_id": op.ID}}
	for replay := 0; replay < 2; replay++ {
		response := call(t, r, "POST", path, body, "", 200)
		if strings.Contains(response.Body.String(), "DSML") || !strings.Contains(response.Body.String(), `"type":"run_finished"`) || !strings.Contains(response.Body.String(), "观察方案草稿已保存") {
			t.Fatal(response.Body.String())
		}
		if requests.Load() != 4 {
			t.Fatal("request cap or replay changed", requests.Load())
		}
	}
	var drafts []types.DecisionRecord
	db.Where("shop_id = ?", shop.ID).Find(&drafts)
	if len(drafts) != 1 || drafts[0].Status != "pending" || drafts[0].ExecutedAt != nil || drafts[0].BudgetMax != nil || drafts[0].PlannedSpend != nil || drafts[0].ActionKind != "observe" {
		t.Fatal("draft execution/amount boundary changed", drafts)
	}
	var purchases, executions int64
	db.Model(&types.PurchaseOrder{}).Where("shop_id = ?", shop.ID).Count(&purchases)
	db.Model(&types.BusinessExecution{}).Where("shop_id = ?", shop.ID).Count(&executions)
	if purchases != 0 || executions != 0 {
		t.Fatal("draft executed a business action")
	}
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	if run.Status != "completed" || run.ModelRequests != 4 || run.ToolExecutions != 4 || strings.Contains(run.PartialContent, "DSML") {
		t.Fatal("bad public/audit state", run)
	}
	var rejected types.AgentToolCall
	db.Where("run_id = ? AND provider_call_id = ?", run.ID, "rejected-native").First(&rejected)
	if rejected.Status != "stopped" || rejected.ErrorCode != "INVALID_MODEL_TOOL_PROTOCOL" {
		t.Fatal("rejected native call left queued", rejected)
	}
	var rawCount int64
	db.Model(&types.ConversationMessage{}).Where("run_id = ? AND content_json LIKE ?", run.ID, "%DSML%").Count(&rawCount)
	if rawCount != 1 {
		t.Fatal("original protocol evidence not retained", rawCount)
	}
}

func TestLegacyCompletedProtocolReplayAndRetry(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		var input purchaseModelInput
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		for _, m := range input.Messages {
			if strings.Contains(m.Content, "DSML") && m.Role == "assistant" {
				t.Error("historical protocol reused as model evidence")
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		localStreamChunk(w, map[string]any{"role": "assistant", "content": "本轮尚未保存草稿，请先核对经营依据。"}, nil)
		localStreamChunk(w, map[string]any{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "fixture", Model: "fixture", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{}, "", 201))
	path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
	page := types.Map{"shop_id": shop.ID, "module": "radar", "path": "/radar"}
	body := types.Map{"message": "核对经营依据", "client_request_id": "legacy-protocol", "context": page}
	call(t, r, "POST", path, body, "", 200)
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	retry := types.Map{"retry_of_run_id": run.ID, "client_request_id": "legacy-retry", "context": page}
	call(t, r, "POST", path, retry, "", 409) // A clean completed answer is still not retryable.
	// Model the historical bug without changing the production conversation.
	raw := `<｜｜DSML｜｜ invoke name="create_decision_draft">not executed`
	db.Model(&run).Update("partial_content", raw)
	content, _ := json.Marshal(types.Map{"role": "assistant", "content": raw})
	db.Model(&types.ConversationMessage{}).Where("run_id = ? AND role = ?", run.ID, "assistant").Update("content_json", string(content))
	replay := call(t, r, "POST", path, body, "", 200)
	if !strings.Contains(replay.Body.String(), "AGENT_TOOL_PROTOCOL_ERROR") || strings.Contains(replay.Body.String(), "DSML") || requests.Load() != 1 {
		t.Fatal("legacy replay leaked protocol or called model", replay.Body.String())
	}
	response := call(t, r, "POST", path, retry, "", 200)
	if !strings.Contains(response.Body.String(), `"type":"run_finished"`) || requests.Load() != 2 {
		t.Fatal("legacy retry failed", response.Body.String())
	}
	var drafts int64
	db.Model(&types.DecisionRecord{}).Where("shop_id = ?", shop.ID).Count(&drafts)
	if drafts != 0 {
		t.Fatal("protocol text created a draft")
	}
}
