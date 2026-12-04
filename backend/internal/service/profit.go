package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
)

func itemCost(item types.OrderItem) (known, unknown int, cost int64, err error) {
	v := item.CostSnapshot
	if v == nil {
		return 0, item.Quantity, 0, nil
	}
	if v.Quantity != item.Quantity || v.KnownQuantity < 0 || v.UnknownQuantity < 0 || v.KnownQuantity+v.UnknownQuantity != v.Quantity || v.KnownCostAmount < 0 || (v.UnknownQuantity == 0 && (v.SalesCost == nil || *v.SalesCost != v.KnownCostAmount)) || (v.UnknownQuantity > 0 && v.SalesCost != nil) {
		return 0, 0, 0, conflict("COST_SNAPSHOT_INVALID", "销售成本快照不完整，不能计算毛利")
	}
	return v.KnownQuantity, v.UnknownQuantity, v.KnownCostAmount, nil
}

// The cohort is selected by completed_at. Refunds and full restocks reflect the
// current recorded state of that cohort, rather than cash movements in a period.
func profitFromOrders(orders []types.Order, refunds []types.Refund, product uint, sku *uint) (types.ProfitSummary, error) {
	v := types.ProfitSummary{ProductID: product, SKUID: sku, Status: "known", MissingFields: []string{}}
	refundTotal, restocked := map[uint]int64{}, map[uint]bool{}
	for _, f := range refunds {
		var err error
		refundTotal[f.OrderID], err = addAmount(refundTotal[f.OrderID], f.Amount)
		if err != nil {
			return v, err
		}
		if f.Restock {
			restocked[f.OrderID] = true
		}
	}
	customers := map[uint]bool{}
	net, attributedRefunds, allocationUnknown := int64(0), int64(0), false
	for _, o := range orders {
		matched := []types.OrderItem{}
		allLineRevenue := int64(0)
		for _, item := range o.Items {
			line, err := amount(item.UnitPrice, item.Quantity)
			if err != nil {
				return v, err
			}
			allLineRevenue, err = addAmount(allLineRevenue, line)
			if err != nil {
				return v, err
			}
			if product != 0 && item.ProductID != product || sku != nil && (item.SKUID == nil || *item.SKUID != *sku) {
				continue
			}
			matched = append(matched, item)
		}
		if product != 0 && len(matched) == 0 {
			continue
		}
		v.OrderCount++
		customers[o.CustomerID] = true
		selectedRevenue := int64(0)
		for _, item := range matched {
			line, err := amount(item.UnitPrice, item.Quantity)
			if err != nil {
				return v, err
			}
			selectedRevenue, err = addAmount(selectedRevenue, line)
			if err != nil {
				return v, err
			}
			v.SalesUnits += int64(item.Quantity)
			if restocked[o.ID] {
				continue
			}
			known, unknown, cost, err := itemCost(item)
			if err != nil {
				return v, err
			}
			v.RetainedUnits += int64(item.Quantity)
			v.KnownCostUnits += int64(known)
			v.UnknownCostUnits += int64(unknown)
			v.KnownSalesCost, err = addAmount(v.KnownSalesCost, cost)
			if err != nil {
				return v, err
			}
		}
		if restocked[o.ID] && refundTotal[o.ID] != o.TotalPrice {
			return v, conflict("COST_REFUND_INVALID", "回补退款记录不满足整单全额口径")
		}
		if len(o.Items) == 0 && !restocked[o.ID] {
			v.MissingItemOrders++
		}
		// If every order line belongs to the requested object, its actual paid
		// total and refund are attributable without inventing a discount split.
		whole := product == 0 || len(matched) == len(o.Items)
		if whole {
			selectedRevenue = o.TotalPrice
		}
		var err error
		v.SalesAmount, err = addAmount(v.SalesAmount, selectedRevenue)
		if err != nil {
			return v, err
		}
		if whole {
			if refundTotal[o.ID] > o.TotalPrice {
				return v, conflict("COST_REFUND_INVALID", "退款超过订单成交额")
			}
			net, err = addAmount(net, o.TotalPrice-refundTotal[o.ID])
			if err != nil {
				return v, err
			}
			attributedRefunds, err = addAmount(attributedRefunds, refundTotal[o.ID])
			if err != nil {
				return v, err
			}
		} else if refundTotal[o.ID] == 0 && allLineRevenue == o.TotalPrice {
			net, err = addAmount(net, selectedRevenue)
			if err != nil {
				return v, err
			}
		} else {
			allocationUnknown = true
		}
	}
	v.CustomerCount = int64(len(customers))
	if v.OrderCount > 0 {
		average := v.SalesAmount / v.OrderCount
		if (v.SalesAmount%v.OrderCount)*2 >= v.OrderCount {
			average++
		}
		v.AverageOrderValue = &average
	}
	if v.RetainedUnits > 0 {
		ratio := float64(v.KnownCostUnits) / float64(v.RetainedUnits)
		v.CostCoverage = &ratio
	}
	if !allocationUnknown {
		v.NetSalesAmount, v.RefundAmount = &net, &attributedRefunds
	} else {
		v.MissingFields = append(v.MissingFields, "混合商品订单的优惠或退款尚未分配到商品/规格")
	}
	if v.UnknownCostUnits == 0 && v.MissingItemOrders == 0 {
		cost := v.KnownSalesCost
		v.SalesCost = &cost
	} else {
		v.MissingFields = append(v.MissingFields, "部分销售明细缺少可追溯成本快照")
	}
	if v.SalesCost != nil && v.NetSalesAmount != nil {
		profit := *v.NetSalesAmount - *v.SalesCost
		v.GrossProfit = &profit
		if *v.NetSalesAmount > 0 {
			margin := float64(profit) / float64(*v.NetSalesAmount)
			v.GrossMargin = &margin
		}
	} else {
		v.Status = "partial_unknown_cost"
		if allocationUnknown {
			v.Status = "unknown_revenue_allocation"
		}
	}
	if v.OrderCount == 0 {
		v.Status = "no_sales"
	}
	return v, nil
}

