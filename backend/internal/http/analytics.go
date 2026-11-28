package http

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"sort"
	"time"
)

func completedQuery(db *gorm.DB, shop uint, r timeRange) *gorm.DB {
	return timeFilter(db.Model(&types.Order{}).Where("shop_id = ? AND completed_at IS NOT NULL", shop), "completed_at", r)
}
func completedOrders(db *gorm.DB, shop uint, r timeRange, items bool) ([]types.Order, error) {
	q := completedQuery(db, shop, r)
	if items {
		q = q.Preload("Items")
	}
	rows := []types.Order{}
	e := q.Order("completed_at asc").Order("id asc").Find(&rows).Error
	return rows, e
}

type salesSummary struct {
	SalesAmount       int64  `json:"sales_amount"`
	OrderCount        int64  `json:"order_count"`
	CustomerCount     int64  `json:"customer_count"`
	AverageOrderValue *int64 `json:"average_order_value"`
	HasData           bool   `json:"has_data"`
}

func summarize(rows []types.Order) (salesSummary, error) {
	s := salesSummary{}
	customers := map[uint]bool{}
	for _, o := range rows {
		var e error
		s.SalesAmount, e = addAmount(s.SalesAmount, o.TotalPrice)
		if e != nil {
			return s, e
		}
		s.OrderCount++
		customers[o.CustomerID] = true
	}
	s.CustomerCount = int64(len(customers))
	s.HasData = s.OrderCount > 0
	if s.HasData {
		v := s.SalesAmount / s.OrderCount
		if (s.SalesAmount%s.OrderCount)*2 >= s.OrderCount {
			v++
		}
		s.AverageOrderValue = &v
	}
	return s, nil
}
func growth(current, previous int64) gin.H {
	if previous == 0 {
		return gin.H{"growth_rate": nil, "reason": "previous_period_zero"}
	}
	return gin.H{"growth_rate": (float64(current) - float64(previous)) / float64(previous) * 100, "unit": "percent", "reason": nil}
}
func (a *API) overview(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "compare"); e != nil {
		fail(c, e)
		return
	}
	compare := c.DefaultQuery("compare", "previous_period")
	if compare != "previous_period" && compare != "none" {
		fail(c, bad("compare 支持 previous_period 或 none"))
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	db := a.db.WithContext(c.Request.Context())
	rows, e := completedOrders(db, shopID(c), r, false)
	if e != nil {
		fail(c, e)
		return
	}
	s, e := summarize(rows)
	if e != nil {
		fail(c, e)
		return
	}
	var refunds int64
	if e = db.Model(&types.Refund{}).Where("shop_id = ? AND status = ? AND order_id IN (?)", shopID(c), "completed", completedQuery(db, shopID(c), r).Select("id")).Select("COALESCE(SUM(amount),0)").Scan(&refunds).Error; e != nil {
		fail(c, e)
		return
	}
	data := gin.H{"current": s, "refund_amount": refunds, "net_sales_amount": s.SalesAmount - refunds}
	if compare == "previous_period" {
		prev := r
		prev.End = r.Start
		prev.Start = r.Start.Add(-r.End.Sub(r.Start))
		old, e := completedOrders(db, shopID(c), prev, false)
		if e != nil {
			fail(c, e)
			return
		}
		p, e := summarize(old)
		if e != nil {
			fail(c, e)
			return
		}
		data["previous"] = p
		data["previous_range"] = gin.H{"start_at": prev.Start, "end_at": prev.End}
		comparison := gin.H{"sales_amount": growth(s.SalesAmount, p.SalesAmount), "order_count": growth(s.OrderCount, p.OrderCount), "customer_count": growth(s.CustomerCount, p.CustomerCount)}
		if s.AverageOrderValue == nil || p.AverageOrderValue == nil {
			comparison["average_order_value"] = gin.H{"growth_rate": nil, "reason": "no_orders_in_current_or_previous_period"}
		} else {
			comparison["average_order_value"] = growth(*s.AverageOrderValue, *p.AverageOrderValue)
		}
		data["comparison"] = comparison
	}
	meta := analyticsMeta(r)
	meta["average_order_value_basis"] = "成交额/成交订单数，四舍五入到分"
	meta["refund_basis"] = "当前成交订单集合截至生成时间的已登记有效退款，非退款发生日期口径"
	c.JSON(200, gin.H{"data": data, "meta": meta})
}

