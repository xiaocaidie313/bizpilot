package http

import (
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"testing"
)

func TestClothingDemoAndMetricRules(t *testing.T) {
	database, router, existing, _ := inventorySignalFixture(t)
	before := createSKUProduct(t, router, existing.ID)
	created := call(t, router, "POST", "/api/v1/demo-shops", map[string]any{"seed": 7}, "clothing-demo", 201)
	demo := dataAs[types.DemoShopResult](t, created)
	if !demo.IsDemo || demo.Type != types.ClothingShop || demo.ProductCount != 3 || demo.CustomerCount != 3 || demo.OrderCount < 50 {
		t.Fatal("incomplete clothing environment", created.Body.String())
	}
	call(t, router, "GET", created.Header().Get("Location"), nil, "", 200)
	if replay := call(t, router, "POST", "/api/v1/demo-shops", map[string]any{"seed": 7}, "clothing-demo", 201); replay.Body.String() != created.Body.String() {
		t.Fatal("demo idempotency changed shop")
	}
	base := fmt.Sprintf("/api/v1/shops/%d", demo.ID)
	response := call(t, router, "GET", base+"/metrics/products?window_days=7", nil, "", 200)
	var result struct {
		Data []types.ProductMetrics
		Meta map[string]any
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 3 {
		t.Fatal("missing metrics")
	}
	growing, slow, partial := 0, 0, 0
	for _, row := range result.Data {
		if row.InventoryCost != nil || row.SalesGrossProfit != nil {
			t.Fatal("unavailable costs fabricated")
		}
		for _, signal := range row.Signals {
			switch signal {
			case "sales_growth":
				growing++
			case "slow_sales":
				slow++
			case "partial_sku_out_of_stock":
				partial++
			}
		}
		var sum int64
		database.Model(&types.ProductSKU{}).Where("shop_id = ? AND product_id = ?", demo.ID, row.ProductID).Select("COALESCE(SUM(stock),0)").Scan(&sum)
		if sum != int64(row.Stock) {
			t.Fatal("demo inventory diverged from SKU sum")
		}
	}
	if growing < 2 || slow < 1 || partial < 1 {
		t.Fatalf("scenario not reflected in signals: %+v", result.Data)
	}
	if result.Meta["cover_basis"] != "historical_sales_equivalent_not_forecast" {
		t.Fatal("missing interpretation boundary")
	}
	old := dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/products/%d", existing.ID, before.ID), nil, "", 200))
	if old.Stock != before.Stock {
		t.Fatal("demo generator altered existing shop")
	}
	for _, query := range []string{"?window_days=0", "?window_days=31", "?product_id=0", "?window_days=7&window_days=14", "?sql=x"} {
		call(t, router, "GET", base+"/metrics/products"+query, nil, "", 400)
	}
	call(t, router, "GET", base+"/metrics/products?product_id=99999999", nil, "", 404)
	definitions := dataAs[[]types.MetricDefinition](t, call(t, router, "GET", base+"/metrics/definitions", nil, "", 200))
	if len(definitions) < 10 {
		t.Fatal("metric definitions missing")
	}
}

func TestMetricNoSalesAndZeroBaseline(t *testing.T) {
	_, router, shop, _ := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	rows := dataAs[[]types.ProductMetrics](t, call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/metrics/products?product_id=%d", shop.ID, product.ID), nil, "", 200))
	if len(rows) != 1 || rows[0].CurrentUnits != 0 || rows[0].UnitsGrowth != nil || rows[0].StockCoverDays != nil || rows[0].GrowthReason != "no_baseline" {
		t.Fatal("zero denominator fabricated a ratio")
	}
}
