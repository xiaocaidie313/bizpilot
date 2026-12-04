package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const maxPurchaseCost int64 = 1_000_000_000_000

func purchaseMeta() types.Map {
	meta := metadata()
	meta["cost_basis"] = "purchase_order_snapshot"
	meta["inventory_cost_basis"] = "fifo_v1_for_new_receipts_unknown_opening_preserved"
	meta["payment_status"] = "not_recorded"
	return meta
}
func validPurchaseStatus(status types.PurchaseStatus) bool {
	return status == types.PurchaseDraft || status == types.PurchaseOrdered || status == types.PurchaseReceived || status == types.PurchaseCanceled
}
func (s *Service) ListPurchaseOrders(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "status", "product_id", "sku_id", "page", "page_size", "sort", "order"); err != nil {
		return types.Response{}, err
	}
	filter := types.PurchaseFilter{Status: types.PurchaseStatus(q.Query("status"))}
	if filter.Status != "" && !validPurchaseStatus(filter.Status) {
		return types.Response{}, bad("采购状态无效")
	}
	for key, target := range map[string]*uint{"product_id": &filter.ProductID, "sku_id": &filter.SKUID} {
		if q.Query(key) != "" {
			value, err := queryInt(q, key, 0, 1, 1<<62)
			if err != nil {
				return types.Response{}, err
			}
			*target = uint(value)
		}
	}
	opt, err := options(q, map[string]string{"id": "id", "created_at": "created_at", "total_cost": "total_cost"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	rows, page, err := s.repo.WithContext(ctx).ListPurchaseOrders(shop, filter, opt)
	meta := purchaseMeta()
	meta["items_included"] = false
	return types.Response{Data: rows, Pagination: &page, Meta: meta}, err
}
func (s *Service) GetPurchaseOrder(ctx context.Context, shop, id uint) (types.Response, error) {
	var order types.PurchaseOrder
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		var e error
		order, e = tx.GetPurchaseOrder(shop, id, false)
		return e
	})
	return types.Response{Data: order, Meta: purchaseMeta()}, err
}

func (s *Service) CreatePurchaseOrder(ctx context.Context, shop uint, in types.PurchaseInput, m types.Mutation) (types.MutationResult, error) {
	in.Supplier = strings.TrimSpace(in.Supplier)
	in.Note = strings.TrimSpace(in.Note)
	if in.Supplier == "" || utf8.RuneCountInString(in.Supplier) > 200 || utf8.RuneCountInString(in.Note) > 1000 || len(in.Items) == 0 || len(in.Items) > 100 {
		return types.MutationResult{}, bad("供应商必填且最多200字，备注最多1000字，采购明细为1至100项")
	}
	var expected *time.Time
	if in.ExpectedAt != nil {
		value, err := parseTime(*in.ExpectedAt)
		if err != nil {
			return types.MutationResult{}, err
		}
		expected = &value
	}
	type key struct{ product, sku uint }
	lines := map[key]types.PurchaseLineInput{}
	productIDs := map[uint]bool{}
	for _, line := range in.Items {
		if line.ProductID == 0 || line.Quantity < 1 || line.Quantity > 100000000 || line.UnitCost == nil || *line.UnitCost < 0 || *line.UnitCost > maxPurchaseCost || (line.SKUID != nil && *line.SKUID == 0) {
			return types.MutationResult{}, bad("商品、规格、采购数量或进价无效；进价必填，为非负整数分")
		}
		k := key{product: line.ProductID}
		if line.SKUID != nil {
			k.sku = *line.SKUID
		}
		if old, exists := lines[k]; exists {
			if *old.UnitCost != *line.UnitCost {
				return types.MutationResult{}, bad("同一规格的重复采购行必须使用相同进价")
			}
			line.Quantity += old.Quantity
			if line.Quantity > 100000000 {
				return types.MutationResult{}, bad("单个规格采购数量过大")
			}
		}
		lines[k] = line
		productIDs[line.ProductID] = true
	}
	ids := []uint{}
	for id := range productIDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	keys := []key{}
	for k := range lines {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].product != keys[j].product {
			return keys[i].product < keys[j].product
		}
		return keys[i].sku < keys[j].sku
	})
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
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
		order := types.PurchaseOrder{ShopID: shop, Supplier: in.Supplier, Note: in.Note, Status: types.PurchaseDraft, ExpectedAt: expected, Items: []types.PurchaseItem{}}
		for _, k := range keys {
			line, p := lines[k], byID[k.product]
			if p.HasVariants != (k.sku != 0) {
				return nil, bad("多规格采购必须指定本款sku_id，未分规格商品不能指定sku_id")
			}
			item := types.PurchaseItem{ProductID: p.ID, ProductTitle: p.Title, Quantity: line.Quantity, UnitCost: *line.UnitCost}
			if k.sku != 0 {
				sku, err := tx.GetSKU(shop, p.ID, k.sku, false)
				if err != nil {
					return nil, err
				}
				id := sku.ID
				item.SKUID = &id
				item.Color = sku.Color
				item.Size = sku.Size
			}
			item.LineCost, err = amount(item.UnitCost, item.Quantity)
			if err != nil {
				return nil, err
			}
			order.TotalCost, err = addAmount(order.TotalCost, item.LineCost)
			if err != nil {
				return nil, err
			}
			if order.TotalCost > maxPurchaseCost {
				return nil, bad("采购单总金额不能超过1000000000000分")
			}
			order.TotalQuantity += int64(item.Quantity)
			order.Items = append(order.Items, item)
		}
		order.ItemCount = len(order.Items)
		if err := tx.CreatePurchaseOrder(&order); err != nil {
			return nil, err
		}
		for i := range order.Items {
			order.Items[i].PurchaseOrderID = order.ID
			if err := tx.CreatePurchaseItem(&order.Items[i]); err != nil {
				return nil, err
			}
		}
		return &order, nil
	})
}

