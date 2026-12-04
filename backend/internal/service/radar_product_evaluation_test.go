package service

import (
	"bizpilot/internal/types"
	"testing"
)

func TestRadarEligibilityExplainsSmallSampleAndKeepsBestsellerRoute(t *testing.T) {
	for _, test := range []struct {
		previous, current, total int64
		want                     string
	}{{0, 7, 23, "internal_growth"}, {3, 7, 23, "internal_growth"}, {1, 7, 23, "internal_growth"}, {5, 8, 23, "internal_growth"}, {0, 20, 40, "internal_bestseller"}, {10, 30, 40, "internal_growth"}, {10, 20, 200, "internal_growth"}, {20, 20, 200, ""}} {
		p := types.ProductMetrics{PreviousUnits: test.previous, CurrentUnits: test.current}
		if test.previous > 0 {
			growth := float64(test.current-test.previous) / float64(test.previous)
			p.UnitsGrowth = &growth
		}
		got := evaluateRadarProduct(p, test.total)
		if (test.previous < 5 && test.current == 7 && got.SignalTier != "watch") || got.MatchedKind != test.want || len(got.Reasons) == 0 {
			t.Fatalf("%+v got %+v", test, got)
		}
	}
}
