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

func TestStoreProfileContract(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	path := fmt.Sprintf("/api/v1/shops/%d/profile", shop.ID)
	initial := dataAs[types.StoreProfileView](t, call(t, router, "GET", path, nil, "", 200))
	if initial.ShopID != shop.ID || initial.Version != 0 || initial.UpdatedAt != nil || initial.AvailableCash != nil || initial.PlanningCash != nil || len(initial.MissingFields) != 8 {
		t.Fatalf("unknown values fabricated: %+v", initial)
	}
	var count int64
	if err := database.Model(&types.StoreProfile{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("GET must not create profiles", err)
	}
	body := map[string]any{"version": 0, "target_customer": " 25至35岁通勤女性 ", "main_categories": "针织衫、衬衫", "style_positioning": "简约通勤", "operating_goal": "控制秋装积压", "available_cash": 1500000, "minimum_cash_reserve": 500000, "max_trial_budget": 200000, "risk_preference": "cautious"}
	first := call(t, router, "PUT", path, body, "profile-save", 200)
	saved := dataAs[types.StoreProfileView](t, first)
	if saved.Version != 1 || saved.TargetCustomer != "25至35岁通勤女性" || saved.UpdatedAt == nil || *saved.PlanningCash != 1000000 || *saved.EffectiveTrialCap != 200000 || len(saved.MissingFields) != 0 {
		t.Fatalf("wrong profile: %s", first.Body.String())
	}
	replay := call(t, router, "PUT", path, body, "profile-save", 200)
	if replay.Body.String() != first.Body.String() {
		t.Fatal("idempotency replay changed result")
	}
	conflict := call(t, router, "PUT", path, body, "", 409)
	if !strings.Contains(conflict.Body.String(), "PROFILE_VERSION_CONFLICT") {
		t.Fatal("stale version overwritten")
	}
	for _, invalid := range []string{
		`{}`, `null`, `{"version":-1}`, `{"version":1,"available_cash":-1}`, `{"version":1,"available_cash":1.2}`, `{"version":1,"available_cash":1000000000001}`, `{"version":1,"risk_preference":"unknown"}`, `{"version":1,"shop_id":999}`, `{"version":1} {}`, `{"version":1,"target_customer":"` + strings.Repeat("服", 1001) + `"}`,
	} {
		response := request(router, "PUT", path, []byte(invalid), "")
		if response.Code != 400 {
			t.Fatalf("accepted bad profile: %s: %d", invalid, response.Code)
		}
	}
	call(t, router, "GET", path+"?shop_id=999", nil, "", 400)
	call(t, router, "PUT", path+"?unknown=1", body, "", 400)
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/profile", foreign.ID), nil, "", 404)
	call(t, router, "PUT", fmt.Sprintf("/api/v1/shops/%d/profile", foreign.ID), body, "", 404)
	// Zero budgets and a reserve exceeding available cash both yield a zero cap.
	zero := dataAs[types.StoreProfileView](t, call(t, router, "PUT", path, map[string]any{"version": 1, "available_cash": 0, "minimum_cash_reserve": 50000, "max_trial_budget": 0}, "", 200))
	if zero.AvailableCash == nil || *zero.AvailableCash != 0 || *zero.PlanningCash != 0 || *zero.EffectiveTrialCap != 0 {
		t.Fatal("zero treated as unknown")
	}
	cleared := dataAs[types.StoreProfileView](t, call(t, router, "PUT", path, map[string]any{"version": 2, "available_cash": nil, "minimum_cash_reserve": nil, "max_trial_budget": nil, "risk_preference": nil}, "", 200))
	if cleared.Version != 3 || cleared.AvailableCash != nil || cleared.RiskPreference != nil || cleared.PlanningCash != nil || cleared.EffectiveTrialCap != nil || len(cleared.MissingFields) != 8 {
		t.Fatal("clearing retained old values")
	}
	loaded := dataAs[types.StoreProfileView](t, call(t, router, "GET", path, nil, "", 200))
	if loaded.Version != 3 || loaded.AvailableCash != nil {
		t.Fatal("null did not persist")
	}
}

func TestStoreProfileAgentFreshEvidence(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	profilePath := fmt.Sprintf("/api/v1/shops/%d/profile", shop.ID)
	call(t, router, "PUT", profilePath, map[string]any{"version": 0, "main_categories": "针织衫", "available_cash": 1500000, "minimum_cash_reserve": 500000, "max_trial_budget": 200000}, "", 200)
	secret := types.StoreProfile{ShopID: foreign.ID, StoreProfileFields: types.StoreProfileFields{MainCategories: "其他店铺私有品类"}, Version: 1}
	if err := database.Create(&secret).Error; err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	var wrongArgs atomic.Bool
	var expected atomic.Int64
	expected.Store(200000)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var input struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if input.Messages[len(input.Messages)-1].Role != "tool" {
			if !strings.Contains(input.Messages[0].Content, "小型服装零售店") || !strings.Contains(input.Messages[0].Content, "get_store_profile") {
				t.Error("missing clothing or profile instructions")
			}
			args := "{}"
			if wrongArgs.Load() {
				args = fmt.Sprintf(`{"shop_id":%d}`, foreign.ID)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"id": "profile", "type": "function", "function": map[string]any{"name": "get_store_profile", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
			return
		}
		last := input.Messages[len(input.Messages)-1].Content
		if strings.Contains(last, "其他店铺私有品类") {
			t.Error("foreign profile leaked")
		}
		if !wrongArgs.Load() {
			var result struct{ Data types.StoreProfileView }
			if err := json.Unmarshal([]byte(last), &result); err != nil || result.Data.EffectiveTrialCap == nil || *result.Data.EffectiveTrialCap != expected.Load() || result.Data.MainCategories != "针织衫" {
				t.Errorf("stale or wrong tool result: %s", last)
			}
		} else if !strings.Contains(last, "INVALID_ARGUMENT") {
			t.Error("tool accepted shop override")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "本地模拟：已查询最新服装店约束，缺少成本时不能确定采购量。"}, "finish_reason": "stop"}}})
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-test", Model: "local-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router = NewRouter(service.New(repo.New(database), client))
	chatPath := fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID)
	body := []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"这家服装店如何控制补货试错预算？"}],"context":{"shop_id":%d,"module":"settings","path":"/settings"}}`, shop.ID))
	for round := 0; round < 2; round++ {
		response := request(router, "POST", chatPath, body, "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"type":"tool_result"`) || !strings.Contains(response.Body.String(), `"tool":"get_store_profile"`) || !strings.Contains(response.Body.String(), "data: [DONE]") {
			t.Fatalf("profile evidence flow failed: %s", response.Body.String())
		}
		if round == 0 {
			call(t, router, "PUT", profilePath, map[string]any{"version": 1, "main_categories": "针织衫", "available_cash": 500000, "minimum_cash_reserve": 500000, "max_trial_budget": 200000}, "", 200)
			expected.Store(0)
		}
	}
	wrongArgs.Store(true)
	response := request(router, "POST", chatPath, body, "")
	if !strings.Contains(response.Body.String(), `"type":"tool_error"`) || strings.Contains(response.Body.String(), "其他店铺私有品类") {
		t.Fatal("tool scope validation failed")
	}
	if requests.Load() != 6 {
		t.Fatalf("unexpected model requests: %d", requests.Load())
	}
}