func bucket(t time.Time, group string, loc *time.Location) time.Time {
	t = t.In(loc)
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	switch group {
	case "week":
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	case "month":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	}
	return day
}
func nextBucket(t time.Time, group string) time.Time {
	switch group {
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 1)
}
func (a *API) salesTrend(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "group_by"); e != nil {
		fail(c, e)
		return
	}
	group := c.DefaultQuery("group_by", "day")
	if group != "day" && group != "week" && group != "month" {
		fail(c, bad("group_by 支持 day、week、month"))
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := completedOrders(a.db.WithContext(c.Request.Context()), shopID(c), r, false)
	if e != nil {
		fail(c, e)
		return
	}
	groups := map[string][]types.Order{}
	for _, o := range rows {
		k := bucket(*o.CompletedAt, group, r.Location).Format(time.RFC3339)
		groups[k] = append(groups[k], o)
	}
	data := []gin.H{}
	for t := bucket(r.Start, group, r.Location); t.Before(r.End); t = nextBucket(t, group) {
		s, e := summarize(groups[t.Format(time.RFC3339)])
		if e != nil {
			fail(c, e)
			return
		}
		end := nextBucket(t, group)
		start := t
		if start.Before(r.Start) {
			start = r.Start
		}
		if end.After(r.End) {
			end = r.End
		}
		data = append(data, gin.H{"bucket_start": t, "start_at": start, "end_at": end, "sales_amount": s.SalesAmount, "order_count": s.OrderCount, "has_data": s.HasData})
	}
	m := analyticsMeta(r)
	m["group_by"] = group
	m["week_start"] = "Monday"
	c.JSON(200, gin.H{"data": data, "meta": m})
}

type productMetric struct {
	ProductID    uint   `json:"product_id"`
	ProductTitle string `json:"product_title"`
	Quantity     int64  `json:"quantity"`
	SalesAmount  int64  `json:"sales_amount"`
	OrderCount   int64  `json:"order_count"`
}

func productsMetrics(rows []types.Order) ([]productMetric, error) {
	m := map[uint]*productMetric{}
	for _, o := range rows {
		seen := map[uint]bool{}
		for _, item := range o.Items {
			v := m[item.ProductID]
			if v == nil {
				v = &productMetric{ProductID: item.ProductID}
				m[item.ProductID] = v
			}
			v.ProductTitle = item.ProductTitle
			v.Quantity += int64(item.Quantity)
			price, e := amount(item.UnitPrice, item.Quantity)
			if e != nil {
				return nil, e
			}
			v.SalesAmount, e = addAmount(v.SalesAmount, price)
			if e != nil {
				return nil, e
			}
			if !seen[item.ProductID] {
				v.OrderCount++
				seen[item.ProductID] = true
			}
		}
	}
	out := []productMetric{}
	for _, v := range m {
		out = append(out, *v)
	}
	return out, nil
}
func rankProducts(c *gin.Context, rows []productMetric) ([]productMetric, error) {
	field := c.DefaultQuery("sort", "quantity")
	if field != "quantity" && field != "sales_amount" {
		return nil, bad("sort 支持 quantity 或 sales_amount")
	}
	direction := c.DefaultQuery("order", "desc")
	if direction != "asc" && direction != "desc" {
		return nil, bad("order 支持 asc 或 desc")
	}
	limit, e := queryInt(c, "limit", 10, 1, 100)
	if e != nil {
		return nil, e
	}
	sort.Slice(rows, func(i, j int) bool {
		x, y := rows[i].Quantity, rows[j].Quantity
		if field == "sales_amount" {
			x, y = rows[i].SalesAmount, rows[j].SalesAmount
		}
		if x == y {
			return rows[i].ProductID < rows[j].ProductID
		}
		if direction == "asc" {
			return x < y
		}
		return x > y
	})
	if int64(len(rows)) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
func (a *API) productRankings(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := completedOrders(a.db.WithContext(c.Request.Context()), shopID(c), r, true)
	if e != nil {
		fail(c, e)
		return
	}
	data, e := productsMetrics(rows)
	if e == nil {
		data, e = rankProducts(c, data)
	}
	if e != nil {
		fail(c, e)
		return
	}
	c.JSON(200, gin.H{"data": data, "meta": analyticsMeta(r)})
}
func (a *API) purchaseSummary(c *gin.Context) {
	customer, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	if e = checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, false)
	if e != nil {
		fail(c, e)
		return
	}
	var rows []types.Order
	e = completedQuery(a.db.WithContext(c.Request.Context()), shopID(c), r).Where("customer_id = ?", customer.ID).Order("completed_at").Find(&rows).Error
	if e != nil {
		fail(c, e)
		return
	}
	s, e := summarize(rows)
	if e != nil {
		fail(c, e)
		return
	}
	var last *time.Time
	if len(rows) > 0 {
		last = rows[len(rows)-1].CompletedAt
	}
	c.JSON(200, gin.H{"data": gin.H{"customer_id": customer.ID, "sales_amount": s.SalesAmount, "order_count": s.OrderCount, "last_purchase_at": last, "has_data": s.HasData}, "meta": analyticsMeta(r)})
}
func (a *API) productPreferences(c *gin.Context) {
	customer, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	if e = checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, false)
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Order{}
	if e = completedQuery(a.db.WithContext(c.Request.Context()), shopID(c), r).Where("customer_id = ?", customer.ID).Preload("Items").Order("completed_at").Find(&rows).Error; e != nil {
		fail(c, e)
		return
	}
	data, e := productsMetrics(rows)
	if e == nil {
		data, e = rankProducts(c, data)
	}
	if e != nil {
		fail(c, e)
		return
	}
	c.JSON(200, gin.H{"data": gin.H{"customer_id": customer.ID, "shop_id": shopID(c), "records": data}, "meta": analyticsMeta(r)})
}

