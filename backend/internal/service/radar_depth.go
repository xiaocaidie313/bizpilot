package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"sort"
	"time"
)

func hotspotGate(d *types.RadarHotspotDetail) {
	d.Eligible = false
	d.CandidateStage = "collecting"
	if d.TrendStatus == "stale" {
		d.CandidateStage = "stale"
		return
	}
	if len(d.MatchReasons) == 0 {
		d.CandidateStage = "unmatched"
		return
	}
	if d.TrendStatus == "rising" {
		d.Eligible = true
		d.CandidateStage = "ready"
	}
}
func radarGroup(tx *repo.Repository, shop uint, h types.RadarHotspot, profile types.StoreProfile, products []types.ProductMetrics, now time.Time) (uint, []types.RadarHotspotDetail, error) {
	group, e := tx.RadarHotspotGroup(shop, h)
	if e != nil {
		return 0, nil, e
	}
	if len(group) == 0 {
		group = []types.RadarHotspot{h}
	}
	details := []types.RadarHotspotDetail{}
	for _, item := range group {
		snap, e := tx.RadarSnapshots(shop, item.ID)
		if e != nil {
			return 0, nil, e
		}
		d := hotspotTrend(item, snap, now)
		hotspotMatch(&d, profile, products)
		hotspotGate(&d)
		details = append(details, d)
	}
	// Keep per-provider numeric series distinct; only identical normalized titles share an opportunity.
	sort.SliceStable(details, func(i, j int) bool {
		score := func(d types.RadarHotspotDetail) int {
			if d.Eligible {
				return 3
			}
			if d.TrendStatus != "stale" && len(d.MatchReasons) > 0 {
				return 2
			}
			if d.TrendStatus != "stale" {
				return 1
			}
			return 0
		}
		a, b := score(details[i]), score(details[j])
		if a != b {
			return a > b
		}
		return details[i].LastSeenAt.After(details[j].LastSeenAt)
	})
	return group[0].ID, details, nil
}
func externalGroupCandidate(tx *repo.Repository, shop uint, h types.RadarHotspot, profile types.StoreProfile, products []types.ProductMetrics, now time.Time) (types.Opportunity, bool, error) {
	canonical, details, e := radarGroup(tx, shop, h, profile, products, now)
	if e != nil {
		return types.Opportunity{}, false, e
	}
	d := details[0]
	old, exists, e := tx.FindRadarCandidate(shop, "external_hotspot", canonical)
	if e != nil {
		return types.Opportunity{}, false, e
	}
	manual := exists && old.EntryMode == "manual" && d.TrendStatus != "stale" && len(d.MatchReasons) > 0
	if !d.Eligible && !manual {
		return types.Opportunity{}, false, nil
	}
	o := types.Opportunity{Kind: "external_hotspot", SourceID: canonical, Title: d.Title, SignalSummary: d.TrendReason, MatchReasons: d.MatchReasons}
	o.OpportunityAssessment = externalAssessment(d, profileView(profile))
	o.EntryMode = "auto"
	o.SignalTier = "established"
	if !d.Eligible {
		o.SignalTier = "watch"
		o.EntryMode = "manual"
		o.Recommendation = "observe"
		o.AssessmentReasons = append(o.AssessmentReasons, "人工纳入观察，尚未满足自动趋势门槛")
	}
	o.SignalSummary = fmt.Sprintf("%s；%d条同名来源分别核对，热度不跨平台相加", d.TrendReason, len(details))
	return o, true, nil
}

