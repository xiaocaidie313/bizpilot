package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"sort"
)

func periodSnapshot(tx *repo.Repository, shop uint, r types.TimeRange) (types.Map, error) {
	orders, err := tx.CompletedOrders(shop, r, false, 0)
	if err != nil {
		return nil, err
	}
	summary, err := summarize(orders)
	if err != nil {
		return nil, err
	}
	refunds, err := tx.CompletedRefundTotal(shop, r)
	if err != nil {
		return nil, err
	}
	return types.Map{"sales_amount": summary.SalesAmount, "net_sales_amount": summary.SalesAmount - refunds, "refund_amount": refunds, "order_count": summary.OrderCount, "customer_count": summary.CustomerCount, "average_order_value": summary.AverageOrderValue, "sales_cost": nil, "gross_profit": nil, "gross_margin": nil}, nil
}
func (s *Service) ProfitAnalysis(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "start_at", "end_at", "timezone"); err != nil {
		return types.Response{}, err
	}
	r, err := rangeQuery(q, true)
	if err != nil {
		return types.Response{}, err
	}
	var data types.Map
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error { var e error; data, e = periodSnapshot(tx, shop, r); return e })
	meta := analyticsMeta(r)
	meta["refund_basis"] = "成交时间落在窗口的订单截至查询时的有效退款"
	meta["missing_fields"] = []string{"历史销售成本快照", "库存计价", "费用与税费"}
	meta["profit_status"] = "unknown_missing_cost"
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
	meta["cost_basis"] = "unknown"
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
	for _, entry := range []struct{ name, label, description string }{{"get_sales_trend", "销售趋势", "按日/周/月读取本店成交趋势，金额分；不是需求预测。"}, {"compare_periods", "经营区间对比", "比较两个等长窗口成交额、净销售额、订单数；默认等长上期，零基数不编增长率。"}, {"get_profit_analysis", "净销售与利润数据缺口", "读取成交额、对应成交订单集合的退款及净销售额；缺销售成本/库存计价，销售成本、实际毛利和毛利率返回null。"}, {"get_return_analysis", "退款口径与原因", "按成交订单集合计算截至查询时退款订单率，部分退款订单计一次；退款原因是店主登记，不能当因果，缺明细数量不提供件数退货率。"}} {
		item := entry
		tools = append(tools, inventory.Tool{Name: item.name, Label: item.label, Description: item.description + "时间为带时区RFC3339[start_at,end_at)，默认最近7天，Asia/Shanghai。", Parameters: toolSchema(`{"start_at":{"type":"string"},"end_at":{"type":"string"},"group_by":{"type":"string","enum":["day","week","month"]},"previous_start_at":{"type":"string"},"previous_end_at":{"type":"string"}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Start         string `json:"start_at"`
				End           string `json:"end_at"`
				Group         string `json:"group_by"`
				PreviousStart string `json:"previous_start_at"`
				PreviousEnd   string `json:"previous_end_at"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if item.name != "get_sales_trend" && in.Group != "" {
				return toolInputError(bad("此工具不支持group_by"))
			}
			if item.name != "compare_periods" && (in.PreviousStart != "" || in.PreviousEnd != "") {
				return toolInputError(bad("此工具不支持比较窗口"))
			}
			q := types.Query{}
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
