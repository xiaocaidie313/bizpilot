package repo

import "bizpilot/internal/types"

func (r *Repository) PendingProductUnits(shop, product uint, sku *uint) (int64, error) {
	q := r.db.Table("purchase_items AS i").Joins("JOIN purchase_orders AS p ON p.id = i.purchase_order_id").Where("p.shop_id = ? AND p.status = ? AND i.product_id = ?", shop, types.PurchaseOrdered, product)
	if sku != nil {
		q = q.Where("i.sku_id = ?", *sku)
	}
	var n int64
	err := q.Select("COALESCE(SUM(i.quantity), 0)").Scan(&n).Error
	return n, normalize(err)
}
func (r *Repository) ActiveOpportunityValidation(shop, id uint) (bool, error) {
	var n int64
	err := r.db.Model(&types.BusinessTask{}).Where("shop_id = ? AND source_kind = ? AND source_id = ? AND status NOT IN ?", shop, "opportunity", id, []string{"completed", "canceled"}).Count(&n).Error
	if err != nil || n > 0 {
		return n > 0, normalize(err)
	}
	err = r.db.Model(&types.DecisionRecord{}).Where("shop_id = ? AND opportunity_id = ? AND status IN ?", shop, id, []string{"accepted", "executed"}).Count(&n).Error
	return n > 0, normalize(err)
}
