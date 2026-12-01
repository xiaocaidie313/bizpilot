package service

import (
	"bizpilot/internal/types"
	"context"
	"fmt"
	"time"
)

func (s *Service) InventorySignals(ctx context.Context, shop uint, query types.Query) (types.Response, error) {
	if err := checkQuery(query, "kind", "stock_lte", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	kind := types.InventorySignalKind(query.Query("kind"))
	if kind != "" && kind != types.OutOfStockSignal && kind != types.LowStockSignal {
		return types.Response{}, bad("kind 支持 out_of_stock 或 low_stock")
	}
	threshold, err := queryInt(query, "stock_lte", 10, 0, 1000000000)
	if err != nil {
		return types.Response{}, err
	}
	page, err := pagination(query)
	if err != nil {
		return types.Response{}, err
	}
	products, pagination, err := s.repo.WithContext(ctx).ListInventorySignalProducts(shop, kind, threshold, types.ListOptions{Page: page.Page, Size: page.Size, Sort: "stock", Order: "asc"})
	if err != nil {
		return types.Response{}, err
	}
	now := time.Now()
	signals := make([]types.InventorySignal, 0, len(products))
	for _, product := range products {
		signalKind, severity := types.LowStockSignal, "warning"
		if product.Stock == 0 {
			signalKind, severity = types.OutOfStockSignal, "critical"
		}
		signals = append(signals, types.InventorySignal{ID: fmt.Sprintf("inventory:%d:%s", product.ID, signalKind), Kind: signalKind, Severity: severity, ProductID: product.ID, ProductTitle: product.Title, Stock: product.Stock, Threshold: threshold, ObservedAt: now, RuleVersion: types.InventorySignalRuleVersion})
	}
	return types.Response{Data: signals, Pagination: &pagination, Meta: types.Map{
		"generated_at": now, "stock_lte": threshold, "rule_version": types.InventorySignalRuleVersion,
		"definition": "当前商品库存：缺货为 stock=0；低库存为 0<stock<=stock_lte。信号不是断货日期预测，刷新时重新计算。",
	}}, nil
}

func (s *Service) checkInventorySignalContext(ctx context.Context, shop uint, signal *types.InventorySignalContext) error {
	if signal == nil {
		return nil
	}
	if signal.ProductID == 0 || signal.Threshold == nil || *signal.Threshold < 0 || *signal.Threshold > 1000000000 {
		return bad("inventory_signal 要求正整数 product_id 和 0～1000000000 的 threshold")
	}
	if signal.Kind != types.OutOfStockSignal && signal.Kind != types.LowStockSignal {
		return bad("inventory_signal.kind 支持 out_of_stock 或 low_stock")
	}
	if s.repo == nil {
		return missing()
	}
	// Validate membership here, but let the Agent query current facts itself.
	// The signal seen on the page may have changed by the time Send is clicked.
	_, err := s.repo.WithContext(ctx).GetProduct(shop, signal.ProductID, false, false)
	return err
}
