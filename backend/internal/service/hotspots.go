package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/trendapi"
	"bizpilot/internal/types"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// NewWithRadarClient supports injecting a transport for local acceptance tests.
// Production uses New and the providers' fixed official hosts.
func NewWithRadarClient(repository *repo.Repository, client *trendapi.Client, models ...types.ChatModel) *Service {
	s := New(repository, models...)
	if client != nil {
		s.trendClient = client
	}
	return s
}

func (s *Service) RadarProviders(ctx context.Context, shop uint) (types.Response, error) {
	return response(types.Map{"endpoints": trendapi.Endpoints, "configured": types.Map{"dataxapi": trendapi.Configured("dataxapi"), "feeda": trendapi.Configured("feeda")}, "collection": "one_page_no_auto_retry", "cluster_method": "apparel_dictionary_v1+normalized_title_v1"}, nil)
}
func (s *Service) RadarSources(ctx context.Context, shop uint) (types.Response, error) {
	v, e := s.repo.WithContext(ctx).RadarSources(shop)
	return response(v, e)
}
func (s *Service) CreateRadarSource(ctx context.Context, shop uint, in types.RadarSourceInput, m types.Mutation) (types.MutationResult, error) {
	spec, ok := trendapi.Find(in.Endpoint)
	if !ok {
		return types.MutationResult{}, bad("不支持的数据接口")
	}
	in.Keyword = strings.TrimSpace(in.Keyword)
	if spec.Mode == "monitor" && (utf8.RuneCountInString(in.Keyword) < 2 || utf8.RuneCountInString(in.Keyword) > 60) {
		return types.MutationResult{}, bad("监测关键词需2至60字")
	}
	if spec.Mode == "discover" && in.Keyword != "" {
		return types.MutationResult{}, bad("热榜发现不使用监测关键词")
	}
	if in.IntervalHours == 0 {
		in.IntervalHours = 6
	}
	if in.DailyLimit == 0 {
		in.DailyLimit = 4
	}
	if in.IntervalHours < 1 || in.IntervalHours > 168 || in.DailyLimit < 1 || in.DailyLimit > 12 {
		return types.MutationResult{}, bad("采集间隔需1至168小时，每日上限1至12次")
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if e := tx.LockProfileShop(shop); e != nil {
			return nil, e
		}
		sources, e := tx.RadarSources(shop)
		if e != nil {
			return nil, e
		}
		if len(sources) >= 10 {
			return nil, bad("每店最多10个外部采集源")
		}
		for _, v := range sources {
			if v.Endpoint == in.Endpoint && v.Keyword == in.Keyword {
				return nil, conflict("SOURCE_EXISTS", "该接口和关键词已在采集源中")
			}
		}
		v := types.RadarSource{ShopID: shop, RadarSourceInput: in, Version: 1, NextRunAt: time.Now().Add(time.Duration(in.IntervalHours) * time.Hour)}
		e = tx.CreateRadarSource(&v)
		return &v, e
	})
}
func (s *Service) PatchRadarSource(ctx context.Context, shop, id uint, in types.RadarSourcePatch, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		v, e := tx.RadarSource(shop, id, true)
		if e != nil {
			return nil, e
		}
		if v.Version != in.Version {
			return nil, conflict("VERSION_CONFLICT", "采集源已更新，请刷新")
		}
		if v.LeaseUntil != nil && v.LeaseUntil.After(time.Now()) {
			return nil, conflict("COLLECTION_RUNNING", "采集中，请稍后修改")
		}
		v.Enabled = in.Enabled
		v.BlockedReason = ""
		v.Version++
		v.NextRunAt = time.Now().Add(time.Duration(v.IntervalHours) * time.Hour)
		return &v, tx.SaveRadarSource(&v)
	})
}
func (s *Service) RadarCollections(ctx context.Context, shop uint) (types.Response, error) {
	v, e := s.repo.WithContext(ctx).RadarCollections(shop)
	return response(v, e)
}
func radarDigest(v string) string { sum := sha256.Sum256([]byte(v)); return hex.EncodeToString(sum[:]) }
func normalizeHotTitle(v string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xff01 && r <= 0xff5e {
			r -= 0xfee0
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, v)
}

