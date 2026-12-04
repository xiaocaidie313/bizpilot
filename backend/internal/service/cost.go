package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"strconv"
	"time"
)

const costMethod = "fifo_v1"

type stockCostInput struct {
	UnitCost        *int64
	PurchaseItemID  *uint
	PurchaseOrderID *uint
	SaleItem        *types.OrderItem
	RestoreItem     *types.OrderItem
}

func costMeta() types.Map {
	m := metadata()
	m["valuation_method"] = costMethod
	m["opening_basis"] = "切换前现货及无进价调整保持未知，不按最新采购价回填"
	m["sales_cost_basis"] = "下单扣库存时固定明细成本，成交后计入毛利；整单退货回补冲回原成本"
	m["payment_status"] = "not_recorded"
	return m
}

func ensureCostAccount(tx *repo.Repository, movement *types.InventoryAdjustment, before int) (*types.StockCostAccount, []types.StockCostBatch, error) {
	sku := uint(0)
	if movement.SKUID != nil {
		sku = *movement.SKUID
	}
	account, err := tx.FindCostAccount(movement.ShopID, movement.ProductID, sku)
	if err != nil {
		return nil, nil, err
	}
	if account == nil {
		account = &types.StockCostAccount{ShopID: movement.ShopID, ProductID: movement.ProductID, SKUKey: sku, Quantity: before}
		if err = tx.CreateCostAccount(account); err != nil {
			return nil, nil, err
		}
		if before > 0 {
			opening := types.StockCostBatch{AccountID: account.ID, ShopID: movement.ShopID, ProductID: movement.ProductID, SKUID: movement.SKUID, Quantity: before, RemainingQuantity: before, Source: "opening_unknown"}
			if err = tx.CreateCostBatch(&opening); err != nil {
				return nil, nil, err
			}
		}
	}
	if account.Quantity != before {
		return nil, nil, conflict("COST_STOCK_MISMATCH", "成本账户与现货不一致，不能静默重算历史成本")
	}
	batches, err := tx.RemainingCostBatches(movement.ShopID, account.ID)
	if err != nil {
		return nil, nil, err
	}
	total := 0
	for _, b := range batches {
		total += b.RemainingQuantity
	}
	if total != before {
		return nil, nil, conflict("COST_STOCK_MISMATCH", "成本批次与现货数量不一致")
	}
	return account, batches, nil
}

