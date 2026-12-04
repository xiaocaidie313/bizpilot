package http

import (
	"bizpilot/internal/types"
	"fmt"
	"testing"
	"time"
)

func TestRadarCandidateGateGroupingDossierAndManualObservation(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	now := time.Now()
	cash, reserve, cap := int64(100000), int64(0), int64(5000)
	profile := types.StoreProfile{ShopID: shop.ID, StoreProfileFields: types.StoreProfileFields{MainCategories: "工装", AvailableCash: &cash, MinimumCashReserve: &reserve, MaxTrialBudget: &cap}}
	if e := db.Create(&profile).Error; e != nil {
		t.Fatal(e)
	}
	product := types.Product{ShopID: shop.ID, Title: "复古工装裤", Price: 10000, Stock: 20}
	if e := db.Create(&product).Error; e != nil {
		t.Fatal(e)
	}
	makeHotspot := func(title string, source uint, at time.Time) types.RadarHotspot {
		h := types.RadarHotspot{ShopID: shop.ID, SourceID: source, Identity: title, Title: title, NormalizedTitle: title, Provider: "dataxapi", Platform: "douyin", Metric: "heat", FirstSeenAt: at, LastSeenAt: at}
		if e := db.Create(&h).Error; e != nil {
			t.Fatal(e)
		}
		return h
	}
	h := makeHotspot("复古工装裤", 1, now)
	makeHotspot("社会新闻话题", 2, now)
	makeHotspot("工装旧话题", 3, now.Add(-72*time.Hour))
	one := 10.0
	if e := db.Create(&types.RadarSnapshot{ShopID: shop.ID, HotspotID: h.ID, CollectionID: 100, Metric: "heat", Heat: &one, FetchedAt: now}).Error; e != nil {
		t.Fatal(e)
	}
	scan := dataAs[types.RadarScanResult](t, call(t, r, "POST", base+"/radar/scans", map[string]any{}, "gate-first", 200))
	if scan.ExternalCandidates != 0 || scan.ExternalPoolCount != 3 {
		t.Fatalf("raw headlines admitted %+v", scan)
	}
	pool := dataAs[[]types.RadarHotspotDetail](t, call(t, r, "GET", base+"/radar/hotspots", nil, "", 200))
	for _, d := range pool {
		if d.Eligible {
			t.Fatal("single snapshot qualified")
		}
	}
	path := fmt.Sprintf("%s/radar/hotspots/%d/opportunities", base, h.ID)
	created := call(t, r, "POST", path, map[string]any{}, "manual-entry", 201)
	o := dataAs[types.Opportunity](t, created)
	if o.SignalTier != "watch" || o.EntryMode != "manual" || o.Recommendation != "observe" {
		t.Fatal("manual entry not provisional", o)
	}
	replay := dataAs[types.Opportunity](t, call(t, r, "POST", path, map[string]any{}, "manual-entry", 201))
	if replay.ID != o.ID {
		t.Fatal("manual duplicate")
	}
	call(t, r, "POST", fmt.Sprintf("/api/v1/shops/%d/radar/hotspots/%d/opportunities", foreign.ID, h.ID), map[string]any{}, "foreign-manual", 404)
	for _, d := range pool {
		if d.CandidateStage == "unmatched" || d.CandidateStage == "stale" {
			call(t, r, "POST", fmt.Sprintf("%s/radar/hotspots/%d/opportunities", base, d.ID), map[string]any{}, "", 400)
		}
	}
	second := makeHotspot("复古工装裤", 4, now)
	db.Model(&second).Updates(map[string]any{"provider": "feeda", "platform": "xiaohongshu", "metric": "hot_value"})
	for i, heat := range []float64{10, 20, 30} {
		at := now.Add(time.Duration(i-2) * 13 * time.Hour)
		v := heat
		if e := db.Create(&types.RadarSnapshot{ShopID: shop.ID, HotspotID: second.ID, CollectionID: uint(200 + i), Metric: "hot_value", Heat: &v, FetchedAt: at}).Error; e != nil {
			t.Fatal(e)
		}
	}
	scan = dataAs[types.RadarScanResult](t, call(t, r, "POST", base+"/radar/scans", map[string]any{}, "gate-rising", 200))
	if scan.ExternalCandidates != 1 {
		t.Fatal("same title not grouped", scan)
	}
	rows := dataAs[[]types.Opportunity](t, call(t, r, "GET", base+"/opportunities?origin=external", nil, "", 200))
	if len(rows) != 1 || rows[0].ID != o.ID || rows[0].SignalTier != "established" {
		t.Fatal("watch did not upgrade in place", rows)
	}
	opp := fmt.Sprintf("%s/opportunities/%d", base, o.ID)
	call(t, r, "POST", opp+"/evidence", map[string]any{"kind": "counter", "text": "尚无直接购买意愿证据", "source_name": "店主访谈", "observed_at": now}, "counter-depth", 201)
	detail := dataAs[types.OpportunityDetail](t, call(t, r, "GET", opp, nil, "", 200))
	if len(detail.ExternalSources) != 2 || detail.Hotspot == nil || detail.Hotspot.Growth == nil || *detail.Hotspot.Growth != 2 || detail.Dossier.CounterEvidenceCount != 1 || len(detail.Dossier.Products) != 1 || detail.Dossier.ValidationHint == "" {
		t.Fatalf("incomplete dossier %+v", detail)
	}
	if detail.Dossier.Products[0].Inventory.InventoryCost != nil || detail.Dossier.Products[0].Profit.Status != "no_sales" {
		t.Fatal("unknown costs invented")
	}
	task := dataAs[types.BusinessTask](t, call(t, r, "POST", opp+"/tasks", map[string]any{"title": "工装小额验证", "product_id": product.ID, "objective": detail.Dossier.ValidationHint, "target_units": 2, "budget_max": 5000, "observation_days": 7, "quantity": 2, "unit_cost": 1000, "sale_price": 10000, "assumed_sell_bps": 6000}, "depth-task", 201))
	if task.SourceID != o.ID || task.Status != "waiting_approval" {
		t.Fatal("validation bypassed approval", task)
	}
}
