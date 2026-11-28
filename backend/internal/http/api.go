package http

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type API struct{ db *gorm.DB }
type apiError struct {
	Status        int
	Code, Message string
}

func (e *apiError) Error() string         { return e.Message }
func bad(message string) error            { return &apiError{400, "INVALID_ARGUMENT", message} }
func conflict(code, message string) error { return &apiError{409, code, message} }
func missing() error                      { return &apiError{404, "NOT_FOUND", "当前店铺范围内资源不存在"} }
func fail(c *gin.Context, err error) {
	var e *apiError
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = missing()
	}
	var pg *pgconn.PgError
	var my *mysqldriver.MySQLError
	if (errors.As(err, &pg) && pg.Code == "23505") || (errors.As(err, &my) && my.Number == 1062) {
		err = conflict("DUPLICATE_RESOURCE", "资源已存在")
	}
	if !errors.As(err, &e) {
		_ = c.Error(err)
		e = &apiError{500, "INTERNAL_ERROR", "服务处理失败"}
	}
	c.AbortWithStatusJSON(e.Status, gin.H{"error": gin.H{"code": e.Code, "message": e.Message, "request_id": c.GetString("request_id")}})
}
func metadata() gin.H             { return gin.H{"currency": "CNY", "money_unit": "cent"} }
func ok(c *gin.Context, data any) { c.JSON(200, gin.H{"data": data, "meta": metadata()}) }
func bind(c *gin.Context, v any) error {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return bad("请求体过大或读取失败")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(v); err != nil {
		return bad("JSON 字段格式错误或包含未支持字段")
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return bad("请求体只能包含一个 JSON 对象")
	}
	var canonical any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	_ = d.Decode(&canonical)
	normalized, _ := json.Marshal(canonical)
	sum := sha256.Sum256(normalized)
	c.Set("request_hash", hex.EncodeToString(sum[:]))
	return nil
}
func paramID(c *gin.Context, name string) (uint, error) {
	n, err := strconv.ParseUint(c.Param(name), 10, 63)
	if err != nil || n == 0 {
		return 0, bad(name + " 必须是正整数")
	}
	return uint(n), nil
}
func shopID(c *gin.Context) uint { return c.GetUint("shop_id") }
func queryInt(c *gin.Context, key string, fallback, min, max int64) (int64, error) {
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
func checkQuery(c *gin.Context, keys ...string) error {
	allowed := map[string]bool{}
	for _, key := range keys {
		allowed[key] = true
	}
	for key, values := range c.Request.URL.Query() {
		if !allowed[key] || len(values) != 1 {
			return bad("不支持或重复的查询参数: " + key)
		}
	}
	return nil
}

type page struct {
	Page  int64 `json:"page"`
	Size  int64 `json:"page_size"`
	Total int64 `json:"total"`
}

func pagination(c *gin.Context) (page, error) {
	p, e := queryInt(c, "page", 1, 1, 1000000)
	if e != nil {
		return page{}, e
	}
	s, e := queryInt(c, "page_size", 20, 1, 100)
	return page{Page: p, Size: s}, e
}
func sorting(c *gin.Context, fields map[string]string, fallback string) (string, error) {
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
func list(c *gin.Context, q *gorm.DB, out any, sortFields map[string]string, fallback string) error {
	p, e := pagination(c)
	if e != nil {
		return e
	}
	order, e := sorting(c, sortFields, fallback)
	if e != nil {
		return e
	}
	if e = q.Count(&p.Total).Error; e != nil {
		return e
	}
	if e = q.Order(order).Order("id asc").Limit(int(p.Size)).Offset(int((p.Page - 1) * p.Size)).Find(out).Error; e != nil {
		return e
	}
	c.JSON(200, gin.H{"data": out, "pagination": p, "meta": metadata()})
	return nil
}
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
func (a *API) mutate(c *gin.Context, status int, fn func(*gorm.DB) (any, error)) {
	key := c.GetHeader("Idempotency-Key")
	if len(key) > 128 {
		fail(c, bad("Idempotency-Key 最长 128 字节"))
		return
	}
	var payload []byte
	var location string
	err := a.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var record types.IdempotencyRecord
		if key != "" {
			record = types.IdempotencyRecord{Scope: c.Request.Method + ":" + c.Request.URL.Path, Key: key, RequestHash: c.GetString("request_hash")}
			created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&record)
			if created.Error != nil {
				return created.Error
			}
			if created.RowsAffected == 0 {
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("scope = ? AND key = ?", record.Scope, key).First(&record).Error; e != nil {
					return e
				}
				if record.RequestHash != c.GetString("request_hash") {
					return conflict("IDEMPOTENCY_CONFLICT", "同一幂等键不能用于不同请求")
				}
				payload, location, status = record.Response, record.Location, record.Status
				return nil
			}
		}
		data, e := fn(tx)
		if e != nil {
			return e
		}
		payload, e = json.Marshal(gin.H{"data": data, "meta": metadata()})
		if e != nil {
			return e
		}
		if status == 201 || status == 202 {
			encoded, _ := json.Marshal(data)
			var resource struct {
				ID uint `json:"id"`
			}
			_ = json.Unmarshal(encoded, &resource)
			location = strings.TrimSuffix(c.Request.URL.Path, "/") + "/" + strconv.FormatUint(uint64(resource.ID), 10)
		}
		if key != "" {
			return tx.Model(&record).Updates(map[string]any{"status": status, "response": payload, "location": location}).Error
		}
		return nil
	})
	if err != nil {
		fail(c, err)
		return
	}
	if location != "" {
		c.Header("Location", location)
	}
	c.Data(status, "application/json; charset=utf-8", payload)
}

