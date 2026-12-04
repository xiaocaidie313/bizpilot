package service

import (
	"bizpilot/internal/types"
	"testing"
	"time"
)

func TestTrendAnalysisMissingAndBaseline(t *testing.T) {
	now := time.Now()
	makeRows := func(prior, current float64) []types.RadarObservation {
		rows := []types.RadarObservation{}
		for _, d := range []int{13, 11, 9, 6, 4, 2} {
			v := prior
			if d < 7 {
				v = current
			}
			rows = append(rows, types.RadarObservation{ObservedAt: radarDay(now).AddDate(0, 0, -d), Value: v})
		}
		return rows
	}
	for _, tc := range []struct {
		p, c   float64
		status string
	}{{0, 100, "no_baseline"}, {1, 100, "low_baseline"}, {10, 11, "stable"}, {10, 20, "rising"}} {
		a := trendAnalysis(makeRows(tc.p, tc.c), now)
		if a.Status != tc.status {
			t.Fatal(tc, a)
		}
	}
	a := trendAnalysis(makeRows(10, 20)[:4], now)
	if a.Eligible || a.Status != "insufficient_samples" {
		t.Fatal("insufficient observations accepted")
	}
	rows := makeRows(10, 20)
	rows[0].Value = 8
	rows[1].Value = 12
	a = trendAnalysis(rows, now)
	if a.ZScore == nil || *a.ZScore <= 0 {
		t.Fatal("nonzero variance score missing")
	}
}
