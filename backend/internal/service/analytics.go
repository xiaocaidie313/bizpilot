package service

import (
	"bizpilot/internal/types"
	"context"
	"sort"
	"time"
	_ "time/tzdata"
)

func (svc *Service) Overview(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "compare"); e != nil {
		return types.Response{}, e
	}
	compare := c.DefaultQuery("compare", "previous_period")
	if compare != "previous_period" && compare != "none" {
		return types.Response{}, bad("compare 支持 previous_period 或 none")
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	db := svc.repo.WithContext(ctx)
	rows, e := db.CompletedOrders(shop, r, false, 0)
	if e != nil {
		return types.Response{}, e
	}
	s, e := summarize(rows)
	if e != nil {
		return types.Response{}, e
	}
	refunds, e := db.CompletedRefundTotal(shop, r)
	if e != nil {
		return types.Response{}, e
	}
	data := types.Map{"current": s, "refund_amount": refunds, "net_sales_amount": s.SalesAmount - refunds}
	if compare == "previous_period" {
		prev := r
		prev.End = r.Start
		prev.Start = r.Start.Add(-r.End.Sub(r.Start))
		old, e := db.CompletedOrders(shop, prev, false, 0)
		if e != nil {
			return types.Response{}, e
		}
		p, e := summarize(old)
		if e != nil {
			return types.Response{}, e
		}
		data["previous"] = p
		data["previous_range"] = types.Map{"start_at": prev.Start, "end_at": prev.End}
		comparison := types.Map{"sales_amount": growth(s.SalesAmount, p.SalesAmount), "order_count": growth(s.OrderCount, p.OrderCount), "customer_count": growth(s.CustomerCount, p.CustomerCount)}
		if s.AverageOrderValue == nil || p.AverageOrderValue == nil {
			comparison["average_order_value"] = types.Map{"growth_rate": nil, "reason": "no_orders_in_current_or_previous_period"}
		} else {
			comparison["average_order_value"] = growth(*s.AverageOrderValue, *p.AverageOrderValue)
		}
		data["comparison"] = comparison
	}
	meta := analyticsMeta(r)
	meta["average_order_value_basis"] = "成交额/成交订单数，四舍五入到分"
	meta["refund_basis"] = "当前成交订单集合截至生成时间的已登记有效退款，非退款发生日期口径"
	return types.Response{Data: data, Meta: meta}, nil
}

func (svc *Service) SalesTrend(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "group_by"); e != nil {
		return types.Response{}, e
	}
	group := c.DefaultQuery("group_by", "day")
	if group != "day" && group != "week" && group != "month" {
		return types.Response{}, bad("group_by 支持 day、week、month")
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).CompletedOrders(shop, r, false, 0)
	if e != nil {
		return types.Response{}, e
	}
	groups := map[string][]types.Order{}
	for _, o := range rows {
		k := bucket(*o.CompletedAt, group, r.Location).Format(time.RFC3339)
		groups[k] = append(groups[k], o)
	}
	data := []types.Map{}
	for t := bucket(r.Start, group, r.Location); t.Before(r.End); t = nextBucket(t, group) {
		s, e := summarize(groups[t.Format(time.RFC3339)])
		if e != nil {
			return types.Response{}, e
		}
		end := nextBucket(t, group)
		start := t
		if start.Before(r.Start) {
			start = r.Start
		}
		if end.After(r.End) {
			end = r.End
		}
		data = append(data, types.Map{"bucket_start": t, "start_at": start, "end_at": end, "sales_amount": s.SalesAmount, "order_count": s.OrderCount, "has_data": s.HasData})
	}
	m := analyticsMeta(r)
	m["group_by"] = group
	m["week_start"] = "Monday"
	return types.Response{Data: data, Meta: m}, nil
}

func (svc *Service) ProductRankings(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).CompletedOrders(shop, r, true, 0)
	if e != nil {
		return types.Response{}, e
	}
	data, e := productsMetrics(rows)
	if e == nil {
		data, e = rankProducts(c, data)
	}
	if e != nil {
		return types.Response{}, e
	}
	return types.Response{Data: data, Meta: analyticsMeta(r)}, nil
}

func (svc *Service) PurchaseSummary(ctx context.Context, shop uint, id uint, c types.Query) (types.Response, error) {
	customer, e := svc.repo.WithContext(ctx).GetCustomer(shop, id, false, false)
	if e != nil {
		return types.Response{}, e
	}
	if e = checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, false)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).CompletedOrders(shop, r, false, customer.ID)
	if e != nil {
		return types.Response{}, e
	}
	s, e := summarize(rows)
	if e != nil {
		return types.Response{}, e
	}
	var last *time.Time
	if len(rows) > 0 {
		last = rows[len(rows)-1].CompletedAt
	}
	return types.Response{Data: types.Map{"customer_id": customer.ID, "sales_amount": s.SalesAmount, "order_count": s.OrderCount, "last_purchase_at": last, "has_data": s.HasData}, Meta: analyticsMeta(r)}, nil
}

func (svc *Service) ProductPreferences(ctx context.Context, shop uint, id uint, c types.Query) (types.Response, error) {
	customer, e := svc.repo.WithContext(ctx).GetCustomer(shop, id, false, false)
	if e != nil {
		return types.Response{}, e
	}
	if e = checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, false)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).CompletedOrders(shop, r, true, customer.ID)
	if e != nil {
		return types.Response{}, e
	}
	data, e := productsMetrics(rows)
	if e == nil {
		data, e = rankProducts(c, data)
	}
	if e != nil {
		return types.Response{}, e
	}
	return types.Response{Data: types.Map{"customer_id": customer.ID, "shop_id": shop, "records": data}, Meta: analyticsMeta(r)}, nil
}

