package http

import (
	"bizpilot/internal/types"
	"fmt"
	"testing"
	"time"
)

func TestOpportunityRadarEvidenceAndTaskLoop(t *testing.T) {
	db, r, _, foreign := inventorySignalFixture(t)
	demo := dataAs[types.DemoShopResult](t, call(t, r, "POST", "/api/v1/demo-shops", map[string]any{"seed": 11}, "radar-demo", 201))
	base := fmt.Sprintf("/api/v1/shops/%d", demo.ID)
	topicResponse := call(t, r, "POST", base+"/radar/topics", map[string]any{"name": "工装讨论观察", "keywords": []string{"工装"}, "source_name": "测试手工记录", "source_url": "https://example.com/trend", "metric_name": "讨论条数", "unit": "条"}, "radar-topic", 201)
	topic := dataAs[types.RadarTopic](t, topicResponse)
	call(t, r, "GET", topicResponse.Header().Get("Location"), nil, "", 200)
	obsPath := fmt.Sprintf("%s/radar/topics/%d/observations", base, topic.ID)
	for i, days := range []int{13, 11, 9, 6, 4, 2} {
		value := 10.0
		if i >= 3 {
			value = 20
		}
		resp := call(t, r, "POST", obsPath, map[string]any{"observed_at": time.Now().AddDate(0, 0, -days), "value": value}, "", 201)
		call(t, r, "GET", resp.Header().Get("Location"), nil, "", 200)
	}
	call(t, r, "POST", obsPath, map[string]any{"observed_at": time.Now().AddDate(0, 0, -2), "value": 20}, "", 409)
	for _, body := range []any{map[string]any{"observed_at": time.Now().AddDate(0, 0, 1), "value": 1}, map[string]any{"observed_at": time.Now(), "value": -1}, map[string]any{"observed_at": time.Now(), "value": 1, "source_url": "file:///C:/secret"}, map[string]any{"observed_at": time.Now(), "value": 1, "source_mode": "verified"}} {
		call(t, r, "POST", obsPath, body, "", 400)
	}
	detail := dataAs[types.RadarTopicDetail](t, call(t, r, "GET", fmt.Sprintf("%s/radar/topics/%d", base, topic.ID), nil, "", 200))
	if !detail.Analysis.Eligible || detail.Analysis.Growth == nil || *detail.Analysis.Growth != 1 || detail.Analysis.ZScore != nil {
		t.Fatal("trend zero variance handling wrong", detail.Analysis)
	}
	scan := dataAs[types.RadarScanResult](t, call(t, r, "POST", base+"/radar/scans", map[string]any{}, "first-scan", 200))
	if scan.InternalCandidates < 2 || scan.ExternalCandidates != 1 {
		t.Fatal("missing candidates", scan)
	}
	list := func() []types.Opportunity {
		return dataAs[[]types.Opportunity](t, call(t, r, "GET", base+"/opportunities", nil, "", 200))
	}
	rows := list()
	count := len(rows)
	call(t, r, "POST", base+"/radar/scans", map[string]any{}, "second-scan", 200)
	if len(list()) != count {
		t.Fatal("duplicate candidates on rescan")
	}
	var external types.Opportunity
	for _, o := range list() {
		if o.Kind == "external_trend" {
			external = o
		}
	}
	oppPath := fmt.Sprintf("%s/opportunities/%d", base, external.ID)
	e := call(t, r, "POST", oppPath+"/evidence", map[string]any{"kind": "counter", "text": "本店客群尚未确认会购买", "source_name": "访谈笔记", "observed_at": time.Now()}, "counter", 201)
	call(t, r, "GET", e.Header().Get("Location"), nil, "", 200)
	o := dataAs[types.OpportunityDetail](t, call(t, r, "GET", oppPath, nil, "", 200))
	if o.Evidence[0].Kind != "counter" || o.Evidence[0].SourceMode != "manual_unverified" || len(o.MatchReasons) == 0 {
		t.Fatal("missing counter evidence or match")
	}
	call(t, r, "PATCH", oppPath, map[string]any{"version": o.Version - 1, "status": "watching"}, "", 409)
	call(t, r, "PATCH", oppPath, map[string]any{"version": o.Version, "status": "archived"}, "", 200)
	call(t, r, "POST", base+"/radar/scans", map[string]any{}, "", 200)
	o = dataAs[types.OpportunityDetail](t, call(t, r, "GET", oppPath, nil, "", 200))
	if o.Status != "archived" {
		t.Fatal("rescan erased disposition")
	}
	call(t, r, "PATCH", oppPath, map[string]any{"version": o.Version, "status": "investigating"}, "", 200)
	products := dataAs[[]types.Product](t, call(t, r, "GET", base+"/products", nil, "", 200))
	product := dataAs[types.ProductDetail](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d", base, products[0].ID), nil, "", 200))
	input := map[string]any{"title": "雷达小额验证", "product_id": product.ID, "sku_id": product.SKUs[0].ID, "target_units": 2, "budget_max": 100000, "observation_days": 7, "quantity": 5, "unit_cost": 5000, "sale_price": 10000, "assumed_sell_bps": 6000}
	taskResponse := call(t, r, "POST", oppPath+"/tasks", input, "convert", 201)
	task := dataAs[types.BusinessTask](t, taskResponse)
	call(t, r, "GET", taskResponse.Header().Get("Location"), nil, "", 200)
	if task.SourceKind != "opportunity" || task.SourceID != o.ID || task.Status != "waiting_approval" {
		t.Fatal("task lineage missing")
	}
	call(t, r, "POST", oppPath+"/tasks", input, "", 409)
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/opportunities/%d", foreign.ID, o.ID), nil, "", 404)
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/radar/topics/%d", foreign.ID, topic.ID), nil, "", 404)
	// Old internal signals remain visible but cannot masquerade as current growth.
	db.Model(&types.Order{}).Where("shop_id = ?", demo.ID).Update("completed_at", time.Now().AddDate(0, 0, -60))
	call(t, r, "POST", base+"/radar/scans", map[string]any{}, "", 200)
	for _, row := range list() {
		if row.Kind == "internal_growth" && row.SignalActive {
			t.Fatal("stale growth still active")
		}
	}
}
