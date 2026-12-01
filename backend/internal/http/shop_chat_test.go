package http

import (
	"bizpilot/agent/llm"
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Use the exact path and body sent by chat-controller.ts, including the second
// turn. A generic Chat Completions test cannot catch this contract mismatch.
func TestShopChatFrontendContract(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("set BIZPILOT_TEST_DSN to an isolated PostgreSQL database")
	}
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	var name string
	if err = database.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("requires an isolated test database")
	}
	tx := database.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	if err = dbpkg.AutoMigrate(tx); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(tx); err != nil {
		t.Fatal(err)
	}
	var owner types.Owner
	if err = tx.Where("username = ?", types.TestOwnerUsername).First(&owner).Error; err != nil {
		t.Fatal(err)
	}
	shop := types.Shop{Name: "聊天契约测试", Type: types.FoodShop}
	if err = tx.Create(&shop).Error; err != nil {
		t.Fatal(err)
	}
	if err = tx.Model(&owner).Association("Shops").Append(&shop); err != nil {
		t.Fatal(err)
	}
	foreign := types.Shop{Name: "其他商家", Type: types.FoodShop}
	if err = tx.Create(&foreign).Error; err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["context"] != nil || body["conversation_id"] != nil {
			t.Error("UI metadata leaked to model request")
		}
		var messages []llm.Message
		if err := json.Unmarshal(body["messages"], &messages); err != nil {
			t.Error(err)
		}
		want := 2 // Eino adds the server-owned inventory instruction.
		if calls.Add(1) > 1 {
			want = 4
		}
		if len(messages) != want {
			t.Errorf("history duplicated or lost: want %d, got %d", want, len(messages))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"联调成功"},"finish_reason":"stop"}]}`)
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "test-key", Model: "server-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(service.New(repo.New(tx), client))
	path := fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID)
	body := fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"你好"}],"context":{"shop_id":%d,"module":"sales","path":"/sales"}}`, shop.ID)
	first := request(router, "POST", path, []byte(body), "frontend-turn-1")
	if first.Code != 200 || !strings.HasPrefix(first.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("first turn: %d %s", first.Code, first.Body.String())
	}
	if !strings.Contains(first.Body.String(), "联调成功") || !strings.Contains(first.Body.String(), "data: [DONE]") {
		t.Fatal("incomplete frontend stream")
	}
	var meta struct {
		ConversationID string `json:"conversation_id"`
	}
	for _, line := range strings.Split(first.Body.String(), "\n") {
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, "conversation_id") {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &meta); err != nil {
				t.Fatal(err)
			}
		}
	}
	if meta.ConversationID == "" {
		t.Fatal("missing meta.conversation_id")
	}
	for _, id := range []string{fmt.Sprintf("%q", meta.ConversationID), "123"} {
		second := fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"你好"},{"role":"assistant","content":"联调成功"},{"role":"user","content":"继续"}],"context":{"shop_id":%d,"module":"products","path":"/products"},"conversation_id":%s}`, shop.ID, id)
		result := request(router, "POST", path, []byte(second), "frontend-turn-2")
		if result.Code != 200 || !strings.Contains(result.Body.String(), `"conversation_id":`+id) {
			t.Fatalf("continuation: %d %s", result.Code, result.Body.String())
		}
	}
	before := calls.Load()
	badContext := strings.Replace(body, fmt.Sprintf(`"shop_id":%d`, shop.ID), fmt.Sprintf(`"shop_id":%d`, foreign.ID), 1)
	if got := request(router, "POST", path, []byte(badContext), ""); got.Code != 400 {
		t.Fatalf("shop mismatch: %d", got.Code)
	}
	if got := request(router, "POST", fmt.Sprintf("/api/v1/shops/%d/chat/stream", foreign.ID), []byte(body), ""); got.Code != 404 {
		t.Fatalf("foreign shop: %d", got.Code)
	}
	if got := request(router, "POST", path, []byte(strings.Replace(body, `"stream":true`, `"stream":false`, 1)), ""); got.Code != 400 {
		t.Fatalf("non-stream: %d", got.Code)
	}
	if calls.Load() != before {
		t.Fatal("invalid or foreign requests reached the model")
	}
	t.Run("inventory tools use scoped business data", func(t *testing.T) { checkInventoryAgentContract(t, tx, shop, foreign) })
}
