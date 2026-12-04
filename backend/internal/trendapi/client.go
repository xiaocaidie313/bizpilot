// Package trendapi adapts verified provider contracts to the radar's evidence model.
package trendapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Endpoint struct {
	ID       string         `json:"id"`
	Provider string         `json:"provider"`
	Platform string         `json:"platform"`
	Mode     string         `json:"mode"`
	Label    string         `json:"label"`
	Path     string         `json:"-"`
	Price    string         `json:"price"`
	Currency string         `json:"currency"`
	Params   map[string]any `json:"-"`
}

var Endpoints = []Endpoint{
	{"datax_douyin_hot", "dataxapi", "douyin", "discover", "抖音热搜榜", "/v1/douyin/trends/list", "0.002", "USD", map[string]any{"board": "hot_search"}},
	{"datax_douyin_rising", "dataxapi", "douyin", "discover", "抖音飙升热点", "/v1/douyin/trends/list", "0.002", "USD", map[string]any{"board": "rising"}},
	{"datax_weibo_hot", "dataxapi", "weibo", "discover", "微博热搜榜", "/v1/weibo/trends/list", "0.002", "USD", nil},
	{"datax_xhs_topics", "dataxapi", "xiaohongshu", "discover", "小红书灵感话题", "/v1/xiaohongshu/trends/list", "0.02", "USD", map[string]any{"board": "inspiration"}},
	{"datax_xhs_search", "dataxapi", "xiaohongshu", "monitor", "小红书关键词搜索", "/v1/xiaohongshu/notes/search", "0.02", "USD", map[string]any{"sort": "latest", "published_within": "week"}},
	{"feeda_douyin_hot", "feeda", "douyin", "discover", "抖音实时热搜", "/v1/douyin/hot_search", "0.02", "CNY", map[string]any{"limit": 20}},
	{"feeda_weibo_hot", "feeda", "weibo", "discover", "微博实时热搜", "/v1/weibo/hot_search", "0.02", "CNY", nil},
	{"feeda_xhs_rising", "feeda", "xiaohongshu", "discover", "小红书时尚热词增量榜", "/v1/xiaohongshu/hotword_increment_rank", "0.05", "CNY", map[string]any{"category": "时尚", "limit": 20}},
	{"feeda_xhs_trade", "feeda", "xiaohongshu", "discover", "小红书时尚商业热度榜", "/v1/xiaohongshu/hotword_trade_rank", "0.05", "CNY", map[string]any{"category": "服饰鞋包", "limit": 20}},
	{"feeda_xhs_search", "feeda", "xiaohongshu", "monitor", "小红书关键词搜索", "/v1/xiaohongshu/search", "0.38", "CNY", map[string]any{"limit": 20}},
}

func Find(id string) (Endpoint, bool) {
	for _, v := range Endpoints {
		if v.ID == id {
			return v, true
		}
	}
	return Endpoint{}, false
}
func Configured(provider string) bool { return key(provider) != "" }
func key(provider string) string {
	if provider == "dataxapi" {
		return os.Getenv("DATAXAPI_API_KEY")
	}
	if provider == "feeda" {
		return os.Getenv("FEEDA_API_KEY")
	}
	return ""
}

type Item struct {
	ID, Title, URL, Metric, Raw string
	Heat                        *float64
	Rank                        *int
	PublishedAt                 *time.Time
}
type Result struct {
	Items                     []Item
	RequestID, Cost, Currency string
	FetchedAt                 time.Time
	HasMore                   bool
}
type Error struct {
	Code, RequestID, Message string
	Stop                     bool
	RetryAfter               time.Duration
}

func (e *Error) Error() string { return e.Message }

// Shared by all clients in one server; no automatic retries or paid pagination.
var pace struct {
	sync.Mutex
	next time.Time
}

