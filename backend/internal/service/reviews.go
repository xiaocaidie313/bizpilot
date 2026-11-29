package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	_ "time/tzdata"
)

func (s *Service) CreateReview(ctx context.Context, shop, id uint, in types.ReviewInput, m types.Mutation) (types.MutationResult, error) {
	if in.Rating < 1 || in.Rating > 5 {
		return types.MutationResult{}, bad("rating 必须在 1 到 5 之间")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		o, e := tx.GetOrder(shop, id, true)
		if e != nil {
			return nil, e
		}
		if o.CompletedAt == nil {
			return nil, conflict("ORDER_NOT_COMPLETED", "只能评价已成交订单")
		}
		if in.CustomerID != 0 && in.CustomerID != o.CustomerID {
			return nil, bad("customer_id 与订单不一致")
		}
		exists, e := tx.HasOrderReview(o.ID)
		if e != nil {
			return nil, e
		}
		if exists {
			return nil, conflict("DUPLICATE_REVIEW", "每单只保留一条评价，内容可通过 PATCH 修正")
		}
		v := types.Review{ShopID: o.ShopID, OrderID: o.ID, CustomerID: o.CustomerID, Rating: in.Rating, Comment: in.Comment}
		return &v, tx.CreateReview(&v)
	})
}
func (s *Service) ListReviews(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if e := checkQuery(q, "rating", "customer_id", "order_id", "start_at", "end_at", "page", "page_size", "sort", "order"); e != nil {
		return types.Response{}, e
	}
	f, e := reviewFilter(q)
	if e != nil {
		return types.Response{}, e
	}
	o, e := options(q, reviewSort, "id")
	if e != nil {
		return types.Response{}, e
	}
	return listed(s.repo.WithContext(ctx).ListReviews(shop, f, o))
}
func (s *Service) GetReview(ctx context.Context, shop, id uint) (types.Response, error) {
	return response(s.repo.WithContext(ctx).GetReview(shop, id))
}
func (s *Service) PatchReview(ctx context.Context, shop, id uint, in types.ReviewPatch, m types.Mutation) (types.MutationResult, error) {
	v, e := s.repo.WithContext(ctx).GetReview(shop, id)
	if e != nil {
		return types.MutationResult{}, e
	}
	updates := map[string]any{}
	if in.Rating != nil {
		if *in.Rating < 1 || *in.Rating > 5 {
			return types.MutationResult{}, bad("rating 必须在 1 到 5 之间")
		}
		updates["rating"] = *in.Rating
	}
	if in.Comment != nil {
		updates["comment"] = *in.Comment
	}
	if len(updates) == 0 {
		return types.MutationResult{}, bad("没有可更新字段")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) { return &v, tx.UpdateReview(&v, updates) })
}
func (s *Service) DeleteReview(ctx context.Context, shop, id uint) error {
	r := s.repo.WithContext(ctx)
	v, e := r.GetReview(shop, id)
	if e != nil {
		return e
	}
	return r.DeleteReview(&v)
}
