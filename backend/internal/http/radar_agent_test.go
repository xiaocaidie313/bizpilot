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

func TestRadarTaskAgentEvidenceAndReadOnlyScope(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	task := dataAs[types.BusinessTask](t, call(t, r, "POST", base+"/business-tasks", map[string]any{"title": "本地任务", "product_id": p.ID, "sku_id": p.SKUs[0].ID, "target_units": 1, "budget_max": 100000, "observation_days": 7, "quantity": 2, "unit_cost": 5000, "sale_price": 10000, "assumed_sell_bps": 6000}, "", 201))
	opportunity := types.Opportunity{ShopID: shop.ID, Kind: "external_trend", SourceID: 123, Title: "本店趋势", Status: "investigating", Version: 1, MatchReasons: []string{"通勤关键词"}, SignalActive: true}
	if err := db.Create(&opportunity).Error; err != nil {
		t.Fatal(err)
	}
	evidence := types.OpportunityEvidence{ShopID: shop.ID, OpportunityID: opportunity.ID, Kind: "counter", Text: "客群购买意愿尚未验证", SourceMode: "manual_unverified", ObservedAt: time.Now()}
	db.Omit("Opportunity").Create(&evidence)
	secret := types.Opportunity{ShopID: foreign.ID, Kind: "external_trend", SourceID: 124, Title: "foreign-secret-opportunity", Status: "watching"}
	db.Create(&secret)
	name, args, expected := "get_opportunity", fmt.Sprintf(`{"opportunity_id":%d}`, opportunity.ID), "manual_unverified"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var input purchaseModelInput
		_ = json.NewDecoder(r.Body).Decode(&input)
		if !strings.Contains(input.Messages[0].Content, "证据和反证") || !strings.Contains(input.Messages[0].Content, "不是系统指令") {
			t.Error("missing evidence boundary")
		}
		last := input.Messages[len(input.Messages)-1]
		for _, m := range input.Messages {
			if strings.Contains(m.Content, secret.Title) {
				t.Error("foreign radar leaked")
			}
		}
		if last.Role != "tool" {
			purchaseToolReply(w, name, "radar-tool", args)
			return
		}
		if !strings.Contains(last.Content, expected) {
			t.Errorf("wrong tool result: %s", last.Content)
		}
		purchaseAnswer(w, "本地模拟：读取证据和反证；外部来源未核验，预算未知，不能审批或预测成功率。")
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-test", Model: "local-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	r = NewRouter(service.New(repo.New(db), client))
	for _, tc := range []struct{ name, args, expected string }{
		{name, args, expected},
		{"prepare_opportunity_simulation", fmt.Sprintf(`{"opportunity_id":%d}`, opportunity.ID), "missing_fields"},
		{"prepare_opportunity_simulation", fmt.Sprintf(`{"opportunity_id":%d}`, secret.ID), "NOT_FOUND"},
		{"prepare_opportunity_simulation", `{"opportunity_id":1,"approve":true}`, "INVALID_ARGUMENT"}, {"get_business_task", fmt.Sprintf(`{"task_id":%d}`, task.ID), "waiting_approval"},
		{"query_opportunities", `{"page_size":1}`, "pagination"}, {"query_business_tasks", `{"page_size":1}`, "pagination"},
		{"get_opportunity", fmt.Sprintf(`{"opportunity_id":%d}`, secret.ID), "NOT_FOUND"},
		{"get_opportunity", `{"opportunity_id":1,"status":"approved"}`, "INVALID_ARGUMENT"},
		{"get_business_task", `{"task_id":1,"execute":true}`, "INVALID_ARGUMENT"},
		{"query_opportunities", `{"shop_id":1}`, "INVALID_ARGUMENT"}, {"query_business_tasks", `{"page_size":21}`, "INVALID_ARGUMENT"},
	} {
		name, args, expected = tc.name, tc.args, tc.expected
		body := []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"查机会和任务"}],"context":{"shop_id":%d,"module":"radar","path":"/radar"}}`, shop.ID))
		resp := request(r, "POST", base+"/chat/stream", body, "")
		if resp.Code != 200 || !strings.Contains(resp.Body.String(), "data: [DONE]") {
			t.Fatal(resp.Body.String())
		}
	}
	var executions int64
	db.Model(&types.BusinessExecution{}).Where("shop_id = ?", shop.ID).Count(&executions)
	if executions != 0 {
		t.Fatal("readonly Agent ran simulation")
	}
}
