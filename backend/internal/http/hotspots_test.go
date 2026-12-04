package http

import (
	"bizpilot/internal/types"
	"fmt"
	"testing"
)

func TestRadarSourceRoutesIsolationAndNoSecretExposure(t *testing.T) {
	_, r, shop, foreign := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	other := fmt.Sprintf("/api/v1/shops/%d", foreign.ID)
	call(t, r, "GET", base+"/radar/providers", nil, "", 200)
	body := map[string]any{"endpoint": "datax_xhs_search", "keyword": "工装", "interval_hours": 6, "daily_limit": 4, "enabled": false}
	created := call(t, r, "POST", base+"/radar/sources", body, "source-key", 201)
	source := dataAs[types.RadarSource](t, created)
	replay := dataAs[types.RadarSource](t, call(t, r, "POST", base+"/radar/sources", body, "source-key", 201))
	if source.ID != replay.ID {
		t.Fatal("duplicate source on replay")
	}
	call(t, r, "POST", base+"/radar/sources", body, "different-key", 409)
	call(t, r, "POST", base+"/radar/sources", map[string]any{"endpoint": "https://attacker.example"}, "", 400)
	call(t, r, "POST", base+"/radar/sources", map[string]any{"endpoint": "datax_xhs_search"}, "", 400)
	path := fmt.Sprintf("/radar/sources/%d", source.ID)
	call(t, r, "PATCH", other+path, map[string]any{"version": 1, "enabled": true}, "", 404)
	call(t, r, "POST", other+path+"/collections", map[string]any{}, "foreign-collect", 404)
	call(t, r, "POST", base+path+"/collections", map[string]any{}, "", 400)
	call(t, r, "PATCH", base+path, map[string]any{"version": 1, "enabled": true}, "enable", 200)
	call(t, r, "PATCH", base+path, map[string]any{"version": 1, "enabled": false}, "", 409)
	call(t, r, "GET", base+"/radar/hotspots", nil, "", 200)
	call(t, r, "GET", base+"/radar/collections", nil, "", 200)
	call(t, r, "GET", base+"/opportunities?origin=internal", nil, "", 200)
	call(t, r, "GET", base+"/opportunities?origin=external", nil, "", 200)
	call(t, r, "GET", base+"/opportunities?origin=invalid", nil, "", 400)
}
