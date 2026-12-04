package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"
)

const businessRuleVersion = "product-signals-v1"

func metricDefinitions() []types.MetricDefinition {
	return []types.MetricDefinition{
		{Key: "current_units", Label: "本期成交件数", Unit: "件", Formula: "本期已成交订单明细数量之和", MissingPolicy: "无成交为0"},
		{Key: "previous_units", Label: "上期成交件数", Unit: "件", Formula: "等长上期成交件数", MissingPolicy: "无成交为0"},
		{Key: "current_revenue", Label: "本期成交额", Unit: "分", Formula: "数量×成交单价快照之和", MissingPolicy: "无成交为0；未扣退款"},
		{Key: "previous_revenue", Label: "上期成交额", Unit: "分", Formula: "等长上期成交额", MissingPolicy: "无成交为0"},
		{Key: "units_growth", Label: "销量增长率", Unit: "比率", Formula: "(本期件数-上期件数)/上期件数", MissingPolicy: "上期0返回null，低于5件不触发增长信号"},
		{Key: "daily_units", Label: "近期日均成交件数", Unit: "件/天", Formula: "本期成交件数/窗口天数", MissingPolicy: "无成交为0，不代表真实需求"},
		{Key: "stock", Label: "当前现货", Unit: "件", Formula: "商品库存；多规格为各已建档SKU之和", MissingPolicy: "当前时点，与历史时间窗口独立"},
		{Key: "registered_skus", Label: "已建档规格数", Unit: "个", Formula: "本款已建档SKU数", MissingPolicy: "未分规格商品为0，不代表无应售规格"},
		{Key: "zero_stock_skus", Label: "已建档零库存规格数", Unit: "个", Formula: "已建档SKU中stock=0数量", MissingPolicy: "未建档尺码未知"},
		{Key: "stock_cover_days", Label: "按近期销量折算可售天数", Unit: "天", Formula: "当前现货/近期日均成交件数", MissingPolicy: "日均为0返回null；不是断货日期预测"},
		{Key: "inventory_cost", Label: "库存成本", Unit: "分", Formula: "专用inventory-cost接口按FIFO批次计算", MissingPolicy: "本指标列表不附成本，请查成本接口；未知现货不回填"},
		{Key: "sales_gross_profit", Label: "销售毛利", Unit: "分", Formula: "净销售额-销售成本", MissingPolicy: "本指标列表不附毛利，请查analytics/profit；缺成本或收入归属时null"},
		{Key: "growth_signal", Label: "增长信号", Unit: "规则", Formula: "上期≥5件、本期≥5件、销量增长率≥50%", MissingPolicy: "低基数不判增长；规则版本随响应返回"},
		{Key: "slow_sales_signal", Label: "近期少销库存信号", Unit: "规则", Formula: "本期销量≤2且当前库存≥20件", MissingPolicy: "不是已知库龄或积压价值"},
	}
}
func (s *Service) MetricDefinitions(ctx context.Context) (types.Response, error) {
	return types.Response{Data: metricDefinitions(), Meta: types.Map{"rule_version": businessRuleVersion, "timezone": "Asia/Shanghai"}}, nil
}
func metricWindow(days int, end time.Time) types.MetricWindow {
	start := end.Add(-time.Duration(days) * 24 * time.Hour)
	return types.MetricWindow{Days: days, Start: start, End: end, PreviousStart: start.Add(-time.Duration(days) * 24 * time.Hour)}
}
func productMetrics(tx *repo.Repository, shop uint, w types.MetricWindow) ([]types.ProductMetrics, error) {
	products, err := tx.ProductsAll(shop)
	if err != nil {
		return nil, err
	}
	orders, err := tx.CompletedOrders(shop, types.TimeRange{Start: w.PreviousStart, End: w.End}, true, 0)
	if err != nil {
		return nil, err
	}
	rows := make([]types.ProductMetrics, 0, len(products))
	index := map[uint]int{}
	for _, p := range products {
		row := types.ProductMetrics{ProductID: p.ID, Title: p.Title, Stock: p.Stock, Price: p.Price, SKUTracking: p.HasVariants, Signals: []string{}}
		if p.HasVariants {
			skus, err := tx.ListSKUs(shop, p.ID)
			if err != nil {
				return nil, err
			}
			row.RegisteredSKUs = len(skus)
			for _, sku := range skus {
				if sku.Stock == 0 {
					row.ZeroStockSKUs++
				}
			}
		}
		index[p.ID] = len(rows)
		rows = append(rows, row)
	}
	for _, order := range orders {
		for _, item := range order.Items {
			i, ok := index[item.ProductID]
			if !ok {
				continue
			}
			revenue, err := amount(item.UnitPrice, item.Quantity)
			if err != nil {
				return nil, err
			}
			if !order.CompletedAt.Before(w.Start) {
				rows[i].CurrentUnits += int64(item.Quantity)
				rows[i].CurrentRevenue, err = addAmount(rows[i].CurrentRevenue, revenue)
			} else {
				rows[i].PreviousUnits += int64(item.Quantity)
				rows[i].PreviousRevenue, err = addAmount(rows[i].PreviousRevenue, revenue)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	for i := range rows {
		r := &rows[i]
		r.DailyUnits = float64(r.CurrentUnits) / float64(w.Days)
		if r.PreviousUnits > 0 {
			growth := float64(r.CurrentUnits-r.PreviousUnits) / float64(r.PreviousUnits)
			r.UnitsGrowth = &growth
			if r.PreviousUnits < 5 {
				r.GrowthReason = "low_baseline"
			}
		} else {
			r.GrowthReason = "no_baseline"
		}
		if r.DailyUnits > 0 {
			cover := float64(r.Stock) / r.DailyUnits
			r.StockCoverDays = &cover
		}
		if r.Stock == 0 {
			r.Signals = append(r.Signals, "out_of_stock")
		} else if r.ZeroStockSKUs > 0 {
			r.Signals = append(r.Signals, "partial_sku_out_of_stock")
		}
		if r.PreviousUnits >= 5 && r.CurrentUnits >= 5 && r.UnitsGrowth != nil && *r.UnitsGrowth >= 0.5 {
			r.Signals = append(r.Signals, "sales_growth")
		}
		if r.CurrentUnits <= 2 && r.Stock >= 20 {
			r.Signals = append(r.Signals, "slow_sales")
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ProductID < rows[j].ProductID })
	return rows, nil
}
func (s *Service) ProductMetrics(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "window_days", "product_id", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	days, err := queryInt(q, "window_days", 7, 1, 30)
	if err != nil {
		return types.Response{}, err
	}
	page, err := pagination(q)
	if err != nil {
		return types.Response{}, err
	}
	var id uint
	if q.Query("product_id") != "" {
		n, err := queryInt(q, "product_id", 0, 1, 1<<62)
		if err != nil {
			return types.Response{}, err
		}
		id = uint(n)
	}
	w := metricWindow(int(days), time.Now())
	var rows []types.ProductMetrics
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error { var e error; rows, e = productMetrics(tx, shop, w); return e })
	if err != nil {
		return types.Response{}, err
	}
	selected := []types.ProductMetrics{}
	for _, row := range rows {
		if id == 0 || row.ProductID == id {
			selected = append(selected, row)
		}
	}
	if id != 0 && len(selected) == 0 {
		return types.Response{}, missing()
	}
	page.Total = int64(len(selected))
	start := (page.Page - 1) * page.Size
	end := start + page.Size
	if start > page.Total {
		start = page.Total
	}
	if end > page.Total {
		end = page.Total
	}
	return types.Response{Data: selected[start:end], Pagination: &page, Meta: types.Map{"window_days": days, "start_at": w.Start, "end_at": w.End, "previous_start_at": w.PreviousStart, "timezone": "Asia/Shanghai", "rule_version": businessRuleVersion, "money_unit": "cent", "currency": "CNY", "stock_basis": "current_on_hand", "revenue_basis": "completed_order_snapshots_before_refunds", "cover_basis": "historical_sales_equivalent_not_forecast", "cost_basis": "unknown"}}, nil
}
func (s *Service) metricTools(shop uint) []inventory.Tool {
	return []inventory.Tool{{Name: "get_product_metrics", Label: "商品经营指标", Description: "读取本店商品等长窗口成交件数、成交额、增长率、当前现货、已建档零库存规格及规则信号。默认7天，最长30天；上期0增长率null，低基数不触发增长。可售天数仅按近期成交速度折算，不是断货预测；本工具不附成本，库存成本与毛利需另查专用成本接口。", Parameters: toolSchema(`{"product_id":{"type":"integer","minimum":1},"window_days":{"type":"integer","minimum":1,"maximum":30}}`, "product_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ProductID uint `json:"product_id"`
			Days      *int `json:"window_days"`
		}
		if err := decodeToolInput(raw, &in); err != nil {
			return toolInputError(err)
		}
		if in.ProductID == 0 {
			return toolInputError(bad("product_id必填"))
		}
		q := types.Query{"product_id": {strconv.FormatUint(uint64(in.ProductID), 10)}}
		if in.Days != nil {
			q["window_days"] = []string{strconv.Itoa(*in.Days)}
		}
		return toolResult(s.ProductMetrics(ctx, shop, q))
	}}}
}
