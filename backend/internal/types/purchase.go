package types

import "time"

type PurchaseStatus string

const (
	PurchaseDraft    PurchaseStatus = "draft"
	PurchaseOrdered  PurchaseStatus = "ordered"
	PurchaseReceived PurchaseStatus = "received"
	PurchaseCanceled PurchaseStatus = "canceled"
)

// Purchase records are entered by the owner; they do not place supplier orders
// or transfer funds. Costs describe this purchase, not current inventory value.
type PurchaseOrder struct {
	ID            uint             `gorm:"primaryKey" json:"id"`
	ShopID        uint             `gorm:"index;not null" json:"shop_id"`
	Shop          Shop             `gorm:"foreignKey:ShopID" json:"-"`
	Supplier      string           `gorm:"size:200;not null" json:"supplier"`
	Note          string           `json:"note"`
	Status        PurchaseStatus   `gorm:"index;not null" json:"status"`
	TotalCost     int64            `json:"total_cost"`
	TotalQuantity int64            `json:"total_quantity"`
	ItemCount     int              `json:"item_count"`
	ExpectedAt    *time.Time       `json:"expected_at"`
	OrderedAt     *time.Time       `json:"ordered_at"`
	ReceivedAt    *time.Time       `json:"received_at"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Items         []PurchaseItem   `gorm:"foreignKey:PurchaseOrderID" json:"items,omitempty"`
	Receipt       *PurchaseReceipt `gorm:"foreignKey:PurchaseOrderID" json:"receipt,omitempty"`
}

type PurchaseItem struct {
	ID              uint        `gorm:"primaryKey" json:"id"`
	PurchaseOrderID uint        `gorm:"index;not null" json:"purchase_order_id"`
	ProductID       uint        `gorm:"index;not null" json:"product_id"`
	Product         Product     `gorm:"foreignKey:ProductID" json:"-"`
	SKUID           *uint       `gorm:"column:sku_id;index" json:"sku_id"`
	SKU             *ProductSKU `gorm:"foreignKey:SKUID" json:"-"`
	ProductTitle    string      `json:"product_title"`
	Color           string      `json:"color"`
	Size            string      `json:"size"`
	Quantity        int         `json:"quantity"`
	UnitCost        int64       `json:"unit_cost"`
	LineCost        int64       `json:"line_cost"`
}

type PurchaseReceipt struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ShopID          uint      `gorm:"index;not null" json:"shop_id"`
	PurchaseOrderID uint      `gorm:"uniqueIndex;not null" json:"purchase_order_id"`
	TotalCost       int64     `json:"total_cost"`
	TotalQuantity   int64     `json:"total_quantity"`
	ReceivedAt      time.Time `json:"received_at"`
}

type PurchaseLineInput struct {
	ProductID uint   `json:"product_id"`
	SKUID     *uint  `json:"sku_id"`
	Quantity  int    `json:"quantity"`
	UnitCost  *int64 `json:"unit_cost"`
}
type PurchaseInput struct {
	Supplier   string              `json:"supplier"`
	Note       string              `json:"note"`
	ExpectedAt *string             `json:"expected_at"`
	Items      []PurchaseLineInput `json:"items"`
}
type PurchasePatch struct {
	Status PurchaseStatus `json:"status"`
}
type PurchaseReceiptInput struct{}
type PurchaseFilter struct {
	Status           PurchaseStatus
	ProductID, SKUID uint
}
