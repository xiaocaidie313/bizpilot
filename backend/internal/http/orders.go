package http

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"sort"
	"strings"
	"time"
)

var statuses = map[types.OrderStatus]bool{types.Pending: true, types.WaitingPayment: true, types.Processing: true, types.Shipped: true, types.Delivered: true, types.Completed: true, types.Canceled: true, types.Failed: true, types.Returned: true, types.RefundOnly: true, types.WaitingReturn: true, types.Refunded: true}

type orderLine struct {
	ProductID uint `json:"product_id"`
	Quantity  int  `json:"quantity"`
}
type orderInput struct {
	CustomerID uint              `json:"customer_id"`
	Items      []orderLine       `json:"items"`
	Status     types.OrderStatus `json:"status"`
}

// 库存变更----加锁后检查余量 流水和实际库存一起提交
func adjustStock(tx *gorm.DB, shop, product uint, delta int, reason, source string, sourceID uint, note string, deleted bool) (*types.InventoryAdjustment, error) {
	q := tx
	if deleted {
		q = q.Unscoped()
	}
	var p types.Product
	if e := q.Clauses(clause.Locking{Strength: "UPDATE"}).Where("shop_id = ?", shop).First(&p, product).Error; e != nil {
		return nil, e
	}
	after := int64(p.Stock) + int64(delta)
	if after < 0 {
		return nil, conflict("INSUFFICIENT_STOCK", "库存不足")
	}
	if after > 1000000000 {
		return nil, bad("库存超出有效范围")
	}
	// 查询与更新分别从事务创建语句----避免复用查询子句
	update := tx.Model(&types.Product{})
	if deleted {
		update = update.Unscoped()
	}
	if e := update.Where("id = ? AND shop_id = ?", p.ID, shop).Update("stock", int(after)).Error; e != nil {
		return nil, e
	}
	v := types.InventoryAdjustment{ShopID: shop, ProductID: product, QuantityDelta: delta, StockAfter: int(after), Reason: reason, Source: source, SourceID: sourceID, Note: note}
	return &v, tx.Create(&v).Error
}

func placeOrder(tx *gorm.DB, shop uint, in orderInput) (*types.Order, error) {
	if in.CustomerID == 0 || len(in.Items) == 0 || len(in.Items) > 100 {
		return nil, bad("customer_id 和 1 到 100 条 items 必填")
	}
	var customer types.Customer
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("shop_id = ?", shop).First(&customer, in.CustomerID).Error; e != nil {
		return nil, e
	}
	if in.Status == "" {
		in.Status = types.Pending
	}
	if in.Status != types.Pending && in.Status != types.WaitingPayment && in.Status != types.Processing && in.Status != types.Completed {
		return nil, bad("初始状态只支持 pending、waiting_payment、processing 或 completed")
	}
	quantities := map[uint]int{}
	for _, line := range in.Items {
		if line.ProductID == 0 || line.Quantity < 1 || line.Quantity > 100000000 {
			return nil, bad("商品和数量无效")
		}
		quantities[line.ProductID] += line.Quantity
		if quantities[line.ProductID] > 100000000 {
			return nil, bad("单个商品数量过大")
		}
	}
	ids := []uint{}
	for id := range quantities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var products []types.Product
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("shop_id = ? AND id IN ?", shop, ids).Order("id").Find(&products).Error; e != nil {
		return nil, e
	}
	if len(products) != len(ids) {
		return nil, missing()
	}
	o := types.Order{ShopID: shop, CustomerID: customer.ID, Status: in.Status, Source: "manual", Items: []types.OrderItem{}}
	if in.Status == types.Completed {
		now := time.Now()
		o.CompletedAt = &now
	}
	for _, p := range products {
		qty := quantities[p.ID]
		if p.Stock < qty {
			return nil, conflict("INSUFFICIENT_STOCK", "库存不足")
		}
		lineTotal, e := amount(p.Price, qty)
		if e != nil {
			return nil, e
		}
		o.TotalPrice, e = addAmount(o.TotalPrice, lineTotal)
		if e != nil {
			return nil, e
		}
		o.Items = append(o.Items, types.OrderItem{ProductID: p.ID, ProductTitle: p.Title, Quantity: qty, UnitPrice: p.Price})
	}
	if e := tx.Omit("Items").Create(&o).Error; e != nil {
		return nil, e
	}
	for i := range o.Items {
		o.Items[i].OrderID = o.ID
		if e := tx.Create(&o.Items[i]).Error; e != nil {
			return nil, e
		}
		if _, e := adjustStock(tx, shop, o.Items[i].ProductID, -o.Items[i].Quantity, "sale", "order", o.ID, "", false); e != nil {
			return nil, e
		}
	}
	return &o, nil
}
func (a *API) createOrder(c *gin.Context) {
	var in orderInput
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) { return placeOrder(tx, shopID(c), in) })
}
func orderQuery(c *gin.Context, db *gorm.DB, shop uint) (*gorm.DB, error) {
	q := db.Model(&types.Order{}).Where("shop_id = ?", shop)
	r, e := rangeQuery(c, false)
	if e != nil {
		return nil, e
	}
	q = timeFilter(q, "created_at", r)
	if v := c.Query("status"); v != "" {
		if !statuses[types.OrderStatus(v)] {
			return nil, bad("status 无效")
		}
		q = q.Where("status = ?", v)
	}
	for _, key := range []string{"customer_id", "product_id"} {
		if c.Query(key) != "" {
			id, e := queryInt(c, key, 0, 1, 1<<62)
			if e != nil {
				return nil, e
			}
			if key == "customer_id" {
				q = q.Where("customer_id = ?", id)
			} else {
				q = q.Where("id IN (SELECT order_id FROM order_items WHERE product_id = ?)", id)
			}
		}
	}
	return q, nil
}

