package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"strings"
	"unicode/utf8"
)

func validateSKU(in *types.SKUInput) error {
	in.Color, in.Size = strings.TrimSpace(in.Color), strings.TrimSpace(in.Size)
	if in.Color == "" || in.Size == "" || utf8.RuneCountInString(in.Color) > 64 || utf8.RuneCountInString(in.Size) > 64 || in.Stock == nil || *in.Stock < 0 || *in.Stock > 1000000000 {
		return bad("颜色、尺码必填且各最多64字；stock必填且为0至1000000000的整数")
	}
	return nil
}

func insertSKU(tx *repo.Repository, shop, product uint, in types.SKUInput) (*types.ProductSKU, error) {
	if err := validateSKU(&in); err != nil {
		return nil, err
	}
	p, err := tx.GetProduct(shop, product, true, false)
	if err != nil {
		return nil, err
	}
	if !p.HasVariants {
		return nil, conflict("SKU_MODE_REQUIRED", "该商品未启用规格库存，请新建多规格款式")
	}
	rows, err := tx.ListSKUs(shop, product)
	if err != nil {
		return nil, err
	}
	if len(rows) >= 100 {
		return nil, bad("每款最多100个已建档规格")
	}
	for _, row := range rows {
		if row.Color == in.Color && row.Size == in.Size {
			return nil, conflict("DUPLICATE_SKU", "该颜色和尺码已建档")
		}
	}
	v := types.ProductSKU{ShopID: shop, ProductID: product, Color: in.Color, Size: in.Size}
	if err = tx.CreateSKU(&v); err != nil {
		return nil, err
	}
	if *in.Stock > 0 {
		if _, err = adjustStockSKU(tx, shop, product, &v.ID, *in.Stock, "initial", "initial", v.ID, "规格初始库存", false); err != nil {
			return nil, err
		}
		v.Stock = *in.Stock
	}
	return &v, nil
}

func (s *Service) CreateSKU(ctx context.Context, shop, product uint, in types.SKUInput, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return insertSKU(tx, shop, product, in) })
}

func productDetail(tx *repo.Repository, shop, id uint) (types.ProductDetail, error) {
	p, err := tx.GetProduct(shop, id, false, false)
	if err != nil {
		return types.ProductDetail{}, err
	}
	result := types.ProductDetail{Product: p, SKUs: []types.ProductSKU{}}
	if p.HasVariants {
		result.SKUs, err = tx.ListSKUs(shop, id)
		if err != nil {
			return result, err
		}
		summary := &types.SKUStockSummary{RegisteredCount: len(result.SKUs), State: "all_in_stock"}
		for _, row := range result.SKUs {
			if row.Stock == 0 {
				summary.OutOfStockCount++
			} else {
				summary.InStockCount++
			}
		}
		if summary.RegisteredCount == 0 {
			summary.State = "no_registered_skus"
		} else if summary.OutOfStockCount == summary.RegisteredCount {
			summary.State = "all_out_of_stock"
		} else if summary.OutOfStockCount > 0 {
			summary.State = "partial_out_of_stock"
		}
		result.SKUStockSummary = summary
	}
	return result, nil
}

func (s *Service) ListProductSKUs(ctx context.Context, shop, id uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q); err != nil {
		return types.Response{}, err
	}
	var detail types.ProductDetail
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error { var e error; detail, e = productDetail(tx, shop, id); return e })
	if err != nil {
		return types.Response{}, err
	}
	return types.Response{Data: detail.SKUs, Meta: types.Map{"scope": "all_registered_skus", "maximum": 100, "sku_stock_summary": detail.SKUStockSummary}}, nil
}

func (s *Service) GetProductSKU(ctx context.Context, shop, product, sku uint) (types.Response, error) {
	var result types.ProductSKU
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		if _, err := tx.GetProduct(shop, product, false, false); err != nil {
			return err
		}
		var err error
		result, err = tx.GetSKU(shop, product, sku, false)
		return err
	})
	return response(result, err)
}
