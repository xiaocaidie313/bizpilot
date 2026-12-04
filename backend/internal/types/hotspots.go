package types

import "time"

// Provider credentials never enter database models or public responses.
type RadarSourceInput struct {
	Endpoint      string `json:"endpoint"`
	Keyword       string `json:"keyword"`
	IntervalHours int    `json:"interval_hours"`
	DailyLimit    int    `json:"daily_limit"`
	Enabled       bool   `json:"enabled"`
}
type RadarSource struct {
	ID               uint `gorm:"primaryKey" json:"id"`
	ShopID           uint `gorm:"index;not null" json:"shop_id"`
	RadarSourceInput `gorm:"embedded"`
	Version          uint       `json:"version"`
	NextRunAt        time.Time  `gorm:"index" json:"next_run_at"`
	LeaseUntil       *time.Time `json:"-"`
	BlockedReason    string     `json:"blocked_reason"`
	LastRunAt        *time.Time `json:"last_run_at"`
	CreatedAt        time.Time  `json:"created_at"`
}
type RadarSourcePatch struct {
	Version uint `json:"version"`
	Enabled bool `json:"enabled"`
}
type RadarCollection struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	ShopID     uint       `gorm:"index;uniqueIndex:collection_key" json:"shop_id"`
	SourceID   uint       `gorm:"index" json:"source_id"`
	Key        string     `gorm:"uniqueIndex:collection_key;size:128" json:"-"`
	Status     string     `json:"status"`
	RequestID  string     `json:"request_id"`
	Cost       string     `json:"cost"`
	Currency   string     `json:"currency"`
	ItemCount  int        `json:"item_count"`
	HasMore    bool       `json:"has_more"`
	ErrorCode  string     `json:"error_code"`
	Message    string     `json:"message"`
	CreatedAt  time.Time  `gorm:"index" json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}
type RadarHotspot struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ShopID          uint      `gorm:"index;uniqueIndex:hotspot_identity" json:"shop_id"`
	SourceID        uint      `gorm:"uniqueIndex:hotspot_identity" json:"source_id"`
	Identity        string    `gorm:"uniqueIndex:hotspot_identity;size:64" json:"identity"`
	Title           string    `json:"title"`
	NormalizedTitle string    `gorm:"index;size:300" json:"normalized_title"`
	Provider        string    `json:"provider"`
	Platform        string    `json:"platform"`
	Mode            string    `json:"mode"`
	Keyword         string    `json:"keyword"`
	URL             string    `json:"url"`
	Metric          string    `json:"metric"`
	Heat            *float64  `json:"heat"`
	Rank            *int      `json:"rank"`
	FirstSeenAt     time.Time `json:"first_seen_at"`
	LastSeenAt      time.Time `gorm:"index" json:"last_seen_at"`
}
type RadarSnapshot struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	ShopID       uint       `gorm:"index" json:"shop_id"`
	HotspotID    uint       `gorm:"index;uniqueIndex:hotspot_collection" json:"hotspot_id"`
	CollectionID uint       `gorm:"uniqueIndex:hotspot_collection" json:"collection_id"`
	Heat         *float64   `json:"heat"`
	Rank         *int       `json:"rank"`
	Metric       string     `json:"metric"`
	FetchedAt    time.Time  `json:"fetched_at"`
	PublishedAt  *time.Time `json:"published_at"`
	RawItem      string     `gorm:"type:text" json:"-"`
}
type RadarHotspotDetail struct {
	ImageURL       string   `json:"image_url"`
	SnapshotCount  int      `json:"snapshot_count"`
	Eligible       bool     `json:"eligible"`
	CandidateStage string   `json:"candidate_stage"`
	Category       string   `json:"category"`
	Tags           []string `json:"tags"`
	ClusterKey     string   `json:"cluster_key"`
	RadarHotspot
	Snapshots         []RadarSnapshot `json:"snapshots"`
	Growth            *float64        `json:"growth"`
	TrendStatus       string          `json:"trend_status"`
	TrendReason       string          `json:"trend_reason"`
	MatchReasons      []string        `json:"match_reasons"`
	RelatedProductIDs []uint          `json:"related_product_ids"`
}
