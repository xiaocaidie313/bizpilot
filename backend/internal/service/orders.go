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
	p, e := tx.GetProduct(shop, product, true, deleted)
	if e != nil {
		return nil, e
	}
	after := int64(p.Stock) + int64(delta)
	if after < 0 {
		return nil, conflict("INSUFFICIENT_STOCK", "库存不足")
	}
	if after > 1000000000 {
		return nil, bad("库存超出有效范围")
	}
	if e = tx.SetStock(shop, p.ID, int(after), deleted); e != nil {
		return nil, e
	}
	v := types.InventoryAdjustment{ShopID: shop, ProductID: product, QuantityDelta: delta, StockAfter: int(after), Reason: reason, Source: source, SourceID: sourceID, Note: note}
	return &v, tx.CreateAdjustment(&v)
}
func placeOrder(tx *repo.Repository, shop uint, in orderInput) (*types.Order, error) {
	if in.CustomerID == 0 || len(in.Items) == 0 || len(in.Items) > 100 {
		return nil, bad("customer_id 和 1 到 100 条 items 必填")
	}
	customer, e := tx.GetCustomer(shop, in.CustomerID, true, false)
	if e != nil {
		return nil, e
	}
	if in.Status == "" {
		in.Status = types.Pending
	}
	if in.Status != types.Pending && in.Status != types.WaitingPayment && in.Status != types.Processing && in.Status != types.Completed {
		return nil, bad("初始状态只支持 pending、waiting_payment、processing 或 completed")
	}
	quantities := map[uint]int{}
	for _, line := range in.Items {
		if line.ProductID == 0 || line.Quantity < 1 || line.Quantity > 100000000 {
			return nil, bad("商品和数量无效")
		}
		quantities[line.ProductID] += line.Quantity
		if quantities[line.ProductID] > 100000000 {
			return nil, bad("单个商品数量过大")
		}
	}
	ids := []uint{}
	for id := range quantities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	products, e := tx.LockProducts(shop, ids)
	if e != nil {
		return nil, e
	}
	if len(products) != len(ids) {
		return nil, missing()
	}
	o := types.Order{ShopID: shop, CustomerID: customer.ID, Status: in.Status, Source: "manual", Items: []types.OrderItem{}}
	if in.Status == types.Completed {
		now := time.Now()
		o.CompletedAt = &now
	}
	for _, p := range products {
		qty := quantities[p.ID]
		if p.Stock < qty {
			return nil, conflict("INSUFFICIENT_STOCK", "库存不足")
		}
		lineTotal, e := amount(p.Price, qty)
		if e != nil {
			return nil, e
		}
		o.TotalPrice, e = addAmount(o.TotalPrice, lineTotal)
		if e != nil {
			return nil, e
		}
		o.Items = append(o.Items, types.OrderItem{ProductID: p.ID, ProductTitle: p.Title, Quantity: qty, UnitPrice: p.Price})
	}
	if e := tx.CreateOrder(&o); e != nil {
		return nil, e
	}
	for i := range o.Items {
		o.Items[i].OrderID = o.ID
		if e := tx.CreateOrderItem(&o.Items[i]); e != nil {
			return nil, e
		}
		if _, e := adjustStock(tx, shop, o.Items[i].ProductID, -o.Items[i].Quantity, "sale", "order", o.ID, "", false); e != nil {
			return nil, e
		}
	}
	return &o, nil
}
func (s *Service) CreateOrder(ctx context.Context, shop uint, in types.OrderInput, m types.Mutation) (types.MutationResult, error) {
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
			return nil, conflict("INVALID_ORDER_TRANSITION", "订单状态不允许这样流转")
		}
		if o.Status == in.Status {
			return &o, nil
		}
		if in.Status == types.Canceled || in.Status == types.Failed {
			for _, item := range o.Items {
				if _, e = adjustStock(tx, o.ShopID, item.ProductID, item.Quantity, "cancel", "cancellation", o.ID, "", true); e != nil {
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
		return adjustStock(tx, shop, in.ProductID, in.Delta, in.Reason, "manual", 0, in.Note, false)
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
				if _, e = adjustStock(tx, o.ShopID, item.ProductID, item.Quantity, "refund", "refund", v.ID, "", true); e != nil {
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
