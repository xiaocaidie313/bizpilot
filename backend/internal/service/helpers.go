package service

import (
	"bizpilot/internal/types"
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

type timeRange = types.TimeRange
type page = types.Pagination
type apiError = types.BusinessError
type salesSummary = types.SalesSummary
type productInput = types.ProductInput
type customerInput = types.CustomerInput
type orderInput = types.OrderInput
type historicalLine = types.HistoricalLine

func bad(message string) error            { return types.Invalid(message) }
func conflict(code, message string) error { return types.Conflict(code, message) }
func missing() error                      { return types.Missing() }
func metadata() types.Map                 { return types.Map{"currency": "CNY", "money_unit": "cent"} }

var statuses = map[types.OrderStatus]bool{types.Pending: true, types.WaitingPayment: true, types.Processing: true, types.Shipped: true, types.Delivered: true, types.Completed: true, types.Canceled: true, types.Failed: true, types.Returned: true, types.RefundOnly: true, types.WaitingReturn: true, types.Refunded: true}

type productMetric struct {
	ProductID    uint   `json:"product_id"`
	ProductTitle string `json:"product_title"`
	Quantity     int64  `json:"quantity"`
	SalesAmount  int64  `json:"sales_amount"`
	OrderCount   int64  `json:"order_count"`
}
type customerMetric struct {
	CustomerID  uint   `json:"customer_id"`
	Name        string `json:"name"`
	SalesAmount int64  `json:"sales_amount"`
	OrderCount  int64  `json:"order_count"`
}

var productSort = map[string]string{"id": "id", "title": "title", "price": "price", "stock": "stock", "created_at": "created_at"}
var customerSort = map[string]string{"id": "id", "name": "name", "created_at": "created_at"}
var orderSort = map[string]string{"id": "id", "created_at": "created_at", "completed_at": "completed_at", "total_price": "total_price"}
var reviewSort = map[string]string{"id": "id", "created_at": "created_at", "rating": "rating"}
var importColumns = map[string]map[string]bool{
	"products":  {"external_id": true, "title": true, "description": true, "price": true, "stock": true, "has_variants": true, "skus_json": true},
	"customers": {"external_id": true, "name": true, "email": true, "phone": true, "address": true},
	"orders":    {"external_id": true, "customer_id": true, "status": true, "completed_at": true, "items_json": true},
}

const maxTaskRows = 10000

func cleanOptional(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}

func amount(price int64, quantity int) (int64, error) {
	if price < 0 || quantity < 1 || quantity > 100000000 || price > math.MaxInt64/int64(quantity) {
		return 0, bad("价格或数量无效")
	}
	return price * int64(quantity), nil
}

func addAmount(a, b int64) (int64, error) {
	if b < 0 || a > math.MaxInt64-b {
		return 0, bad("金额超出有效范围")
	}
	return a + b, nil
}

// 写操作----业务变更和幂等结果放在同一个事务里

func queryInt(c types.Query, key string, fallback, min, max int64) (int64, error) {
	v := c.Query(key)
	if v == "" {
		return fallback, nil
	}
	n, e := strconv.ParseInt(v, 10, 64)
	if e != nil || n < min || n > max {
		return 0, bad(key + " 超出有效范围")
	}
	return n, nil
}

func checkQuery(c types.Query, keys ...string) error {
	allowed := map[string]bool{}
	for _, key := range keys {
		allowed[key] = true
	}
	for key, values := range c {
		if !allowed[key] || len(values) != 1 {
			return bad("不支持或重复的查询参数: " + key)
		}
	}
	return nil
}

func pagination(c types.Query) (page, error) {
	p, e := queryInt(c, "page", 1, 1, 1000000)
	if e != nil {
		return page{}, e
	}
	s, e := queryInt(c, "page_size", 20, 1, 100)
	return page{Page: p, Size: s}, e
}

func sorting(c types.Query, fields map[string]string, fallback string) (string, error) {
	field := c.DefaultQuery("sort", fallback)
	column, ok := fields[field]
	if !ok {
		return "", bad("不支持的排序字段")
	}
	direction := c.DefaultQuery("order", "desc")
	if direction != "asc" && direction != "desc" {
		return "", bad("order 只支持 asc 或 desc")
	}
	return column + " " + direction, nil
}

func parseTime(value string) (time.Time, error) {
	t, e := time.Parse(time.RFC3339Nano, value)
	if e != nil {
		return t, bad("时间必须是带时区的 ISO 8601")
	}
	return t, nil
}

func rangeQuery(c types.Query, defaults bool) (timeRange, error) {
	zone := c.DefaultQuery("timezone", "Asia/Shanghai")
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return timeRange{}, bad("timezone 无效")
	}
	r := timeRange{Zone: zone, Location: loc}
	if defaults {
		r.End = time.Now()
		n := r.End.In(loc)
		r.Start = time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -6)
	}
	if v := c.Query("start_at"); v != "" {
		r.Start, e = parseTime(v)
		if e != nil {
			return r, e
		}
	}
	if v := c.Query("end_at"); v != "" {
		r.End, e = parseTime(v)
		if e != nil {
			return r, e
		}
	}
	if !r.Start.IsZero() && !r.End.IsZero() && !r.Start.Before(r.End) {
		return r, bad("start_at 必须早于 end_at")
	}
	return r, nil
}