func (s *Service) PatchPurchaseOrder(ctx context.Context, shop, id uint, in types.PurchasePatch, m types.Mutation) (types.MutationResult, error) {
	if in.Status != types.PurchaseOrdered && in.Status != types.PurchaseCanceled {
		return types.MutationResult{}, bad("这里只能登记ordered或canceled；到货通过入库接口登记")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		order, err := tx.GetPurchaseOrder(shop, id, true)
		if err != nil {
			return nil, err
		}
		if order.Status == in.Status {
			return &order, nil
		}
		allowed := (order.Status == types.PurchaseDraft && in.Status == types.PurchaseOrdered) || ((order.Status == types.PurchaseDraft || order.Status == types.PurchaseOrdered) && in.Status == types.PurchaseCanceled)
		if !allowed {
			return nil, conflict("INVALID_PURCHASE_TRANSITION", "采购单状态不允许这样流转")
		}
		values := map[string]any{"status": in.Status}
		if in.Status == types.PurchaseOrdered {
			now := time.Now()
			values["ordered_at"] = &now
		}
		if err = tx.UpdatePurchaseOrder(&order, values); err != nil {
			return nil, err
		}
		result, err := tx.GetPurchaseOrder(shop, id, false)
		return &result, err
	})
}

func (s *Service) ReceivePurchase(ctx context.Context, shop, id uint, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		order, err := tx.GetPurchaseOrder(shop, id, true)
		if err != nil {
			return nil, err
		}
		if order.Status == types.PurchaseReceived {
			return nil, conflict("PURCHASE_ALREADY_RECEIVED", "此采购单已整单入库，不能重复入库")
		}
		if order.Status != types.PurchaseOrdered {
			return nil, conflict("PURCHASE_NOT_ORDERED", "只有已登记下单、待到货的采购单可以入库")
		}
		ids := []uint{}
		seen := map[uint]bool{}
		for _, item := range order.Items {
			if !seen[item.ProductID] {
				ids = append(ids, item.ProductID)
				seen[item.ProductID] = true
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		products, err := tx.LockProducts(shop, ids)
		if err != nil {
			return nil, err
		}
		if len(products) != len(ids) {
			return nil, missing()
		}
		now := time.Now()
		receipt := types.PurchaseReceipt{ShopID: shop, PurchaseOrderID: order.ID, TotalCost: order.TotalCost, TotalQuantity: order.TotalQuantity, ReceivedAt: now}
		if err = tx.CreatePurchaseReceipt(&receipt); err != nil {
			return nil, err
		}
		for _, item := range order.Items {
			if _, err = adjustStockSKUWithCost(tx, shop, item.ProductID, item.SKUID, item.Quantity, "purchase_delivery", "purchase_receipt", receipt.ID, "采购到货入库", false, stockCostInput{UnitCost: &item.UnitCost, PurchaseItemID: &item.ID, PurchaseOrderID: &order.ID}); err != nil {
				return nil, err
			}
		}
		if err = tx.UpdatePurchaseOrder(&order, map[string]any{"status": types.PurchaseReceived, "received_at": &now}); err != nil {
			return nil, err
		}
		return &receipt, nil
	})
}

func (s *Service) GetPurchaseReceipt(ctx context.Context, shop, order, id uint) (types.Response, error) {
	receipt, err := s.repo.WithContext(ctx).GetPurchaseReceipt(shop, order, id)
	return types.Response{Data: receipt, Meta: purchaseMeta()}, err
}
