package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const radarRuleVersion = "radar-rules-v3"

func radarMeta() types.Map {
	return types.Map{"rule_version": radarRuleVersion, "external_source_mode": "api_and_manual", "external_fetch": true, "evidence_detail_limit": 30, "topic_history_days": 60, "probability": "not_estimated", "money_unit": "cent", "currency": "CNY"}
}
func safeSourceURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, e := url.Parse(raw)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && len(raw) <= 2000
}
func radarDay(t time.Time) time.Time {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	v := t.In(loc)
	return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, loc)
}
func trendAnalysis(rows []types.RadarObservation, now time.Time) types.TrendAnalysis {
	// Use completed calendar days only; a partial current day is not comparable.
	end := radarDay(now)
	start := end.AddDate(0, 0, -7)
	previous := start.AddDate(0, 0, -7)
	a := types.TrendAnalysis{WindowDays: 7, StartAt: start, EndAt: end, PreviousStartAt: previous, Status: "insufficient_samples", Reason: "每个等长7天窗口至少需要3个已完成日期的同口径观测"}
	var current, prior []float64
	for _, r := range rows {
		if r.ObservedAt.Before(previous) || !r.ObservedAt.Before(end) {
			continue
		}
		if r.ObservedAt.Before(start) {
			prior = append(prior, r.Value)
		} else {
			current = append(current, r.Value)
		}
	}
	a.CurrentSamples = len(current)
	a.PreviousSamples = len(prior)
	mean := func(v []float64) *float64 {
		if len(v) == 0 {
			return nil
		}
		sum := 0.0
		for _, x := range v {
			sum += x
		}
		n := sum / float64(len(v))
		return &n
	}
	a.CurrentMean = mean(current)
	a.PreviousMean = mean(prior)
	if len(current) < 3 || len(prior) < 3 {
		return a
	}
	if *a.PreviousMean == 0 {
		a.Status = "no_baseline"
		a.Reason = "上期均值为0，增长率和Z分数未知，不判趋势"
		return a
	}
	growth := (*a.CurrentMean - *a.PreviousMean) / *a.PreviousMean
	a.Growth = &growth
	variance := 0.0
	for _, v := range prior {
		variance += math.Pow(v-*a.PreviousMean, 2)
	}
	variance /= float64(len(prior))
	if variance > 0 {
		z := (*a.CurrentMean - *a.PreviousMean) / math.Sqrt(variance)
		a.ZScore = &z
	}
	a.Status = "stable"
	a.Reason = "均值增长未达到30%"
	if *a.PreviousMean < 5 {
		a.Status = "low_baseline"
		a.Reason = "上期均值低于5个观测单位，低基数不判趋势"
		return a
	}
	if growth >= 0.30 {
		a.Status = "rising"
		a.Reason = "本期均值较上期增长至少30%，每期至少3个观测"
		a.Eligible = true
	}
	if variance == 0 {
		a.Reason += "；上期方差为0，Z分数未知"
	}
	return a
}
func (s *Service) CreateRadarTopic(ctx context.Context, shop uint, in types.RadarTopicInput, m types.Mutation) (types.MutationResult, error) {
	for _, v := range []*string{&in.Name, &in.SourceName, &in.MetricName, &in.Unit} {
		*v = strings.TrimSpace(*v)
		if *v == "" || utf8.RuneCountInString(*v) > 100 {
			return types.MutationResult{}, bad("主题、来源名称、观测指标及单位必填，最多100字")
		}
	}
	if len(in.Keywords) < 1 || len(in.Keywords) > 10 || !safeSourceURL(in.SourceURL) {
		return types.MutationResult{}, bad("填写1至10个匹配关键词及有效http(s)来源链接")
	}
	seen := map[string]bool{}
	keywords := []string{}
	for _, k := range in.Keywords {
		k = strings.ToLower(strings.TrimSpace(k))
		if utf8.RuneCountInString(k) < 2 || utf8.RuneCountInString(k) > 30 {
			return types.MutationResult{}, bad("关键词长度2至30字")
		}
		if !seen[k] {
			keywords = append(keywords, k)
			seen[k] = true
		}
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		topics, err := tx.RadarTopics(shop)
		if err != nil {
			return nil, err
		}
		if len(topics) >= 50 {
			return nil, conflict("TOPIC_LIMIT", "首版每店最多50个观察主题")
		}
		for _, t := range topics {
			if t.Name == in.Name {
				return nil, conflict("DUPLICATE_TOPIC", "该主题名称已存在")
			}
		}
		v := types.RadarTopic{ShopID: shop, Name: in.Name, Keywords: keywords, SourceName: in.SourceName, SourceURL: in.SourceURL, MetricName: in.MetricName, Unit: in.Unit}
		err = tx.CreateRadarTopic(&v)
		return &v, err
	})
}
func (s *Service) ListRadarTopics(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q); err != nil {
		return types.Response{}, err
	}
	v, err := s.repo.WithContext(ctx).RadarTopics(shop)
	return types.Response{Data: v, Meta: radarMeta()}, err
}
func (s *Service) GetRadarTopic(ctx context.Context, shop, id uint) (types.Response, error) {
	var result types.RadarTopicDetail
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		t, err := tx.GetRadarTopic(shop, id)
		if err != nil {
			return err
		}
		now := time.Now()
		rows, err := tx.RadarObservations(shop, id, radarDay(now).AddDate(0, 0, -60))
		result = types.RadarTopicDetail{RadarTopic: t, Observations: rows, Analysis: trendAnalysis(rows, now)}
		return err
	})
	return types.Response{Data: result, Meta: radarMeta()}, err
}
func (s *Service) AddRadarObservation(ctx context.Context, shop, topic uint, in types.RadarObservationInput, m types.Mutation) (types.MutationResult, error) {
	now := time.Now()
	if in.ObservedAt.IsZero() || in.ObservedAt.After(now) || in.ObservedAt.Before(radarDay(now).AddDate(0, 0, -60)) || in.Value == nil || math.IsNaN(*in.Value) || math.IsInf(*in.Value, 0) || *in.Value < 0 || *in.Value > 1e12 || !safeSourceURL(in.SourceURL) || utf8.RuneCountInString(in.Note) > 1000 {
		return types.MutationResult{}, bad("观测需为最近60天非未来日期、0至1e12数值及有效来源链接")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		t, err := tx.GetRadarTopic(shop, topic)
		if err != nil {
			return nil, err
		}
		source := in.SourceURL
		if source == "" {
			source = t.SourceURL
		}
		v := types.RadarObservation{ShopID: shop, TopicID: topic, ObservedAt: radarDay(in.ObservedAt), Value: *in.Value, SourceURL: source, Note: strings.TrimSpace(in.Note), SourceMode: "manual_unverified"}
		err = tx.CreateRadarObservation(&v)
		return &v, err
	})
}
func (s *Service) GetRadarObservation(ctx context.Context, shop, topic, id uint) (types.Response, error) {
	v, err := s.repo.WithContext(ctx).GetRadarObservation(shop, topic, id)
	return types.Response{Data: v, Meta: radarMeta()}, err
}
func validOpportunityStatus(s string) bool {
	return s == "discovered" || s == "watching" || s == "investigating" || s == "validating" || s == "archived"
}
func (s *Service) ListOpportunities(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "status", "page", "page_size", "origin", "tier"); err != nil {
		return types.Response{}, err
	}
	status := q.Query("status")
	if status != "" && !validOpportunityStatus(status) {
		return types.Response{}, bad("机会状态无效")
	}
	opt, err := options(q, map[string]string{"id": "id", "created_at": "created_at"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	origin := q.Query("origin")
	if origin != "" && origin != "internal" && origin != "external" {
		return types.Response{}, bad("origin需internal或external")
	}
	tier := q.Query("tier")
	if tier != "" && tier != "watch" && tier != "established" {
		return types.Response{}, bad("tier需watch或established")
	}
	rows, page, err := s.repo.WithContext(ctx).ListRadarOpportunities(shop, status, origin, opt, tier)
	return types.Response{Data: rows, Pagination: &page, Meta: radarMeta()}, err
}
func (s *Service) GetOpportunity(ctx context.Context, shop, id uint) (types.Response, error) {
	var v types.OpportunityDetail
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		var e error
		v, e = opportunityDetail(tx, shop, id)
		return e
	})
	return types.Response{Data: v, Meta: radarMeta()}, err
}
func opportunityDetail(tx *repo.Repository, shop, id uint) (types.OpportunityDetail, error) {
	var v types.OpportunityDetail
	o, err := tx.GetOpportunity(shop, id, false)
	if err != nil {
		return v, err
	}
	v.Opportunity = o
	v.ActionPlans, err = tx.OpportunityDecisions(shop, id)
	if err != nil {
		return v, err
	}
	v.Evidence, v.EvidenceTotal, err = tx.OpportunityEvidence(shop, id)
	if err != nil {
		return v, err
	}
	v.Tasks, err = tx.OpportunityTasks(shop, id)
	if err != nil {
		return v, err
	}
	profile, err := tx.GetStoreProfile(shop)
	v.StoreProfile = profileView(profile)
	if err != nil {
		return v, err
	}
	now := time.Now()
	products, e := productMetrics(tx, shop, metricWindow(7, now))
	if e != nil {
		return v, e
	}
	v.ExternalSources = []types.RadarHotspotDetail{}
	if o.Kind == "external_hotspot" {
		h, e := tx.RadarHotspot(shop, o.SourceID)
		if e != nil {
			return v, e
		}
		_, details, e := radarGroup(tx, shop, h, profile, products, now)
		if e != nil {
			return v, e
		}
		for i := range details {
			if len(details[i].Snapshots) > 6 {
				details[i].Snapshots = details[i].Snapshots[:6]
			}
		}
		v.ExternalSources = details
		if len(details) > 0 {
			v.Hotspot = &details[0]
		}
	}
	if e = buildRadarDossier(tx, shop, &v, products); e != nil {
		return v, e
	}
	return v, nil
}
func (s *Service) PatchOpportunity(ctx context.Context, shop, id uint, in types.OpportunityPatch, m types.Mutation) (types.MutationResult, error) {
	if !validOpportunityStatus(in.Status) || in.Status == "validating" {
		return types.MutationResult{}, bad("状态支持discovered/watching/investigating/archived；创建验证任务后进入validating")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		v, err := tx.GetOpportunity(shop, id, true)
		if err != nil {
			return nil, err
		}
		if v.Version != in.Version {
			return nil, conflict("OPPORTUNITY_VERSION_CONFLICT", "机会已更新，请刷新")
		}
		err = tx.UpdateOpportunity(&v, map[string]any{"status": in.Status, "version": v.Version + 1})
		return &v, err
	})
}
func (s *Service) AddOpportunityEvidence(ctx context.Context, shop, id uint, in types.OpportunityEvidenceInput, m types.Mutation) (types.MutationResult, error) {
	in.Text = strings.TrimSpace(in.Text)
	if (in.Kind != "support" && in.Kind != "counter") || in.Text == "" || utf8.RuneCountInString(in.Text) > 2000 || utf8.RuneCountInString(in.SourceName) > 100 || !safeSourceURL(in.SourceURL) || in.ObservedAt.IsZero() || in.ObservedAt.After(time.Now()) {
		return types.MutationResult{}, bad("支持/反证、说明及非未来观测时间必填，来源须为有效http(s)链接")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if _, err := tx.GetOpportunity(shop, id, true); err != nil {
			return nil, err
		}
		v := types.OpportunityEvidence{ShopID: shop, OpportunityID: id, Kind: in.Kind, Text: in.Text, SourceName: in.SourceName, SourceURL: in.SourceURL, ObservedAt: in.ObservedAt, SourceMode: "manual_unverified"}
		err := tx.CreateOpportunityEvidence(&v)
		return &v, err
	})
}
func (s *Service) GetOpportunityEvidence(ctx context.Context, shop, id, evidence uint) (types.Response, error) {
	v, err := s.repo.WithContext(ctx).GetOpportunityEvidence(shop, id, evidence)
	return types.Response{Data: v, Meta: radarMeta()}, err
}