// The caller holds the product/SKU lock, and this shares the stock transaction.
func applyStockCost(tx *repo.Repository, movement *types.InventoryAdjustment, before int, input stockCostInput) error {
	account, batches, err := ensureCostAccount(tx, movement, before)
	if err != nil {
		return err
	}
	known, unknown, knownAmount := 0, 0, int64(0)
	addValue := func(quantity int, unit *int64) error {
		if unit == nil {
			unknown += quantity
			return nil
		}
		v, e := amount(*unit, quantity)
		if e != nil {
			return e
		}
		knownAmount, e = addAmount(knownAmount, v)
		known += quantity
		return e
	}
	if movement.QuantityDelta > 0 {
		incoming := []types.StockCostBatch{}
		if item := input.RestoreItem; item != nil {
			allocations, e := tx.OrderItemAllocations(movement.ShopID, item.ID)
			if e != nil {
				return e
			}
			if len(allocations) == 0 {
				if item.CostSnapshot != nil {
					return conflict("COST_ALLOCATION_MISSING", "原销售成本分摊缺失，不能回填进价")
				}
				incoming = append(incoming, types.StockCostBatch{Quantity: movement.QuantityDelta})
			} else {
				for _, a := range allocations {
					id := a.BatchID
					incoming = append(incoming, types.StockCostBatch{Quantity: a.Quantity, UnitCost: a.UnitCost, OriginBatchID: &id})
				}
			}
		} else {
			incoming = append(incoming, types.StockCostBatch{Quantity: movement.QuantityDelta, UnitCost: input.UnitCost, PurchaseItemID: input.PurchaseItemID, PurchaseOrderID: input.PurchaseOrderID})
		}
		total := 0
		for _, batch := range incoming {
			total += batch.Quantity
		}
		if total != movement.QuantityDelta {
			return conflict("COST_RETURN_MISMATCH", "回补数量与原销售分摊不一致")
		}
		for i := range incoming {
			b := &incoming[i]
			b.AccountID, b.ShopID, b.ProductID, b.SKUID = account.ID, movement.ShopID, movement.ProductID, movement.SKUID
			b.AdjustmentID, b.RemainingQuantity, b.Source, b.SourceID = &movement.ID, b.Quantity, movement.Source, movement.SourceID
			if input.RestoreItem != nil {
				b.OrderItemID = &input.RestoreItem.ID
			}
			if err = tx.CreateCostBatch(b); err != nil {
				return err
			}
			if err = addValue(b.Quantity, b.UnitCost); err != nil {
				return err
			}
		}
	} else {
		remaining := -movement.QuantityDelta
		for i := range batches {
			if remaining == 0 {
				break
			}
			b := &batches[i]
			qty := b.RemainingQuantity
			if qty > remaining {
				qty = remaining
			}
			allocation := types.StockCostAllocation{ShopID: movement.ShopID, AdjustmentID: movement.ID, BatchID: b.ID, Quantity: qty, UnitCost: b.UnitCost}
			if input.SaleItem != nil {
				allocation.OrderItemID = &input.SaleItem.ID
			}
			if b.UnitCost != nil {
				v, e := amount(*b.UnitCost, qty)
				if e != nil {
					return e
				}
				allocation.CostAmount = &v
			}
			if err = tx.CreateCostAllocation(&allocation); err != nil {
				return err
			}
			if err = tx.SetCostBatchRemaining(b, b.RemainingQuantity-qty); err != nil {
				return err
			}
			if err = addValue(qty, b.UnitCost); err != nil {
				return err
			}
			remaining -= qty
		}
		if remaining != 0 {
			return conflict("COST_STOCK_MISMATCH", "成本批次不足，不能越过未知库存计算成本")
		}
		if item := input.SaleItem; item != nil {
			snapshot := &types.OrderItemCost{ShopID: movement.ShopID, OrderItemID: item.ID, Quantity: item.Quantity, KnownQuantity: known, UnknownQuantity: unknown, KnownCostAmount: knownAmount, Method: costMethod, CapturedAt: time.Now()}
			if unknown == 0 {
				snapshot.SalesCost = &knownAmount
			}
			if err = tx.CreateOrderItemCost(snapshot); err != nil {
				return err
			}
			item.CostSnapshot = snapshot
		}
	}
	movement.CostTracked, movement.KnownCostAmount, movement.UnknownCostQuantity = true, knownAmount, unknown
	if unknown == 0 {
		movement.CostAmount = &knownAmount
	}
	if err = tx.SaveAdjustmentCost(movement); err != nil {
		return err
	}
	return tx.SetCostQuantity(account, before+movement.QuantityDelta)
}

