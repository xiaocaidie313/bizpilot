package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"time"
	_ "time/tzdata"
)

type exportSelection struct {
	Options    types.ListOptions
	Product    types.ProductFilter
	Customer   types.CustomerFilter
	Order      types.OrderFilter
	Adjustment types.AdjustmentFilter
	Review     types.ReviewFilter
}

// 导出与列表共用筛选 DTO；后台任务不再构造虚拟 gin.Context。
func prepareExport(resource string, filters map[string]string) (exportSelection, error) {
	q := types.Query{}
	for key, value := range filters {
		q[key] = []string{value}
	}
	var selection exportSelection
	var fields map[string]string
	var e error
	switch resource {
	case "products":
		e = checkQuery(q, "keyword", "min_price", "max_price", "stock_lte", "sort", "order")
		if e == nil {
			selection.Product, e = productFilter(q)
		}
		fields = productSort
	case "customers":
		e = checkQuery(q, "keyword", "phone", "sort", "order")
		selection.Customer = customerFilter(q)
		fields = customerSort
	case "orders":
		e = checkQuery(q, "start_at", "end_at", "status", "customer_id", "product_id", "sort", "order")
		if e == nil {
			selection.Order, e = orderFilter(q)
		}
		fields = orderSort
	case "inventory-adjustments":
		e = checkQuery(q, "product_id", "start_at", "end_at", "reason", "source", "sort", "order")
		if e == nil {
			selection.Adjustment, e = adjustmentFilter(q)
		}
		fields = map[string]string{"id": "id", "created_at": "created_at"}
	case "reviews":
		e = checkQuery(q, "rating", "customer_id", "order_id", "start_at", "end_at", "sort", "order")
		if e == nil {
			selection.Review, e = reviewFilter(q)
		}
		fields = reviewSort
	default:
		return selection, bad("resource 支持 products、customers、orders、inventory-adjustments、reviews")
	}
	if e != nil {
		return selection, e
	}
	selection.Options, e = options(q, fields, "id")
	selection.Options.Page = 1
	selection.Options.Size = maxTaskRows + 1
	return selection, e
}
func (s *Service) CreateExport(ctx context.Context, shop uint, in types.ExportInput, m types.Mutation) (types.MutationResult, error) {
	if _, e := prepareExport(in.Resource, in.Filters); e != nil {
		return types.MutationResult{}, e
	}
	filters, _ := json.Marshal(in.Filters)
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task := types.DataTask{ShopID: shop, Kind: "export", Resource: in.Resource, Filters: string(filters), Status: "queued"}
		return &task, tx.CreateTask(&task)
	})
}
func (s *Service) ExportFile(ctx context.Context, shop, id uint) (types.DataTask, error) {
	task, e := s.repo.WithContext(ctx).GetTask(shop, id, "export")
	if e != nil {
		return task, e
	}
	if task.Status != "completed" {
		return task, conflict("EXPORT_NOT_READY", "导出文件尚未生成")
	}
	return task, nil
}
func processExport(ctx context.Context, db *repo.Repository, task *types.DataTask) error {
	filters := map[string]string{}
	if e := json.Unmarshal([]byte(task.Filters), &filters); e != nil {
		return e
	}
	var content bytes.Buffer
	writer := csv.NewWriter(&content)
	count := 0
	e := db.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		selection, e := prepareExport(task.Resource, filters)
		if e != nil {
			return e
		}
		var header []string
		records := [][]string{}
		switch task.Resource {
		case "products":
			rows, _, e := tx.ListProducts(task.ShopID, selection.Product, selection.Options)
			if e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "title", "description", "price", "stock", "has_variants", "skus_json"}
			for _, p := range rows {
				variants, specs := "false", ""
				if p.HasVariants {
					variants = "true"
					skus, err := tx.ListSKUs(task.ShopID, p.ID)
					if err != nil {
						return err
					}
					inputs := []types.SKUInput{}
					for _, sku := range skus {
						stock := sku.Stock
						inputs = append(inputs, types.SKUInput{Color: sku.Color, Size: sku.Size, Stock: &stock})
					}
					raw, _ := json.Marshal(inputs)
					specs = string(raw)
				}
				records = append(records, []string{"product-" + formattedID(p.ID), p.Title, p.Description, integer(p.Price), integer(int64(p.Stock)), variants, specs})
			}
		case "customers":
			rows, _, e := tx.ListCustomers(task.ShopID, selection.Customer, selection.Options)
			if e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "name", "email", "phone", "address"}
			for _, v := range rows {
				records = append(records, []string{"customer-" + formattedID(v.ID), v.Name, optional(v.Email), optional(v.Phone), v.Address})
			}
		case "orders":
			rows, _, e := tx.ListOrders(task.ShopID, selection.Order, selection.Options)
			if e != nil {
				return e
			}
			count = len(rows)
			header = []string{"external_id", "customer_id", "status", "completed_at", "items_json"}
			for _, o := range rows {
				items := []historicalLine{}
				for _, item := range o.Items {
					items = append(items, historicalLine{ProductID: item.ProductID, SKUID: item.SKUID, Color: item.Color, Size: item.Size, ProductTitle: item.ProductTitle, Quantity: item.Quantity, UnitPrice: item.UnitPrice})
				}
				raw, _ := json.Marshal(items)
				records = append(records, []string{"order-" + formattedID(o.ID), formattedID(o.CustomerID), string(o.Status), timestamp(o.CompletedAt), string(raw)})
			}
		case "inventory-adjustments":
			rows, _, e := tx.ListAdjustments(task.ShopID, selection.Adjustment, selection.Options)
			if e != nil {
				return e
			}
			count = len(rows)
			header = []string{"id", "product_id", "quantity_delta", "stock_after", "reason", "source", "source_id", "note", "created_at", "sku_id", "sku_stock_after"}
			for _, v := range rows {
				skuID, skuAfter := "", ""
				if v.SKUID != nil {
					skuID = formattedID(*v.SKUID)
				}
				if v.SKUStockAfter != nil {
					skuAfter = integer(int64(*v.SKUStockAfter))
				}
				records = append(records, []string{formattedID(v.ID), formattedID(v.ProductID), integer(int64(v.QuantityDelta)), integer(int64(v.StockAfter)), v.Reason, v.Source, formattedID(v.SourceID), v.Note, timestamp(&v.CreatedAt), skuID, skuAfter})
			}
		case "reviews":
			rows, _, e := tx.ListReviews(task.ShopID, selection.Review, selection.Options)
			if e != nil {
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
	})
	if e != nil {
		return e
	}
	now := time.Now()
	return db.WithContext(ctx).UpdateTask(task, map[string]any{"status": "completed", "result": content.Bytes(), "total_rows": count, "success_count": count, "generated_at": now})
}
