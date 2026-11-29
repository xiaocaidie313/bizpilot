package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
)

func (r *Repository) reviewQuery(shop uint, f types.ReviewFilter) *gorm.DB {
	q := timeFilter(r.db.Model(&types.Review{}).Where("shop_id = ?", shop), "created_at", f.Range)
	if f.Rating != 0 {
		q = q.Where("rating = ?", f.Rating)
	}
	if f.CustomerID != 0 {
		q = q.Where("customer_id = ?", f.CustomerID)
	}
	if f.OrderID != 0 {
		q = q.Where("order_id = ?", f.OrderID)
	}
	return q
}
func (r *Repository) ListReviews(shop uint, f types.ReviewFilter, opt types.ListOptions) ([]types.Review, types.Pagination, error) {
	return list[types.Review](r.reviewQuery(shop, f), opt, map[string]string{"id": "id", "created_at": "created_at", "rating": "rating"})
}
func (r *Repository) ReviewsAll(shop uint, period types.TimeRange) ([]types.Review, error) {
	rows := []types.Review{}
	err := r.reviewQuery(shop, types.ReviewFilter{Range: period}).Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) GetReview(shop, id uint) (types.Review, error) {
	var v types.Review
	err := r.db.Where("shop_id = ?", shop).First(&v, id).Error
	return v, normalize(err)
}
func (r *Repository) HasOrderReview(order uint) (bool, error) {
	var count int64
	err := r.db.Unscoped().Model(&types.Review{}).Where("order_id = ?", order).Count(&count).Error
	return count > 0, normalize(err)
}
func (r *Repository) CreateReview(v *types.Review) error { return normalize(r.db.Create(v).Error) }
func (r *Repository) UpdateReview(v *types.Review, updates map[string]any) error {
	return normalize(r.db.Model(v).Updates(updates).Error)
}
func (r *Repository) DeleteReview(v *types.Review) error { return normalize(r.db.Delete(v).Error) }
