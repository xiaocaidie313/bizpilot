package repo

import (
	"bizpilot/internal/types"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func (r *Repository) RadarSources(shop uint) ([]types.RadarSource, error) {
	v := []types.RadarSource{}
	e := r.db.Where("shop_id = ?", shop).Order("id").Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) CreateRadarSource(v *types.RadarSource) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) RadarSource(shop, id uint, lock bool) (types.RadarSource, error) {
	var v types.RadarSource
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	e := q.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(e)
}
func (r *Repository) SaveRadarSource(v *types.RadarSource) error {
	return normalize(r.db.Save(v).Error)
}
func (r *Repository) DueRadarSources(now time.Time) ([]types.RadarSource, error) {
	v := []types.RadarSource{}
	e := r.db.Where("(enabled = ? AND next_run_at <= ? AND lease_until IS NULL) OR (lease_until IS NOT NULL AND lease_until <= ?)", true, now, now).Order("next_run_at").Limit(20).Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) RadarCollectionByKey(shop uint, key string) (types.RadarCollection, bool, error) {
	var v types.RadarCollection
	e := r.db.Where("shop_id = ? AND key = ?", shop, key).First(&v).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return v, false, nil
	}
	return v, e == nil, normalize(e)
}
func (r *Repository) CountRadarCalls(shop, source uint, since time.Time) (int64, error) {
	var n int64
	e := r.db.Model(&types.RadarCollection{}).Where("shop_id = ? AND source_id = ? AND created_at >= ?", shop, source, since).Count(&n).Error
	return n, normalize(e)
}
func (r *Repository) CreateRadarCollection(v *types.RadarCollection) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) SaveRadarCollection(v *types.RadarCollection) error {
	return normalize(r.db.Save(v).Error)
}
func (r *Repository) RadarCollections(shop uint) ([]types.RadarCollection, error) {
	v := []types.RadarCollection{}
	e := r.db.Where("shop_id = ?", shop).Order("id desc").Limit(50).Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) PendingRadarCollections(shop, source uint) ([]types.RadarCollection, error) {
	v := []types.RadarCollection{}
	e := r.db.Where("shop_id = ? AND source_id = ? AND status = ?", shop, source, "running").Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) UpsertRadarHotspot(v *types.RadarHotspot) error {
	var old types.RadarHotspot
	e := r.db.Where("shop_id = ? AND source_id = ? AND identity = ?", v.ShopID, v.SourceID, v.Identity).First(&old).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return normalize(r.db.Create(v).Error)
	}
	if e != nil {
		return normalize(e)
	}
	v.ID = old.ID
	v.FirstSeenAt = old.FirstSeenAt
	return normalize(r.db.Save(v).Error)
}
func (r *Repository) CreateRadarSnapshot(v *types.RadarSnapshot) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) RadarHotspots(shop uint) ([]types.RadarHotspot, error) {
	v := []types.RadarHotspot{}
	e := r.db.Where("shop_id = ?", shop).Order("last_seen_at desc, id desc").Limit(200).Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) RadarHotspot(shop, id uint) (types.RadarHotspot, error) {
	var v types.RadarHotspot
	e := r.db.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(e)
}
func (r *Repository) RadarSnapshots(shop, id uint) ([]types.RadarSnapshot, error) {
	v := []types.RadarSnapshot{}
	e := r.db.Where("shop_id = ? AND hotspot_id = ?", shop, id).Order("fetched_at desc, id desc").Limit(60).Find(&v).Error
	return v, normalize(e)
}
func (r *Repository) ListRadarOpportunities(shop uint, status, origin string, opt types.ListOptions, tiers ...string) ([]types.Opportunity, types.Pagination, error) {
	q := r.db.Model(&types.Opportunity{}).Where("shop_id = ?", shop)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if origin == "internal" {
		q = q.Where("kind IN ?", []string{"internal_growth", "internal_bestseller"})
	}
	if origin == "external" {
		q = q.Where("kind IN ?", []string{"external_trend", "external_hotspot"})
	}
	if len(tiers) > 0 && tiers[0] != "" {
		if tiers[0] == "established" {
			q = q.Where("signal_tier = ?", "established")
		} else {
			q = q.Where("signal_tier = ?", tiers[0])
		}
	}
	return list[types.Opportunity](q, opt, idSort)
}
func (r *Repository) MarkRadarCandidateInactive(shop uint, kind string, source uint) error {
	return normalize(r.db.Model(&types.Opportunity{}).Where("shop_id = ? AND kind = ? AND source_id = ?", shop, kind, source).Update("signal_active", false).Error)
}
