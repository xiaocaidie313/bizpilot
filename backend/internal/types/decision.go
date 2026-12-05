package types

import (
	"encoding/json"
	"time"
)

type DecisionProposal struct {
	ActionKind     string   `json:"action_kind,omitempty"`
	Hypothesis     string   `json:"hypothesis,omitempty"`
	Steps          []string `gorm:"serializer:json;type:text" json:"steps,omitempty"`
	StopConditions []string `gorm:"serializer:json;type:text" json:"stop_conditions,omitempty"`
	PlannedSpend   *int64   `json:"planned_spend,omitempty"`
	ProductID      uint     `json:"product_id"`
	SKUID          *uint    `gorm:"column:sku_id" json:"sku_id"`
	OpportunityID  *uint    `json:"opportunity_id"`
	Problem        string   `json:"problem"`
	Recommendation string   `json:"recommendation"`
	Risks          []string `gorm:"serializer:json;type:text" json:"risks"`
	ExpectedUnits  int      `json:"expected_units"`
	EvaluationDays int      `json:"evaluation_days"`
	Quantity       int      `json:"quantity"`
	UnitCost       *int64   `json:"unit_cost"`
	SalePrice      *int64   `json:"sale_price"`
	BudgetMax      *int64   `json:"budget_max"`
}
type DecisionRecord struct {
	ID                 uint `gorm:"primaryKey" json:"id"`
	ShopID             uint `gorm:"index" json:"shop_id"`
	Shop               Shop `gorm:"foreignKey:ShopID" json:"-"`
	DecisionProposal   `gorm:"embedded"`
	Source             string     `json:"source"`
	SourceRunID        *uint      `gorm:"uniqueIndex:decision_source_call" json:"source_run_id"`
	SourceCallID       string     `gorm:"uniqueIndex:decision_source_call" json:"source_call_id"`
	Status             string     `gorm:"index" json:"status"`
	Version            uint       `json:"version"`
	ProposalVersion    uint       `json:"proposal_version"`
	ParamsHash         string     `json:"params_hash"`
	ApprovedParamsHash string     `json:"approved_params_hash"`
	BaselineJSON       string     `gorm:"type:text" json:"-"`
	EvidenceJSON       string     `gorm:"type:text" json:"-"`
	AcceptedAt         *time.Time `json:"accepted_at"`
	ExecutedAt         *time.Time `json:"executed_at"`
	EvaluationDueAt    *time.Time `gorm:"index" json:"evaluation_due_at"`
	ActualActionJSON   string     `gorm:"type:text" json:"-"`
	LastFeedbackID     *uint      `json:"last_feedback_id"`
	Note               string     `json:"note"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}
type DecisionRevision struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	DecisionID      uint      `gorm:"uniqueIndex:decision_revision" json:"decision_id"`
	ProposalVersion uint      `gorm:"uniqueIndex:decision_revision" json:"proposal_version"`
	SnapshotJSON    string    `gorm:"type:text" json:"-"`
	CreatedAt       time.Time `json:"created_at"`
}
type DecisionFeedback struct {
	Source            string         `json:"source"`
	ID                uint           `gorm:"primaryKey" json:"id"`
	ShopID            uint           `gorm:"index" json:"shop_id"`
	DecisionID        uint           `gorm:"index" json:"decision_id"`
	Decision          DecisionRecord `gorm:"foreignKey:DecisionID" json:"-"`
	ActualOutcomeJSON string         `gorm:"type:text" json:"-"`
	EvaluationJSON    string         `gorm:"type:text" json:"-"`
	OwnerNotes        string         `json:"owner_notes"`
	Interim           bool           `json:"interim"`
	CreatedAt         time.Time      `json:"created_at"`
}
type DecisionInput struct{ DecisionProposal }
type ActualDecisionAction struct {
	Spend       *int64     `json:"spend,omitempty"`
	Description string     `json:"description"`
	Quantity    int        `json:"quantity"`
	UnitCost    int64      `json:"unit_cost"`
	ExecutedAt  *time.Time `json:"executed_at"`
	PurchaseID  *uint      `json:"purchase_id"`
}
type DecisionPatch struct {
	Version      uint                  `json:"version"`
	ParamsHash   string                `json:"params_hash"`
	Status       string                `json:"status"`
	Proposal     *DecisionProposal     `json:"proposal"`
	ActualAction *ActualDecisionAction `json:"actual_action"`
	Note         string                `json:"note"`
}
type DecisionEvaluationInput struct {
	Version    uint   `json:"version"`
	OwnerNotes string `json:"owner_notes"`
}
type DecisionFeedbackView struct {
	DecisionFeedback
	ActualOutcome json.RawMessage `json:"actual_outcome"`
	Evaluation    json.RawMessage `json:"evaluation"`
}
type DecisionView struct {
	DecisionRecord
	Baseline      json.RawMessage        `json:"baseline"`
	Evidence      json.RawMessage        `json:"evidence"`
	ActualAction  json.RawMessage        `json:"actual_action"`
	Scenarios     []BusinessScenario     `json:"scenarios"`
	BudgetGate    BudgetGate             `json:"budget_gate"`
	MissingFields []string               `json:"missing_fields"`
	Feedback      []DecisionFeedbackView `json:"feedback"`
	Revisions     []DecisionRevision     `json:"revisions"`
}
