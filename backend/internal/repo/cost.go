package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
)

func (r *Repository) FindCostAccount(shop, product, sku uint) (*types.StockCostAccount, error) {
	var row types.StockCostAccount
	err := r.db.Where("shop_id = ? AND product_id = ? AND sku_key = ?", shop, product, sku).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &row, normalize(err)
}
func (r *Repository) CreateCostAccount(v *types.StockCostAccount) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) SetCostQuantity(v *types.StockCostAccount, quantity int) error {
	return normalize(r.db.Model(v).Update("quantity", quantity).Error)
}
func (r *Repository) CreateCostBatch(v *types.StockCostBatch) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) SetCostBatchRemaining(v *types.StockCostBatch, quantity int) error {
	return normalize(r.db.Model(v).Update("remaining_quantity", quantity).Error)
}
func (r *Repository) RemainingCostBatches(shop, account uint) ([]types.StockCostBatch, error) {
	rows := []types.StockCostBatch{}
	err := r.db.Where("shop_id = ? AND account_id = ? AND remaining_quantity > 0", shop, account).Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) LatestCostPurchase(shop, product uint, sku *uint) (*int64, error) {
	var rows []types.StockCostBatch
	q := r.db.Where("shop_id = ? AND product_id = ? AND source = ?", shop, product, "purchase_receipt")
	if sku == nil {
		q = q.Where("sku_id IS NULL")
	} else {
		q = q.Where("sku_id = ?", *sku)
	}
	if err := q.Order("id desc").Limit(1).Find(&rows).Error; err != nil {
		return nil, normalize(err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0].UnitCost, nil
}
func (r *Repository) CreateCostAllocation(v *types.StockCostAllocation) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) OrderItemAllocations(shop, item uint) ([]types.StockCostAllocation, error) {
	rows := []types.StockCostAllocation{}
	err := r.db.Where("shop_id = ? AND order_item_id = ?", shop, item).Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) AdjustmentAllocations(shop, adjustment uint) ([]types.StockCostAllocation, error) {
	rows := []types.StockCostAllocation{}
	err := r.db.Where("shop_id = ? AND adjustment_id = ?", shop, adjustment).Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) CreateOrderItemCost(v *types.OrderItemCost) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) SaveAdjustmentCost(v *types.InventoryAdjustment) error {
	return normalize(r.db.Model(v).Updates(map[string]any{"cost_tracked": true, "known_cost_amount": v.KnownCostAmount, "unknown_cost_quantity": v.UnknownCostQuantity, "cost_amount": v.CostAmount}).Error)
}
func (r *Repository) ListCostBatches(shop, product uint, sku *uint, remaining bool, opt types.ListOptions) ([]types.StockCostBatch, types.Pagination, error) {
	q := r.db.Model(&types.StockCostBatch{}).Where("shop_id = ? AND product_id = ?", shop, product)
	if sku != nil {
		q = q.Where("sku_id = ?", *sku)
	}
	if remaining {
		q = q.Where("remaining_quantity > 0")
	}
	return list[types.StockCostBatch](q, opt, idSort)
}
func (r *Repository) OrderCostRefunds(shop, order uint) ([]types.Refund, error) {
	rows := []types.Refund{}
	err := r.db.Where("shop_id = ? AND order_id = ? AND status = ?", shop, order, "completed").Order("id asc").Find(&rows).Error
	return rows, normalize(err)
}
