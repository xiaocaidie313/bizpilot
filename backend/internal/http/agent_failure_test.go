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

func TestPersistentAgentFailuresKeepSpecificReasonAndReplayWithoutBilling(t *testing.T) {
	for _, tc := range []struct {
		name, finish, code string
		status, requests   int
	}{
		{"empty", "stop", "AGENT_EMPTY_RESPONSE", 200, 2},
		{"raw tool protocol", "stop", "AGENT_TOOL_PROTOCOL_ERROR", 200, 2},
		{"truncated reasoning", "length", "AGENT_OUTPUT_TRUNCATED", 200, 2},
		{"provider balance", "", "MODEL_INSUFFICIENT_BALANCE", 402, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, router, shop, _ := inventorySignalFixture(t)
			var requests atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if tc.status != 200 {
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"error":{"message":"private provider diagnostic","type":"billing"}}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.name == "raw tool protocol" {
					for _, part := range []string{"证据已齐。", "<｜", "｜DSML｜｜ invoke name=\"create_decision_draft\">", "未执行的参数"} {
						localStreamChunk(w, map[string]any{"role": "assistant", "content": part}, nil)
					}
				} else {
					localStreamChunk(w, map[string]any{"role": "assistant", "reasoning_content": "private reasoning"}, nil)
				}
				localStreamChunk(w, map[string]any{}, tc.finish)
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer upstream.Close()
			client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "fixture", Model: "fixture", Timeout: 3 * time.Second})
			if err != nil {
				t.Fatal(err)
			}
			router = NewRouter(service.New(repo.New(database), client))
			base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
			c := dataAs[types.Conversation](t, call(t, router, "POST", base+"/conversations", map[string]any{}, "", 201))
			path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
			body := map[string]any{"message": "调查本店经营", "client_request_id": "failure-audit", "context": map[string]any{"shop_id": shop.ID, "module": "radar", "path": "/radar"}}
			for replay := 0; replay < 2; replay++ {
				response := call(t, router, "POST", path, body, "", 200)
				text := response.Body.String()
				if !strings.Contains(text, tc.code) || strings.Contains(text, `"type":"run_finished"`) || strings.Contains(text, "private") || strings.Contains(text, "DSML") {
					t.Fatal("unsafe or generic failure", text)
				}
				if requests.Load() != int32(tc.requests) {
					t.Fatal("unbounded retry or billed replay", requests.Load())
				}
			}
			var run types.AgentRun
			if err := database.Where("conversation_id = ?", c.ID).First(&run).Error; err != nil {
				t.Fatal(err)
			}
			if run.Status != "failed" || run.ErrorCode != tc.code || run.ModelRequests != tc.requests {
				t.Fatal("wrong audit", run)
			}
			if tc.status == 200 {
				var message types.ConversationMessage
				database.Where("run_id = ? AND role = ?", run.ID, "assistant").Last(&message)
				var saved struct {
					Meta struct {
						Finish string `json:"finish_reason"`
					} `json:"response_meta"`
				}
				if err := json.Unmarshal([]byte(message.ContentJSON), &saved); err != nil || saved.Meta.Finish != tc.finish || strings.Contains(message.ContentJSON, "private") {
					t.Fatal("finish metadata not safely retained", message.ContentJSON)
				}
			}
		})
	}
}
