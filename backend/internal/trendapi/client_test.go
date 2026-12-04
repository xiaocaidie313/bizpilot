package trendapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixtureClient(t *testing.T, body string, status int, check func(*http.Request)) *Client {
	t.Helper()
	c := New()
	c.Key = func(string) string { return "test-secret-do-not-echo" }
	c.HTTP = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		check(r)
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	return c
}
func TestDataXContractAndNoPagination(t *testing.T) {
	calls := 0
	c := fixtureClient(t, `{"code":"ok","request_id":"receipt","data":{"items":[{"id":"t1","name":"工装裤","heat":120,"rank":2},{"id":"t1","name":"工装裤","heat":120}]},"page":{"next_cursor":"paid-next"},"meta":{"fetched_at":"2026-12-03T08:00:00Z","billing":{"amount":"0.002","currency":"USD"}}}`, 200, func(r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test-secret-do-not-echo" || r.Header.Get("Idempotency-Key") != "stable" || r.Header.Get("X-Max-Price") != "0.002" {
			t.Fatal("billing/auth headers missing")
		}
		if r.Method != "GET" || r.URL.Query().Get("board") != "hot_search" {
			t.Fatal("wrong request")
		}
	})
	spec, _ := Find("datax_douyin_hot")
	v, e := c.Fetch(context.Background(), spec, "", "stable")
	if e != nil || len(v.Items) != 1 || !v.HasMore || calls != 1 || v.Cost != "0.002" || v.Items[0].Heat == nil {
		t.Fatalf("unexpected result %+v %v", v, e)
	}
}
func TestFeedaSearchUsesDocumentedPOSTAndUnknownHeat(t *testing.T) {
	c := fixtureClient(t, `{"request_id":"f1","items":[{"note_id":"n1","title":"工装搭配","url":"javascript:alert(1)"}],"usage":{"cost":38,"currency":"CNY"}}`, 200, func(r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || !strings.Contains(string(b), `"keyword":"工装"`) || strings.Contains(r.URL.String(), "test-secret") {
			t.Fatal("invalid request")
		}
	})
	spec, _ := Find("feeda_xhs_search")
	v, e := c.Fetch(context.Background(), spec, "工装", "stable")
	if e != nil || len(v.Items) != 1 || v.Items[0].Heat != nil || v.Items[0].URL != "" || v.Cost != "0.38" {
		t.Fatalf("bad feeda normalization %+v %v", v, e)
	}
}
func TestFeedaWeiboNestedBoard(t *testing.T) {
	c := fixtureClient(t, `{"items":[{"realtime":[{"word":"服装趋势","hot_value":30,"rank":1}]}]}`, 200, func(*http.Request) {})
	spec, _ := Find("feeda_weibo_hot")
	v, e := c.Fetch(context.Background(), spec, "", "stable")
	if e != nil || len(v.Items) != 1 || v.Items[0].Title != "服装趋势" {
		t.Fatalf("nested board %+v %v", v, e)
	}
}
func TestErrorDoesNotRetryOrEchoProviderMessage(t *testing.T) {
	calls := 0
	c := fixtureClient(t, `{"code":"insufficient_balance","message":"test-secret-do-not-echo"}`, 402, func(*http.Request) { calls++ })
	spec, _ := Find("datax_douyin_hot")
	_, e := c.Fetch(context.Background(), spec, "", "stable")
	if e == nil || calls != 1 || strings.Contains(e.Error(), "test-secret") {
		t.Fatalf("unsafe error %v", e)
	}
	p, ok := e.(*Error)
	if !ok || !p.Stop {
		t.Fatal("402 must pause")
	}
}
func TestRateLimitDefersInsteadOfRetrying(t *testing.T) {
	c := fixtureClient(t, `{"code":"rate_limited","retry_after_seconds":2}`, 429, func(*http.Request) {})
	spec, _ := Find("datax_douyin_hot")
	_, e := c.Fetch(context.Background(), spec, "", "stable")
	p, ok := e.(*Error)
	if !ok || p.Stop || p.RetryAfter != 2*time.Second {
		t.Fatalf("wrong 429 %v", e)
	}
}
