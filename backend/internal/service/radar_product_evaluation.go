package service

import (
	"bizpilot/internal/types"
	"fmt"
)

// One evaluation drives both eligibility and its explanation in the scan report.
func evaluateRadarProduct(p types.ProductMetrics, total int64) types.RadarProductEvaluation {
	v := types.RadarProductEvaluation{ProductID: p.ProductID, Title: p.Title, CurrentUnits: p.CurrentUnits, PreviousUnits: p.PreviousUnits, UnitsGrowth: p.UnitsGrowth, Reasons: []string{}}
	if total > 0 {
		v.SalesShare = float64(p.CurrentUnits) / float64(total)
	}
	growth := p.PreviousUnits >= 5 && p.CurrentUnits >= 5 && p.UnitsGrowth != nil && *p.UnitsGrowth >= .5
	bestseller := p.CurrentUnits >= 20 && v.SalesShare >= .2
	if growth {
		v.SignalTier = "established"
		v.MatchedKind = "internal_growth"
		v.Reasons = append(v.Reasons, "命中销量增长：两期至少5件，增幅达到50%")
	} else if bestseller {
		v.SignalTier = "established"
		v.MatchedKind = "internal_bestseller"
		v.Reasons = append(v.Reasons, "命中畅销：本期至少20件，成交件数占比达到20%")
	}
	if v.MatchedKind != "" {
		return v
	}
	// Small-shop signals remain explicitly provisional; a high percentage alone is insufficient.
	if p.CurrentUnits >= 5 && p.CurrentUnits-p.PreviousUnits >= 3 && (p.PreviousUnits == 0 || p.UnitsGrowth != nil && *p.UnitsGrowth >= .5) {
		v.MatchedKind = "internal_growth"
		v.SignalTier = "watch"
		v.Reasons = append(v.Reasons, fmt.Sprintf("低样本上升观察：%d→%d件，净增%d件；未达原增长样本门槛，需继续积累成交", p.PreviousUnits, p.CurrentUnits, p.CurrentUnits-p.PreviousUnits))
		return v
	}
	if total >= 10 && p.CurrentUnits >= 5 && p.CurrentUnits >= p.PreviousUnits && v.SalesShare >= .2 {
		v.MatchedKind = "internal_bestseller"
		v.SignalTier = "watch"
		v.Reasons = append(v.Reasons, fmt.Sprintf("小店相对畅销观察：本期%d件，占比%.1f%%；尚未达20件畅销门槛", p.CurrentUnits, v.SalesShare*100))
		return v
	}
	switch {
	case p.CurrentUnits == 0:
		v.Reasons = append(v.Reasons, "本期无成交，未形成销量增长信号")
	case p.PreviousUnits < 5:
		v.Reasons = append(v.Reasons, fmt.Sprintf("上期%d件，低于增长检测所需的5件基线；增幅仅供观察", p.PreviousUnits))
	case p.CurrentUnits < 5:
		v.Reasons = append(v.Reasons, fmt.Sprintf("本期%d件，低于增长检测所需的5件样本", p.CurrentUnits))
	case p.UnitsGrowth == nil:
		v.Reasons = append(v.Reasons, "增长基线不足，无法判定增幅")
	default:
		v.Reasons = append(v.Reasons, fmt.Sprintf("销量增幅%.1f%%，未达50%%", *p.UnitsGrowth*100))
	}
	if p.CurrentUnits < 20 {
		v.Reasons = append(v.Reasons, fmt.Sprintf("本期%d件，未达畅销门槛20件", p.CurrentUnits))
	} else {
		v.Reasons = append(v.Reasons, fmt.Sprintf("成交件数占比%.1f%%，未达畅销门槛20%%", v.SalesShare*100))
	}
	return v
}
