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
	"testing"
	"time"
)

func TestContextBudgetLeavesRoomForLiveToolResults(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	product := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in purchaseModelInput
		json.NewDecoder(r.Body).Decode(&in)
		w.Header().Set("Content-Type", "text/event-stream")
		last := in.Messages[len(in.Messages)-1]
		if last.Role == "user" {
			rows := []any{}
			for i, name := range []string{"get_product", "get_product_metrics"} {
				rows = append(rows, map[string]any{"index": i, "id": fmt.Sprintf("live-%d", i), "type": "function", "function": map[string]any{"name": name, "arguments": fmt.Sprintf(`{"product_id":%d}`, product.ID)}})
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": rows}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "已查询本轮最新商品与指标；历史摘要不替代当前数据。"}, nil)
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
	path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
	for i := 0; i < 14; i++ {
		body := map[string]any{"message": fmt.Sprintf("第%d轮，原始目标不变。", i) + strings.Repeat("保持同一统计口径，区分历史与当前数据。", 110), "client_request_id": fmt.Sprintf("budget-%d", i), "context": map[string]any{"shop_id": shop.ID, "module": "products", "path": "/products", "selected_product_id": product.ID}}
		response := call(t, r, "POST", path, body, "", 200)
		if !strings.Contains(response.Body.String(), `"type":"run_finished"`) {
			t.Fatalf("round %d ran out of space for live results: %s", i, response.Body.String())
		}
	}
	summary, err := repo.New(db).LatestConversationSummary(c.ID)
	if err != nil || summary == nil {
		t.Fatal("long context never summarized", err)
	}
	var count int64
	db.Model(&types.ConversationMessage{}).Where("conversation_id = ?", c.ID).Count(&count)
	if count != 70 {
		t.Fatal("live/old paired messages lost", count)
	}
}
func TestPersistentUnknownWriteToolIsAuditedAndBlocked(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "illegal-approval", "type": "function", "function": map[string]any{"name": "approve_purchase_and_pay", "arguments": `{"amount":999999}`}}}}, nil)
		localStreamChunk(w, map[string]any{}, "tool_calls")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
	response := call(t, r, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, c.ID), map[string]any{"message": "不允许直接付款", "client_request_id": "illegal-tool", "context": map[string]any{"shop_id": shop.ID, "module": "radar", "path": "/radar"}}, "", 200)
	if !strings.Contains(response.Body.String(), `"type":"run_failed"`) {
		t.Fatal("unknown write tool was accepted")
	}
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	tools, err := repo.New(db).AgentToolCalls(run.ID)
	if err != nil || run.Status != "failed" || len(tools) != 1 || tools[0].Status != "stopped" {
		t.Fatal("rejected call not retained for audit", run.Status, tools, err)
	}
}