func (s *Service) PromoteRadarHotspot(ctx context.Context, shop, id uint, m types.Mutation) (types.MutationResult, error) {
	m.Path = fmt.Sprintf("/api/v1/shops/%d/opportunities", shop)
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if e := tx.LockProfileShop(shop); e != nil {
			return nil, e
		}
		h, e := tx.RadarHotspot(shop, id)
		if e != nil {
			return nil, e
		}
		profile, e := tx.GetStoreProfile(shop)
		if e != nil {
			return nil, e
		}
		now := time.Now()
		products, e := productMetrics(tx, shop, metricWindow(7, now))
		if e != nil {
			return nil, e
		}
		canonical, details, e := radarGroup(tx, shop, h, profile, products, now)
		if e != nil {
			return nil, e
		}
		d := details[0]
		if d.TrendStatus == "stale" || len(d.MatchReasons) == 0 {
			return nil, bad("候选已过期或缺少店铺关联，请先补充来源和店铺画像")
		}
		old, exists, e := tx.FindRadarCandidate(shop, "external_hotspot", canonical)
		if e != nil {
			return nil, e
		}
		if exists {
			return &old, nil
		}
		o := types.Opportunity{ShopID: shop, Kind: "external_hotspot", SourceID: canonical, Title: d.Title, Status: "watching", Version: 1, RuleVersion: radarRuleVersion, MatchReasons: d.MatchReasons, SignalActive: true, LastScannedAt: now, SignalSummary: d.TrendReason}
		o.OpportunityAssessment = externalAssessment(d, profileView(profile))
		o.SignalTier = "watch"
		o.EntryMode = "manual"
		if o.Recommendation == "follow_up" {
			o.Recommendation = "observe"
		}
		o.AssessmentReasons = append(o.AssessmentReasons, "店主主动纳入观察；仍需调查需求与反证")
		if e = tx.SaveRadarCandidate(&o); e != nil {
			return nil, e
		}
		e = tx.CreateOpportunityEvidence(&types.OpportunityEvidence{ShopID: shop, OpportunityID: o.ID, Kind: "support", Text: "店主主动纳入观察。" + d.TrendReason, SourceName: d.Provider + " / " + d.Platform, SourceURL: d.URL, SourceMode: "external_api", ObservedAt: now})
		return &o, e
	})
}

func buildRadarDossier(tx *repo.Repository, shop uint, v *types.OpportunityDetail, products []types.ProductMetrics) error {
	now := time.Now()
	v.Dossier = types.RadarDossier{AsOf: now, Window: metricWindow(7, now), Products: []types.RadarBusinessContext{}, Checks: []string{"核对需求来源、推广和重复传播，补充反证", "核对采购报价、交付周期和规格，不以历史进价承诺未来成本"}, ValidationHint: "先明确验证商品、预算、观察期、成交目标和停止条件，再创建待审批任务。"}
	ids := map[uint]bool{}
	if v.ProductID != nil {
		ids[*v.ProductID] = true
	}
	for _, d := range v.ExternalSources {
		for _, id := range d.RelatedProductIDs {
			ids[id] = true
		}
	}
	v.Dossier.RelatedProductCount = len(ids)
	for _, p := range products {
		if !ids[p.ProductID] || len(v.Dossier.Products) >= 5 {
			continue
		}
		profit, e := profitSnapshot(tx, shop, types.TimeRange{Start: v.Dossier.Window.Start, End: now}, p.ProductID, nil)
		if e != nil {
			return e
		}
		inventory, e := inventoryCostSnapshot(tx, shop, p.ProductID, nil)
		if e != nil {
			return e
		}
		v.Dossier.Products = append(v.Dossier.Products, types.RadarBusinessContext{ProductMetrics: p, Profit: profit, Inventory: inventory})
		if profit.OrderCount == 1 && p.CurrentUnits >= 5 {
			v.Dossier.Checks = append(v.Dossier.Checks, "关联商品「"+p.Title+"」本期成交来自1笔订单，先核对单笔大单影响")
		}
		if profit.Status == "no_sales" {
			v.Dossier.Checks = append(v.Dossier.Checks, "关联商品「"+p.Title+"」本期无成交，不能据零毛利评价盈利能力")
		}
	}
	count, e := tx.CounterEvidenceCount(shop, v.ID)
	if e != nil {
		return e
	}
	v.Dossier.CounterEvidenceCount = count
	if count > 0 {
		v.Dossier.Checks = append(v.Dossier.Checks, "存在已登记反证，先核验再制定投入方案")
	}
	if v.SignalTier == "watch" {
		v.Dossier.ValidationHint = "低样本观察：先追加一个等长7天窗口，核对新增成交是否持续及退款情况；小额验证需另填目标、预算与停止条件。"
	}
	if v.StoreProfile.EffectiveTrialCap == nil {
		v.Dossier.Checks = append(v.Dossier.Checks, "店主预算未知，补齐现金、保留金额和试错上限")
	}
	if len(ids) == 0 {
		v.Dossier.Checks = append(v.Dossier.Checks, "尚无对应在售商品，验证前选择明确商品或规格")
	}
	return nil
}
