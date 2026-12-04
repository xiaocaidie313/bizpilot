package repo

import (
	"bizpilot/internal/types"
	"time"
)

// Called only while creating a new isolated demo shop. Both the sale and its
// stock movement use the simulated event time, retaining stock consistency.
func (r *Repository) DateDemoOrder(shop, order uint, at time.Time) error {
	if err := r.db.Model(&types.Order{}).Where("shop_id = ? AND id = ?", shop, order).Updates(map[string]any{"created_at": at, "completed_at": at}).Error; err != nil {
		return normalize(err)
	}
	return normalize(r.db.Model(&types.InventoryAdjustment{}).Where("shop_id = ? AND source = ? AND source_id = ?", shop, "order", order).Update("created_at", at).Error)
}
