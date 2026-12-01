package types

import "time"

type InventorySignalKind string

const (
	OutOfStockSignal           InventorySignalKind = "out_of_stock"
	LowStockSignal             InventorySignalKind = "low_stock"
	InventorySignalRuleVersion                     = "stock-threshold-v1"
)

// InventorySignal is a current observation, not a prediction or saved alert.
type InventorySignal struct {
	ID           string              `json:"id"`
	Kind         InventorySignalKind `json:"kind"`
	Severity     string              `json:"severity"`
	ProductID    uint                `json:"product_id"`
	ProductTitle string              `json:"product_title"`
	Stock        int                 `json:"stock"`
	Threshold    int64               `json:"threshold"`
	ObservedAt   time.Time           `json:"observed_at"`
	RuleVersion  string              `json:"rule_version"`
}

type InventorySignalContext struct {
	ProductID uint                `json:"product_id"`
	Kind      InventorySignalKind `json:"kind"`
	Threshold *int64              `json:"threshold"`
}
