package service

import "bizpilot/internal/types"

// Transparent preliminary screening; the Agent investigates evidence on request.
func internalAssessment(p types.ProfitSummary, profile types.StoreProfileView) types.OpportunityAssessment {
	v := types.OpportunityAssessment{Recommendation: "follow_up", AssessmentReasons: []string{"已达到店内畅销或明显增长门槛，值得调查"}, Risks: []string{"需核对退款、库存规格、在途采购和交付周期"}, GrossProfit: p.GrossProfit, CostCoverage: p.CostCoverage}
	if p.GrossProfit == nil {
		v.Recommendation = "observe"
		v.Risks = append(v.Risks, "成本或收入归属不完整，盈利能力未知")
	}
	if p.GrossProfit != nil && *p.GrossProfit <= 0 {
		v.Recommendation = "do_not_follow"
		v.AssessmentReasons = append(v.AssessmentReasons, "当前窗口毛利不为正，暂不建议扩大投入")
	}
	applyRadarBudget(&v, profile)
	return v
}
func externalAssessment(d types.RadarHotspotDetail, profile types.StoreProfileView) types.OpportunityAssessment {
	v := types.OpportunityAssessment{Recommendation: "observe", AssessmentReasons: []string{d.TrendReason}, Risks: []string{"外部热度不等于本店成交；售价、未来报价、交付周期和退货风险待调查"}}
	if len(d.MatchReasons) == 0 {
		v.AssessmentReasons = append(v.AssessmentReasons, "尚未找到可追溯的店铺匹配依据")
	} else {
		v.AssessmentReasons = append(v.AssessmentReasons, d.MatchReasons...)
		if d.TrendStatus == "rising" {
			v.Recommendation = "follow_up"
		}
	}
	if d.TrendStatus == "stale" {
		v.Recommendation = "do_not_follow"
	}
	applyRadarBudget(&v, profile)
	return v
}
func applyRadarBudget(v *types.OpportunityAssessment, p types.StoreProfileView) {
	if p.EffectiveTrialCap == nil {
		v.Risks = append(v.Risks, "店主预算未补齐，不能评估试水可行性")
		if v.Recommendation == "follow_up" {
			v.Recommendation = "observe"
		}
	}
	if p.EffectiveTrialCap != nil && *p.EffectiveTrialCap == 0 {
		v.Recommendation = "do_not_follow"
		v.AssessmentReasons = append(v.AssessmentReasons, "当前可用试错预算为0，暂不建议投入")
	}
}
