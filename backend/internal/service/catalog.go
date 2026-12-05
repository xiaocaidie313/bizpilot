package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strings"
	_ "time/tzdata"
)

func (s *Service) ListShops(ctx context.Context, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	o, e := options(q, map[string]string{"id": "id", "created_at": "created_at", "name": "name"}, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListShops(o))
}
func (s *Service) GetShop(ctx context.Context, shop uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetShop(shop))
}
func (s *Service) CreateShop(ctx context.Context, in types.ShopInput, m types.Mutation) (types.MutationResult, error) {
	if strings.TrimSpace(in.Name) == "" || (in.Type != types.FoodShop && in.Type != types.ClothingShop) {
		return types.MutationResult{}, bad("name 必填，type 支持 food 或 clothing")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		v := types.Shop{Name: strings.TrimSpace(in.Name), Type: in.Type, Description: in.Description}
		return &v, tx.CreateShop(&v)
	})
}
func (s *Service) PatchShop(ctx context.Context, shop uint, in types.ShopPatch, m types.Mutation) (types.MutationResult, error) {
	updates := map[string]any{}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return types.MutationResult{}, bad("name 不能为空")
		}
		updates["name"] = strings.TrimSpace(*in.Name)
	}
	if in.Type != nil {
		if *in.Type != types.FoodShop && *in.Type != types.ClothingShop {
			return types.MutationResult{}, bad("type 无效")
		}
		updates["type"] = *in.Type
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if len(updates) == 0 {
		return types.MutationResult{}, bad("没有可更新字段")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return tx.UpdateShop(shop, updates) })
}
func insertProduct(tx *repo.Repository, shop uint, in productInput) (*types.Product, error) {
	if in.HasVariants {
		if in.Stock != nil || len(in.SKUs) == 0 || len(in.SKUs) > 100 || strings.TrimSpace(in.Title) == "" || in.Price == nil || *in.Price < 0 {
			return nil, bad("多规格款式需要名称、非负价格及1至100条skus；stock总库存由规格汇总，请勿填写")
		}
		p := types.Product{ShopID: shop, Title: strings.TrimSpace(in.Title), Description: in.Description, Price: *in.Price, HasVariants: true}
		if err := tx.CreateProduct(&p); err != nil {
			return nil, err
		}
		for _, sku := range in.SKUs {
			if _, err := insertSKU(tx, shop, p.ID, sku); err != nil {
				return nil, err
			}
		}
		saved, err := tx.GetProduct(shop, p.ID, false, false)
		return &saved, err
	}
	if len(in.SKUs) != 0 {
		return nil, bad("填写skus时必须启用has_variants")
	}
	if strings.TrimSpace(in.Title) == "" || in.Price == nil || *in.Price < 0 || in.Stock == nil || *in.Stock < 0 || *in.Stock > 1000000000 {
		return nil, bad("title、非负 price 和 stock 必填")
	}
	p := types.Product{ShopID: shop, Title: strings.TrimSpace(in.Title), Description: in.Description, Price: *in.Price, Stock: *in.Stock}
	if e := tx.CreateProduct(&p); e != nil {
		return nil, e
	}
	if p.Stock > 0 {
		if e := tx.CreateAdjustment(&types.InventoryAdjustment{ShopID: shop, ProductID: p.ID, QuantityDelta: p.Stock, StockAfter: p.Stock, Reason: "initial", Source: "initial", SourceID: p.ID}); e != nil {
			return nil, e
		}
	}
	return &p, nil
}
func (s *Service) CreateProduct(ctx context.Context, shop uint, in types.ProductInput, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return insertProduct(tx, shop, in) })
}
func (s *Service) ListProducts(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "keyword", "min_price", "max_price", "stock_lte", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f, e := productFilter(q)
	if e != nil {
		return types.Response{}, e
	}
	o, e := options(q, productSort, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListProducts(shop, f, o))
}
func (s *Service) GetProduct(ctx context.Context, shop, id uint) (types.Response, error) {
	var detail types.ProductDetail
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error { var e error; detail, e = productDetail(tx, shop, id); return e })
	return response(detail, err)
}
func (s *Service) PatchProduct(ctx context.Context, shop, id uint, in types.ProductPatch, m types.Mutation) (types.MutationResult, error) {
	updates := map[string]any{}
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return types.MutationResult{}, bad("title 不能为空")
		}
		updates["title"] = strings.TrimSpace(*in.Title)
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if in.Price != nil {
		if *in.Price < 0 {
			return types.MutationResult{}, bad("price 不能为负数")
		}
		updates["price"] = *in.Price
	}
	if len(updates) == 0 {
		return types.MutationResult{}, bad("没有可更新字段，库存请通过库存调整修改")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		p, e := tx.GetProduct(shop, id, false, false)
		if e != nil {
			return nil, e
		}
		return &p, tx.UpdateProduct(&p, updates)
	})
}
func (s *Service) DeleteProduct(ctx context.Context, shop, id uint) error {
	return s.repo.WithContext(ctx).DeleteProduct(shop, id)
}
func insertCustomer(tx *repo.Repository, shop uint, in customerInput) (*types.Customer, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, bad("name 必填")
	}
	profile := types.Customer{Age: in.Age, Gender: in.Gender, Identity: in.Identity, PreferenceTags: in.PreferenceTags}
	if err := normalizeCustomerProfile(&profile); err != nil {
		return nil, err
	}
	v := profile
	v.ShopID, v.Name, v.Email, v.Phone, v.Address = shop, strings.TrimSpace(in.Name), cleanOptional(in.Email), cleanOptional(in.Phone), in.Address
	return &v, tx.CreateCustomer(&v)
}
func (s *Service) CreateCustomer(ctx context.Context, shop uint, in types.CustomerInput, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return insertCustomer(tx, shop, in) })
}
func (s *Service) ListCustomers(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "keyword", "phone", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	o, e := options(q, customerSort, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListCustomers(shop, customerFilter(q), o))
}
func (s *Service) GetCustomer(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetCustomer(shop, id, false, false))
}
func (s *Service) PatchCustomer(ctx context.Context, shop, id uint, in types.CustomerPatch, m types.Mutation) (types.MutationResult, error) {
	v, e := s.repo.WithContext(ctx).GetCustomer(shop, id, false, false)
	if e != nil {
		return types.MutationResult{}, e
	}
	updates := map[string]any{}
	for key, raw := range in {
		switch key {
		case "age", "gender", "identity", "preference_tags":
			switch key {
			case "age":
				e = json.Unmarshal(raw, &v.Age)
			case "gender":
				e = json.Unmarshal(raw, &v.Gender)
			case "identity":
				e = json.Unmarshal(raw, &v.Identity)
			case "preference_tags":
				e = json.Unmarshal(raw, &v.PreferenceTags)
			}
			if e != nil {
				return types.MutationResult{}, bad(key + " 格式无效")
			}
			if e = normalizeCustomerProfile(&v); e != nil {
				return types.MutationResult{}, e
			}
			switch key {
			case "age":
				updates[key] = v.Age
			case "gender":
				updates[key] = v.Gender
			case "identity":
				updates[key] = v.Identity
			case "preference_tags":
				encoded, _ := json.Marshal(v.PreferenceTags)
				updates[key] = string(encoded)
			}
		case "name", "address":
			var value string
			if e = json.Unmarshal(raw, &value); e != nil || string(raw) == "null" {
				return types.MutationResult{}, bad(key + " 必须是字符串")
			}
			if key == "name" && strings.TrimSpace(value) == "" {
				return types.MutationResult{}, bad("name 不能为空")
			}
			updates[key] = value
		case "email", "phone":
			var value *string
			if e = json.Unmarshal(raw, &value); e != nil {
				return types.MutationResult{}, bad(key + " 必须是字符串或 null")
			}
			updates[key] = cleanOptional(value)
		default:
			return types.MutationResult{}, bad("不支持的字段: " + key)
		}
	}
	if len(updates) == 0 {
		return types.MutationResult{}, bad("没有可更新字段")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return &v, tx.UpdateCustomer(&v, updates) })
}
func (s *Service) DeleteCustomer(ctx context.Context, shop, id uint) error {
	r := s.repo.WithContext(ctx)
	v, e := r.GetCustomer(shop, id, false, false)
	if e != nil {
		return e
	}
	return r.DeleteCustomer(&v)
}
