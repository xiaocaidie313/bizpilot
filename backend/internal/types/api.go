package types

import (
	"encoding/json"
	"net/url"
	"time"
)

// Query 是普通查询参数，供 HTTP 请求和后台导出复用，不依赖 Web 框架。
type Query url.Values

func (q Query) Query(key string) string { return url.Values(q).Get(key) }
func (q Query) DefaultQuery(key, fallback string) string {
	if values, ok := q[key]; ok && len(values) > 0 {
		return values[0]
	}
	return fallback
}

type Map map[string]any
type Response struct {
	Data       any         `json:"data"`
	Meta       Map         `json:"meta,omitempty"`
	Pagination *Pagination `json:"pagination,omitempty"`
}
type Pagination struct {
	Page  int64 `json:"page"`
	Size  int64 `json:"page_size"`
	Total int64 `json:"total"`
}
type ListOptions struct {
	Page, Size  int64
	Sort, Order string
}
type TimeRange struct {
	Start, End time.Time
	Zone       string
	Location   *time.Location
}
type ProductFilter struct {
	Keyword                      string
	MinPrice, MaxPrice, StockLTE *int64
}
type CustomerFilter struct{ Keyword, Phone string }
type OrderFilter struct {
	Range                 TimeRange
	Status                OrderStatus
	CustomerID, ProductID uint
}
type AdjustmentFilter struct {
	Range          TimeRange
	ProductID      uint
	Reason, Source string
}
type ReviewFilter struct {
	Range               TimeRange
	Rating              int
	CustomerID, OrderID uint
}
type TaskFilter struct{ Resource, Status string }

type BusinessError struct {
	Status        int
	Code, Message string
}

func (e *BusinessError) Error() string    { return e.Message }
func Invalid(message string) error        { return &BusinessError{400, "INVALID_ARGUMENT", message} }
func Conflict(code, message string) error { return &BusinessError{409, code, message} }
func Missing() error                      { return &BusinessError{404, "NOT_FOUND", "当前店铺范围内资源不存在"} }

// Mutation 保留写入意图与幂等范围，事务和幂等回放由 service 协调。
type Mutation struct {
	Key, Scope, RequestHash, Path string
	Status                        int
}
type MutationResult struct {
	Status   int
	Payload  []byte
	Location string
}
type ShopInput struct {
	Name        string   `json:"name"`
	Type        ShopType `json:"type"`
	Description string   `json:"description"`
}
type ShopPatch struct {
	Name        *string   `json:"name"`
	Type        *ShopType `json:"type"`
	Description *string   `json:"description"`
}
type ProductInput struct {
	HasVariants bool       `json:"has_variants"`
	SKUs        []SKUInput `json:"skus"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Price       *int64     `json:"price"`
	Stock       *int       `json:"stock"`
}
type ProductPatch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Price       *int64  `json:"price"`
}
type CustomerInput struct {
	Age            *int     `json:"age"`
	Gender         string   `json:"gender"`
	Identity       string   `json:"identity"`
	PreferenceTags []string `json:"preference_tags"`
	Name           string   `json:"name"`
	Email          *string  `json:"email"`
	Phone          *string  `json:"phone"`
	Address        string   `json:"address"`
}
type CustomerPatch map[string]json.RawMessage
type OrderLine struct {
	SKUID     *uint `json:"sku_id"`
	ProductID uint  `json:"product_id"`
	Quantity  int   `json:"quantity"`
}
type OrderInput struct {
	CustomerID uint        `json:"customer_id"`
	Items      []OrderLine `json:"items"`
	Status     OrderStatus `json:"status"`
}
type OrderPatch struct {
	Status OrderStatus `json:"status"`
}
type AdjustmentInput struct {
	SKUID     *uint  `json:"sku_id"`
	ProductID uint   `json:"product_id"`
	Delta     int    `json:"quantity_delta"`
	Reason    string `json:"reason"`
	Note      string `json:"note"`
}
type RefundInput struct {
	Amount  int64  `json:"amount"`
	Reason  string `json:"reason"`
	Restock bool   `json:"restock"`
}
type ReviewInput struct {
	Rating     int    `json:"rating"`
	Comment    string `json:"comment"`
	CustomerID uint   `json:"customer_id"`
}
type ReviewPatch struct {
	Rating  *int    `json:"rating"`
	Comment *string `json:"comment"`
}
type ExportInput struct {
	Resource string            `json:"resource"`
	Filters  map[string]string `json:"filters"`
}
type HistoricalLine struct {
	SKUID        *uint  `json:"sku_id,omitempty"`
	Color        string `json:"color,omitempty"`
	Size         string `json:"size,omitempty"`
	ProductID    uint   `json:"product_id"`
	ProductTitle string `json:"product_title"`
	Quantity     int    `json:"quantity"`
	UnitPrice    int64  `json:"unit_price"`
}
type SalesSummary struct {
	SalesAmount       int64  `json:"sales_amount"`
	OrderCount        int64  `json:"order_count"`
	CustomerCount     int64  `json:"customer_count"`
	AverageOrderValue *int64 `json:"average_order_value"`
	HasData           bool   `json:"has_data"`
}