var orderSort = map[string]string{"id": "id", "created_at": "created_at", "completed_at": "completed_at", "total_price": "total_price"}

func (a *API) listOrders(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "status", "customer_id", "product_id", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q, e := orderQuery(c, a.db.WithContext(c.Request.Context()), shopID(c))
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Order{}
	if e = list(c, q.Preload("Items"), &rows, orderSort, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) customerOrders(c *gin.Context) {
	customer, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	if e = checkQuery(c, "start_at", "end_at", "status", "product_id", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q, e := orderQuery(c, a.db.WithContext(c.Request.Context()), shopID(c))
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Order{}
	if e = list(c, q.Where("customer_id = ?", customer.ID).Preload("Items"), &rows, orderSort, "id"); e != nil {
		fail(c, e)
	}
}
func loadOrder(tx *gorm.DB, shop, id uint, lock bool) (types.Order, error) {
	q := tx
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var o types.Order
	e := q.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("product_id asc") }).Where("shop_id = ?", shop).First(&o, id).Error
	return o, e
}
func (a *API) getOrder(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	o, e := loadOrder(a.db.WithContext(c.Request.Context()), shopID(c), id, false)
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, o)
}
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
func (a *API) patchOrder(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in struct {
		Status types.OrderStatus `json:"status"`
	}
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if !statuses[in.Status] {
		fail(c, bad("status 无效"))
		return
	}
	a.mutate(c, 200, func(tx *gorm.DB) (any, error) {
		o, e := loadOrder(tx, shopID(c), id, true)
		if e != nil {
			return nil, e
		}
		if !canTransition(o.Status, in.Status) {
			return nil, conflict("INVALID_ORDER_TRANSITION", "订单状态不允许这样流转")
		}
		if o.Status == in.Status {
			return &o, nil
		}
		if in.Status == types.Canceled || in.Status == types.Failed {
			for _, item := range o.Items {
				if _, e = adjustStock(tx, o.ShopID, item.ProductID, item.Quantity, "cancel", "cancellation", o.ID, "", true); e != nil {
					return nil, e
				}
			}
		}
		updates := map[string]any{"status": in.Status}
		if in.Status == types.Completed {
			now := time.Now()
			updates["completed_at"] = &now
		}
		if e = tx.Model(&o).Updates(updates).Error; e != nil {
			return nil, e
		}
		// 返回实际落库的时间精度----重复完成请求保持一致
		saved, e := loadOrder(tx, o.ShopID, o.ID, false)
		return &saved, e
	})
}

