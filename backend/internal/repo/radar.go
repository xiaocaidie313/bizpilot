package repo

import (
	"bizpilot/internal/types"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func (r *Repository) CreateRadarTopic(v *types.RadarTopic) error {
	return normalize(r.db.Omit("Shop").Create(v).Error)
}
func (r *Repository) RadarTopics(shop uint) ([]types.RadarTopic, error) {
	v := []types.RadarTopic{}
	err := r.db.Where("shop_id = ?", shop).Order("id asc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetRadarTopic(shop, id uint) (types.RadarTopic, error) {
	var v types.RadarTopic
	err := r.db.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) CreateRadarObservation(v *types.RadarObservation) error {
	return normalize(r.db.Omit("Topic").Create(v).Error)
}
func (r *Repository) RadarObservations(shop, topic uint, since time.Time) ([]types.RadarObservation, error) {
	v := []types.RadarObservation{}
	err := r.db.Where("shop_id = ? AND topic_id = ? AND observed_at >= ?", shop, topic, since).Order("observed_at asc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetRadarObservation(shop, topic, id uint) (types.RadarObservation, error) {
	var v types.RadarObservation
	err := r.db.Where("shop_id = ? AND topic_id = ? AND id = ?", shop, topic, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) ListOpportunities(shop uint, status string, opt types.ListOptions) ([]types.Opportunity, types.Pagination, error) {
	q := r.db.Model(&types.Opportunity{}).Where("shop_id = ?", shop)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return list[types.Opportunity](q, opt, idSort)
}
func (r *Repository) GetOpportunity(shop, id uint, lock bool) (types.Opportunity, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v types.Opportunity
	err := q.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) UpdateOpportunity(v *types.Opportunity, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}

// Shop row is locked by scan; one persistent candidate per business source.
func (r *Repository) SaveRadarCandidate(v *types.Opportunity) error {
	var existing types.Opportunity
	err := r.db.Where("shop_id = ? AND kind = ? AND source_id = ?", v.ShopID, v.Kind, v.SourceID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return normalize(r.db.Omit("Shop").Create(v).Error)
	}
	if err != nil {
		return normalize(err)
	}
	v.ID = existing.ID
	v.Status = existing.Status
	v.Version = existing.Version + 1
	v.CreatedAt = existing.CreatedAt
	if existing.EntryMode == "manual" {
		v.EntryMode = "manual"
	}
	return normalize(r.db.Omit("Shop").Save(v).Error)
}
func (r *Repository) DeactivateRadarCandidates(shop uint, now time.Time) error {
	return normalize(r.db.Model(&types.Opportunity{}).Where("shop_id = ?", shop).Updates(map[string]any{"signal_active": false, "last_scanned_at": now}).Error)
}
func (r *Repository) CreateOpportunityEvidence(v *types.OpportunityEvidence) error {
	return normalize(r.db.Omit("Opportunity").Create(v).Error)
}
func (r *Repository) OpportunityEvidence(shop, id uint) ([]types.OpportunityEvidence, int64, error) {
	v := []types.OpportunityEvidence{}
	var count int64
	q := r.db.Model(&types.OpportunityEvidence{}).Where("shop_id = ? AND opportunity_id = ?", shop, id)
	if err := q.Count(&count).Error; err != nil {
		return v, 0, normalize(err)
	}
	err := q.Order("id desc").Limit(30).Find(&v).Error
	return v, count, normalize(err)
}
func (r *Repository) GetOpportunityEvidence(shop, id, evidence uint) (types.OpportunityEvidence, error) {
	var v types.OpportunityEvidence
	err := r.db.Where("shop_id = ? AND opportunity_id = ? AND id = ?", shop, id, evidence).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) OpportunityTasks(shop, id uint) ([]types.BusinessTask, error) {
	v := []types.BusinessTask{}
	err := r.db.Where("shop_id = ? AND source_kind = ? AND source_id = ?", shop, "opportunity", id).Order("id desc").Find(&v).Error
	return v, normalize(err)
}
