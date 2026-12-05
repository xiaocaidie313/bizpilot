package types

type ConversationScope struct {
	Type string `json:"scope_type"`
	ID   uint   `json:"scope_id"`
}

// Only identity, view state and editable assumptions cross the page boundary.
// Inventory, sales, margin and budgets must still be read from business tools.
type PageEntity struct {
	Type string `json:"type"`
	ID   uint   `json:"id"`
	Name string `json:"name,omitempty"`
}

type PageSimulation struct {
	Status          string `json:"status"`
	Strategy        string `json:"strategy"`
	ProductID       uint   `json:"product_id"`
	SKUID           *uint  `json:"sku_id,omitempty"`
	Quantity        *int   `json:"quantity"`
	UnitCost        *int64 `json:"unit_cost"`
	SalePrice       *int64 `json:"sale_price"`
	BudgetMax       *int64 `json:"budget_max"`
	TargetUnits     *int   `json:"target_units"`
	ObservationDays *int   `json:"observation_days"`
	AssumedSellBPS  *int   `json:"assumed_sell_bps"`
	ProposalHash    string `json:"proposal_hash,omitempty"`
}
