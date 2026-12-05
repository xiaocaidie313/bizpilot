package types

// Adjustments are explicit owner assumptions; nil means use the sourced default.
type SimulationAdjustment struct {
	ProductID       uint   `json:"product_id,omitempty"`
	SKUID           *uint  `json:"sku_id,omitempty"`
	Strategy        string `json:"strategy,omitempty"`
	Quantity        *int   `json:"quantity,omitempty"`
	UnitCost        *int64 `json:"unit_cost,omitempty"`
	SalePrice       *int64 `json:"sale_price,omitempty"`
	BudgetMax       *int64 `json:"budget_max,omitempty"`
	TargetUnits     *int   `json:"target_units,omitempty"`
	ObservationDays *int   `json:"observation_days,omitempty"`
	AssumedSellBPS  *int   `json:"assumed_sell_bps,omitempty"`
}
type SimulationSKU struct {
	ID         uint   `json:"id"`
	Label      string `json:"label"`
	Stock      int    `json:"stock"`
	SalesUnits int64  `json:"sales_units"`
}
type SimulationReferences struct {
	UnitCost  *int64 `json:"unit_cost"`
	SalePrice *int64 `json:"sale_price"`
	BudgetMax *int64 `json:"budget_max"`
}
type SimulationProposal struct {
	References         SimulationReferences `json:"references"`
	Hash               string               `json:"hash"`
	Strategy           string               `json:"strategy"`
	Summary            string               `json:"summary"`
	ProductTitle       string               `json:"product_title"`
	Params             BusinessTaskInput    `json:"params"`
	Sources            map[string]string    `json:"sources"`
	MissingFields      []string             `json:"missing_fields"`
	Risks              []string             `json:"risks"`
	ValidationRules    []string             `json:"validation_rules"`
	CanStart           bool                 `json:"can_start"`
	BudgetGate         BudgetGate           `json:"budget_gate"`
	Scenarios          []BusinessScenario   `json:"scenarios"`
	Stock              int                  `json:"stock"`
	PendingUnits       int64                `json:"pending_units"`
	CurrentUnits       int64                `json:"current_units"`
	PreviousUnits      int64                `json:"previous_units"`
	UnassignedSKUUnits int64                `json:"unassigned_sku_units"`
	SKUs               []SimulationSKU      `json:"skus"`
}
type SimulationStart struct {
	Adjustments  SimulationAdjustment `json:"adjustments"`
	ProposalHash string               `json:"proposal_hash"`
}
type SimulationStarted struct {
	ID     uint   `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
}
