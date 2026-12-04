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
type Opportunity struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	ShopID        uint      `gorm:"index;uniqueIndex:opportunity_source" json:"shop_id"`
	Shop          Shop      `gorm:"foreignKey:ShopID" json:"-"`
	Kind          string    `gorm:"uniqueIndex:opportunity_source" json:"kind"`
	SourceID      uint      `gorm:"uniqueIndex:opportunity_source" json:"source_id"`
	ProductID     *uint     `json:"product_id"`
	Title         string    `json:"title"`
	Status        string    `gorm:"index" json:"status"`
	Version       uint      `json:"version"`
	RuleVersion   string    `json:"rule_version"`
	MatchReasons  []string  `gorm:"serializer:json;type:text" json:"match_reasons"`
	SignalActive  bool      `json:"signal_active"`
	SignalSummary string    `json:"signal_summary"`
	LastScannedAt time.Time `json:"last_scanned_at"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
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
	InternalCandidates int       `json:"internal_candidates"`
	ExternalCandidates int       `json:"external_candidates"`
	UnmatchedTopics    int       `json:"unmatched_topics"`
	InsufficientTopics int       `json:"insufficient_topics"`
	ScannedAt          time.Time `json:"scanned_at"`
	RuleVersion        string    `json:"rule_version"`
}
