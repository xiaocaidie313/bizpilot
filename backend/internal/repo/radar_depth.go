package repo

import (
	"bizpilot/internal/types"
	"errors"
	"gorm.io/gorm"
)

func (r *Repository) RadarHotspotGroup(shop uint, h types.RadarHotspot) ([]types.RadarHotspot, error) {
	rows := []types.RadarHotspot{}
	q := r.db.Where("shop_id = ?", shop)
	if h.Mode == "monitor" {
		q = q.Where("mode = ? AND platform = ? AND identity = ?", "monitor", h.Platform, h.Identity)
	} else {
		q = q.Where("normalized_title = ? AND (mode <> ? OR mode IS NULL)", h.NormalizedTitle, "monitor")
	}
	e := q.Order("id asc").Find(&rows).Error
	return rows, normalize(e)
}
func (r *Repository) FindRadarCandidate(shop uint, kind string, source uint) (types.Opportunity, bool, error) {
	var row types.Opportunity
	e := r.db.Where("shop_id = ? AND kind = ? AND source_id = ?", shop, kind, source).First(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return row, false, nil
	}
	return row, e == nil, normalize(e)
}
func (r *Repository) CounterEvidenceCount(shop, id uint) (int64, error) {
	var n int64
	e := r.db.Model(&types.OpportunityEvidence{}).Where("shop_id = ? AND opportunity_id = ? AND kind = ?", shop, id, "counter").Count(&n).Error
	return n, normalize(e)
}
