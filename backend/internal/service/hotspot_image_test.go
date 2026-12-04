package service

import (
	"bizpilot/internal/types"
	"testing"
	"time"
)

func TestHotspotCoverUsesLatestAvailableSnapshot(t *testing.T) {
	now := time.Now()
	rows := []types.RadarSnapshot{
		{ID: 2, FetchedAt: now.Add(-time.Hour), RawItem: `{"image_url":"https://cdn.example/new.jpg"}`},
		{ID: 1, FetchedAt: now.Add(-2 * time.Hour), RawItem: `{"image_url":"https://cdn.example/old.jpg"}`},
		{ID: 3, FetchedAt: now, RawItem: `{"title":"no cover"}`},
	}
	detail := hotspotTrend(types.RadarHotspot{LastSeenAt: now}, rows, now)
	if detail.ImageURL != "https://cdn.example/new.jpg" || detail.TrendStatus != "insufficient" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}
