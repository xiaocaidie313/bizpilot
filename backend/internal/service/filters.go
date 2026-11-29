package service

import (
	"bizpilot/internal/types"
	_ "time/tzdata"
)

func options(q types.Query, fields map[string]string, fallback string) (types.ListOptions, error) {
	p, e := pagination(q)
	if e != nil {
		return types.ListOptions{}, e
	}
	if _, e = sorting(q, fields, fallback); e != nil {
		return types.ListOptions{}, e
	}
	return types.ListOptions{Page: p.Page, Size: p.Size, Sort: q.DefaultQuery("sort", fallback), Order: q.DefaultQuery("order", "desc")}, nil
}
func productFilter(q types.Query) (types.ProductFilter, error) {
	f := types.ProductFilter{Keyword: q.Query("keyword")}
	for key, target := range map[string]**int64{"min_price": &f.MinPrice, "max_price": &f.MaxPrice, "stock_lte": &f.StockLTE} {
		if q.Query(key) != "" {
			n, e := queryInt(q, key, 0, 0, 1<<62)
			if e != nil {
				return f, e
			}
			*target = &n
		}
	}
	if f.MinPrice != nil && f.MaxPrice != nil && *f.MinPrice > *f.MaxPrice {
		return f, bad("min_price 不能大于 max_price")
	}
	return f, nil
}
func customerFilter(q types.Query) types.CustomerFilter {
	return types.CustomerFilter{Keyword: q.Query("keyword"), Phone: q.Query("phone")}
}
func orderFilter(q types.Query) (types.OrderFilter, error) {
	r, e := rangeQuery(q, false)
	f := types.OrderFilter{Range: r, Status: types.OrderStatus(q.Query("status"))}
	if e != nil {
		return f, e
	}
	if f.Status != "" && !statuses[f.Status] {
		return f, bad("status 无效")
	}
	for key, target := range map[string]*uint{"customer_id": &f.CustomerID, "product_id": &f.ProductID} {
		if q.Query(key) != "" {
			id, e := queryInt(q, key, 0, 1, 1<<62)
			if e != nil {
				return f, e
			}
			*target = uint(id)
		}
	}
	return f, nil
}
func adjustmentFilter(q types.Query) (types.AdjustmentFilter, error) {
	r, e := rangeQuery(q, false)
	f := types.AdjustmentFilter{Range: r, Reason: q.Query("reason"), Source: q.Query("source")}
	if e != nil {
		return f, e
	}
	if q.Query("product_id") != "" {
		id, e := queryInt(q, "product_id", 0, 1, 1<<62)
		if e != nil {
			return f, e
		}
		f.ProductID = uint(id)
	}
	return f, nil
}
func reviewFilter(q types.Query) (types.ReviewFilter, error) {
	r, e := rangeQuery(q, false)
	f := types.ReviewFilter{Range: r}
	if e != nil {
		return f, e
	}
	for _, key := range []string{"rating", "customer_id", "order_id"} {
		if q.Query(key) == "" {
			continue
		}
		max := int64(1 << 62)
		if key == "rating" {
			max = 5
		}
		id, e := queryInt(q, key, 0, 1, max)
		if e != nil {
			return f, e
		}
		switch key {
		case "rating":
			f.Rating = int(id)
		case "customer_id":
			f.CustomerID = uint(id)
		case "order_id":
			f.OrderID = uint(id)
		}
	}
	return f, nil
}
