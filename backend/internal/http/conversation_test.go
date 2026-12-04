package http

import (
	"bizpilot/agent/llm"
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func localStreamChunk(w http.ResponseWriter, delta any, finish any) {
	raw, _ := json.Marshal(map[string]any{"id": "local-stream", "object": "chat.completion.chunk", "model": "local", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
	fmt.Fprintf(w, "data: %s\n\n", raw)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}
func TestPersistentConversationRestoresToolPairs(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	var calls atomic.Int32
	var second atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in struct {
			Stream   bool
			Messages []struct {
				Role, Content string
				ToolCalls     []any  `json:"tool_calls"`
				ToolCallID    string `json:"tool_call_id"`
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if !in.Stream {
			t.Error("persistent agent did not stream")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if second.Load() {
			assistantCalls, results := 0, 0
			for _, m := range in.Messages {
				assistantCalls += len(m.ToolCalls)
				if m.Role == "tool" && m.ToolCallID == "stock-evidence" {
					results++
				}
			}
			if assistantCalls < 1 || results < 1 {
				t.Error("restart did not restore paired tool history")
			}
		}
		last := in.Messages[len(in.Messages)-1]
		if last.Role == "user" {
			localStreamChunk(w, map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "stock-evidence", "type": "function", "function": map[string]any{"name": "get_product", "arguments": fmt.Sprintf(`{"product_id":%d}`, p.ID)}}}}, nil)
			localStreamChunk(w, map[string]any{}, "tool_calls")
		} else {
			localStreamChunk(w, map[string]any{"role": "assistant", "content": "查询到本款库存"}, nil)
			localStreamChunk(w, map[string]any{"content": "5件，已建档黑色L缺货。"}, nil)
			localStreamChunk(w, map[string]any{}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	created := call(t, r, "POST", base+"/conversations", map[string]any{}, "persistent-conversation", 201)
	c := dataAs[types.Conversation](t, created)
	call(t, r, "GET", created.Header().Get("Location"), nil, "", 200)
	path := fmt.Sprintf("%s/conversations/%d", base, c.ID)
	body := map[string]any{"message": "检查当前款式库存", "client_request_id": "round-one", "context": map[string]any{"shop_id": shop.ID, "module": "products", "path": "/products", "selected_product_id": p.ID}}
	first := call(t, r, "POST", path+"/chat", body, "", 200)
	if !strings.Contains(first.Body.String(), `"type":"delta"`) || !strings.Contains(first.Body.String(), `"type":"run_finished"`) || !strings.Contains(first.Body.String(), "data: [DONE]") {
		t.Fatal("persistent stream incomplete", first.Body.String())
	}
	var messages []types.ConversationMessage
	db.Where("conversation_id = ?", c.ID).Order("seq").Find(&messages)
	if len(messages) != 4 || messages[1].Role != "assistant" || !strings.Contains(messages[1].ContentJSON, "stock-evidence") || messages[2].Role != "tool" || !strings.Contains(messages[2].ContentJSON, "stock-evidence") {
		t.Fatal("did not persist paired model/tool messages", messages)
	}
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	if run.Status != "completed" || run.ModelRequests != 2 || run.ToolExecutions != 1 {
		t.Fatal("incorrect run audit", run)
	}
	call(t, r, "POST", path+"/chat", body, "", 200)
	if calls.Load() != 2 {
		t.Fatal("request replay made new provider calls")
	}
	body["message"] = "different request"
	call(t, r, "POST", path+"/chat", body, "", 409)
	// New service instance has no in-memory history; PostgreSQL must restore it.
	second.Store(true)
	r = NewRouter(service.New(repo.New(db), client))
	body["message"] = "刚才哪个规格缺货？"
	body["client_request_id"] = "round-two"
	secondResponse := call(t, r, "POST", path+"/chat", body, "", 200)
	if !strings.Contains(secondResponse.Body.String(), `"type":"run_finished"`) {
		t.Fatal(secondResponse.Body.String())
	}
	page := call(t, r, "GET", path+"/messages?limit=2", nil, "", 200)
	if !strings.Contains(page.Body.String(), `"has_more":true`) || !strings.Contains(page.Body.String(), `"tool_calls"`) {
		t.Fatal("history/audit pagination missing", page.Body.String())
	}
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/conversations/%d/messages", foreign.ID, c.ID), nil, "", 404)
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/runs/%d", foreign.ID, run.ID), nil, "", 404)
	call(t, r, "DELETE", path, nil, "", 200)
	var remaining int64
	db.Model(&types.ConversationMessage{}).Where("conversation_id = ?", c.ID).Count(&remaining)
	if remaining != 0 {
		t.Fatal("conversation deletion left message history")
	}
	call(t, r, "GET", path, nil, "", 404)
}

func TestPersistentConversationBusyCancelAndRecovery(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, _ := db.DB()
	defer connection.Close()
	var name string
	db.Raw("select current_database()").Scan(&name)
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("unsafe test database")
	}
	if err = dbpkg.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(db); err != nil {
		t.Fatal(err)
	}
	r := SetupRouter(db)
	shop := dataAs[types.Shop](t, call(t, r, "POST", "/api/v1/shops", map[string]any{"name": "会话取消隔离验收", "type": "clothing"}, "", 201))
	defer func() {
		var conversations []types.Conversation
		db.Where("shop_id = ?", shop.ID).Find(&conversations)
		for _, c := range conversations {
			repo.New(db).DeleteConversationData(c.ID)
		}
		db.Exec("DELETE FROM owner_shops WHERE shop_id = ?", shop.ID)
		db.Delete(&types.Shop{}, shop.ID)
	}()
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", map[string]any{}, "", 201))
	started := make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		started <- struct{}{}
		<-r.Context().Done()
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(repo.New(db), client)
	in := types.PersistentChatInput{Message: "等待查询", ClientRequestID: "cancel-run", Context: types.ChatContext{ShopID: shop.ID, Module: "products", Path: "/products"}}
	stream, run, err := svc.OpenConversationStream(context.Background(), shop.ID, c.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, e := stream.Next()
			if e != nil {
				if e != io.EOF && e != context.Canceled { /* canceled transport is expected */
				}
				return
			}
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("provider did not start")
	}
	in.ClientRequestID = "concurrent"
	if _, _, e := svc.OpenConversationStream(context.Background(), shop.ID, c.ID, in); e == nil {
		t.Fatal("same conversation ran concurrently")
	}
	if _, err = svc.CancelAgentRun(context.Background(), shop.ID, run.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not stop stream")
	}
	stored, err := repo.New(db).GetAgentRun(shop.ID, run.ID)
	if err != nil || stored.Status != "canceled" {
		t.Fatal("cancellation not persisted", stored, err)
	}
	expired := types.AgentRun{ShopID: shop.ID, ConversationID: c.ID, ClientRequestID: "expired", Status: "running", LeaseUntil: time.Now().Add(-time.Minute)}
	db.Omit("Conversation").Create(&expired)
	db.Model(&types.Conversation{}).Where("id = ?", c.ID).Update("active_run_id", expired.ID)
	if err = svc.RecoverAgentRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
	stored, _ = repo.New(db).GetAgentRun(shop.ID, expired.ID)
	if stored.Status != "failed" || stored.ErrorCode != "RUN_INTERRUPTED" {
		t.Fatal("expired run not recovered")
	}
}
