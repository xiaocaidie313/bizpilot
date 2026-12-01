package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

const maxProfileAmount int64 = 1_000_000_000_000

func profileView(profile types.StoreProfile) types.StoreProfileView {
	v := types.StoreProfileView{StoreProfile: profile, Currency: "CNY", Source: "owner_declared", MissingFields: []string{}}
	for _, item := range []struct{ key, value string }{
		{"target_customer", profile.TargetCustomer}, {"main_categories", profile.MainCategories},
		{"style_positioning", profile.StylePositioning}, {"operating_goal", profile.OperatingGoal},
	} {
		if item.value == "" {
			v.MissingFields = append(v.MissingFields, item.key)
		}
	}
	for _, item := range []struct {
		key   string
		value *int64
	}{
		{"available_cash", profile.AvailableCash}, {"minimum_cash_reserve", profile.MinimumCashReserve}, {"max_trial_budget", profile.MaxTrialBudget},
	} {
		if item.value == nil {
			v.MissingFields = append(v.MissingFields, item.key)
		}
	}
	if profile.RiskPreference == nil {
		v.MissingFields = append(v.MissingFields, "risk_preference")
	}
	if profile.AvailableCash != nil && profile.MinimumCashReserve != nil {
		cash := max(int64(0), *profile.AvailableCash-*profile.MinimumCashReserve)
		v.PlanningCash = &cash
		if profile.MaxTrialBudget != nil {
			cap := min(cash, *profile.MaxTrialBudget)
			v.EffectiveTrialCap = &cap
		}
	}
	return v
}

func (s *Service) GetStoreProfile(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q); err != nil {
		return types.Response{}, err
	}
	profile, err := s.repo.WithContext(ctx).GetStoreProfile(shop)
	if err != nil {
		return types.Response{}, err
	}
	return response(profileView(profile), nil)
}

func (s *Service) PutStoreProfile(ctx context.Context, shop uint, in types.StoreProfileInput, m types.Mutation) (types.MutationResult, error) {
	if in.Version == nil || *in.Version < 0 {
		return types.MutationResult{}, bad("version 必填且必须为非负整数")
	}
	for _, text := range []*string{&in.TargetCustomer, &in.MainCategories, &in.StylePositioning, &in.OperatingGoal} {
		*text = strings.TrimSpace(*text)
		if utf8.RuneCountInString(*text) > 1000 {
			return types.MutationResult{}, bad("画像文字每项最多1000字")
		}
	}
	for _, amount := range []*int64{in.AvailableCash, in.MinimumCashReserve, in.MaxTrialBudget} {
		if amount != nil && (*amount < 0 || *amount > maxProfileAmount) {
			return types.MutationResult{}, bad("约束金额必须为0至1000000000000的整数分，未知请用null")
		}
	}
	if risk := in.RiskPreference; risk != nil && *risk != "cautious" && *risk != "balanced" && *risk != "aggressive" {
		return types.MutationResult{}, bad("risk_preference 支持 cautious、balanced、aggressive，未知请用null")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		current, err := tx.GetStoreProfile(shop)
		if err != nil {
			return nil, err
		}
		if current.Version != *in.Version {
			return nil, conflict("PROFILE_VERSION_CONFLICT", "画像已被更新，请重新载入后再保存")
		}
		now := time.Now().UTC()
		profile := types.StoreProfile{ShopID: shop, StoreProfileFields: in.StoreProfileFields, Version: current.Version + 1, UpdatedAt: &now}
		if err = tx.SaveStoreProfile(&profile); err != nil {
			return nil, err
		}
		return profileView(profile), nil
	})
}
