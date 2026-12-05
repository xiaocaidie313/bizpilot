package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"
)

// 同一事务中锁定商品、检查库存并记录流水，允许对软删除商品进行取消或退款回补。
func adjustStock(tx *repo.Repository, shop, product uint, delta int, reason, source string, sourceID uint, note string, deleted bool) (*types.InventoryAdjustment, error) {
	return adjustStockSKU(tx, shop, product, nil, delta, reason, source, sourceID, note, deleted)
}
func adjustStockSKU(tx *repo.Repository, shop, product uint, skuID *uint, delta int, reason, source string, sourceID uint, note string, deleted bool) (*types.InventoryAdjustment, error) {
	return adjustStockSKUWithCost(tx, shop, product, skuID, delta, reason, source, sourceID, note, deleted, stockCostInput{})
}
func adjustStockSKUWithCost(tx *repo.Repository, shop, product uint, skuID *uint, delta int, reason, source string, sourceID uint, note string, deleted bool, cost stockCostInput) (*types.InventoryAdjustment, error) {
	p, err := tx.GetProduct(shop, product, true, deleted)
	if err != nil {
		return nil, err
	}
	if p.HasVariants != (skuID != nil) || (skuID != nil && *skuID == 0) {
		return nil, bad("多规格款式必须指定有效sku_id，普通商品不能指定sku_id")
	}
	after := int64(p.Stock) + int64(delta)
	if after < 0 {
		return nil, conflict("INSUFFICIENT_STOCK", "库存不足")
	}
	if after > 1000000000 {
		return nil, bad("库存超出有效范围")
	}
	before := p.Stock
	var skuAfter *int
	if skuID != nil {
		sku, err := tx.GetSKU(shop, product, *skuID, true)
		if err != nil {
			return nil, err
		}
		before = sku.Stock
		value := int64(sku.Stock) + int64(delta)
		if value < 0 {
			return nil, conflict("INSUFFICIENT_STOCK", "该颜色尺码库存不足")
		}
		if value > 1000000000 {
			return nil, bad("规格库存超出有效范围")
		}
		n := int(value)
		skuAfter = &n
		if err = tx.SetSKUStock(shop, product, *skuID, n); err != nil {
			return nil, err
		}
	}
	if err = tx.SetStock(shop, product, int(after), deleted); err != nil {
		return nil, err
	}
	v := types.InventoryAdjustment{ShopID: shop, ProductID: product, SKUID: skuID, SKUStockAfter: skuAfter, QuantityDelta: delta, StockAfter: int(after), Reason: reason, Source: source, SourceID: sourceID, Note: note}
	if err = tx.CreateAdjustment(&v); err != nil {
		return nil, err
	}
	if err = applyStockCost(tx, &v, before, cost); err != nil {
		return nil, err
	}
	return &v, nil
}
func placeOrder(tx *repo.Repository, shop uint, in orderInput) (*types.Order, error) {
	if in.CustomerID == 0 || len(in.Items) == 0 || len(in.Items) > 100 {
		return nil, bad("customer_id 和1至100条items必填")
	}
	customer, err := tx.GetCustomer(shop, in.CustomerID, true, false)
	if err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = types.Pending
	}
	if in.Status != types.Pending && in.Status != types.WaitingPayment && in.Status != types.Processing && in.Status != types.Completed {
		return nil, bad("初始订单状态无效")
	}
	type lineKey struct{ product, sku uint }
	quantities := map[lineKey]int{}
	productIDs := map[uint]bool{}
	for _, line := range in.Items {
		if line.ProductID == 0 || line.Quantity < 1 || line.Quantity > 100000000 || (line.SKUID != nil && *line.SKUID == 0) {
			return nil, bad("商品、规格或数量无效")
		}
		key := lineKey{product: line.ProductID}
		if line.SKUID != nil {
			key.sku = *line.SKUID
		}
		quantities[key] += line.Quantity
		if quantities[key] > 100000000 {
			return nil, bad("单个规格数量过大")
		}
		productIDs[line.ProductID] = true
	}
	ids := []uint{}
	for id := range productIDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	products, err := tx.LockProducts(shop, ids)
	if err != nil {
		return nil, err
	}
	if len(products) != len(ids) {
		return nil, missing()
	}
	byID := map[uint]types.Product{}
	for _, p := range products {
		byID[p.ID] = p
	}
	keys := []lineKey{}
	for key := range quantities {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].product != keys[j].product {
			return keys[i].product < keys[j].product
		}
		return keys[i].sku < keys[j].sku
	})
	order := types.Order{ShopID: shop, CustomerID: customer.ID, Status: in.Status, Source: "manual", Items: []types.OrderItem{}}
	if in.Status == types.Completed {
		now := time.Now()
		order.CompletedAt = &now
	}
	for _, key := range keys {
		p, qty := byID[key.product], quantities[key]
		if p.HasVariants != (key.sku != 0) {
			return nil, bad("多规格款式必须指定sku_id，普通商品不能指定sku_id")
		}
		line := types.OrderItem{ProductID: p.ID, ProductTitle: p.Title, Quantity: qty, UnitPrice: p.Price}
		stock := p.Stock
		if key.sku != 0 {
			sku, err := tx.GetSKU(shop, p.ID, key.sku, false)
			if err != nil {
				return nil, err
			}
			id := sku.ID
			line.SKUID = &id
			line.Color = sku.Color
			line.Size = sku.Size
			stock = sku.Stock
		}
		if stock < qty {
			return nil, conflict("INSUFFICIENT_STOCK", "选定商品或颜色尺码库存不足")
		}
		total, err := amount(p.Price, qty)
		if err != nil {
			return nil, err
		}
		order.TotalPrice, err = addAmount(order.TotalPrice, total)
		if err != nil {
			return nil, err
		}
		order.Items = append(order.Items, line)
	}
	if err = tx.CreateOrder(&order); err != nil {
		return nil, err
	}
	for i := range order.Items {
		line := &order.Items[i]
		line.OrderID = order.ID
		if err = tx.CreateOrderItem(line); err != nil {
			return nil, err
		}
		if _, err = adjustStockSKUWithCost(tx, shop, line.ProductID, line.SKUID, -line.Quantity, "sale", "order", order.ID, "", false, stockCostInput{SaleItem: line}); err != nil {
			return nil, err
		}
	}
	return &order, nil
}
func (s *Service) CreateOrder(ctx context.Context, shop uint, in types.OrderInput, m types.Mutation) (types.MutationResult, error) {
	// Completed orders are historical imports or explicit receipt confirmations.
	// Normal order creation must not bypass payment and delivery.
	if in.Status == types.Completed {
		return types.MutationResult{}, bad("新订单不能直接设为已完成，请先发货、登记送到，再确认收货")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return placeOrder(tx, shop, in) })
}
func (s *Service) GetOrder(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetOrder(shop, id, false))
}
func (s *Service) ListOrders(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "start_at", "end_at", "status", "customer_id", "product_id", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f, e := orderFilter(q)
	if e != nil {
		return types.Response{}, e
	}
	o, e := options(q, orderSort, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListOrders(shop, f, o))
}
func (s *Service) CustomerOrders(ctx context.Context, shop, id uint, q types.Query) (types.Response, error) {
	r := s.repo.WithContext(ctx)
	customer, e := r.GetCustomer(shop, id, false, false)
	if e != nil {
		return types.Response{}, e
	}
	if e = checkQuery(q, "start_at", "end_at", "status", "product_id", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f, e := orderFilter(q)
	if e != nil {
		return types.Response{}, e
	}
	f.CustomerID = customer.ID
	o, e := options(q, orderSort, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(r.ListOrders(shop, f, o))
}
func (s *Service) PatchOrder(ctx context.Context, shop, id uint, in types.OrderPatch, m types.Mutation) (types.MutationResult, error) {
	if !statuses[in.Status] {
		return types.MutationResult{}, bad("status 无效")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		o, e := tx.GetOrder(shop, id, true)
		if e != nil {
			return nil, e
		}
		if !canTransition(o.Status, in.Status) {
			return nil, conflict("INVALID_ORDER_TRANSITION", "订单状态不允许这样流转，请先付款、发货、登记送到，再确认收货")
		}
		if o.Status == in.Status {
			return &o, nil
		}
		if in.Status == types.Canceled || in.Status == types.Failed {
			for _, item := range o.Items {
				if _, e = adjustStockSKUWithCost(tx, o.ShopID, item.ProductID, item.SKUID, item.Quantity, "cancel", "cancellation", o.ID, "", true, stockCostInput{RestoreItem: &item}); e != nil {
					return nil, e
				}
			}
		}
		updates := map[string]any{"status": in.Status}
		if in.Status == types.Completed {
			now := time.Now()
			updates["completed_at"] = &now
		}
		if e = tx.UpdateOrder(&o, updates); e != nil {
			return nil, e
		}
		saved, e := tx.GetOrder(o.ShopID, o.ID, false)
		return &saved, e
	})
}
func (s *Service) CreateAdjustment(ctx context.Context, shop uint, in types.AdjustmentInput, m types.Mutation) (types.MutationResult, error) {
	if in.ProductID == 0 || in.Delta == 0 || in.Delta < -100000000 || in.Delta > 100000000 || (in.Reason != "restock" && in.Reason != "stocktake" && in.Reason != "damage") {
		return types.MutationResult{}, bad("商品、数量或 reason 无效，reason 支持 restock、stocktake、damage")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		return adjustStockSKU(tx, shop, in.ProductID, in.SKUID, in.Delta, in.Reason, "manual", 0, in.Note, false)
	})
}
func (s *Service) ListAdjustments(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "product_id", "start_at", "end_at", "reason", "source", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f, e := adjustmentFilter(q)
	if e != nil {
		return types.Response{}, e
	}
	o, e := options(q, map[string]string{"id": "id", "created_at": "created_at"}, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListAdjustments(shop, f, o))
}
func (s *Service) GetAdjustment(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetAdjustment(shop, id))
}
func (s *Service) CreateRefund(ctx context.Context, shop, id uint, in types.RefundInput, m types.Mutation) (types.MutationResult, error) {
	if in.Amount <= 0 || strings.TrimSpace(in.Reason) == "" {
		return types.MutationResult{}, bad("正数 amount 和 reason 必填")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		o, e := tx.GetOrder(shop, id, true)
		if e != nil {
			return nil, e
		}
		if o.CompletedAt == nil {
			return nil, conflict("ORDER_NOT_COMPLETED", "只允许登记已成交订单的退款")
		}
		refunded, e := tx.RefundTotal(o.ID)
		if e != nil {
			return nil, e
		}
		if in.Amount > o.TotalPrice-refunded {
			return nil, conflict("REFUND_EXCEEDS_TOTAL", "退款金额超过剩余可退金额")
		}
		if in.Restock && (refunded+in.Amount != o.TotalPrice || o.Source == "import") {
			return nil, conflict("INVALID_RESTOCK", "只支持普通订单全额退款时整单回补库存，历史导入请单独盘点")
		}
		v := types.Refund{ShopID: o.ShopID, OrderID: o.ID, Amount: in.Amount, Status: "completed", Reason: in.Reason, Restock: in.Restock, RefundedAt: time.Now()}
		if e = tx.CreateRefund(&v); e != nil {
			return nil, e
		}
		if in.Restock {
			for _, item := range o.Items {
				if _, e = adjustStockSKUWithCost(tx, o.ShopID, item.ProductID, item.SKUID, item.Quantity, "refund", "refund", v.ID, "", true, stockCostInput{RestoreItem: &item}); e != nil {
					return nil, e
				}
			}
		}
		if refunded+in.Amount == o.TotalPrice {
			status := types.RefundOnly
			if in.Restock {
				status = types.Refunded
			}
			if e = tx.UpdateOrder(&o, map[string]any{"status": status}); e != nil {
				return nil, e
			}
		}
		return &v, nil
	})
}
func (s *Service) ListRefunds(ctx context.Context, shop, id uint, q types.Query) (types.Response, error) {
	r := s.repo.WithContext(ctx)
	if _, e := r.GetOrder(shop, id, false); e != nil {
		return types.Response{}, e
	}
	if e := checkQuery(q, "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	o, e := options(q, map[string]string{"id": "id", "refunded_at": "refunded_at", "amount": "amount"}, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(r.ListRefunds(shop, id, o))
}
