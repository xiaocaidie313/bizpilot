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

func TestLargeLiveToolResultIsProjectedAndOriginalCanBeRead(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	description := strings.Repeat("原始商品说明必须保留用于回看。", 4000)
	if e := database.Model(&types.Product{}).Where("id = ?", p.ID).Update("description", description).Error; e != nil {
		t.Fatal(e)
	}
	phase := 0
	sourceRun := uint(0)
	expected := ""
	args := ""
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input purchaseModelInput
		if e := json.NewDecoder(r.Body).Decode(&input); e != nil {
			t.Error(e)
			return
		}
		last := input.Messages[len(input.Messages)-1]
		w.Header().Set("Content-Type", "text/event-stream")
		if last.Role == "user" {
			name, arguments := "get_product", fmt.Sprintf(`{"product_id":%d}`, p.ID)
			if phase > 0 {
				name, arguments = "get_tool_evidence", args
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "evidence-source", "type": "function", "function": map[string]any{"name": name, "arguments": arguments}}}}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			if phase == 0 {
				if !strings.Contains(last.Content, "_model_projection") || strings.Contains(last.Content, description) {
					t.Error("huge result was not projected before provider call")
				}
			} else if !strings.Contains(last.Content, expected) {
				t.Error("unexpected paged evidence result", last.Content)
			}
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "已核对当前依据，原始说明可按需读取，未知成本仍未知。"}, nil)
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
	c := dataAs[types.Conversation](t, call(t, router, "POST", base+"/conversations", map[string]any{}, "", 201))
	other := dataAs[types.Conversation](t, call(t, router, "POST", base+"/conversations", map[string]any{}, "", 201))
	send := func(conversation uint, key string) {
		t.Helper()
		body := map[string]any{"message": "核对商品及原始工具依据", "client_request_id": key, "context": map[string]any{"shop_id": shop.ID, "module": "products", "path": "/products"}}
		result := call(t, router, "POST", fmt.Sprintf("%s/conversations/%d/chat", base, conversation), body, "", 200)
		if !strings.Contains(result.Body.String(), `"type":"run_finished"`) {
			t.Fatal(result.Body.String())
		}
	}
	send(c.ID, "large-product")
	var run types.AgentRun
	database.Where("conversation_id = ?", c.ID).First(&run)
	sourceRun = run.ID
	var saved types.AgentToolCall
	database.Where("run_id = ? AND provider_call_id = ?", run.ID, "evidence-source").First(&saved)
	if !strings.Contains(saved.ResultJSON, description) {
		t.Fatal("full original tool result was not stored")
	}
	phase = 1
	args = fmt.Sprintf(`{"run_id":%d,"tool_call_id":"evidence-source","path":"/data/stock"}`, sourceRun)
	expected = `"data":5`
	send(c.ID, "read-stock")
	args = fmt.Sprintf(`{"run_id":%d,"tool_call_id":"evidence-source","path":"/data/description","offset":0,"limit":120}`, sourceRun)
	expected = `"next_offset":120`
	send(c.ID, "read-description")
	expected = "NOT_FOUND"
	send(other.ID, "block-other-conversation")
	args = fmt.Sprintf(`{"run_id":%d,"tool_call_id":"evidence-source","path":"/~2"}`, sourceRun)
	expected = "INVALID_ARGUMENT"
	send(c.ID, "block-invalid-pointer")
}
