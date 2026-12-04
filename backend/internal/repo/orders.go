package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) orderQuery(shop uint, f types.OrderFilter) *gorm.DB {
	q := timeFilter(r.db.Model(&types.Order{}).Where("shop_id = ?", shop), "created_at", f.Range)
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.CustomerID != 0 {
		q = q.Where("customer_id = ?", f.CustomerID)
	}
	if f.ProductID != 0 {
		q = q.Where("id IN (SELECT order_id FROM order_items WHERE product_id = ?)", f.ProductID)
	}
	return q
}
func (r *Repository) ListOrders(shop uint, f types.OrderFilter, opt types.ListOptions) ([]types.Order, types.Pagination, error) {
	return list[types.Order](r.orderQuery(shop, f).Preload("Items.CostSnapshot"), opt, map[string]string{"id": "id", "created_at": "created_at", "completed_at": "completed_at", "total_price": "total_price"})
}
func (r *Repository) GetOrder(shop, id uint, lock bool) (types.Order, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var o types.Order
	err := q.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("product_id asc").Order("sku_id asc").Order("id asc") }).Preload("Items.CostSnapshot").Where("shop_id = ?", shop).First(&o, id).Error
	return o, normalize(err)
}
func (r *Repository) CreateOrder(o *types.Order) error {
	return normalize(r.db.Omit("Items").Create(o).Error)
}
func (r *Repository) CreateOrderItem(v *types.OrderItem) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) UpdateOrder(o *types.Order, updates map[string]any) error {
	return normalize(r.db.Model(o).Updates(updates).Error)
}
func (r *Repository) adjustmentQuery(shop uint, f types.AdjustmentFilter) *gorm.DB {
	q := timeFilter(r.db.Model(&types.InventoryAdjustment{}).Where("shop_id = ?", shop), "created_at", f.Range)
	if f.ProductID != 0 {
		q = q.Where("product_id = ?", f.ProductID)
	}
	if f.Reason != "" {
		q = q.Where("reason = ?", f.Reason)
	}
	if f.Source != "" {
		q = q.Where("source = ?", f.Source)
	}
	return q
}
func (r *Repository) ListAdjustments(shop uint, f types.AdjustmentFilter, opt types.ListOptions) ([]types.InventoryAdjustment, types.Pagination, error) {
	return list[types.InventoryAdjustment](r.adjustmentQuery(shop, f), opt, idSort)
}
func (r *Repository) GetAdjustment(shop, id uint) (types.InventoryAdjustment, error) {
	var v types.InventoryAdjustment
	err := r.db.Where("shop_id = ?", shop).First(&v, id).Error
	return v, normalize(err)
}
func (r *Repository) CreateAdjustment(v *types.InventoryAdjustment) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) RefundTotal(order uint) (int64, error) {
	var total int64
	err := r.db.Model(&types.Refund{}).Where("order_id = ? AND status = ?", order, "completed").Select("COALESCE(SUM(amount),0)").Scan(&total).Error
	return total, normalize(err)
}
func (r *Repository) CreateRefund(v *types.Refund) error { return normalize(r.db.Create(v).Error) }
func (r *Repository) ListRefunds(shop, order uint, opt types.ListOptions) ([]types.Refund, types.Pagination, error) {
	return list[types.Refund](r.db.Model(&types.Refund{}).Where("shop_id = ? AND order_id = ?", shop, order), opt, map[string]string{"id": "id", "refunded_at": "refunded_at", "amount": "amount"})
}
func (r *Repository) completedQuery(shop uint, period types.TimeRange) *gorm.DB {
	return timeFilter(r.db.Model(&types.Order{}).Where("shop_id = ? AND completed_at IS NOT NULL", shop), "completed_at", period)
}
func (r *Repository) CompletedOrders(shop uint, period types.TimeRange, items bool, customer uint) ([]types.Order, error) {
	q := r.completedQuery(shop, period)
	if items {
		q = q.Preload("Items.CostSnapshot")
	}
	if customer != 0 {
		q = q.Where("customer_id = ?", customer)
	}
	rows := []types.Order{}
	err := q.Order("completed_at asc").Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) CompletedRefundTotal(shop uint, period types.TimeRange) (int64, error) {
	var total int64
	err := r.db.Model(&types.Refund{}).Where("shop_id = ? AND status = ? AND order_id IN (?)", shop, "completed", r.completedQuery(shop, period).Select("id")).Select("COALESCE(SUM(amount),0)").Scan(&total).Error
	return total, normalize(err)
}