type Client struct {
	HTTP                 *http.Client
	DataXBase, FeedaBase string
	Key                  func(string) string
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, DataXBase: "https://api.dataxapi.com", FeedaBase: "https://www.feeda.app", Key: key}
}
func (c *Client) Fetch(ctx context.Context, spec Endpoint, keyword, idempotency string) (Result, error) {
	var out Result
	secret := c.Key(spec.Provider)
	if secret == "" {
		return out, &Error{Code: "NOT_CONFIGURED", Message: "后端尚未配置该数据源密钥", Stop: true}
	}
	pace.Lock()
	defer pace.Unlock()
	if wait := time.Until(pace.next); wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-t.C:
		}
	}
	pace.next = time.Now().Add(time.Second)
	params := map[string]any{}
	for k, v := range spec.Params {
		params[k] = v
	}
	method, base := "GET", c.DataXBase
	if spec.Provider == "feeda" {
		method, base = "POST", c.FeedaBase
		if keyword != "" {
			params["keyword"] = keyword
		}
	} else if keyword != "" {
		params["query"] = keyword
	}
	address := base + spec.Path
	var body io.Reader
	if method == "GET" {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, fmt.Sprint(v))
		}
		address += "?" + q.Encode()
	} else {
		b, _ := json.Marshal(params)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotency)
	if spec.Provider == "dataxapi" {
		req.Header.Set("X-Max-Price", spec.Price)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return out, &Error{Code: "OUTCOME_UNKNOWN", Message: "未收到数据源响应，请核对供应商账单后再采集", Stop: true}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil || len(raw) > 4<<20 {
		return out, &Error{Code: "OUTCOME_UNKNOWN", Message: "数据源响应不完整，请核对供应商账单", Stop: true}
	}
	var envelope map[string]any
	if err = json.Unmarshal(raw, &envelope); err != nil {
		return out, &Error{Code: "INVALID_RESPONSE", Message: "数据源返回非预期格式，已暂停采集", Stop: true}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (spec.Provider == "dataxapi" && str(envelope, "code") != "ok") || envelope["error"] != nil {
		code := str(envelope, "code")
		if e, ok := envelope["error"].(map[string]any); ok && str(e, "code") != "" {
			code = str(e, "code")
		}
		if code == "" {
			code = fmt.Sprintf("HTTP_%d", resp.StatusCode)
		}
		code = safeCode(code)
		stop := resp.StatusCode != 429
		delay := time.Minute
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			delay = time.Duration(seconds) * time.Second
		}
		if n := number(envelope["retry_after_seconds"]); n != nil && *n > 0 {
			delay = time.Duration(*n) * time.Second
		}
		if resp.StatusCode == 429 {
			pace.next = time.Now().Add(delay)
		}
		return out, &Error{Code: code, RequestID: str(envelope, "request_id"), Message: fmt.Sprintf("数据源请求未完成（HTTP %d，%s）；未自动重试", resp.StatusCode, safeCode(code)), Stop: stop, RetryAfter: delay}
	}
	out.RequestID = str(envelope, "request_id")
	out.FetchedAt = time.Now().UTC()
	out.Items = []Item{}
	container := envelope
	if spec.Provider == "dataxapi" {
		container, _ = envelope["data"].(map[string]any)
		meta, _ := envelope["meta"].(map[string]any)
		billing, _ := meta["billing"].(map[string]any)
		out.Cost = str(billing, "amount")
		out.Currency = str(billing, "currency")
		if t, e := time.Parse(time.RFC3339Nano, str(meta, "fetched_at")); e == nil {
			out.FetchedAt = t
		}
		page, _ := envelope["page"].(map[string]any)
		out.HasMore = str(page, "next_cursor") != ""
	} else {
		usage, _ := envelope["usage"].(map[string]any)
		out.Currency = str(usage, "currency")
		if n := number(usage["cost"]); n != nil {
			out.Cost = strconv.FormatFloat(*n/100, 'f', 2, 64)
		}
		out.HasMore, _ = envelope["has_more"].(bool)
	}
	rows, ok := container["items"].([]any)
	if !ok {
		return out, &Error{Code: "INVALID_RESPONSE", RequestID: out.RequestID, Message: "数据源响应缺少 items 数组，已暂停采集", Stop: true}
	}
	if spec.ID == "feeda_weibo_hot" && len(rows) > 0 {
		if m, ok := rows[0].(map[string]any); ok {
			if realtime, ok := m["realtime"].([]any); ok {
				rows = realtime
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range rows {
		m, ok := r.(map[string]any)
		if !ok {
			continue
		}
		item := Item{Title: first(m, "name", "word", "hotword", "title"), ID: first(m, "id", "note_id", "sentence_id"), URL: str(m, "url"), Rank: integer(m["rank"])}
		if strings.TrimSpace(item.Title) == "" {
			continue
		}
		if len([]rune(item.Title)) > 300 {
			item.Title = string([]rune(item.Title)[:300])
		}
		for _, f := range []string{"heat", "hot_value", "hot_score"} {
			if v := number(m[f]); v != nil && *v >= 0 {
				item.Heat = v
				item.Metric = f
				break
			}
		}
		if item.ID == "" {
			item.ID = item.Title
		}
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		if parsed, e := url.Parse(item.URL); e != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			item.URL = ""
		}
		if t, e := time.Parse(time.RFC3339Nano, str(m, "published_at")); e == nil {
			item.PublishedAt = &t
		}
		clean := map[string]any{"id": item.ID, "title": item.Title, "url": item.URL, "metric": item.Metric, "heat": item.Heat, "rank": item.Rank}
		if cover := imageFields(m, 0); cover != "" {
			clean["image_url"] = cover
		}
		b, _ := json.Marshal(clean)
		item.Raw = string(b)
		out.Items = append(out.Items, item)
		if len(out.Items) >= 50 {
			break
		}
	}
	return out, nil
}
func safeCode(s string) string {
	if len(s) > 80 {
		return "PROVIDER_ERROR"
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return "PROVIDER_ERROR"
		}
	}
	return s
}
func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }
func first(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := str(m, k); v != "" {
			return v
		}
	}
	return ""
}
func number(v any) *float64 {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case string:
		var e error
		n, e = strconv.ParseFloat(x, 64)
		if e != nil {
			return nil
		}
	default:
		return nil
	}
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return nil
	}
	return &n
}
func integer(v any) *int {
	n := number(v)
	if n == nil || *n < 1 || *n > 10000 || math.Trunc(*n) != *n {
		return nil
	}
	r := int(*n)
	return &r
}
