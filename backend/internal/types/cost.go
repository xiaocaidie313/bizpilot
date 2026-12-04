package types

import "time"

// A product row is locked before changing its per-SKU account and FIFO batches.
// SKUKey=0 represents an unvarianted product; NULL cannot enforce this uniqueness.
type StockCostAccount struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ShopID    uint      `gorm:"not null;uniqueIndex:cost_account_unit" json:"shop_id"`
	ProductID uint      `gorm:"not null;uniqueIndex:cost_account_unit" json:"product_id"`
	SKUKey    uint      `gorm:"not null;uniqueIndex:cost_account_unit" json:"-"`
	Quantity  int       `json:"quantity"`
	CreatedAt time.Time `json:"created_at"`
}

type StockCostBatch struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	AccountID         uint      `gorm:"index;not null" json:"account_id"`
	ShopID            uint      `gorm:"index;not null" json:"shop_id"`
	ProductID         uint      `gorm:"index;not null" json:"product_id"`
	SKUID             *uint     `gorm:"column:sku_id;index" json:"sku_id"`
	AdjustmentID      *uint     `gorm:"index" json:"adjustment_id"`
	OriginBatchID     *uint     `json:"origin_batch_id"`
	OrderItemID       *uint     `gorm:"index" json:"order_item_id"`
	PurchaseItemID    *uint     `json:"purchase_item_id"`
	PurchaseOrderID   *uint     `json:"purchase_order_id"`
	Quantity          int       `json:"quantity"`
	RemainingQuantity int       `json:"remaining_quantity"`
	UnitCost          *int64    `json:"unit_cost"`
	Source            string    `json:"source"`
	SourceID          uint      `json:"source_id"`
	CreatedAt         time.Time `json:"created_at"`
}

// Outgoing allocations and order snapshots are append-only. Returns add new
// batches at the original costs; later purchase prices never rewrite a sale.
type StockCostAllocation struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	ShopID       uint      `gorm:"index;not null" json:"shop_id"`
	AdjustmentID uint      `gorm:"index;not null" json:"adjustment_id"`
	BatchID      uint      `gorm:"index;not null" json:"batch_id"`
	OrderItemID  *uint     `gorm:"index" json:"order_item_id"`
	Quantity     int       `json:"quantity"`
	UnitCost     *int64    `json:"unit_cost"`
	CostAmount   *int64    `json:"cost_amount"`
	CreatedAt    time.Time `json:"created_at"`
}

type OrderItemCost struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ShopID          uint      `gorm:"index;not null" json:"shop_id"`
	OrderItemID     uint      `gorm:"uniqueIndex;not null" json:"order_item_id"`
	Quantity        int       `json:"quantity"`
	KnownQuantity   int       `json:"known_quantity"`
	UnknownQuantity int       `json:"unknown_quantity"`
	KnownCostAmount int64     `json:"known_cost_amount"`
	SalesCost       *int64    `json:"sales_cost"`
	Method          string    `json:"method"`
	CapturedAt      time.Time `json:"captured_at"`
}

type InventoryCostUnit struct {
	SKUID                  *uint  `json:"sku_id"`
	Color                  string `json:"color"`
	Size                   string `json:"size"`
	Stock                  int    `json:"stock"`
	KnownQuantity          int    `json:"known_quantity"`
	UnknownQuantity        int    `json:"unknown_quantity"`
	KnownInventoryCost     int64  `json:"known_inventory_cost"`
	InventoryCost          *int64 `json:"inventory_cost"`
	LatestReceivedUnitCost *int64 `json:"latest_received_unit_cost"`
	Status                 string `json:"status"`
}
type ProductInventoryCost struct {
	ProductID          uint                `json:"product_id"`
	Stock              int                 `json:"stock"`
	KnownQuantity      int                 `json:"known_quantity"`
	UnknownQuantity    int                 `json:"unknown_quantity"`
	KnownInventoryCost int64               `json:"known_inventory_cost"`
	InventoryCost      *int64              `json:"inventory_cost"`
	Method             string              `json:"method"`
	Status             string              `json:"status"`
	Units              []InventoryCostUnit `json:"units"`
}
type OrderCostLine struct {
	OrderItemID  uint                  `json:"order_item_id"`
	ProductID    uint                  `json:"product_id"`
	SKUID        *uint                 `json:"sku_id"`
	ProductTitle string                `json:"product_title"`
	Color        string                `json:"color"`
	Size         string                `json:"size"`
	Quantity     int                   `json:"quantity"`
	Snapshot     *OrderItemCost        `json:"snapshot"`
	Allocations  []StockCostAllocation `json:"allocations"`
}
type OrderCostView struct {
	OrderID             uint            `json:"order_id"`
	Status              string          `json:"status"`
	KnownQuantity       int             `json:"known_quantity"`
	UnknownQuantity     int             `json:"unknown_quantity"`
	KnownCostAmount     int64           `json:"known_cost_amount"`
	OriginalSalesCost   *int64          `json:"original_sales_cost"`
	RecognizedSalesCost *int64          `json:"recognized_sales_cost"`
	NetSalesAmount      *int64          `json:"net_sales_amount"`
	GrossProfit         *int64          `json:"gross_profit"`
	Restocked           bool            `json:"restocked"`
	Items               []OrderCostLine `json:"items"`
}

type ProfitSummary struct {
	ProductID         uint     `json:"product_id,omitempty"`
	SKUID             *uint    `json:"sku_id"`
	SalesAmount       int64    `json:"sales_amount"`
	RefundAmount      *int64   `json:"refund_amount"`
	NetSalesAmount    *int64   `json:"net_sales_amount"`
	SalesUnits        int64    `json:"sales_units"`
	RetainedUnits     int64    `json:"retained_units"`
	KnownCostUnits    int64    `json:"known_cost_units"`
	UnknownCostUnits  int64    `json:"unknown_cost_units"`
	MissingItemOrders int64    `json:"missing_item_orders"`
	KnownSalesCost    int64    `json:"known_sales_cost"`
	SalesCost         *int64   `json:"sales_cost"`
	GrossProfit       *int64   `json:"gross_profit"`
	GrossMargin       *float64 `json:"gross_margin"`
	CostCoverage      *float64 `json:"cost_coverage"`
	OrderCount        int64    `json:"order_count"`
	CustomerCount     int64    `json:"customer_count"`
	AverageOrderValue *int64   `json:"average_order_value"`
	Status            string   `json:"status"`
	MissingFields     []string `json:"missing_fields"`
}