func (a *API) createAdjustment(c *gin.Context) {
	var in struct {
		ProductID uint   `json:"product_id"`
		Delta     int    `json:"quantity_delta"`
		Reason    string `json:"reason"`
		Note      string `json:"note"`
	}
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if in.ProductID == 0 || in.Delta == 0 || in.Delta < -100000000 || in.Delta > 100000000 || (in.Reason != "restock" && in.Reason != "stocktake" && in.Reason != "damage") {
		fail(c, bad("商品、数量或 reason 无效，reason 支持 restock、stocktake、damage"))
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) {
		return adjustStock(tx, shopID(c), in.ProductID, in.Delta, in.Reason, "manual", 0, in.Note, false)
	})
}
func adjustmentQuery(c *gin.Context, db *gorm.DB, shop uint) (*gorm.DB, error) {
	q := db.Model(&types.InventoryAdjustment{}).Where("shop_id = ?", shop)
	r, e := rangeQuery(c, false)
	if e != nil {
		return nil, e
	}
	q = timeFilter(q, "created_at", r)
	if c.Query("product_id") != "" {
		id, e := queryInt(c, "product_id", 0, 1, 1<<62)
		if e != nil {
			return nil, e
		}
		q = q.Where("product_id = ?", id)
	}
	for _, key := range []string{"reason", "source"} {
		if c.Query(key) != "" {
			q = q.Where(key+" = ?", c.Query(key))
		}
	}
	return q, nil
}
func (a *API) listAdjustments(c *gin.Context) {
	if e := checkQuery(c, "product_id", "start_at", "end_at", "reason", "source", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q, e := adjustmentQuery(c, a.db.WithContext(c.Request.Context()), shopID(c))
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.InventoryAdjustment{}
	if e = list(c, q, &rows, map[string]string{"id": "id", "created_at": "created_at"}, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) getAdjustment(c *gin.Context) {
	id, e := paramID(c, "adjustment_id")
	if e != nil {
		fail(c, e)
		return
	}
	var v types.InventoryAdjustment
	if e = a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)).First(&v, id).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, v)
}

func (a *API) createRefund(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in struct {
		Amount  int64  `json:"amount"`
		Reason  string `json:"reason"`
		Restock bool   `json:"restock"`
	}
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if in.Amount <= 0 || strings.TrimSpace(in.Reason) == "" {
		fail(c, bad("正数 amount 和 reason 必填"))
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) {
		o, e := loadOrder(tx, shopID(c), id, true)
		if e != nil {
			return nil, e
		}
		if o.CompletedAt == nil {
			return nil, conflict("ORDER_NOT_COMPLETED", "只允许登记已成交订单的退款")
		}
		var refunded int64
		if e = tx.Model(&types.Refund{}).Where("order_id = ? AND status = ?", o.ID, "completed").Select("COALESCE(SUM(amount),0)").Scan(&refunded).Error; e != nil {
			return nil, e
		}
		if in.Amount > o.TotalPrice-refunded {
			return nil, conflict("REFUND_EXCEEDS_TOTAL", "退款金额超过剩余可退金额")
		}
		if in.Restock && (refunded+in.Amount != o.TotalPrice || o.Source == "import") {
			return nil, conflict("INVALID_RESTOCK", "只支持普通订单全额退款时整单回补库存，历史导入请单独盘点")
		}
		v := types.Refund{ShopID: o.ShopID, OrderID: o.ID, Amount: in.Amount, Status: "completed", Reason: in.Reason, Restock: in.Restock, RefundedAt: time.Now()}
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if in.Restock {
			for _, item := range o.Items {
				if _, e = adjustStock(tx, o.ShopID, item.ProductID, item.Quantity, "refund", "refund", v.ID, "", true); e != nil {
					return nil, e
				}
			}
		}
		if refunded+in.Amount == o.TotalPrice {
			status := types.RefundOnly
			if in.Restock {
				status = types.Refunded
			}
			if e = tx.Model(&o).Update("status", status).Error; e != nil {
				return nil, e
			}
		}
		return &v, nil
	})
}
func (a *API) listRefunds(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	if _, e = loadOrder(a.db.WithContext(c.Request.Context()), shopID(c), id, false); e != nil {
		fail(c, e)
		return
	}
	if e = checkQuery(c, "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	rows := []types.Refund{}
	if e = list(c, a.db.WithContext(c.Request.Context()).Model(&types.Refund{}).Where("shop_id = ? AND order_id = ?", shopID(c), id), &rows, map[string]string{"id": "id", "refunded_at": "refunded_at", "amount": "amount"}, "id"); e != nil {
		fail(c, e)
	}
}