func inventoryCostSnapshot(tx *repo.Repository, shop, product uint, selectedSKU *uint) (types.ProductInventoryCost, error) {
	p, err := tx.GetProduct(shop, product, false, false)
	if err != nil {
		return types.ProductInventoryCost{}, err
	}
	view := types.ProductInventoryCost{ProductID: p.ID, Method: costMethod, Status: "known", Units: []types.InventoryCostUnit{}}
	units := []types.InventoryCostUnit{{Stock: p.Stock}}
	if p.HasVariants {
		skus, e := tx.ListSKUs(shop, p.ID)
		if e != nil {
			return view, e
		}
		units = []types.InventoryCostUnit{}
		for _, sku := range skus {
			id := sku.ID
			units = append(units, types.InventoryCostUnit{SKUID: &id, Color: sku.Color, Size: sku.Size, Stock: sku.Stock})
		}
	} else if selectedSKU != nil {
		return view, bad("未分规格商品不能指定sku_id")
	}
	if selectedSKU != nil {
		filtered := []types.InventoryCostUnit{}
		for _, u := range units {
			if u.SKUID != nil && *u.SKUID == *selectedSKU {
				filtered = append(filtered, u)
			}
		}
		if len(filtered) == 0 {
			return view, missing()
		}
		units = filtered
	}
	for _, unit := range units {
		key := uint(0)
		if unit.SKUID != nil {
			key = *unit.SKUID
		}
		account, e := tx.FindCostAccount(shop, product, key)
		if e != nil {
			return view, e
		}
		if account == nil {
			unit.UnknownQuantity = unit.Stock
		} else {
			if account.Quantity != unit.Stock {
				return view, conflict("COST_STOCK_MISMATCH", "成本账户与现货不一致")
			}
			batches, e := tx.RemainingCostBatches(shop, account.ID)
			if e != nil {
				return view, e
			}
			for _, b := range batches {
				if b.UnitCost == nil {
					unit.UnknownQuantity += b.RemainingQuantity
					continue
				}
				v, e := amount(*b.UnitCost, b.RemainingQuantity)
				if e != nil {
					return view, e
				}
				unit.KnownQuantity += b.RemainingQuantity
				unit.KnownInventoryCost, e = addAmount(unit.KnownInventoryCost, v)
				if e != nil {
					return view, e
				}
			}
			if unit.KnownQuantity+unit.UnknownQuantity != unit.Stock {
				return view, conflict("COST_STOCK_MISMATCH", "成本批次数量与现货不一致")
			}
		}
		unit.Status = "known"
		if unit.UnknownQuantity == 0 {
			cost := unit.KnownInventoryCost
			unit.InventoryCost = &cost
		} else {
			unit.Status = "partial_unknown_cost"
		}
		unit.LatestReceivedUnitCost, err = tx.LatestCostPurchase(shop, product, unit.SKUID)
		if err != nil {
			return view, err
		}
		view.Stock += unit.Stock
		view.KnownQuantity += unit.KnownQuantity
		view.UnknownQuantity += unit.UnknownQuantity
		view.KnownInventoryCost, err = addAmount(view.KnownInventoryCost, unit.KnownInventoryCost)
		if err != nil {
			return view, err
		}
		view.Units = append(view.Units, unit)
	}
	if view.UnknownQuantity == 0 {
		value := view.KnownInventoryCost
		view.InventoryCost = &value
	} else {
		view.Status = "partial_unknown_cost"
	}
	return view, nil
}

func costSKUQuery(q types.Query) (*uint, error) {
	if q.Query("sku_id") == "" {
		return nil, nil
	}
	v, err := queryInt(q, "sku_id", 0, 1, 1<<62)
	if err != nil {
		return nil, err
	}
	id := uint(v)
	return &id, nil
}
func (s *Service) InventoryCost(ctx context.Context, shop, product uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "sku_id"); err != nil {
		return types.Response{}, err
	}
	sku, err := costSKUQuery(q)
	if err != nil {
		return types.Response{}, err
	}
	var data types.ProductInventoryCost
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		var e error
		data, e = inventoryCostSnapshot(tx, shop, product, sku)
		return e
	})
	return types.Response{Data: data, Meta: costMeta()}, err
}
func (s *Service) CostBatches(ctx context.Context, shop, product uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "sku_id", "remaining_only", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	sku, err := costSKUQuery(q)
	if err != nil {
		return types.Response{}, err
	}
	remaining := true
	if raw := q.Query("remaining_only"); raw != "" {
		if raw != "true" && raw != "false" {
			return types.Response{}, bad("remaining_only只支持true或false")
		}
		remaining, _ = strconv.ParseBool(raw)
	}
	opt, err := options(q, map[string]string{"id": "id"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	tx := s.repo.WithContext(ctx)
	if _, err = tx.GetProduct(shop, product, false, false); err != nil {
		return types.Response{}, err
	}
	if sku != nil {
		if _, err = tx.GetSKU(shop, product, *sku, false); err != nil {
			return types.Response{}, err
		}
	}
	rows, page, err := tx.ListCostBatches(shop, product, sku, remaining, opt)
	meta := costMeta()
	meta["untracked_opening"] = "尚未发生库存变动的旧现货可能没有批次行，总未知数量以inventory-cost为准"
	return types.Response{Data: rows, Pagination: &page, Meta: meta}, err
}
func (s *Service) AdjustmentCostAllocations(ctx context.Context, shop, adjustment uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q); err != nil {
		return types.Response{}, err
	}
	tx := s.repo.WithContext(ctx)
	if _, err := tx.GetAdjustment(shop, adjustment); err != nil {
		return types.Response{}, err
	}
	rows, err := tx.AdjustmentAllocations(shop, adjustment)
	return types.Response{Data: rows, Meta: costMeta()}, err
}
