package types

import "time"

// Profile values are owner declarations, not balances calculated from orders.
// A nil amount is unknown; zero is an explicitly declared zero budget.
type StoreProfileFields struct {
	TargetCustomer     string  `json:"target_customer"`
	MainCategories     string  `json:"main_categories"`
	StylePositioning   string  `json:"style_positioning"`
	OperatingGoal      string  `json:"operating_goal"`
	AvailableCash      *int64  `json:"available_cash"`
	MinimumCashReserve *int64  `json:"minimum_cash_reserve"`
	MaxTrialBudget     *int64  `json:"max_trial_budget"`
	RiskPreference     *string `json:"risk_preference"`
}

type StoreProfile struct {
	ShopID             uint `gorm:"primaryKey;autoIncrement:false" json:"shop_id"`
	Shop               Shop `gorm:"foreignKey:ShopID" json:"-"`
	StoreProfileFields `gorm:"embedded"`
	Version            int64      `json:"version"`
	UpdatedAt          *time.Time `json:"updated_at"`
}

type StoreProfileInput struct {
	StoreProfileFields
	Version *int64 `json:"version"`
}

type StoreProfileView struct {
	StoreProfile
	Currency          string   `json:"currency"`
	Source            string   `json:"source"`
	PlanningCash      *int64   `json:"planning_cash"`
	EffectiveTrialCap *int64   `json:"effective_trial_cap"`
	MissingFields     []string `json:"missing_fields"`
}
