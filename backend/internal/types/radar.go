package types

import "time"

type RadarTopic struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ShopID     uint      `gorm:"index;not null" json:"shop_id"`
	Shop       Shop      `gorm:"foreignKey:ShopID" json:"-"`
	Name       string    `json:"name"`
	Keywords   []string  `gorm:"serializer:json;type:text" json:"keywords"`
	SourceName string    `json:"source_name"`
	SourceURL  string    `json:"source_url"`
	MetricName string    `json:"metric_name"`
	Unit       string    `json:"unit"`
	CreatedAt  time.Time `json:"created_at"`
}
type RadarTopicInput struct {
	Name       string   `json:"name"`
	Keywords   []string `json:"keywords"`
	SourceName string   `json:"source_name"`
	SourceURL  string   `json:"source_url"`
	MetricName string   `json:"metric_name"`
	Unit       string   `json:"unit"`
}
type RadarObservation struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	ShopID     uint       `gorm:"index" json:"shop_id"`
	TopicID    uint       `gorm:"index;uniqueIndex:radar_topic_day" json:"topic_id"`
	Topic      RadarTopic `gorm:"foreignKey:TopicID" json:"-"`
	ObservedAt time.Time  `gorm:"uniqueIndex:radar_topic_day" json:"observed_at"`
	Value      float64    `json:"value"`
	SourceURL  string     `json:"source_url"`
	Note       string     `json:"note"`
	SourceMode string     `json:"source_mode"`
	CreatedAt  time.Time  `json:"created_at"`
}
type RadarObservationInput struct {
	ObservedAt time.Time `json:"observed_at"`
	Value      *float64  `json:"value"`
	SourceURL  string    `json:"source_url"`
	Note       string    `json:"note"`
}
type TrendAnalysis struct {
	WindowDays      int       `json:"window_days"`
	StartAt         time.Time `json:"start_at"`
	EndAt           time.Time `json:"end_at"`
	PreviousStartAt time.Time `json:"previous_start_at"`
	CurrentSamples  int       `json:"current_samples"`
	PreviousSamples int       `json:"previous_samples"`
	CurrentMean     *float64  `json:"current_mean"`
	PreviousMean    *float64  `json:"previous_mean"`
	Growth          *float64  `json:"growth"`
	ZScore          *float64  `json:"z_score"`
	Status          string    `json:"status"`
	Reason          string    `json:"reason"`
	Eligible        bool      `json:"eligible"`
}
type RadarTopicDetail struct {
	RadarTopic
	Observations []RadarObservation `json:"observations"`
	Analysis     TrendAnalysis      `json:"analysis"`
}
type OpportunityAssessment struct {
	SignalTier        string   `json:"signal_tier"`
	EntryMode         string   `json:"entry_mode"`
	Recommendation    string   `json:"recommendation"`
	AssessmentReasons []string `gorm:"serializer:json;type:text" json:"assessment_reasons"`
	Risks             []string `gorm:"serializer:json;type:text" json:"risks"`
	GrossProfit       *int64   `json:"gross_profit"`
	CostCoverage      *float64 `json:"cost_coverage"`
}
type Opportunity struct {
	OpportunityAssessment `gorm:"embedded"`
	ID                    uint      `gorm:"primaryKey" json:"id"`
	ShopID                uint      `gorm:"index;uniqueIndex:opportunity_source" json:"shop_id"`
	Shop                  Shop      `gorm:"foreignKey:ShopID" json:"-"`
	Kind                  string    `gorm:"uniqueIndex:opportunity_source" json:"kind"`
	SourceID              uint      `gorm:"uniqueIndex:opportunity_source" json:"source_id"`
	ProductID             *uint     `json:"product_id"`
	Title                 string    `json:"title"`
	Status                string    `gorm:"index" json:"status"`
	Version               uint      `json:"version"`
	RuleVersion           string    `json:"rule_version"`
	MatchReasons          []string  `gorm:"serializer:json;type:text" json:"match_reasons"`
	SignalActive          bool      `json:"signal_active"`
	SignalSummary         string    `json:"signal_summary"`
	LastScannedAt         time.Time `json:"last_scanned_at"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}
type OpportunityEvidence struct {
	ID            uint        `gorm:"primaryKey" json:"id"`
	ShopID        uint        `gorm:"index" json:"shop_id"`
	OpportunityID uint        `gorm:"index" json:"opportunity_id"`
	Opportunity   Opportunity `gorm:"foreignKey:OpportunityID" json:"-"`
	Kind          string      `json:"kind"`
	Text          string      `json:"text"`
	SourceName    string      `json:"source_name"`
	SourceURL     string      `json:"source_url"`
	SourceMode    string      `json:"source_mode"`
	ObservedAt    time.Time   `json:"observed_at"`
	CreatedAt     time.Time   `json:"created_at"`
}
type OpportunityEvidenceInput struct {
	Kind       string    `json:"kind"`
	Text       string    `json:"text"`
	SourceName string    `json:"source_name"`
	SourceURL  string    `json:"source_url"`
	ObservedAt time.Time `json:"observed_at"`
}
type OpportunityDetail struct {
	ActionPlans     []DecisionRecord     `json:"action_plans"`
	Dossier         RadarDossier         `json:"dossier"`
	ExternalSources []RadarHotspotDetail `json:"external_sources"`
	Hotspot         *RadarHotspotDetail  `json:"hotspot,omitempty"`
	Opportunity
	Evidence      []OpportunityEvidence `json:"evidence"`
	EvidenceTotal int64                 `json:"evidence_total"`
	Tasks         []BusinessTask        `json:"tasks"`
	StoreProfile  StoreProfileView      `json:"store_profile"`
}
type OpportunityPatch struct {
	Version uint   `json:"version"`
	Status  string `json:"status"`
}
type RadarScanResult struct {
	InternalWatch       int                      `json:"internal_watch"`
	InternalEstablished int                      `json:"internal_established"`
	ExternalPoolCount   int                      `json:"external_pool_count"`
	ExternalFiltered    int                      `json:"external_filtered"`
	Window              MetricWindow             `json:"window"`
	InternalEvaluations []RadarProductEvaluation `json:"internal_evaluations"`
	InternalCandidates  int                      `json:"internal_candidates"`
	ExternalCandidates  int                      `json:"external_candidates"`
	UnmatchedTopics     int                      `json:"unmatched_topics"`
	InsufficientTopics  int                      `json:"insufficient_topics"`
	ScannedAt           time.Time                `json:"scanned_at"`
	RuleVersion         string                   `json:"rule_version"`
}

type RadarProductEvaluation struct {
	SignalTier    string   `json:"signal_tier"`
	ProductID     uint     `json:"product_id"`
	Title         string   `json:"title"`
	CurrentUnits  int64    `json:"current_units"`
	PreviousUnits int64    `json:"previous_units"`
	UnitsGrowth   *float64 `json:"units_growth"`
	SalesShare    float64  `json:"sales_share"`
	MatchedKind   string   `json:"matched_kind"`
	Reasons       []string `json:"reasons"`
}

type RadarBusinessContext struct {
	ProductMetrics
	Profit    ProfitSummary        `json:"profit"`
	Inventory ProductInventoryCost `json:"inventory"`
}
type RadarDossier struct {
	AsOf                 time.Time              `json:"as_of"`
	Window               MetricWindow           `json:"window"`
	Products             []RadarBusinessContext `json:"products"`
	RelatedProductCount  int                    `json:"related_product_count"`
	CounterEvidenceCount int64                  `json:"counter_evidence_count"`
	Checks               []string               `json:"checks"`
	ValidationHint       string                 `json:"validation_hint"`
}