// Reserve durably before the HTTP call. A replay returns that exact collection;
// uncertain outcomes stay blocked instead of repeating a potentially billed call.
func (s *Service) CollectRadarSource(ctx context.Context, shop, id uint, key string) (types.Response, error) {
	if key == "" || len(key) > 128 {
		return types.Response{}, bad("采集必须提供1至128字节的 Idempotency-Key")
	}
	var source types.RadarSource
	var run types.RadarCollection
	fresh := false
	now := time.Now()
	hash := radarDigest(fmt.Sprintf("%d:%s", id, key))
	e := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		var err error
		source, err = tx.RadarSource(shop, id, true)
		if err != nil {
			return err
		}
		var found bool
		run, found, err = tx.RadarCollectionByKey(shop, hash)
		if err != nil || found {
			return err
		}
		if source.BlockedReason != "" {
			return conflict("SOURCE_BLOCKED", "该采集源已暂停，请先核对供应商账单和错误，再重新启用")
		}
		if source.LeaseUntil != nil && source.LeaseUntil.After(now) {
			return conflict("COLLECTION_RUNNING", "该采集源正在采集")
		}
		pending, err := tx.PendingRadarCollections(shop, id)
		if err != nil {
			return err
		}
		if len(pending) > 0 {
			for _, v := range pending {
				v.Status = "outcome_unknown"
				v.ErrorCode = "INTERRUPTED"
				v.Message = "上次采集中断，请核对供应商账单"
				v.FinishedAt = &now
				if err = tx.SaveRadarCollection(&v); err != nil {
					return err
				}
			}
			source.Enabled = false
			source.LeaseUntil = nil
			source.BlockedReason = "INTERRUPTED"
			return tx.SaveRadarSource(&source)
		}
		if strings.HasPrefix(key, "scheduled-") && (!source.Enabled || source.NextRunAt.After(now)) {
			return conflict("NOT_DUE", "尚未到下一次采集时间或定时已关闭")
		}
		n, err := tx.CountRadarCalls(shop, id, radarDay(now))
		if err != nil {
			return err
		}
		if n >= int64(source.DailyLimit) {
			return conflict("DAILY_COLLECTION_LIMIT", "该采集源已达当日调用上限（含失败和手动采集）")
		}
		until := now.Add(90 * time.Second)
		source.LeaseUntil = &until
		source.LastRunAt = &now
		source.NextRunAt = now.Add(time.Duration(source.IntervalHours) * time.Hour)
		if err = tx.SaveRadarSource(&source); err != nil {
			return err
		}
		run = types.RadarCollection{ShopID: shop, SourceID: id, Key: hash, Status: "running"}
		if err = tx.CreateRadarCollection(&run); err != nil {
			return err
		}
		fresh = true
		return nil
	})
	if e != nil {
		return types.Response{}, e
	}
	if !fresh {
		if run.ID == 0 {
			return types.Response{}, conflict("SOURCE_BLOCKED", "上次采集中断，已暂停该源，请核对账单")
		}
		return response(run, nil)
	}
	spec, _ := trendapi.Find(source.Endpoint)
	result, fetchErr := s.trendClient.Fetch(ctx, spec, source.Keyword, fmt.Sprintf("bizpilot-%d-%d", shop, run.ID))
	// Persist completion even when the browser disconnects after the upstream billed call.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	e = s.repo.WithContext(saveCtx).Transaction(func(tx *repo.Repository) error {
		v, err := tx.RadarSource(shop, id, true)
		if err != nil {
			return err
		}
		finished := time.Now()
		v.LeaseUntil = nil
		run.FinishedAt = &finished
		if fetchErr != nil {
			run.Status = "failed"
			run.ErrorCode = "OUTCOME_UNKNOWN"
			run.Message = "采集结果未知，请核对供应商账单"
			v.Enabled = false
			v.BlockedReason = run.ErrorCode
			var providerErr *trendapi.Error
			if errors.As(fetchErr, &providerErr) {
				run.ErrorCode = providerErr.Code
				run.RequestID = providerErr.RequestID
				run.Message = providerErr.Message
				v.BlockedReason = providerErr.Code
				if !providerErr.Stop {
					v.Enabled = source.Enabled
					v.BlockedReason = ""
					v.NextRunAt = finished.Add(max(providerErr.RetryAfter, time.Hour))
				}
			}
			if run.ErrorCode == "OUTCOME_UNKNOWN" || run.ErrorCode == "INVALID_RESPONSE" {
				run.Status = "outcome_unknown"
			}
		} else {
			run.Status = "completed"
			run.RequestID = result.RequestID
			run.Cost = result.Cost
			run.Currency = result.Currency
			run.HasMore = result.HasMore
			for _, item := range result.Items {
				h := types.RadarHotspot{ShopID: shop, SourceID: id, Identity: radarDigest(item.ID), Title: item.Title, NormalizedTitle: normalizeHotTitle(item.Title), Provider: spec.Provider, Platform: spec.Platform, Mode: spec.Mode, Keyword: source.Keyword, URL: item.URL, Metric: item.Metric, Heat: item.Heat, Rank: item.Rank, FirstSeenAt: result.FetchedAt, LastSeenAt: result.FetchedAt}
				if err = tx.UpsertRadarHotspot(&h); err != nil {
					return err
				}
				snap := types.RadarSnapshot{ShopID: shop, HotspotID: h.ID, CollectionID: run.ID, Heat: item.Heat, Rank: item.Rank, Metric: item.Metric, FetchedAt: result.FetchedAt, PublishedAt: item.PublishedAt, RawItem: item.Raw}
				if err = tx.CreateRadarSnapshot(&snap); err != nil {
					return err
				}
				run.ItemCount++
			}
		}
		v.Version++
		if err = tx.SaveRadarSource(&v); err != nil {
			return err
		}
		return tx.SaveRadarCollection(&run)
	})
	if e != nil {
		return types.Response{}, e
	}
	if fetchErr == nil {
		_, e = s.ScanRadar(saveCtx, shop, types.Mutation{Status: 200})
		if e != nil {
			run.Message = "数据已保存，机会扫描失败，请手动扫描"
		}
	}
	return response(run, nil)
}