func (s *Service) ScanRadar(ctx context.Context, shop uint, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		now := time.Now()
		window := metricWindow(7, now)
		result := types.RadarScanResult{ScannedAt: now, RuleVersion: radarRuleVersion, Window: window, InternalEvaluations: []types.RadarProductEvaluation{}}
		rows, err := productMetrics(tx, shop, window)
		if err != nil {
			return nil, err
		}
		profile, err := tx.GetStoreProfile(shop)
		if err != nil {
			return nil, err
		}
		topics, err := tx.RadarTopics(shop)
		if err != nil {
			return nil, err
		}
		if err = tx.DeactivateRadarCandidates(shop, now); err != nil {
			return nil, err
		}
		save := func(o types.Opportunity, e types.OpportunityEvidence) error {
			o.ShopID = shop
			o.Status = "discovered"
			o.Version = 1
			o.RuleVersion = radarRuleVersion
			o.SignalActive = true
			o.LastScannedAt = now
			if err := tx.SaveRadarCandidate(&o); err != nil {
				return err
			}
			e.ShopID = shop
			e.OpportunityID = o.ID
			e.ObservedAt = now
			return tx.CreateOpportunityEvidence(&e)
		}
		totalUnits := int64(0)
		for _, r := range rows {
			totalUnits += r.CurrentUnits
		}
		for _, r := range rows {
			evaluation := evaluateRadarProduct(r, totalUnits)
			result.InternalEvaluations = append(result.InternalEvaluations, evaluation)
			if evaluation.MatchedKind == "" {
				continue
			}
			kind, label := "internal_bestseller", "店内畅销"
			summary := fmt.Sprintf("最近7天成交%d件，占全店件数%.1f%%；现货%d件", r.CurrentUnits, float64(r.CurrentUnits)*100/float64(totalUnits), r.Stock)
			if evaluation.MatchedKind == "internal_growth" {
				kind, label = "internal_growth", "店内销量增长"
				if r.UnitsGrowth != nil {
					summary = fmt.Sprintf("等长7天销量 %d→%d 件，增长%.1f%%；当前现货%d件，已建档零库存规格%d个", r.PreviousUnits, r.CurrentUnits, *r.UnitsGrowth*100, r.Stock, r.ZeroStockSKUs)
				} else {
					summary = fmt.Sprintf("等长7天销量 %d→%d 件，增长基线不足；当前现货%d件", r.PreviousUnits, r.CurrentUnits, r.Stock)
				}
			}
			id := r.ProductID
			o := types.Opportunity{Kind: kind, SourceID: id, ProductID: &id, Title: r.Title + " · " + label, MatchReasons: []string{"来自本店实际销售商品"}, SignalSummary: summary}
			profit, profitErr := profitSnapshot(tx, shop, types.TimeRange{Start: metricWindow(7, now).Start, End: now}, id, nil)
			if profitErr != nil {
				return nil, profitErr
			}
			o.OpportunityAssessment = internalAssessment(profit, profileView(profile))
			o.SignalTier = evaluation.SignalTier
			o.EntryMode = "auto"
			if evaluation.SignalTier == "watch" {
				if o.Recommendation == "follow_up" {
					o.Recommendation = "observe"
				}
				o.AssessmentReasons = append(o.AssessmentReasons, evaluation.Reasons...)
				o.Risks = append(o.Risks, "小样本信号尚未达到原热点门槛，不能据此扩大采购")
				o.Title = r.Title + " · 观察线索"
				o.SignalSummary = evaluation.Reasons[0]
			}
			if evaluation.SignalTier == "watch" {
				result.InternalWatch++
			} else {
				result.InternalEstablished++
			}
			e := types.OpportunityEvidence{Kind: "support", Text: summary + "。窗口截至" + now.Format(time.RFC3339) + "；成交未扣退款，不等于未来需求或销售毛利。", SourceName: "本店已成交订单快照", SourceMode: "internal_metric"}
			if err = save(o, e); err != nil {
				return nil, err
			}
			result.InternalCandidates++
		}
		corpus := strings.ToLower(profile.TargetCustomer + " " + profile.MainCategories + " " + profile.StylePositioning)
		for _, r := range rows {
			corpus += " " + strings.ToLower(r.Title)
		}
		for _, t := range topics {
			obs, err := tx.RadarObservations(shop, t.ID, radarDay(now).AddDate(0, 0, -14))
			if err != nil {
				return nil, err
			}
			a := trendAnalysis(obs, now)
			if !a.Eligible {
				result.InsufficientTopics++
				continue
			}
			matches := []string{}
			for _, k := range t.Keywords {
				if strings.Contains(corpus, k) {
					matches = append(matches, "关键词「"+k+"」命中店铺画像或在售商品")
				}
			}
			if len(matches) == 0 {
				result.UnmatchedTopics++
				continue
			}
			summary := fmt.Sprintf("%s：%s均值 %.2f→%.2f %s，增长%.1f%%；样本%d/%d天", t.Name, t.MetricName, *a.PreviousMean, *a.CurrentMean, t.Unit, *a.Growth*100, a.PreviousSamples, a.CurrentSamples)
			o := types.Opportunity{Kind: "external_trend", SourceID: t.ID, Title: t.Name + " · 外部趋势待验证", MatchReasons: matches, SignalSummary: summary}
			o.OpportunityAssessment = types.OpportunityAssessment{Recommendation: "observe", AssessmentReasons: []string{"手工外部来源未自动核验，先调查"}, Risks: []string{"热度不代表需求；采购报价及交期待确认"}}
			e := types.OpportunityEvidence{Kind: "support", Text: summary + "。" + a.Reason + "；窗口" + a.PreviousStartAt.Format("2006-01-02") + "至" + a.EndAt.Format("2006-01-02") + "，仅手工来源观测，未自动核验，热度不等于购买需求。", SourceName: t.SourceName, SourceURL: t.SourceURL, SourceMode: "manual_unverified"}
			if err = save(o, e); err != nil {
				return nil, err
			}
			result.ExternalCandidates++
		}
		hotspots, e := tx.RadarHotspots(shop)
		if e != nil {
			return nil, e
		}
		result.ExternalPoolCount = len(hotspots)
		groups := map[string]bool{}
		for _, h := range hotspots {
			groupKey := h.NormalizedTitle
			if h.Mode == "monitor" {
				groupKey = h.Platform + ":" + h.Identity
			}
			if groups[groupKey] {
				continue
			}
			groups[groupKey] = true
			o, eligible, e := externalGroupCandidate(tx, shop, h, profile, rows, now)
			if e != nil {
				return nil, e
			}
			if !eligible {
				result.ExternalFiltered++
				continue
			}
			evidence := types.OpportunityEvidence{Kind: "support", Text: o.SignalSummary + "；平台热度不等于本店购买需求。", SourceName: "同名热点来源组，详见各来源快照", SourceMode: "external_api"}
			if e = save(o, evidence); e != nil {
				return nil, e
			}
			result.ExternalCandidates++
		}
		return &result, nil
	})
}
func (s *Service) OpportunityToTask(ctx context.Context, shop, id uint, in types.BusinessTaskInput, m types.Mutation) (types.MutationResult, error) {
	// The resource is the same task exposed by /business-tasks/{id}.
	m.Path = fmt.Sprintf("/api/v1/shops/%d/business-tasks", shop)
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		o, err := tx.GetOpportunity(shop, id, true)
		if err != nil {
			return nil, err
		}
		if o.Status == "archived" {
			return nil, conflict("OPPORTUNITY_ARCHIVED", "请先恢复已归档机会")
		}
		if o.ProductID != nil && *o.ProductID != in.ProductID {
			return nil, bad("店内机会的验证商品必须与信号商品一致")
		}
		tasks, err := tx.OpportunityTasks(shop, id)
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			if t.Status != "completed" && t.Status != "canceled" {
				return nil, conflict("ACTIVE_VALIDATION_EXISTS", "已有未结束验证任务，请打开该任务")
			}
		}
		task, err := createBusinessTask(tx, shop, in, "opportunity", id)
		if err != nil {
			return nil, err
		}
		if err = tx.UpdateOpportunity(&o, map[string]any{"status": "validating", "version": o.Version + 1}); err != nil {
			return nil, err
		}
		return &task, nil
	})
}
