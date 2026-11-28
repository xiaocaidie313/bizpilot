package http

import (
	"bizpilot/internal/types"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxTaskRows = 10000

var importColumns = map[string]map[string]bool{
	"products":  {"external_id": true, "title": true, "description": true, "price": true, "stock": true},
	"customers": {"external_id": true, "name": true, "email": true, "phone": true, "address": true},
	"orders":    {"external_id": true, "customer_id": true, "status": true, "completed_at": true, "items_json": true},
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
func (a *API) createImport(c *gin.Context) {
	resource := c.PostForm("resource")
	file, e := c.FormFile("file")
	if e != nil {
		fail(c, bad("需要 multipart/form-data 的 resource 和 file"))
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	stream, e := file.Open()
	if e != nil {
		fail(c, e)
		return
	}
	defer stream.Close()
	payload, e := io.ReadAll(io.LimitReader(stream, (5<<20)+1))
	if e != nil || len(payload) > 5<<20 {
		fail(c, bad("CSV 文件不能超过 5 MiB"))
		return
	}
	_, rows, e := parseCSV(resource, payload)
	if e != nil {
		fail(c, e)
		return
	}
	sum := sha256.Sum256(append([]byte(resource+"\x00"), payload...))
	c.Set("request_hash", hex.EncodeToString(sum[:]))
	a.mutate(c, 202, func(tx *gorm.DB) (any, error) {
		task := types.DataTask{ShopID: shopID(c), Kind: "import", Resource: resource, Status: "queued", TotalRows: len(rows), Payload: payload}
		return &task, tx.Create(&task).Error
	})
}
func (a *API) listImports(c *gin.Context) {
	if e := checkQuery(c, "resource", "status", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q := a.db.WithContext(c.Request.Context()).Model(&types.DataTask{}).Where("shop_id = ? AND kind = ?", shopID(c), "import")
	if resource := c.Query("resource"); resource != "" {
		if importColumns[resource] == nil {
			fail(c, bad("resource 无效"))
			return
		}
		q = q.Where("resource = ?", resource)
	}
	if status := c.Query("status"); status != "" {
		if status != "queued" && status != "processing" && status != "completed" && status != "failed" {
			fail(c, bad("status 无效"))
			return
		}
		q = q.Where("status = ?", status)
	}
	rows := []types.DataTask{}
	if e := list(c, q.Omit("payload", "result"), &rows, map[string]string{"id": "id", "created_at": "created_at"}, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) findTask(c *gin.Context, kind, param string) (types.DataTask, error) {
	id, e := paramID(c, param)
	if e != nil {
		return types.DataTask{}, e
	}
	var task types.DataTask
	e = a.db.WithContext(c.Request.Context()).Where("shop_id = ? AND kind = ?", shopID(c), kind).First(&task, id).Error
	return task, e
}
func (a *API) getImport(c *gin.Context) {
	v, e := a.findTask(c, "import", "import_id")
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, v)
}
func (a *API) getExport(c *gin.Context) {
	v, e := a.findTask(c, "export", "export_id")
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, v)
}
func (a *API) importErrors(c *gin.Context) {
	task, e := a.findTask(c, "import", "import_id")
	if e != nil {
		fail(c, e)
		return
	}
	if e = checkQuery(c, "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	rows := []types.ImportError{}
	if e = list(c, a.db.WithContext(c.Request.Context()).Model(&types.ImportError{}).Where("task_id = ?", task.ID), &rows, map[string]string{"line": "line", "id": "id"}, "line"); e != nil {
		fail(c, e)
	}
}

// 后台数据任务----单实例运行 重启后重新接续未完成任务
func RunDataTasks(ctx context.Context, database *gorm.DB) {
	db := database.WithContext(ctx)
	if e := db.Model(&types.DataTask{}).Where("status = ?", "processing").Update("status", "queued").Error; e != nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		handled, e := ProcessNextTask(ctx, database)
		if e == nil && handled {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func ProcessNextTask(ctx context.Context, database *gorm.DB) (bool, error) {
	var task types.DataTask
	e := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ?", "queued").Order("id").Limit(1).Find(&task)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&task).Update("status", "processing").Error
	})
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if task.Kind == "import" {
		e = processImport(ctx, database, &task)
	} else {
		e = processExport(ctx, database, &task)
	}
	if e != nil {
		message := taskErrorMessage(e)
		if update := database.WithContext(ctx).Model(&task).Updates(map[string]any{"status": "failed", "message": message}).Error; update != nil {
			return true, update
		}
	}
	return true, e
}
func taskErrorMessage(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		return e.Message
	}
	return "数据处理失败，请检查字段和重复资源"
}
func processImport(ctx context.Context, db *gorm.DB, task *types.DataTask) error {
	header, records, e := parseCSV(task.Resource, task.Payload)
	if e != nil {
		return e
	}
	success, failed := 0, 0
	for index, record := range records {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		values := map[string]string{}
		for i, key := range header {
			values[key] = record[i]
		}
		line := index + 2
		e = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return importRow(tx, task, values) })
		if e != nil {
			failed++
			item := types.ImportError{TaskID: task.ID, Line: line, Message: taskErrorMessage(e)}
			if e = db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "task_id"}, {Name: "line"}}, DoUpdates: clause.AssignmentColumns([]string{"message"})}).Create(&item).Error; e != nil {
				return e
			}
		} else {
			success++
			if e = db.WithContext(ctx).Where("task_id = ? AND line = ?", task.ID, line).Delete(&types.ImportError{}).Error; e != nil {
				return e
			}
		}
		if e = db.WithContext(ctx).Model(task).Updates(map[string]any{"success_count": success, "failure_count": failed}).Error; e != nil {
			return e
		}
	}
	now := time.Now()
	return db.WithContext(ctx).Model(task).Updates(map[string]any{"status": "completed", "generated_at": now, "success_count": success, "failure_count": failed}).Error
}
func rowInteger(values map[string]string, key string) (int64, error) {
	v, e := strconv.ParseInt(values[key], 10, 64)
	if e != nil || v < 0 {
		return 0, bad(key + " 必须是非负整数")
	}
	return v, nil
}
func importRow(tx *gorm.DB, task *types.DataTask, values map[string]string) error {
	external := strings.TrimSpace(values["external_id"])
	if external == "" || len(external) > 128 {
		return bad("external_id 必填且最长 128 字节")
	}
	raw, _ := json.Marshal(values)
	sum := sha256.Sum256(raw)
	receipt := types.ImportReceipt{ShopID: task.ShopID, Resource: task.Resource, ExternalID: external, Hash: hex.EncodeToString(sum[:])}
	created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt)
	if created.Error != nil {
		return created.Error
	}
	if created.RowsAffected == 0 {
		var old types.ImportReceipt
		if e := tx.Where("shop_id = ? AND resource = ? AND external_id = ?", task.ShopID, task.Resource, external).First(&old).Error; e != nil {
			return e
		}
		if old.Hash != receipt.Hash {
			return conflict("IMPORT_CONFLICT", "external_id 已存在且数据不同")
		}
		return nil
	}
	var id uint
	switch task.Resource {
	case "products":
		price, e := rowInteger(values, "price")
		if e != nil {
			return e
		}
		stock, e := rowInteger(values, "stock")
		if e != nil {
			return e
		}
		if stock > 1000000000 {
			return bad("stock 超出有效范围")
		}
		n := int(stock)
		v, e := insertProduct(tx, task.ShopID, productInput{Title: values["title"], Description: values["description"], Price: &price, Stock: &n})
		if e != nil {
			return e
		}
		id = v.ID
	case "customers":
		email, phone := values["email"], values["phone"]
		v, e := insertCustomer(tx, task.ShopID, customerInput{Name: values["name"], Email: &email, Phone: &phone, Address: values["address"]})
		if e != nil {
			return e
		}
		id = v.ID
	case "orders":
		v, e := importHistoricalOrder(tx, task.ShopID, values)
		if e != nil {
			return e
		}
		id = v.ID
	default:
		return bad("resource 无效")
	}
	return tx.Model(&receipt).Update("resource_id", id).Error
}

