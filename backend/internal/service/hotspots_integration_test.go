package service

import (
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/repo"
	"bizpilot/internal/trendapi"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type radarTransport func(*http.Request) (*http.Response, error)

func (f radarTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRadarCollectionPersistenceAndBillingReplay(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_RADAR_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated radar test database required")
	}
	database, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	connection, _ := database.DB()
	defer connection.Close()
	var name string
	database.Raw("SELECT current_database()").Scan(&name)
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("isolated database required")
	}
	if e = dbpkg.AutoMigrate(database); e != nil {
		t.Fatal(e)
	}
	shop := types.Shop{Name: "采集持久化测试", Type: types.ClothingShop}
	if e = database.Create(&shop).Error; e != nil {
		t.Fatal(e)
	}
	budget, reserve := int64(10000), int64(0)
	profile := types.StoreProfile{ShopID: shop.ID, StoreProfileFields: types.StoreProfileFields{MainCategories: "工装", AvailableCash: &budget, MinimumCashReserve: &reserve, MaxTrialBudget: &budget}}
	if e = database.Create(&profile).Error; e != nil {
		t.Fatal(e)
	}
	s := New(repo.New(database))
	s.trendClient = trendapi.New()
	s.trendClient.Key = func(string) string { return "fixture-only-key" }
	var calls atomic.Int32
	status := 200
	s.trendClient.HTTP = &http.Client{Transport: radarTransport(func(r *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "bizpilot-") {
			t.Error("no upstream billing key")
		}
		fetched := time.Now().Add(time.Duration(n-3) * 13 * time.Hour).UTC().Format(time.RFC3339)
		body := fmt.Sprintf(`{"code":"ok","request_id":"receipt-%d","data":{"items":[{"id":"cargo","name":"工装裤","heat":%d,"cover":{"url_list":["https://cdn.example/cargo.jpg"]}}]},"meta":{"fetched_at":"%s","billing":{"amount":"0.002","currency":"USD"}}}`, n, 10*n, fetched)
		if status != 200 {
			body = `{"code":"insufficient_balance","message":"fixture-only-key"}`
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	source := types.RadarSource{ShopID: shop.ID, RadarSourceInput: types.RadarSourceInput{Endpoint: "datax_douyin_hot", IntervalHours: 6, DailyLimit: 4}, Version: 1}
	if e = database.Create(&source).Error; e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		v, e := s.CollectRadarSource(ctx, shop.ID, source.ID, fmt.Sprintf("capture-%d", i))
		if e != nil {
			t.Fatal(e)
		}
		run := v.Data.(types.RadarCollection)
		if run.Status != "completed" || run.ItemCount != 1 {
			t.Fatalf("collection failed %+v", run)
		}
	}
	v, e := s.CollectRadarSource(ctx, shop.ID, source.ID, "capture-1")
	if e != nil || v.Data.(types.RadarCollection).RequestID != "receipt-1" || calls.Load() != 3 {
		t.Fatalf("replay charged again %v %v", v, e)
	}
	restarted := New(repo.New(database))
	hot, e := restarted.RadarHotspots(ctx, shop.ID)
	if e != nil {
		t.Fatal(e)
	}
	hs := hot.Data.([]types.RadarHotspotDetail)
	if len(hs) != 1 || len(hs[0].Snapshots) != 3 || hs[0].TrendStatus != "rising" {
		t.Fatalf("history did not survive restart %+v", hs)
	}
	if hs[0].ImageURL != "https://cdn.example/cargo.jpg" {
		t.Fatalf("cover did not survive persistence and restart: %q", hs[0].ImageURL)
	}
	opp, _, e := s.repo.ListRadarOpportunities(shop.ID, "", "external", types.ListOptions{Page: 1, Size: 20, Sort: "id", Order: "asc"})
	if e != nil || len(opp) != 1 || opp[0].Recommendation != "follow_up" {
		t.Fatalf("missing opportunity %+v %v", opp, e)
	}
	detail, e := s.GetOpportunity(ctx, shop.ID, opp[0].ID)
	if e != nil || detail.Data.(types.OpportunityDetail).Hotspot == nil {
		t.Fatalf("Agent lacks evidence %v", e)
	}
	if _, e = s.CollectRadarSource(ctx, shop.ID+10000, source.ID, "cross-shop"); e == nil {
		t.Fatal("cross shop collect allowed")
	}
	status = 402
	failed, e := s.CollectRadarSource(ctx, shop.ID, source.ID, "no-balance")
	if e != nil {
		t.Fatal(e)
	}
	run := failed.Data.(types.RadarCollection)
	if run.Status != "failed" || strings.Contains(run.Message, "fixture-only-key") {
		t.Fatalf("invalid error %+v", run)
	}
	if _, e = s.CollectRadarSource(ctx, shop.ID, source.ID, "retry-402"); e == nil || calls.Load() != 4 {
		t.Fatal("402 retried")
	}
	var saved types.RadarSource
	database.First(&saved, source.ID)
	if saved.Enabled || saved.BlockedReason == "" {
		t.Fatal("source not paused")
	}
	// Pausing and acknowledging a resolved error must not bypass the daily cap.
	saved.BlockedReason = ""
	database.Save(&saved)
	if _, e = s.CollectRadarSource(ctx, shop.ID, source.ID, "over-limit"); e == nil || calls.Load() != 4 {
		t.Fatal("daily cap bypassed")
	}

	// Two browser submissions share one durable collection while the HTTP call is running.
	concurrentSource := types.RadarSource{ShopID: shop.ID, RadarSourceInput: types.RadarSourceInput{Endpoint: "datax_weibo_hot", IntervalHours: 6, DailyLimit: 4}, Version: 1}
	if e = database.Create(&concurrentSource).Error; e != nil {
		t.Fatal(e)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	s.trendClient.HTTP = &http.Client{Transport: radarTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":"ok","data":{"items":[]},"meta":{}}`))}, nil
	})}
	completed := make(chan error, 1)
	go func() {
		_, err := s.CollectRadarSource(ctx, shop.ID, concurrentSource.ID, "double-click")
		completed <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("collector did not start")
	}
	replay, e := s.CollectRadarSource(ctx, shop.ID, concurrentSource.ID, "double-click")
	if e != nil || replay.Data.(types.RadarCollection).Status != "running" {
		t.Fatalf("inflight replay %+v %v", replay, e)
	}
	if _, e = s.CollectRadarSource(ctx, shop.ID, concurrentSource.ID, "second-click"); e == nil {
		t.Fatal("concurrent duplicate HTTP call allowed")
	}
	close(release)
	if e = <-completed; e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 5 {
		t.Fatal("concurrent collection charged twice")
	}

	// Recover a crashed reservation without issuing another upstream call.
	stale := types.RadarSource{ShopID: shop.ID, RadarSourceInput: types.RadarSourceInput{Endpoint: "datax_douyin_hot", IntervalHours: 6, DailyLimit: 4, Enabled: true}, Version: 1}
	if e = database.Create(&stale).Error; e != nil {
		t.Fatal(e)
	}
	unfinished := types.RadarCollection{ShopID: shop.ID, SourceID: stale.ID, Key: "crashed-reservation", Status: "running"}
	if e = database.Create(&unfinished).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectRadarSource(ctx, shop.ID, stale.ID, "recover-crash"); e == nil {
		t.Fatal("uncertain reservation was retried")
	}
	database.First(&unfinished, unfinished.ID)
	database.First(&stale, stale.ID)
	if unfinished.Status != "outcome_unknown" || stale.Enabled || calls.Load() != 5 {
		t.Fatal("crash was not stopped safely")
	}

	t.Setenv("DATAXAPI_API_KEY", "fixture-scheduler-only")
	s.trendClient.HTTP = &http.Client{Transport: radarTransport(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"code":"ok","data":{"items":[]},"meta":{}}`))}, nil
	})}
	due := types.RadarSource{ShopID: shop.ID, RadarSourceInput: types.RadarSourceInput{Endpoint: "datax_douyin_hot", Enabled: true, DailyLimit: 4, IntervalHours: 6}, Version: 1, NextRunAt: time.Now().Add(-time.Minute)}
	if e = database.Create(&due).Error; e != nil {
		t.Fatal(e)
	}
	s.collectDueRadarSources(ctx)
	s.collectDueRadarSources(ctx)
	if calls.Load() != 6 {
		t.Fatal("worker did not collect exactly one due source")
	}
	database.First(&due, due.ID)
	if !due.NextRunAt.After(time.Now()) {
		t.Fatal("worker did not advance schedule")
	}
	expired := time.Now().Add(-time.Minute)
	interrupted := types.RadarSource{ShopID: shop.ID, RadarSourceInput: types.RadarSourceInput{Endpoint: "datax_douyin_hot", DailyLimit: 4, IntervalHours: 6}, Version: 1, NextRunAt: time.Now().Add(6 * time.Hour), LeaseUntil: &expired}
	if e = database.Create(&interrupted).Error; e != nil {
		t.Fatal(e)
	}
	leftover := types.RadarCollection{ShopID: shop.ID, SourceID: interrupted.ID, Key: "expired-manual-lease", Status: "running"}
	if e = database.Create(&leftover).Error; e != nil {
		t.Fatal(e)
	}
	s.collectDueRadarSources(ctx)
	database.First(&leftover, leftover.ID)
	if leftover.Status != "outcome_unknown" || calls.Load() != 6 {
		t.Fatal("worker failed to recover expired manual lease without spending")
	}
}
