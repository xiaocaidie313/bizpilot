package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	_ "time/tzdata"
)

func (s *Service) CreateImport(ctx context.Context, shop uint, resource string, payload []byte, m types.Mutation) (types.MutationResult, error) {
	if len(payload) > 5<<20 {
		return types.MutationResult{}, bad("CSV 文件不能超过 5 MiB")
	}
	_, rows, e := parseCSV(resource, payload)
	if e != nil {
		return types.MutationResult{}, e
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task := types.DataTask{ShopID: shop, Kind: "import", Resource: resource, Status: "queued", TotalRows: len(rows), Payload: payload}
		return &task, tx.CreateTask(&task)
	})
}
func (s *Service) ListImports(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "resource", "status", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f := types.TaskFilter{Resource: q.Query("resource"), Status: q.Query("status")}
	if f.Resource != "" && importColumns[f.Resource] == nil {
		return types.Response{}, bad("resource 无效")
	}
	if f.Status != "" && f.Status != "queued" && f.Status != "processing" && f.Status != "completed" && f.Status != "failed" {
		return types.Response{}, bad("status 无效")
	}
	o, e := options(q, map[string]string{"id": "id", "created_at": "created_at"}, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListImports(shop, f, o))
}
func (s *Service) GetImport(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetTask(shop, id, "import"))
}
func (s *Service) GetExport(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetTask(shop, id, "export"))
}
func (s *Service) ImportErrors(ctx context.Context, shop, id uint, q types.Query) (types.Response, error) {
	r := s.repo.WithContext(ctx)
	task, e := r.GetTask(shop, id, "import")
	if e != nil {
		return types.Response{}, e
	}
	if e = checkQuery(q, "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	o, e := options(q, map[string]string{"line": "line", "id": "id"}, "line")
	if e != nil {
		return types.Response{}, e
	}
	return listed(r.ListImportErrors(task.ID, o))
}
func (s *Service) RunDataTasks(ctx context.Context) {
	db := s.repo.WithContext(ctx)
	if e := db.RequeueTasks(); e != nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		handled, e := s.ProcessNextTask(ctx)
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
func (s *Service) ProcessNextTask(ctx context.Context) (bool, error) {
	r := s.repo.WithContext(ctx)
	task, found, e := r.ClaimTask()
	if e != nil || !found {
		return false, e
	}
	if task.Kind == "import" {
		e = processImport(ctx, r, &task)
	} else {
		e = processExport(ctx, r, &task)
	}
	if e != nil {
		if update := r.UpdateTask(&task, map[string]any{"status": "failed", "message": taskErrorMessage(e)}); update != nil {
			return true, update
		}
	}
	return true, e
}
func taskErrorMessage(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		// 仓储将数据库错误归一化后，文件任务仍保持原有的失败行文案。
		if e.Code != "NOT_FOUND" && e.Code != "DUPLICATE_RESOURCE" {
			return e.Message
		}
	}
	return "数据处理失败，请检查字段和重复资源"
}
func processImport(ctx context.Context, db *repo.Repository, task *types.DataTask) error {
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
		e = db.WithContext(ctx).Transaction(func(tx *repo.Repository) error { return importRow(tx, task, values) })
		if e != nil {
			failed++
			item := types.ImportError{TaskID: task.ID, Line: line, Message: taskErrorMessage(e)}
			if e = db.WithContext(ctx).UpsertImportError(&item); e != nil {
				return e
			}
		} else {
			success++
			if e = db.WithContext(ctx).DeleteImportError(task.ID, line); e != nil {
				return e
			}
		}
		if e = db.WithContext(ctx).UpdateTask(task, map[string]any{"success_count": success, "failure_count": failed}); e != nil {
			return e
		}
	}
	now := time.Now()
	return db.WithContext(ctx).UpdateTask(task, map[string]any{"status": "completed", "generated_at": now, "success_count": success, "failure_count": failed})
}
func importRow(tx *repo.Repository, task *types.DataTask, values map[string]string) error {
	external := strings.TrimSpace(values["external_id"])
	if external == "" || len(external) > 128 {
		return bad("external_id 必填且最长 128 字节")
	}
	raw, _ := json.Marshal(values)
	sum := sha256.Sum256(raw)
	receipt := types.ImportReceipt{ShopID: task.ShopID, Resource: task.Resource, ExternalID: external, Hash: hex.EncodeToString(sum[:])}
	created, e := tx.ReserveReceipt(&receipt)
	if e != nil {
		return e
	}
	if !created {
		old, e := tx.GetReceipt(task.ShopID, task.Resource, external)
		if e != nil {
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
		if values["has_variants"] == "true" {
			var skus []types.SKUInput
			decoder := json.NewDecoder(strings.NewReader(values["skus_json"]))
			decoder.DisallowUnknownFields()
			if e = decoder.Decode(&skus); e != nil {
				return bad("skus_json 格式无效")
			}
			if e = decoder.Decode(new(any)); e != io.EOF {
				return bad("skus_json 只能包含一个数组")
			}
			v, e := insertProduct(tx, task.ShopID, productInput{Title: values["title"], Description: values["description"], Price: &price, HasVariants: true, SKUs: skus})
			if e != nil {
				return e
			}
			id = v.ID
			break
		}
		if values["has_variants"] != "" && values["has_variants"] != "false" {
			return bad("has_variants 支持true或false")
		}
		if strings.TrimSpace(values["skus_json"]) != "" && strings.TrimSpace(values["skus_json"]) != "[]" {
			return bad("多规格商品需要has_variants=true")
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
	return tx.SaveReceipt(&receipt, id)
}
func importHistoricalOrder(tx *repo.Repository, shop uint, values map[string]string) (*types.Order, error) {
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
	c, e := tx.GetCustomer(shop, uint(customer), false, true)
	if e != nil {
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
		p, e := tx.GetProduct(shop, item.ProductID, false, true)
		if e != nil {
			return nil, e
		}
		if p.HasVariants != (item.SKUID != nil) {
			return nil, bad("多规格历史订单必须提供sku_id")
		}
		if item.SKUID != nil {
			sku, err := tx.GetSKU(shop, p.ID, *item.SKUID, false)
			if err != nil {
				return nil, err
			}
			if item.Color == "" {
				item.Color = sku.Color
			}
			if item.Size == "" {
				item.Size = sku.Size
			}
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
		o.Items = append(o.Items, types.OrderItem{ProductID: p.ID, SKUID: item.SKUID, Color: item.Color, Size: item.Size, ProductTitle: title, Quantity: item.Quantity, UnitPrice: item.UnitPrice})
	}
	if e = tx.CreateOrder(&o); e != nil {
		return nil, e
	}
	for i := range o.Items {
		o.Items[i].OrderID = o.ID
		if e = tx.CreateOrderItem(&o.Items[i]); e != nil {
			return nil, e
		}
	}
	return &o, nil
}