type historicalLine struct {
	ProductID    uint   `json:"product_id"`
	ProductTitle string `json:"product_title"`
	Quantity     int    `json:"quantity"`
	UnitPrice    int64  `json:"unit_price"`
}

// 历史订单----仅导入已成交记录 不重复扣减当前库存
func importHistoricalOrder(tx *gorm.DB, shop uint, values map[string]string) (*types.Order, error) {
	customer, e := rowInteger(values, "customer_id")
	if e != nil || customer == 0 {
		return nil, bad("customer_id 无效")
	}
	if values["status"] != "completed" {
		return nil, bad("历史订单只支持 completed 状态")
	}
	completed, e := parseTime(values["completed_at"])
	if e != nil {
		return nil, e
	}
	var c types.Customer
	if e = tx.Unscoped().Where("shop_id = ?", shop).First(&c, uint(customer)).Error; e != nil {
		return nil, e
	}
	var items []historicalLine
	decoder := json.NewDecoder(strings.NewReader(values["items_json"]))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(&items); e != nil || len(items) == 0 || len(items) > 100 {
		return nil, bad("items_json 格式错误或为空")
	}
	if e = decoder.Decode(new(any)); e != io.EOF {
		return nil, bad("items_json 格式错误")
	}
	o := types.Order{ShopID: shop, CustomerID: c.ID, Status: types.Completed, CompletedAt: &completed, Source: "import", Items: []types.OrderItem{}}
	for _, item := range items {
		var p types.Product
		if e = tx.Unscoped().Where("shop_id = ?", shop).First(&p, item.ProductID).Error; e != nil {
			return nil, e
		}
		total, e := amount(item.UnitPrice, item.Quantity)
		if e != nil {
			return nil, e
		}
		o.TotalPrice, e = addAmount(o.TotalPrice, total)
		if e != nil {
			return nil, e
		}
		title := item.ProductTitle
		if strings.TrimSpace(title) == "" {
			title = p.Title
		}
		o.Items = append(o.Items, types.OrderItem{ProductID: p.ID, ProductTitle: title, Quantity: item.Quantity, UnitPrice: item.UnitPrice})
	}
	if e = tx.Omit("Items").Create(&o).Error; e != nil {
		return nil, e
	}
	for i := range o.Items {
		o.Items[i].OrderID = o.ID
		if e = tx.Create(&o.Items[i]).Error; e != nil {
			return nil, e
		}
	}
	return &o, nil
}
