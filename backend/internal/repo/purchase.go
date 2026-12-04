package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) ListPurchaseOrders(shop uint, filter types.PurchaseFilter, opt types.ListOptions) ([]types.PurchaseOrder, types.Pagination, error) {
	q := r.db.Model(&types.PurchaseOrder{}).Where("shop_id = ?", shop)
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.ProductID != 0 || filter.SKUID != 0 {
		items := r.db.Model(&types.PurchaseItem{}).Select("purchase_order_id")
		if filter.ProductID != 0 {
			items = items.Where("product_id = ?", filter.ProductID)
		}
		if filter.SKUID != 0 {
			items = items.Where("sku_id = ?", filter.SKUID)
		}
		q = q.Where("id IN (?)", items)
	}
	return list[types.PurchaseOrder](q, opt, map[string]string{"id": "id", "created_at": "created_at", "total_cost": "total_cost"})
}

func (r *Repository) GetPurchaseOrder(shop, id uint, lock bool) (types.PurchaseOrder, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var order types.PurchaseOrder
	err := q.Where("shop_id = ?", shop).Preload("Items", func(q *gorm.DB) *gorm.DB { return q.Order("product_id asc").Order("sku_id asc").Order("id asc") }).Preload("Receipt").First(&order, id).Error
	return order, normalize(err)
}
func (r *Repository) CreatePurchaseOrder(order *types.PurchaseOrder) error {
	return normalize(r.db.Omit("Items", "Receipt", "Shop").Create(order).Error)
}
func (r *Repository) CreatePurchaseItem(item *types.PurchaseItem) error {
	return normalize(r.db.Omit("Product", "SKU").Create(item).Error)
}
func (r *Repository) UpdatePurchaseOrder(order *types.PurchaseOrder, values map[string]any) error {
	return normalize(r.db.Model(order).Updates(values).Error)
}
func (r *Repository) CreatePurchaseReceipt(receipt *types.PurchaseReceipt) error {
	return normalize(r.db.Create(receipt).Error)
}
func (r *Repository) GetPurchaseReceipt(shop, order, id uint) (types.PurchaseReceipt, error) {
	var receipt types.PurchaseReceipt
	err := r.db.Where("shop_id = ? AND purchase_order_id = ? AND id = ?", shop, order, id).First(&receipt).Error
	return receipt, normalize(err)
}