func (s *Service) RunRadarCollector(ctx context.Context) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.collectDueRadarSources(ctx)
		}
	}
}
func (s *Service) collectDueRadarSources(ctx context.Context) {
	now := time.Now()
	rows, e := s.repo.WithContext(ctx).DueRadarSources(now)
	if e != nil {
		return
	}
	for _, v := range rows {
		if ctx.Err() != nil {
			return
		}
		spec, ok := trendapi.Find(v.Endpoint)
		if !ok || !trendapi.Configured(spec.Provider) {
			continue
		}
		_, _ = s.CollectRadarSource(ctx, v.ShopID, v.ID, fmt.Sprintf("scheduled-%d-%d", v.ID, v.NextRunAt.Unix()))
	}
}

func hotspotTrend(h types.RadarHotspot, snapshots []types.RadarSnapshot, now time.Time) types.RadarHotspotDetail {
	v := types.RadarHotspotDetail{RadarHotspot: h, Snapshots: snapshots, SnapshotCount: len(snapshots), TrendStatus: "insufficient", TrendReason: "需至少3个不同时间快照、跨越24小时且同口径，才能比较增长", MatchReasons: []string{}, RelatedProductIDs: []uint{}}
	var coverTime time.Time
	var coverID uint
	for _, snapshot := range snapshots {
		if snapshot.FetchedAt.After(coverTime) || (snapshot.FetchedAt.Equal(coverTime) && snapshot.ID > coverID) {
			if image := trendapi.ImageURL(snapshot.RawItem); image != "" {
				v.ImageURL, coverTime, coverID = image, snapshot.FetchedAt, snapshot.ID
			}
		}
	}
	v.Category, v.Tags = apparelTopic(h.Title)
	v.ClusterKey = v.NormalizedTitle
	if v.Category != "" {
		v.ClusterKey = "apparel:" + v.Category
	}
	if now.Sub(h.LastSeenAt) > 48*time.Hour {
		v.TrendStatus = "stale"
		v.TrendReason = "超过48小时未观察到，信号已过期"
		return v
	}
	// Ignore duplicate provider cached timestamps and old snapshots; compare one metric only.
	ordered := append([]types.RadarSnapshot(nil), snapshots...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].FetchedAt.Before(ordered[j].FetchedAt) })
	valid := []types.RadarSnapshot{}
	for _, r := range ordered {
		if r.Metric != h.Metric || r.Heat == nil || r.FetchedAt.Before(now.Add(-14*24*time.Hour)) || r.FetchedAt.After(now.Add(time.Minute)) {
			continue
		}
		if len(valid) == 0 || r.FetchedAt.Sub(valid[len(valid)-1].FetchedAt) >= time.Hour {
			valid = append(valid, r)
		}
	}
	if len(valid) < 3 || valid[len(valid)-1].FetchedAt.Sub(valid[0].FetchedAt) < 24*time.Hour {
		return v
	}
	base := *valid[0].Heat
	if base < 5 {
		v.TrendReason = "零基数或低基数，不判定增长"
		return v
	}
	growth := (*valid[len(valid)-1].Heat - base) / base
	v.Growth = &growth
	if growth >= .3 && *valid[len(valid)-1].Heat >= *valid[len(valid)-2].Heat {
		v.TrendStatus = "rising"
		v.TrendReason = "同来源热度较观察起点增长至少30%，最近一次未回落"
	} else {
		v.TrendStatus = "observing"
		v.TrendReason = "同来源快照尚未达到持续上升门槛"
	}
	return v
}
func hotspotMatch(v *types.RadarHotspotDetail, profile types.StoreProfile, products []types.ProductMetrics) {
	text := normalizeHotTitle(v.Title)
	terms := strings.FieldsFunc(profile.MainCategories+" "+profile.StylePositioning+" "+profile.TargetCustomer, func(r rune) bool { return strings.ContainsRune(" ,，、;；/|\n", r) })
	if v.Keyword != "" {
		terms = append(terms, v.Keyword)
	}
	seen := map[string]bool{}
	for _, t := range terms {
		t = normalizeHotTitle(t)
		if utf8.RuneCountInString(t) >= 2 && strings.Contains(text, t) && !seen[t] {
			v.MatchReasons = append(v.MatchReasons, "热点包含店铺/监测关键词「"+t+"」")
			seen[t] = true
		}
	}
	for _, p := range products {
		category, _ := apparelTopic(p.Title)
		t := normalizeHotTitle(p.Title)
		if utf8.RuneCountInString(t) >= 2 && (strings.Contains(text, t) || strings.Contains(t, text)) {
			v.RelatedProductIDs = append(v.RelatedProductIDs, p.ProductID)
			v.MatchReasons = append(v.MatchReasons, "关联本店商品「"+p.Title+"」")
		} else if category != "" && category == v.Category {
			v.RelatedProductIDs = append(v.RelatedProductIDs, p.ProductID)
			v.MatchReasons = append(v.MatchReasons, "服装词典同品类「"+v.Category+"」关联商品「"+p.Title+"」")
		}
	}
}
func (s *Service) RadarHotspots(ctx context.Context, shop uint) (types.Response, error) {
	v := []types.RadarHotspotDetail{}
	e := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		rows, e := tx.RadarHotspots(shop)
		if e != nil {
			return e
		}
		profile, e := tx.GetStoreProfile(shop)
		if e != nil {
			return e
		}
		products, e := productMetrics(tx, shop, metricWindow(7, time.Now()))
		if e != nil {
			return e
		}
		for _, h := range rows {
			snap, e := tx.RadarSnapshots(shop, h.ID)
			if e != nil {
				return e
			}
			d := hotspotTrend(h, snap, time.Now())
			hotspotMatch(&d, profile, products)
			hotspotGate(&d)
			v = append(v, d)
		}
		return nil
	})
	return response(v, e)
}