func (a *API) customerSummary(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	all, e := completedOrders(a.db.WithContext(c.Request.Context()), shopID(c), timeRange{End: r.End}, false)
	if e != nil {
		fail(c, e)
		return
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
	c.JSON(200, gin.H{"data": gin.H{"new_customer_count": fresh, "returning_customer_count": old, "repeat_customer_count": repeat, "customer_count": len(counts), "repeat_purchase_rate": rate, "has_data": len(counts) > 0}, "meta": m})
}

type customerMetric struct {
	CustomerID  uint   `json:"customer_id"`
	Name        string `json:"name"`
	SalesAmount int64  `json:"sales_amount"`
	OrderCount  int64  `json:"order_count"`
}

func (a *API) customerRankings(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone", "sort", "order", "limit"); e != nil {
		fail(c, e)
		return
	}
	field := c.DefaultQuery("sort", "sales_amount")
	direction := c.DefaultQuery("order", "desc")
	if (field != "sales_amount" && field != "order_count") || (direction != "asc" && direction != "desc") {
		fail(c, bad("sort 支持 sales_amount、order_count；order 支持 asc、desc"))
		return
	}
	limit, e := queryInt(c, "limit", 10, 1, 100)
	if e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := completedOrders(a.db.WithContext(c.Request.Context()), shopID(c), r, false)
	if e != nil {
		fail(c, e)
		return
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
			fail(c, e)
			return
		}
		v.OrderCount++
	}
	customers := []types.Customer{}
	if e = a.db.WithContext(c.Request.Context()).Unscoped().Where("shop_id = ?", shopID(c)).Find(&customers).Error; e != nil {
		fail(c, e)
		return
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
	c.JSON(200, gin.H{"data": data, "meta": analyticsMeta(r)})
}
func (a *API) inventorySummary(c *gin.Context) {
	if e := checkQuery(c, "stock_lte"); e != nil {
		fail(c, e)
		return
	}
	threshold, e := queryInt(c, "stock_lte", 10, 0, 1000000000)
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Product{}
	if e = a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)).Find(&rows).Error; e != nil {
		fail(c, e)
		return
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
	c.JSON(200, gin.H{"data": gin.H{"product_count": len(rows), "stock_quantity": total, "out_of_stock_count": out, "low_stock_count": low, "stock_lte": threshold, "has_data": len(rows) > 0}, "meta": gin.H{"generated_at": time.Now(), "low_stock_basis": "0 < stock <= stock_lte，缺货单独计数"}})
}
