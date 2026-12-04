package repo

import "bizpilot/internal/types"

func (r *Repository) CohortRefunds(shop uint, period types.TimeRange) ([]types.Refund, error) {
	rows := []types.Refund{}
	err := r.db.Where("shop_id = ? AND status = ? AND order_id IN (?)", shop, "completed", r.completedQuery(shop, period).Select("id")).Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