func profitSnapshot(tx *repo.Repository, shop uint, period types.TimeRange, product uint, sku *uint) (types.ProfitSummary, error) {
	orders, err := tx.CompletedOrders(shop, period, true, 0)
	if err != nil {
		return types.ProfitSummary{}, err
	}
	refunds, err := tx.CohortRefunds(shop, period)
	if err != nil {
		return types.ProfitSummary{}, err
	}
	return profitFromOrders(orders, refunds, product, sku)
}

func (s *Service) OrderCost(ctx context.Context, shop, order uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q); err != nil {
		return types.Response{}, err
	}
	var view types.OrderCostView
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		o, err := tx.GetOrder(shop, order, false)
		if err != nil {
			return err
		}
		view = types.OrderCostView{OrderID: o.ID, Status: "not_completed", Items: []types.OrderCostLine{}}
		for _, item := range o.Items {
			known, unknown, cost, e := itemCost(item)
			if e != nil {
				return e
			}
			view.KnownQuantity += known
			view.UnknownQuantity += unknown
			view.KnownCostAmount, err = addAmount(view.KnownCostAmount, cost)
			if err != nil {
				return err
			}
			allocations, e := tx.OrderItemAllocations(shop, item.ID)
			if e != nil {
				return e
			}
			view.Items = append(view.Items, types.OrderCostLine{OrderItemID: item.ID, ProductID: item.ProductID, SKUID: item.SKUID, ProductTitle: item.ProductTitle, Color: item.Color, Size: item.Size, Quantity: item.Quantity, Snapshot: item.CostSnapshot, Allocations: allocations})
		}
		if view.UnknownQuantity == 0 && len(o.Items) > 0 {
			cost := view.KnownCostAmount
			view.OriginalSalesCost = &cost
		}
		if o.CompletedAt == nil {
			return nil
		}
		refunds, err := tx.OrderCostRefunds(shop, order)
		if err != nil {
			return err
		}
		p, err := profitFromOrders([]types.Order{o}, refunds, 0, nil)
		if err != nil {
			return err
		}
		for _, f := range refunds {
			view.Restocked = view.Restocked || f.Restock
		}
		view.Status, view.RecognizedSalesCost, view.NetSalesAmount, view.GrossProfit = p.Status, p.SalesCost, p.NetSalesAmount, p.GrossProfit
		return nil
	})
	return types.Response{Data: view, Meta: costMeta()}, err
}
