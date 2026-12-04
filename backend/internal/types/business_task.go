package types

import "time"

type BusinessTask struct {
	ID                uint        `gorm:"primaryKey" json:"id"`
	ShopID            uint        `gorm:"index;not null" json:"shop_id"`
	Shop              Shop        `gorm:"foreignKey:ShopID" json:"-"`
	ProductID         uint        `gorm:"index;not null" json:"product_id"`
	Product           Product     `gorm:"foreignKey:ProductID" json:"-"`
	SKUID             *uint       `gorm:"column:sku_id;index" json:"sku_id"`
	SKU               *ProductSKU `gorm:"foreignKey:SKUID" json:"-"`
	Title             string      `json:"title"`
	Objective         string      `json:"objective"`
	SourceKind        string      `json:"source_kind"`
	SourceID          uint        `json:"source_id"`
	TargetUnits       int         `json:"target_units"`
	BudgetMax         int64       `json:"budget_max"`
	ObservationDays   int         `json:"observation_days"`
	CheckEveryMinutes int         `json:"check_every_minutes"`
	Status            string      `gorm:"index" json:"status"`
	PlanVersion       int         `json:"plan_version"`
	Version           uint        `json:"version"`
	ActiveActionID    uint        `json:"active_action_id"`
	NextRunAt         *time.Time  `gorm:"index" json:"next_run_at"`
	Deadline          *time.Time  `json:"deadline"`
	LeaseToken        string      `json:"-"`
	LeaseUntil        *time.Time  `gorm:"index" json:"-"`
	RetryCount        int         `json:"retry_count"`
	LastError         string      `json:"last_error"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}
type BusinessPlan struct {
	ID        uint         `gorm:"primaryKey" json:"id"`
	TaskID    uint         `gorm:"index;uniqueIndex:business_plan_version" json:"task_id"`
	Task      BusinessTask `gorm:"foreignKey:TaskID" json:"-"`
	Version   int          `gorm:"uniqueIndex:business_plan_version" json:"version"`
	Objective string       `json:"objective"`
	Steps     string       `json:"steps"`
	CreatedAt time.Time    `json:"created_at"`
}
type BusinessAction struct {
	ID             uint         `gorm:"primaryKey" json:"id"`
	ShopID         uint         `gorm:"index" json:"shop_id"`
	TaskID         uint         `gorm:"index" json:"task_id"`
	Task           BusinessTask `gorm:"foreignKey:TaskID" json:"-"`
	PlanVersion    int          `json:"plan_version"`
	Kind           string       `json:"kind"`
	ProductID      uint         `json:"product_id"`
	SKUID          *uint        `gorm:"column:sku_id" json:"sku_id"`
	Quantity       int          `json:"quantity"`
	UnitCost       int64        `json:"unit_cost"`
	SalePrice      int64        `json:"sale_price"`
	AssumedSellBPS int          `json:"assumed_sell_bps"`
	ParamsHash     string       `json:"params_hash"`
	Status         string       `json:"status"`
	CreatedAt      time.Time    `json:"created_at"`
}
type BusinessApproval struct {
	ID             uint           `gorm:"primaryKey" json:"id"`
	ShopID         uint           `json:"shop_id"`
	TaskID         uint           `gorm:"index" json:"task_id"`
	ActionID       uint           `gorm:"uniqueIndex" json:"action_id"`
	Action         BusinessAction `gorm:"foreignKey:ActionID" json:"-"`
	ParamsHash     string         `json:"params_hash"`
	ProfileVersion int64          `json:"profile_version"`
	ApprovedAt     time.Time      `json:"approved_at"`
	ExpiresAt      time.Time      `json:"expires_at"`
}
type BusinessExecution struct {
	ID         uint               `gorm:"primaryKey" json:"id"`
	ShopID     uint               `json:"shop_id"`
	TaskID     uint               `gorm:"index" json:"task_id"`
	ActionID   uint               `gorm:"uniqueIndex" json:"action_id"`
	Action     BusinessAction     `gorm:"foreignKey:ActionID" json:"-"`
	ApprovalID uint               `json:"approval_id"`
	Mode       string             `json:"mode"`
	ParamsHash string             `json:"params_hash"`
	CreatedAt  time.Time          `json:"created_at"`
	Scenarios  []BusinessScenario `gorm:"foreignKey:ExecutionID" json:"scenarios"`
}
type BusinessScenario struct {
	ID                     uint   `gorm:"primaryKey" json:"id"`
	ExecutionID            uint   `gorm:"index" json:"execution_id"`
	Name                   string `json:"name"`
	SoldQuantity           int    `json:"sold_quantity"`
	PurchaseCost           int64  `json:"purchase_cost"`
	Revenue                int64  `json:"revenue"`
	AssumedSoldGrossProfit int64  `json:"assumed_sold_gross_profit"`
	NetCashRecovery        int64  `json:"net_cash_recovery"`
	RemainingCost          int64  `json:"remaining_cost"`
	BreakEvenUnits         *int64 `json:"break_even_units"`
}
type BusinessObservation struct {
	ID            uint         `gorm:"primaryKey" json:"id"`
	ShopID        uint         `gorm:"index" json:"shop_id"`
	TaskID        uint         `gorm:"index" json:"task_id"`
	Task          BusinessTask `gorm:"foreignKey:TaskID" json:"-"`
	ExecutionID   uint         `json:"execution_id"`
	PlanVersion   int          `json:"plan_version"`
	Source        string       `json:"source"`
	Since         time.Time    `json:"since"`
	Until         time.Time    `json:"until"`
	ObservedAt    time.Time    `json:"observed_at"`
	SalesUnits    int64        `json:"sales_units"`
	Stock         int          `json:"stock"`
	TargetReached bool         `json:"target_reached"`
	Note          string       `json:"note"`
}
type BudgetGate struct {
	Status         string `json:"status"`
	PlannedCost    int64  `json:"planned_cost"`
	EffectiveCap   *int64 `json:"effective_cap"`
	ProfileVersion int64  `json:"profile_version"`
	Reason         string `json:"reason"`
}
type BusinessTaskDetail struct {
	BusinessTask
	Plans            []BusinessPlan        `json:"plans"`
	Actions          []BusinessAction      `json:"actions"`
	Approvals        []BusinessApproval    `json:"approvals"`
	Executions       []BusinessExecution   `json:"executions"`
	Observations     []BusinessObservation `json:"observations"`
	ObservationTotal int64                 `json:"observation_total"`
	BudgetGate       BudgetGate            `json:"budget_gate"`
}
type BusinessTaskInput struct {
	Title             string `json:"title"`
	Objective         string `json:"objective"`
	ProductID         uint   `json:"product_id"`
	SKUID             *uint  `json:"sku_id"`
	TargetUnits       int    `json:"target_units"`
	BudgetMax         *int64 `json:"budget_max"`
	ObservationDays   int    `json:"observation_days"`
	CheckEveryMinutes *int   `json:"check_every_minutes"`
	Quantity          int    `json:"quantity"`
	UnitCost          *int64 `json:"unit_cost"`
	SalePrice         *int64 `json:"sale_price"`
	AssumedSellBPS    int    `json:"assumed_sell_bps"`
}
type BusinessTaskPatch struct {
	Version uint   `json:"version"`
	Status  string `json:"status"`
}
type BusinessTaskReplan struct {
	BusinessTaskInput
	Version uint `json:"version"`
}
type BusinessActionConfirm struct {
	TaskVersion uint   `json:"task_version"`
	ParamsHash  string `json:"params_hash"`
}
