package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm/clause"
)

func (r *Repository) ListSKUs(shop, product uint) ([]types.ProductSKU, error) {
	rows := []types.ProductSKU{}
	err := r.db.Where("shop_id = ? AND product_id = ?", shop, product).Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) GetSKU(shop, product, sku uint, lock bool) (types.ProductSKU, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row types.ProductSKU
	err := q.Where("shop_id = ? AND product_id = ? AND id = ?", shop, product, sku).First(&row).Error
	return row, normalize(err)
}
func (r *Repository) CreateSKU(sku *types.ProductSKU) error {
	return normalize(r.db.Omit("Product").Create(sku).Error)
}
func (r *Repository) SetSKUStock(shop, product, sku uint, stock int) error {
	return normalize(r.db.Model(&types.ProductSKU{}).Where("shop_id = ? AND product_id = ? AND id = ?", shop, product, sku).Update("stock", stock).Error)
}
