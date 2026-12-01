package repo

import "bizpilot/internal/types"

func (r *Repository) ListInventorySignalProducts(shop uint, kind types.InventorySignalKind, threshold int64, options types.ListOptions) ([]types.Product, types.Pagination, error) {
	query := r.productQuery(shop, types.ProductFilter{StockLTE: &threshold})
	switch kind {
	case types.OutOfStockSignal:
		query = query.Where("stock = 0")
	case types.LowStockSignal:
		query = query.Where("stock > 0")
	}
	return list[types.Product](query, options, map[string]string{"stock": "stock"})
}