func analyticsMeta(r timeRange) types.Map {
	m := metadata()
	m["start_at"] = r.Start
	m["end_at"] = r.End
	if r.Start.IsZero() {
		m["start_at"] = nil
	}
	if r.End.IsZero() {
		m["end_at"] = nil
	}
	m["timezone"] = r.Zone
	m["generated_at"] = time.Now()
	m["time_semantics"] = "[start_at, end_at)"
	m["sales_basis"] = "按 completed_at 归属成交，含后续退款订单的原始成交额"
	m["product_sales_basis"] = "成交单价 × 数量，尚未分摊订单级优惠"
	return m
}

func formattedID(id uint) string { return fmt.Sprint(id) }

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

func growth(current, previous int64) types.Map {
	if previous == 0 {
		return types.Map{"growth_rate": nil, "reason": "previous_period_zero"}
	}
	return types.Map{"growth_rate": (float64(current) - float64(previous)) / float64(previous) * 100, "unit": "percent", "reason": nil}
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

func rankProducts(c types.Query, rows []productMetric) ([]productMetric, error) {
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

func rowInteger(values map[string]string, key string) (int64, error) {
	v, e := strconv.ParseInt(values[key], 10, 64)
	if e != nil || v < 0 {
		return 0, bad(key + " 必须是非负整数")
	}
	return v, nil
}

func parseCSV(resource string, payload []byte) ([]string, [][]string, error) {
	allowed, ok := importColumns[resource]
	if !ok {
		return nil, nil, bad("resource 支持 products、customers、orders")
	}
	if !utf8.Valid(payload) {
		return nil, nil, bad("CSV 必须使用 UTF-8 编码")
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(payload, []byte{239, 187, 191})))
	records, e := r.ReadAll()
	if e != nil || len(records) == 0 {
		return nil, nil, bad("CSV 格式错误或缺少表头")
	}
	if len(records)-1 > maxTaskRows {
		return nil, nil, bad("CSV 最多 10000 条数据")
	}
	seen := map[string]bool{}
	for _, column := range records[0] {
		if !allowed[column] || seen[column] {
			return nil, nil, bad("CSV 包含未知或重复表头: " + column)
		}
		seen[column] = true
	}
	if !seen["external_id"] {
		return nil, nil, bad("CSV 缺少 external_id 表头")
	}
	return records[0], records[1:], nil
}

func integer(n int64) string { return strconv.FormatInt(n, 10) }

func optional(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func timestamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}

// 导出----与列表共用筛选条件 在同一只读快照内生成 CSV

func canTransition(from, to types.OrderStatus) bool {
	if from == to {
		return true
	}
	switch from {
	case types.Pending, types.WaitingPayment:
		return to == types.Processing || to == types.WaitingPayment || to == types.Completed || to == types.Canceled || to == types.Failed
	case types.Processing:
		return to == types.Shipped || to == types.Delivered || to == types.Completed || to == types.Canceled || to == types.Failed
	case types.Shipped:
		return to == types.Delivered || to == types.Completed
	case types.Delivered:
		return to == types.Completed
	}
	return false
}