// 店铺权限----本阶段固定测试身份 不接受请求伪造账号 ID
func (a *API) shopScope(c *gin.Context) {
	id, e := paramID(c, "shop_id")
	if e != nil {
		fail(c, e)
		return
	}
	var count int64
	e = a.db.WithContext(c.Request.Context()).Model(&types.Shop{}).Joins("JOIN owner_shops ON owner_shops.shop_id = shops.id JOIN owners ON owners.id = owner_shops.owner_id").Where("shops.id = ? AND owners.username = ?", id, types.TestOwnerUsername).Count(&count).Error
	if e != nil {
		fail(c, e)
		return
	}
	if count == 0 {
		fail(c, missing())
		return
	}
	c.Set("shop_id", id)
	c.Next()
}
func requestContext(c *gin.Context) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		fail(c, e)
		return
	}
	id := hex.EncodeToString(b[:])
	c.Set("request_id", id)
	c.Header("X-Request-ID", id)
	c.Header("X-BizPilot-Mode", "fixed-test-identity")
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
	c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
	c.Header("Access-Control-Expose-Headers", "Location, X-Request-ID, X-BizPilot-Mode")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 6<<20)
	if c.Request.Method == "OPTIONS" {
		c.AbortWithStatus(204)
		return
	}
	c.Next()
}

type timeRange struct {
	Start, End time.Time
	Zone       string
	Location   *time.Location
}

func parseTime(value string) (time.Time, error) {
	t, e := time.Parse(time.RFC3339Nano, value)
	if e != nil {
		return t, bad("时间必须是带时区的 ISO 8601")
	}
	return t, nil
}
func rangeQuery(c *gin.Context, defaults bool) (timeRange, error) {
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
func timeFilter(q *gorm.DB, column string, r timeRange) *gorm.DB {
	if !r.Start.IsZero() {
		q = q.Where(column+" >= ?", r.Start)
	}
	if !r.End.IsZero() {
		q = q.Where(column+" < ?", r.End)
	}
	return q
}
func analyticsMeta(r timeRange) gin.H {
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
