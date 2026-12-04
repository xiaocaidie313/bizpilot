package service

import (
	"bizpilot/internal/types"
	"testing"
	"time"
)

func floatPtr(v float64) *float64 { return &v }
func TestHotspotNeedsHistoryAndSameMetric(t *testing.T) {
	now := time.Now()
	h := types.RadarHotspot{Metric: "heat", LastSeenAt: now}
	rows := []types.RadarSnapshot{{Metric: "heat", Heat: floatPtr(10), FetchedAt: now.Add(-25 * time.Hour)}, {Metric: "heat", Heat: floatPtr(15), FetchedAt: now.Add(-12 * time.Hour)}, {Metric: "heat", Heat: floatPtr(20), FetchedAt: now}}
	if d := hotspotTrend(h, rows[:1], now); d.TrendStatus != "insufficient" || d.Growth != nil {
		t.Fatal(d)
	}
	if d := hotspotTrend(h, rows, now); d.TrendStatus != "rising" || d.Growth == nil || *d.Growth != 1 {
		t.Fatal(d)
	}
	rows[0].Metric = "likes"
	if d := hotspotTrend(h, rows, now); d.TrendStatus != "insufficient" {
		t.Fatal("mixed metrics", d)
	}
	rows[0].Metric = "heat"
	rows[0].Heat = floatPtr(0)
	if d := hotspotTrend(h, rows, now); d.Growth != nil {
		t.Fatal("zero base", d)
	}
	h.LastSeenAt = now.Add(-49 * time.Hour)
	if d := hotspotTrend(h, rows, now); d.TrendStatus != "stale" {
		t.Fatal(d)
	}
}
func TestRepeatedCachedSnapshotsDoNotInventTrend(t *testing.T) {
	now := time.Now()
	h := types.RadarHotspot{Metric: "heat", LastSeenAt: now}
	rows := []types.RadarSnapshot{{Metric: "heat", Heat: floatPtr(10), FetchedAt: now}, {Metric: "heat", Heat: floatPtr(20), FetchedAt: now}, {Metric: "heat", Heat: floatPtr(30), FetchedAt: now}}
	if d := hotspotTrend(h, rows, now); d.TrendStatus != "insufficient" {
		t.Fatal(d)
	}
}
func TestBudgetAndUnknownCostCannotBeOverriddenByHeat(t *testing.T) {
	zero := int64(0)
	profile := types.StoreProfileView{EffectiveTrialCap: &zero}
	d := types.RadarHotspotDetail{TrendStatus: "rising", MatchReasons: []string{"match"}}
	if v := externalAssessment(d, profile); v.Recommendation != "do_not_follow" {
		t.Fatal(v)
	}
	budget := int64(10000)
	profile.EffectiveTrialCap = &budget
	if v := internalAssessment(types.ProfitSummary{}, profile); v.Recommendation != "observe" {
		t.Fatal(v)
	}
}
func TestHotspotTitleNormalizationDoesNotClaimSemanticEquivalence(t *testing.T) {
	if normalizeHotTitle("Ｗｏｒｋ 工装 #裤") != "work工装裤" {
		t.Fatal("normalization")
	}
	if normalizeHotTitle("工装裤") == normalizeHotTitle("cargo pants") {
		t.Fatal("must not invent semantic clustering")
	}
}

func TestApparelDictionaryGroupsSynonymsWithoutMixingSeries(t *testing.T) {
	a, tags := apparelTopic("Vintage cargo pants")
	b, _ := apparelTopic("复古工装裤")
	if a != "工装裤" || a != b || len(tags) != 1 || tags[0] != "复古" {
		t.Fatalf("synonyms not grouped %s %s %v", a, b, tags)
	}
	if category, _ := apparelTopic("其他社会热点"); category != "" {
		t.Fatal("unknown category must stay unknown")
	}
}
