package types

import "time"

// A product is the style (SPU); each registered color/size is a stock unit.
type ProductSKU struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ShopID    uint      `gorm:"index;not null" json:"shop_id"`
	ProductID uint      `gorm:"index;not null;uniqueIndex:sku_product_spec" json:"product_id"`
	Product   Product   `gorm:"foreignKey:ProductID" json:"-"`
	Color     string    `gorm:"size:64;not null;uniqueIndex:sku_product_spec" json:"color"`
	Size      string    `gorm:"size:64;not null;uniqueIndex:sku_product_spec" json:"size"`
	Stock     int       `gorm:"not null" json:"stock"`
	CreatedAt time.Time `json:"created_at"`
}

type SKUInput struct {
	Color string `json:"color"`
	Size  string `json:"size"`
	Stock *int   `json:"stock"`
}

type SKUStockSummary struct {
	RegisteredCount int    `json:"registered_count"`
	OutOfStockCount int    `json:"out_of_stock_count"`
	InStockCount    int    `json:"in_stock_count"`
	State           string `json:"state"`
}

type ProductDetail struct {
	Product
	SKUs            []ProductSKU     `json:"skus"`
	SKUStockSummary *SKUStockSummary `json:"sku_stock_summary"`
}
