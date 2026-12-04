package http

import (
	"bizpilot/internal/types"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestRadarExplainsLowSampleGrowthWithoutCreatingHotspots(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	customer := types.Customer{ShopID: shop.ID, Name: "扫描解释测试顾客"}
	if e := database.Create(&customer).Error; e != nil {
		t.Fatal(e)
	}
	for index, previous := range []int{3, 1} {
		p := types.Product{ShopID: shop.ID, Title: fmt.Sprintf("低样本测试商品%d", index), Price: 10000, Stock: 20}
		if e := database.Create(&p).Error; e != nil {
			t.Fatal(e)
		}
		for _, window := range []struct{ days, units int }{{10, previous}, {2, 7}} {
			when := time.Now().AddDate(0, 0, -window.days)
			order := types.Order{ShopID: shop.ID, CustomerID: customer.ID, Status: types.Completed, TotalPrice: int64(window.units) * p.Price, CompletedAt: &when, Items: []types.OrderItem{{ProductID: p.ID, ProductTitle: p.Title, Quantity: window.units, UnitPrice: p.Price}}}
			if e := database.Create(&order).Error; e != nil {
				t.Fatal(e)
			}
		}
	}
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	scan := dataAs[types.RadarScanResult](t, call(t, router, "POST", base+"/radar/scans", map[string]any{}, "explain-low-sample", 200))
	if scan.InternalCandidates != 2 || scan.InternalWatch != 2 || scan.InternalEstablished != 0 || len(scan.InternalEvaluations) != 2 {
		t.Fatalf("wrong scan report %+v", scan)
	}
	if scan.Window.Days != 7 || !scan.Window.PreviousStart.Before(scan.Window.Start) {
		t.Fatal("missing observation windows")
	}
	for _, row := range scan.InternalEvaluations {
		if row.CurrentUnits != 7 || row.MatchedKind != "internal_growth" || row.SignalTier != "watch" || row.UnitsGrowth == nil || *row.UnitsGrowth < 1 || len(row.Reasons) == 0 || !strings.Contains(row.Reasons[0], "低样本") {
			t.Fatalf("missing low-sample explanation %+v", row)
		}
	}
	rows := dataAs[[]types.Opportunity](t, call(t, router, "GET", base+"/opportunities?origin=internal", nil, "", 200))
	if len(rows) != 2 {
		t.Fatal("missing provisional signals")
	}
	for _, o := range rows {
		if o.SignalTier != "watch" || o.Recommendation != "observe" {
			t.Fatal("small sample was overstated", o)
		}
	}
	strong := dataAs[[]types.Opportunity](t, call(t, router, "GET", base+"/opportunities?origin=internal&tier=established", nil, "", 200))
	if len(strong) != 0 {
		t.Fatal("provisional signals leaked into established filter")
	}
	replay := dataAs[types.RadarScanResult](t, call(t, router, "POST", base+"/radar/scans", map[string]any{}, "explain-low-sample", 200))
	if len(replay.InternalEvaluations) != 2 || !replay.ScannedAt.Equal(scan.ScannedAt) {
		t.Fatal("report missing on idempotent replay")
	}
}
