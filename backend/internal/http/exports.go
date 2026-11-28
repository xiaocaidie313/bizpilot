package http

import (
	"bizpilot/internal/types"
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func filterContext(filters map[string]string) *gin.Context {
	values := url.Values{}
	for key, value := range filters {
		values.Set(key, value)
	}
	return &gin.Context{Request: &http.Request{URL: &url.URL{RawQuery: values.Encode()}}}
}
func exportQuery(db *gorm.DB, shop uint, resource string, filters map[string]string) (*gorm.DB, error) {
	c := filterContext(filters)
	var q *gorm.DB
	var e error
	var fields map[string]string
	switch resource {
	case "products":
		e = checkQuery(c, "keyword", "min_price", "max_price", "stock_lte", "sort", "order")
		if e == nil {
			q, e = productQuery(c, db, shop)
		}
		fields = productSort
	case "customers":
		e = checkQuery(c, "keyword", "phone", "sort", "order")
		q = customerQuery(c, db, shop)
		fields = customerSort
	case "orders":
		e = checkQuery(c, "start_at", "end_at", "status", "customer_id", "product_id", "sort", "order")
		if e == nil {
			q, e = orderQuery(c, db, shop)
		}
		fields = orderSort
	case "inventory-adjustments":
		e = checkQuery(c, "product_id", "start_at", "end_at", "reason", "source", "sort", "order")
		if e == nil {
			q, e = adjustmentQuery(c, db, shop)
		}
		fields = map[string]string{"id": "id", "created_at": "created_at"}
	case "reviews":
		e = checkQuery(c, "rating", "customer_id", "order_id", "start_at", "end_at", "sort", "order")
		if e == nil {
			q, e = reviewQuery(c, db, shop)
		}
		fields = reviewSort
	default:
		return nil, bad("resource 支持 products、customers、orders、inventory-adjustments、reviews")
	}
	if e != nil {
		return nil, e
	}
	order, e := sorting(c, fields, "id")
	if e != nil {
		return nil, e
	}
	return q.Order(order).Order("id asc").Limit(maxTaskRows + 1), nil
}
func (a *API) createExport(c *gin.Context) {
	var in struct {
		Resource string            `json:"resource"`
		Filters  map[string]string `json:"filters"`
	}
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if _, e := exportQuery(a.db, shopID(c), in.Resource, in.Filters); e != nil {
		fail(c, e)
		return
	}
	filters, _ := json.Marshal(in.Filters)
	a.mutate(c, 202, func(tx *gorm.DB) (any, error) {
		task := types.DataTask{ShopID: shopID(c), Kind: "export", Resource: in.Resource, Filters: string(filters), Status: "queued"}
		return &task, tx.Create(&task).Error
	})
}
func (a *API) exportFile(c *gin.Context) {
	task, e := a.findTask(c, "export", "export_id")
	if e != nil {
		fail(c, e)
		return
	}
	if task.Status != "completed" {
		fail(c, conflict("EXPORT_NOT_READY", "导出文件尚未生成"))
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s-%d.csv", task.Resource, task.ID))
	c.Data(200, "text/csv; charset=utf-8", task.Result)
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
func processExport(ctx context.Context, db *gorm.DB, task *types.DataTask) error {
	filters := map[string]string{}
	if e := json.Unmarshal([]byte(task.Filters), &filters); e != nil {
		return e
	}
	var content bytes.Buffer
	writer := csv.NewWriter(&content)
	count := 0
	e := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, e := exportQuery(tx, task.ShopID, task.Resource, filters)
		if e != nil {
			return e
		}
		var header []string
		records := [][]string{}
		switch task.Resource {
		case "products":
			rows := []types.Product{}
			if e = q.Find(&rows).Error; e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "title", "description", "price", "stock"}
			for _, p := range rows {
				records = append(records, []string{"product-" + formattedID(p.ID), p.Title, p.Description, integer(p.Price), integer(int64(p.Stock))})
			}
		case "customers":
			rows := []types.Customer{}
			if e = q.Find(&rows).Error; e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "name", "email", "phone", "address"}
			for _, v := range rows {
				records = append(records, []string{"customer-" + formattedID(v.ID), v.Name, optional(v.Email), optional(v.Phone), v.Address})
			}
		case "orders":
			rows := []types.Order{}
			if e = q.Preload("Items").Find(&rows).Error; e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "customer_id", "status", "completed_at", "items_json"}
			for _, o := range rows {
				items := []historicalLine{}
				for _, item := range o.Items {
					items = append(items, historicalLine{ProductID: item.ProductID, ProductTitle: item.ProductTitle, Quantity: item.Quantity, UnitPrice: item.UnitPrice})
				}
				raw, _ := json.Marshal(items)
				records = append(records, []string{"order-" + formattedID(o.ID), formattedID(o.CustomerID), string(o.Status), timestamp(o.CompletedAt), string(raw)})
			}
		case "inventory-adjustments":
			rows := []types.InventoryAdjustment{}
			if e = q.Find(&rows).Error; e != nil {
				return e
			}
			count = len(rows)
			header = []string{"id", "product_id", "quantity_delta", "stock_after", "reason", "source", "source_id", "note", "created_at"}
			for _, v := range rows {
				records = append(records, []string{formattedID(v.ID), formattedID(v.ProductID), integer(int64(v.QuantityDelta)), integer(int64(v.StockAfter)), v.Reason, v.Source, formattedID(v.SourceID), v.Note, timestamp(&v.CreatedAt)})
			}
		case "reviews":
			rows := []types.Review{}
			if e = q.Find(&rows).Error; e != nil {
				return e
			}
			count = len(rows)
			header = []string{"id", "order_id", "customer_id", "rating", "comment", "created_at"}
			for _, v := range rows {
				records = append(records, []string{formattedID(v.ID), formattedID(v.OrderID), formattedID(v.CustomerID), integer(int64(v.Rating)), v.Comment, timestamp(&v.CreatedAt)})
			}
		}
		if count > maxTaskRows {
			return bad("导出结果超过 10000 条，请缩小筛选范围")
		}
		if e = writer.Write(header); e != nil {
			return e
		}
		writer.WriteAll(records)
		if e = writer.Error(); e != nil {
			return e
		}
		if content.Len() > 50<<20 {
			return bad("导出文件超过 50 MiB，请缩小筛选范围")
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return e
	}
	now := time.Now()
	return db.WithContext(ctx).Model(task).Updates(map[string]any{"status": "completed", "result": content.Bytes(), "total_rows": count, "success_count": count, "generated_at": now}).Error
}
