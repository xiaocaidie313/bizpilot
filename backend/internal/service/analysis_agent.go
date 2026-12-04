package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"sort"
	"strconv"
)

func periodSnapshot(tx *repo.Repository, shop uint, r types.TimeRange) (types.Map, error) {
	p, err := profitSnapshot(tx, shop, r, 0, nil)
	if err != nil {
		return nil, err
	}
	return types.Map{"sales_amount": p.SalesAmount, "net_sales_amount": *p.NetSalesAmount, "refund_amount": *p.RefundAmount, "order_count": p.OrderCount, "customer_count": p.CustomerCount, "average_order_value": p.AverageOrderValue, "sales_cost": p.SalesCost, "gross_profit": p.GrossProfit, "gross_margin": p.GrossMargin, "known_sales_cost": p.KnownSalesCost, "unknown_cost_units": p.UnknownCostUnits}, nil
}
func (s *Service) ProfitAnalysis(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "start_at", "end_at", "timezone", "product_id", "sku_id"); err != nil {
		return types.Response{}, err
	}
	r, err := rangeQuery(q, true)
	if err != nil {
		return types.Response{}, err
	}
	var product uint
	if q.Query("product_id") != "" {
		id, e := queryInt(q, "product_id", 0, 1, 1<<62)
		if e != nil {
			return types.Response{}, e
		}
		product = uint(id)
	}
	sku, err := costSKUQuery(q)
	if err != nil {
		return types.Response{}, err
	}
	if sku != nil && product == 0 {
		return types.Response{}, bad("sku_id必须同时指定product_id")
	}
	var data types.ProfitSummary
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		if product != 0 {
			if _, e := tx.GetProduct(shop, product, false, true); e != nil {
				return e
			}
		}
		if sku != nil {
			if _, e := tx.GetSKU(shop, product, *sku, false); e != nil {
				return e
			}
		}
		var e error
		data, e = profitSnapshot(tx, shop, r, product, sku)
		return e
	})
	meta := analyticsMeta(r)
	meta["refund_basis"] = "成交时间落在窗口的订单截至查询时的有效退款"
	meta["missing_fields"] = data.MissingFields
	meta["profit_status"] = data.Status
	meta["cost_basis"] = costMethod
	meta["revenue_basis"] = "完整归属订单使用实付额；混合订单商品只按明细金额，未分配优惠/退款时净额与毛利未知"
	meta["cost_reversal"] = "仅整单全额退款且回补库存时冲回成本；退款不回补保留成本"
	meta["limitations"] = []string{"登记采购进价，不证明实际付款", "毛利未扣经营费用和税费，不等于净利润", "未知成本不使用最新进价补齐"}
	return types.Response{Data: data, Meta: meta}, err
}
func (s *Service) PeriodComparison(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "start_at", "end_at", "timezone", "previous_start_at", "previous_end_at"); err != nil {
		return types.Response{}, err
	}
	rangeParams := types.Query{}
	for _, k := range []string{"start_at", "end_at", "timezone"} {
		if q.Query(k) != "" {
			rangeParams[k] = []string{q.Query(k)}
		}
	}
	r, err := rangeQuery(rangeParams, true)
	if err != nil {
		return types.Response{}, err
	}
	prior := r
	prior.End = r.Start
	prior.Start = r.Start.Add(-r.End.Sub(r.Start))
	if (q.Query("previous_start_at") == "") != (q.Query("previous_end_at") == "") {
		return types.Response{}, bad("比较窗口起止时间必须同时填写")
	}
	if q.Query("previous_start_at") != "" || q.Query("previous_end_at") != "" {
		prior, err = rangeQuery(types.Query{"start_at": {q.Query("previous_start_at")}, "end_at": {q.Query("previous_end_at")}, "timezone": {r.Zone}}, true)
		if err != nil {
			return types.Response{}, err
		}
		if prior.End.Sub(prior.Start) != r.End.Sub(r.Start) {
			return types.Response{}, bad("比较窗口需要等长")
		}
	}
	var current, previous types.Map
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		var e error
		current, e = periodSnapshot(tx, shop, r)
		if e != nil {
			return e
		}
		previous, e = periodSnapshot(tx, shop, prior)
		return e
	})
	if err != nil {
		return types.Response{}, err
	}
	comparison := types.Map{}
	for _, key := range []string{"sales_amount", "net_sales_amount", "refund_amount", "order_count"} {
		comparison[key] = growth(current[key].(int64), previous[key].(int64))
	}
	meta := analyticsMeta(r)
	meta["refund_basis"] = "各成交订单集合截至查询时的有效退款"
	meta["cost_basis"] = costMethod
	return types.Response{Data: types.Map{"current": current, "previous": previous, "comparison": comparison, "previous_range": types.Map{"start_at": prior.Start, "end_at": prior.End}}, Meta: meta}, nil
}
func (s *Service) ReturnAnalysis(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "start_at", "end_at", "timezone"); err != nil {
		return types.Response{}, err
	}
	r, err := rangeQuery(q, true)
	if err != nil {
		return types.Response{}, err
	}
	var result types.Map
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		orders, e := tx.CompletedOrders(shop, r, false, 0)
		if e != nil {
			return e
		}
		refunds, e := tx.CohortRefunds(shop, r)
		if e != nil {
			return e
		}
		seen := map[uint]bool{}
		reasons := map[string]int{}
		total := int64(0)
		for _, v := range refunds {
			seen[v.OrderID] = true
			reasons[v.Reason]++
			total, e = addAmount(total, v.Amount)
			if e != nil {
				return e
			}
		}
		reasonRows := []types.Map{}
		keys := []string{}
		for k := range reasons {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if reasons[keys[i]] == reasons[keys[j]] {
				return keys[i] < keys[j]
			}
			return reasons[keys[i]] > reasons[keys[j]]
		})
		for i, k := range keys {
			if i >= 20 {
				break
			}
			reasonRows = append(reasonRows, types.Map{"reason": k, "refund_records": reasons[k]})
		}
		var rate *float64
		if len(orders) > 0 {
			v := float64(len(seen)) / float64(len(orders))
			rate = &v
		}
		result = types.Map{"completed_orders": len(orders), "refunded_orders": len(seen), "refund_records": len(refunds), "refund_amount": total, "order_refund_rate": rate, "item_return_rate": nil, "reasons": reasonRows}
		return nil
	})
	meta := analyticsMeta(r)
	meta["refund_basis"] = "窗口成交订单集合截至查询时已登记有效退款；部分退款也计1个退款订单"
	meta["item_return_rate_reason"] = "没有逐明细退货数量，件数退货率未知"
	meta["causality"] = "reason_is_owner_recorded_not_proven_cause"
	return types.Response{Data: result, Meta: meta}, err
}
func (s *Service) analysisTools(shop uint) []inventory.Tool {
	tools := []inventory.Tool{}
	for _, entry := range []struct{ name, label, description string }{{"get_sales_trend", "销售趋势", "按日/周/月读取本店成交趋势，金额分；不是需求预测。"}, {"compare_periods", "经营区间对比", "比较两个等长窗口成交额、净销售额、订单数；默认等长上期，零基数不编增长率。"}, {"get_profit_analysis", "销售成本与毛利", "读取成交订单的净收入、FIFO销售成本快照、已知成本覆盖和毛利，可选product_id/sku_id。任一成本未知时总成本/毛利为null。混合订单未分摊退款/优惠时商品净收入与毛利未知。金额退款不回补则保留成本，整单回补冲回成本。毛利不是净利润，不能用最新采购价回填历史。"}, {"get_return_analysis", "退款口径与原因", "按成交订单集合计算截至查询时退款订单率，部分退款订单计一次；退款原因是店主登记，不能当因果，缺明细数量不提供件数退货率。"}} {
		item := entry
		parameters := `{"start_at":{"type":"string"},"end_at":{"type":"string"},"group_by":{"type":"string","enum":["day","week","month"]},"previous_start_at":{"type":"string"},"previous_end_at":{"type":"string"}}`
		if item.name == "get_profit_analysis" {
			parameters = `{"start_at":{"type":"string"},"end_at":{"type":"string"},"product_id":{"type":"integer","minimum":1},"sku_id":{"type":"integer","minimum":1}}`
		}
		tools = append(tools, inventory.Tool{Name: item.name, Label: item.label, Description: item.description + "时间为带时区RFC3339[start_at,end_at)，默认最近7天，Asia/Shanghai。", Parameters: toolSchema(parameters), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Start         string `json:"start_at"`
				End           string `json:"end_at"`
				Group         string `json:"group_by"`
				PreviousStart string `json:"previous_start_at"`
				PreviousEnd   string `json:"previous_end_at"`
				ProductID     *uint  `json:"product_id"`
				SKUID         *uint  `json:"sku_id"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if item.name != "get_sales_trend" && in.Group != "" {
				return toolInputError(bad("此工具不支持group_by"))
			}
			if in.ProductID != nil || in.SKUID != nil {
				if item.name != "get_profit_analysis" {
					return toolInputError(bad("此工具不支持商品/规格筛选"))
				}
				if in.ProductID == nil || *in.ProductID == 0 || in.SKUID != nil && *in.SKUID == 0 {
					return toolInputError(bad("商品/规格编号无效"))
				}
			}
			if item.name != "compare_periods" && (in.PreviousStart != "" || in.PreviousEnd != "") {
				return toolInputError(bad("此工具不支持比较窗口"))
			}
			q := types.Query{}
			if in.ProductID != nil {
				q["product_id"] = []string{strconv.FormatUint(uint64(*in.ProductID), 10)}
			}
			if in.SKUID != nil {
				q["sku_id"] = []string{strconv.FormatUint(uint64(*in.SKUID), 10)}
			}
			if in.Start != "" {
				q["start_at"] = []string{in.Start}
			}
			if in.End != "" {
				q["end_at"] = []string{in.End}
			}
			switch item.name {
			case "get_sales_trend":
				if in.Group != "" {
					q["group_by"] = []string{in.Group}
				}
				return toolResult(s.SalesTrend(ctx, shop, q))
			case "compare_periods":
				if in.PreviousStart != "" {
					q["previous_start_at"] = []string{in.PreviousStart}
				}
				if in.PreviousEnd != "" {
					q["previous_end_at"] = []string{in.PreviousEnd}
				}
				return toolResult(s.PeriodComparison(ctx, shop, q))
			case "get_return_analysis":
				return toolResult(s.ReturnAnalysis(ctx, shop, q))
			default:
				return toolResult(s.ProfitAnalysis(ctx, shop, q))
			}
		}})
	}
	return tools
}