func (svc *Service) CustomerSummary(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	all, e := svc.repo.WithContext(ctx).CompletedOrders(shop, timeRange{End: r.End}, false, 0)
	if e != nil {
		return types.Response{}, e
	}
	first := map[uint]time.Time{}
	counts := map[uint]int{}
	for _, o := range all {
		if _, found := first[o.CustomerID]; !found {
			first[o.CustomerID] = *o.CompletedAt
		}
		if !o.CompletedAt.Before(r.Start) {
			counts[o.CustomerID]++
		}
	}
	fresh, old, repeat := 0, 0, 0
	for id, n := range counts {
		if first[id].Before(r.Start) {
			old++
		} else {
			fresh++
		}
		if n >= 2 {
			repeat++
		}
	}
	var rate *float64
	if len(counts) > 0 {
		v := float64(repeat) / float64(len(counts)) * 100
		rate = &v
	}
	m := analyticsMeta(r)
	m["new_customer_basis"] = "本店历史首次完成订单位于当前周期"
	m["repeat_rate_basis"] = "当前周期至少完成两单的客户数/当前周期成交客户数，百分比"
	return types.Response{Data: types.Map{"new_customer_count": fresh, "returning_customer_count": old, "repeat_customer_count": repeat, "customer_count": len(counts), "repeat_purchase_rate": rate, "has_data": len(counts) > 0}, Meta: m}, nil
}

func (svc *Service) CustomerRankings(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		return types.Response{}, e
	}
	field := c.DefaultQuery("sort", "sales_amount")
	direction := c.DefaultQuery("order", "desc")
	if (field != "sales_amount" && field != "order_count") || (direction != "asc" && direction != "desc") {
		return types.Response{}, bad("sort 支持 sales_amount、order_count；order 支持 asc、desc")
	}
	limit, e := queryInt(c, "limit", 10, 1, 100)
	if e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).CompletedOrders(shop, r, false, 0)
	if e != nil {
		return types.Response{}, e
	}
	metrics := map[uint]*customerMetric{}
	for _, o := range rows {
		v := metrics[o.CustomerID]
		if v == nil {
			v = &customerMetric{CustomerID: o.CustomerID}
			metrics[o.CustomerID] = v
		}
		v.SalesAmount, e = addAmount(v.SalesAmount, o.TotalPrice)
		if e != nil {
			return types.Response{}, e
		}
		v.OrderCount++
	}
	customers, e := svc.repo.WithContext(ctx).CustomersAll(shop, true)
	if e != nil {
		return types.Response{}, e
	}
	for _, v := range customers {
		if m := metrics[v.ID]; m != nil {
			m.Name = v.Name
		}
	}
	data := []customerMetric{}
	for _, v := range metrics {
		data = append(data, *v)
	}
	sort.Slice(data, func(i, j int) bool {
		x, y := data[i].SalesAmount, data[j].SalesAmount
		if field == "order_count" {
			x, y = data[i].OrderCount, data[j].OrderCount
		}
		if x == y {
			return data[i].CustomerID < data[j].CustomerID
		}
		if direction == "asc" {
			return x < y
		}
		return x > y
	})
	if int64(len(data)) > limit {
		data = data[:limit]
	}
	return types.Response{Data: data, Meta: analyticsMeta(r)}, nil
}

func (svc *Service) InventorySummary(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "stock_lte"); e != nil {
		return types.Response{}, e
	}
	threshold, e := queryInt(c, "stock_lte", 10, 0, 1000000000)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).ProductsAll(shop)
	if e != nil {
		return types.Response{}, e
	}
	total, out, low := int64(0), 0, 0
	for _, p := range rows {
		total += int64(p.Stock)
		if p.Stock == 0 {
			out++
		} else if int64(p.Stock) <= threshold {
			low++
		}
	}
	return types.Response{Data: types.Map{"product_count": len(rows), "stock_quantity": total, "out_of_stock_count": out, "low_stock_count": low, "stock_lte": threshold, "has_data": len(rows) > 0}, Meta: types.Map{"generated_at": time.Now(), "low_stock_basis": "0 < stock <= stock_lte，缺货单独计数"}}, nil
}

func (svc *Service) ReviewSummary(ctx context.Context, shop uint, c types.Query) (types.Response, error) {
	if e := checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		return types.Response{}, e
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		return types.Response{}, e
	}
	rows, e := svc.repo.WithContext(ctx).ReviewsAll(shop, r)
	if e != nil {
		return types.Response{}, e
	}
	distribution := map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0}
	sum, poor := 0, 0
	for _, v := range rows {
		distribution[v.Rating]++
		sum += v.Rating
		if v.Rating <= 2 {
			poor++
		}
	}
	var avg *float64
	if len(rows) > 0 {
		v := float64(sum) / float64(len(rows))
		avg = &v
	}
	m := analyticsMeta(r)
	m["review_time_basis"] = "评价创建时间"
	m["poor_rating_threshold"] = 2
	return types.Response{Data: types.Map{"review_count": len(rows), "average_rating": avg, "rating_distribution": distribution, "poor_review_count": poor, "has_data": len(rows) > 0}, Meta: m}, nil
}
