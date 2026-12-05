package http

import (
	"bizpilot/agent/llm"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"github.com/cloudwego/eino/schema"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStoreMemoryConfirmationAndContext(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	expected, forbidden := "", "待确认风格A"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(r.Body).Decode(&in)
		system := ""
		for _, message := range in.Messages {
			if message.Role == "system" {
				system += message.Content + "\n"
			}
		}
		if expected != "" && !strings.Contains(system, expected) {
			t.Error("confirmed memory missing")
		}
		if forbidden != "" && strings.Contains(system, forbidden) {
			t.Error("unconfirmed/old/deleted memory injected")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		localStreamChunk(w, map[string]any{"role": "assistant", "content": "已核对当前有效记忆；库存需要实时查询。"}, nil)
		localStreamChunk(w, map[string]any{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	candidate := dataAs[types.StoreMemory](t, call(t, r, "POST", base+"/memories", map[string]any{"type": "preference", "key": "选品风格", "value": "待确认风格A", "status": "candidate"}, "", 201))
	chat := func(key string) {
		c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
		resp := call(t, r, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, c.ID), map[string]any{"message": "我的长期偏好是什么？", "client_request_id": key, "context": map[string]any{"shop_id": shop.ID, "module": "settings", "path": "/settings"}}, "", 200)
		if !strings.Contains(resp.Body.String(), `"type":"run_finished"`) {
			t.Fatal(resp.Body.String())
		}
	}
	chat("candidate-not-effective")
	call(t, r, "PATCH", fmt.Sprintf("%s/memories/%d", base, candidate.ID), map[string]any{"version": candidate.Version, "status": "confirmed"}, "", 200)
	expected = "待确认风格A"
	forbidden = ""
	chat("confirmed-effective")
	call(t, r, "PATCH", fmt.Sprintf("%s/memories/%d", base, candidate.ID), map[string]any{"version": 1, "status": "confirmed", "value": "过期覆盖"}, "", 409)
	call(t, r, "PATCH", fmt.Sprintf("%s/memories/%d", base, candidate.ID), map[string]any{"version": 2, "status": "confirmed", "value": "已修正风格B"}, "", 200)
	expected = "已修正风格B"
	forbidden = "待确认风格A"
	chat("corrected-effective")
	past := time.Now().Add(-time.Hour)
	db.Model(&types.StoreMemory{}).Where("id = ?", candidate.ID).Update("expires_at", past)
	expected = ""
	forbidden = "已修正风格B"
	chat("expired-not-effective")
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/memories/%d", foreign.ID, candidate.ID), nil, "", 404)
	call(t, r, "DELETE", fmt.Sprintf("%s/memories/%d", base, candidate.ID), nil, "", 200)
	call(t, r, "GET", fmt.Sprintf("%s/memories/%d", base, candidate.ID), nil, "", 404)
	chat("deleted-not-effective")
}

func TestBudgetedSummaryKeepsWholeTurnsAndOriginalHistory(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
	tx := repo.New(db)
	initialGoal := "最初确认的目标XYZ：只研究通勤服装"
	for i := 0; i < 35; i++ {
		run := types.AgentRun{ShopID: shop.ID, ConversationID: c.ID, ClientRequestID: fmt.Sprintf("seed-%d", i), Status: "completed"}
		if err := tx.CreateAgentRun(&run); err != nil {
			t.Fatal(err)
		}
		question := strings.Repeat("历史分析范围", 180)
		if i == 0 {
			question = initialGoal + question
		}
		callID := fmt.Sprintf("history-%d", i)
		messages := []*schema.Message{schema.UserMessage(question), {Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: callID, Type: "function", Function: schema.FunctionCall{Name: "get_inventory_summary", Arguments: `{}`}}}}, {Role: schema.Tool, ToolCallID: callID, Content: `{"data":{"snapshot":"` + strings.Repeat("历史库存数据", 120) + `"}}`}, schema.AssistantMessage(strings.Repeat("历史结论需要重新核验", 180), nil)}
		for j, m := range messages {
			raw, _ := json.Marshal(m)
			v := types.ConversationMessage{RunID: run.ID, Role: string(m.Role), ContentJSON: string(raw)}
			if err := tx.AppendConversationMessage(&c, &v); err != nil {
				t.Fatal(err)
			}
			if j == 0 {
				if err := tx.UpdateAgentRun(&run, map[string]any{"user_message_id": v.ID}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Messages []*schema.Message }
		json.NewDecoder(r.Body).Decode(&in)
		system := ""
		for _, message := range in.Messages {
			if message.Role == schema.System {
				system += message.Content + "\n"
			}
		}
		if !strings.Contains(system, "历史摘要") || !strings.Contains(system, initialGoal) {
			t.Error("summary lost original goal")
		}
		pending := map[string]bool{}
		for _, m := range in.Messages {
			for _, call := range m.ToolCalls {
				pending[call.ID] = true
			}
			if m.Role == schema.Tool {
				if !pending[m.ToolCallID] {
					t.Error("orphan tool response")
				}
				delete(pending, m.ToolCallID)
			}
			if m.Role == schema.User && len(pending) > 0 {
				t.Error("truncated tool group")
			}
		}
		if len(in.Messages) > 100 {
			t.Error("history not reduced by budget")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		localStreamChunk(w, map[string]any{"role": "assistant", "content": "保留原始目标，需要细节可以读取原始历史依据。"}, nil)
		localStreamChunk(w, map[string]any{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(repo.New(db), client)
	r = NewRouter(svc)
	resp := call(t, r, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, c.ID), map[string]any{"message": "继续最初的目标", "client_request_id": "after-summary", "context": map[string]any{"shop_id": shop.ID, "module": "overview", "path": "/overview"}}, "", 200)
	if !strings.Contains(resp.Body.String(), `"type":"run_finished"`) {
		t.Fatal(resp.Body.String())
	}
	summary, err := tx.LatestConversationSummary(c.ID)
	if err != nil || summary == nil || summary.CoveredUntilSeq <= 0 || summary.CoveredUntilSeq%4 != 0 {
		t.Fatal("summary boundary split a completed turn", summary, err)
	}
	var count int64
	db.Model(&types.ConversationMessage{}).Where("conversation_id = ?", c.ID).Count(&count)
	if count != 142 {
		t.Fatal("summary deleted original history", count)
	}
}
