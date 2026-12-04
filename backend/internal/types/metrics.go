package types

import "time"

type ProductMetrics struct {
	ProductID        uint     `json:"product_id"`
	Title            string   `json:"title"`
	Stock            int      `json:"stock"`
	Price            int64    `json:"price"`
	SKUTracking      bool     `json:"sku_tracking"`
	RegisteredSKUs   int      `json:"registered_skus"`
	ZeroStockSKUs    int      `json:"zero_stock_skus"`
	CurrentUnits     int64    `json:"current_units"`
	PreviousUnits    int64    `json:"previous_units"`
	CurrentRevenue   int64    `json:"current_revenue"`
	PreviousRevenue  int64    `json:"previous_revenue"`
	UnitsGrowth      *float64 `json:"units_growth"`
	GrowthReason     string   `json:"growth_reason"`
	DailyUnits       float64  `json:"daily_units"`
	StockCoverDays   *float64 `json:"stock_cover_days"`
	InventoryCost    *int64   `json:"inventory_cost"`
	SalesGrossProfit *int64   `json:"sales_gross_profit"`
	Signals          []string `json:"signals"`
}
type MetricDefinition struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	Unit          string `json:"unit"`
	Formula       string `json:"formula"`
	MissingPolicy string `json:"missing_policy"`
}
type MetricWindow struct {
	Days          int       `json:"days"`
	Start         time.Time `json:"start_at"`
	End           time.Time `json:"end_at"`
	PreviousStart time.Time `json:"previous_start_at"`
}
type DemoShopInput struct {
	Seed int64 `json:"seed"`
}
type DemoShopResult struct {
	Shop
	Scenario      string `json:"scenario"`
	Seed          int64  `json:"seed"`
	ProductCount  int    `json:"product_count"`
	CustomerCount int    `json:"customer_count"`
	OrderCount    int    `json:"order_count"`
}
