package collector

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

func insightsHeartbeat(id string) heartbeat.Payload {
	return heartbeat.Payload{
		Schema: 1, InstanceID: id, Version: "1.2.3", OS: "linux", Arch: "amd64", Container: true,
		Library: heartbeat.Library{Tracks: "1k-10k", Releases: "1-999"}, Members: "2-5",
		Features:   heartbeat.Features{AutoCuration: true, MCPToken: true, DSP: true, ScheduledScan: true, Plugins: "1"},
		Devices30d: heartbeat.Devices{Browser: "2-5", UPnP: "0"},
	}
}

const collectorFixtureID = "a1000000-0000-4000-8000-000000000001"

func encodeInsightsHeartbeat(t *testing.T, payload heartbeat.Payload) string {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func newInsightsCollector(t *testing.T) *Store {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func postInsightsHeartbeat(h http.Handler, body, peer, forwarded, kind string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/heartbeat", strings.NewReader(body))
	req.RemoteAddr = peer
	req.Header.Set("Content-Type", kind)
	if forwarded != "" {
		req.Header.Set("X-Real-IP", forwarded)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func getInsightsCollector(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestInsightsCollectorHeartbeatSamples(t *testing.T) {
	store := newInsightsCollector(t)
	h := NewHandler(store, nil)
	for _, file := range []string{"schema-1.json", "schema-2.json", "schema-3.json"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "heartbeats", file))
		if err != nil {
			t.Fatal(err)
		}
		reply := postInsightsHeartbeat(h, string(body), "203.0.113.20:20000", "", "application/json")
		if reply.Code != http.StatusNoContent {
			t.Fatalf("提交 %s 返回 %d，期望 204", file, reply.Code)
		}
	}

	summary := store.Summary(time.Now())
	if summary.Active30d != 3 {
		t.Errorf("active_30d = %d，期望 3", summary.Active30d)
	}
	wantCast := distribution{"0": 2}
	if got := summary.Devices30d["cast"]; !reflect.DeepEqual(got, wantCast) {
		t.Errorf("devices_30d.cast = %v，期望 %v", got, wantCast)
	}
	wantAirplay := distribution{"1": 1}
	if got := summary.Devices30d["airplay"]; !reflect.DeepEqual(got, wantAirplay) {
		t.Errorf("devices_30d.airplay = %v，期望 %v", got, wantAirplay)
	}
}

func TestInsightsCollectorHeartbeatValidation(t *testing.T) {
	store := newInsightsCollector(t)
	handler := NewHandler(store, nil)
	valid := encodeInsightsHeartbeat(t, insightsHeartbeat(collectorFixtureID))
	current := insightsHeartbeat(collectorFixtureID)
	current.Schema, current.Devices30d.Cast = 2, "0"
	validV2 := encodeInsightsHeartbeat(t, current)
	withoutCast := strings.Replace(validV2, `,"cast":"0"`, "", 1)
	exactLimit := valid + strings.Repeat(" ", 4096-len(valid))
	for _, tc := range []struct {
		name, body, contentType string
		want                    int
	}{
		{"valid_v1", valid, "application/json", http.StatusNoContent},
		{"valid_v2", validV2, "application/json", http.StatusNoContent},
		{"v1_with_cast", strings.Replace(validV2, `"schema":2`, `"schema":1`, 1), "application/json", http.StatusBadRequest},
		{"v2_missing_cast", withoutCast, "application/json", http.StatusBadRequest},
		{"v2_null_cast", strings.Replace(validV2, `"cast":"0"`, `"cast":null`, 1), "application/json", http.StatusBadRequest},
		{"v2_invalid_cast", strings.Replace(validV2, `"cast":"0"`, `"cast":"20+"`, 1), "application/json", http.StatusBadRequest},
		{"exactly_4KiB", exactLimit, "application/json; charset=utf-8", http.StatusNoContent},
		{"over_4KiB", exactLimit + " ", "application/json", http.StatusBadRequest},
		{"unknown_field", strings.Replace(valid, `"schema":1`, `"schema":1,"client_ip":"203.0.113.20"`, 1), "application/json", http.StatusBadRequest},
		{"wrong_type", strings.Replace(valid, `"container":true`, `"container":"true"`, 1), "application/json", http.StatusBadRequest},
		{"wrong_content_type", valid, "text/plain", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := postInsightsHeartbeat(handler, tc.body, "203.0.113.20:20000", "", tc.contentType)
			if reply.Code != tc.want || reply.Body.Len() != 0 {
				t.Fatalf("心跳返回 %d %q，期望 %d 空正文", reply.Code, reply.Body, tc.want)
			}
		})
	}
}

func TestInsightsCollectorRateLimitPrefixes(t *testing.T) {
	for _, tc := range []struct {
		name, peer, forwarded, samePrefix, sameForwarded, otherPrefix, otherForwarded string
	}{
		{"ipv4_32", "198.51.100.18:12000", "", "[::ffff:198.51.100.18]:12001", "", "198.51.100.19:12001", ""},
		{"ipv6_64", "[2001:db8:0:1::aaaa]:12000", "", "[2001:db8:0:1::bbbb]:12001", "", "[2001:db8:0:2::aaaa]:12001", ""},
		{"real_ip", "192.0.2.10:12000", "198.51.100.18", "192.0.2.11:12001", "198.51.100.18", "192.0.2.10:12001", "198.51.100.19"},
		{"invalid_real_ip", "192.0.2.10:12000", "not-an-ip", "192.0.2.10:12001", "fe80::1%eth0", "192.0.2.11:12001", "not-an-ip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(newInsightsCollector(t), nil)
			body := encodeInsightsHeartbeat(t, insightsHeartbeat(collectorFixtureID))
			for i := range 30 {
				if r := postInsightsHeartbeat(h, body, tc.peer, tc.forwarded, "application/json"); r.Code != http.StatusNoContent {
					t.Fatalf("同组第 %d 次心跳返回 %d，期望 204", i+1, r.Code)
				}
			}
			if r := postInsightsHeartbeat(h, body, tc.samePrefix, tc.sameForwarded, "application/json"); r.Code != http.StatusTooManyRequests {
				t.Errorf("同组第 31 次心跳返回 %d，期望 429", r.Code)
			}
			if r := postInsightsHeartbeat(h, body, tc.otherPrefix, tc.otherForwarded, "application/json"); r.Code != http.StatusNoContent {
				t.Errorf("另一地址组首次心跳返回 %d，期望 204", r.Code)
			}
		})
	}
}

func TestInsightsCollectorSummaryAndPage(t *testing.T) {
	store := newInsightsCollector(t)
	now := time.Now()
	older := insightsHeartbeat("a1000000-0000-4000-8000-000000000002")
	older.Arch, older.Version, older.Container = "arm64", "2.0.0", false
	older.Features = heartbeat.Features{StewardModel: true, LANDevices: true, Plugins: "0"}
	if err := store.put(older, now.Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(store, nil)
	newest := insightsHeartbeat(collectorFixtureID)
	newest.Schema, newest.Devices30d.Cast = heartbeat.Version, "1"
	newest.Devices30d.Airplay = "2-5"
	previous := newest
	previous.Version = "1.1.0"
	newest.InstanceID = strings.ToUpper(newest.InstanceID)
	for _, p := range []heartbeat.Payload{previous, newest} {
		body := encodeInsightsHeartbeat(t, p)
		if reply := postInsightsHeartbeat(h, body, "203.0.113.40:45000", "", "application/json"); reply.Code != http.StatusNoContent {
			t.Fatalf("写入心跳返回 %d", reply.Code)
		}
	}
	r := getInsightsCollector(h, "/api/v1/summary")
	if r.Code != http.StatusOK || r.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("JSON 汇总响应 %d %v", r.Code, r.Header())
	}
	got := decodePublicSummary(t, r.Body.Bytes())
	if got.GeneratedAt.Before(now) || got.GeneratedAt.After(time.Now()) {
		t.Errorf("汇总时间不在测试区间：%v", got.GeneratedAt)
	}
	if got.Active7d != 1 || got.Active30d != 2 {
		t.Errorf("公开活跃实例数 = (%d, %d)，期望 (1, 2)", got.Active7d, got.Active30d)
	}
	wantVersions := []VersionCount{{Version: "2.0.0", Count: 1}, {Version: "1.2.3", Count: 1}}
	if !slices.Equal(got.Versions, wantVersions) {
		t.Errorf("公开版本分布 = %v，期望 %v", got.Versions, wantVersions)
	}

	// 核对同一实例换版本后的完整汇总。
	fullNow := time.Now()
	full := store.Summary(fullNow)
	wantFull := Summary{
		GeneratedAt: fullNow.UTC(),
		Active7d:    1,
		Active30d:   2,
		Versions:    distribution{"1.2.3": 1, "2.0.0": 1},
		Arch:        distribution{"amd64": 1, "arm64": 1},
		Container:   distribution{"true": 1, "false": 1},
		Library:     map[string]distribution{"tracks": {"1k-10k": 2}, "releases": {"1-999": 2}},
		Members:     distribution{"2-5": 2},
		Features:    FeatureSummary{AutoCuration: 1, StewardModel: 1, MCPToken: 1, LANDevices: 1, DSP: 1, ScheduledScan: 1, Plugins: distribution{"1": 1, "0": 1}},
		Devices30d:  map[string]distribution{"browser": {"2-5": 2}, "upnp": {"0": 2}, "cast": {"1": 1}, "airplay": {"2-5": 1}},
	}
	if !reflect.DeepEqual(full, wantFull) {
		t.Errorf("完整汇总 = %+v，期望 %+v", full, wantFull)
	}

	page := getInsightsCollector(h, "/stats")
	if page.Code != http.StatusOK || page.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("HTML 汇总响应 %d %v", page.Code, page.Header())
	}
	html := page.Body.String()
	for _, fragment := range []string{
		"<title>ROOMusic 使用统计</title>",
		`<p class="kicker">最近 30 天</p>`,
		`<h1 class="figure">2</h1>`,
		"<span>其中 1 个这一周还在发心跳</span>",
		`aria-label="最近 7 天仍活跃的实例占 50%"`,
		`<li><b>2.0.0</b><span class="track" style="--w:50.00%" aria-hidden="true"></span><span>50%</span></li>`,
		`<li><b>1.2.3</b><span class="track" style="--w:50.00%" aria-hidden="true"></span><span>50%</span></li>`,
		`docs/insights.md">收集了什么、怎么关闭</a>`,
		`href="/api/v1/summary"`,
	} {
		if !strings.Contains(html, fragment) {
			t.Errorf("HTML 汇总缺少 %q", fragment)
		}
	}
	lowerHTML := strings.ToLower(html)
	for _, fragment := range []string{"<script", `role="tablist"`, `role="tab"`, `role="tabpanel"`} {
		if strings.Contains(lowerHTML, fragment) {
			t.Errorf("HTML 汇总含有 %q", fragment)
		}
	}
	lowerJSON := strings.ToLower(r.Body.String())
	for _, id := range []string{collectorFixtureID, older.InstanceID} {
		if strings.Contains(lowerJSON, id) {
			t.Error("公开 JSON 汇总暴露了实例 ID")
		}
		if strings.Contains(lowerHTML, id) {
			t.Error("HTML 汇总暴露了实例 ID")
		}
	}
}

func TestInsightsCollectorStatsRoutes(t *testing.T) {
	h := NewHandler(newInsightsCollector(t), nil)
	root := getInsightsCollector(h, "/")
	if root.Code != http.StatusFound {
		t.Errorf("GET / 返回 %d，期望 302", root.Code)
	}
	if location := root.Header().Get("Location"); location != "/stats" {
		t.Errorf("GET / 的 Location 为 %q，期望 %q", location, "/stats")
	}

	for _, path := range []string{"/stats/", "/other"} {
		if r := getInsightsCollector(h, path); r.Code != http.StatusNotFound {
			t.Errorf("GET %s 返回 %d，期望 404", path, r.Code)
		}
	}
}

func TestInsightsCollectorEmptyPage(t *testing.T) {
	page := getInsightsCollector(NewHandler(newInsightsCollector(t), nil), "/stats")
	if page.Code != http.StatusOK {
		t.Fatalf("HTML 汇总返回 %d，期望 200", page.Code)
	}
	html := page.Body.String()
	if !strings.Contains(html, "还没有实例上报") {
		t.Error("空汇总页缺少未上报提示")
	}
	if strings.Contains(html, `<ul class="vers">`) {
		t.Error("空汇总页渲染了版本列表")
	}
}

func TestInsightsCollectorPageRenderError(t *testing.T) {
	original := summaryPage
	t.Cleanup(func() { summaryPage = original })
	summaryPage = template.Must(template.New("broken").Parse(`<p>页面前缀</p>{{.MissingField}}`))

	page := getInsightsCollector(NewHandler(newInsightsCollector(t), nil), "/stats")
	if page.Code != http.StatusInternalServerError {
		t.Errorf("模板渲染失败时返回 %d，期望 500", page.Code)
	}
	if strings.Contains(page.Body.String(), "页面前缀") {
		t.Error("模板渲染失败时返回了部分页面")
	}
}

func TestInsightsCollectorRateLimitRollingHour(t *testing.T) {
	limit := limiter{clients: make(map[netip.Prefix]*bucket)}
	addr := netip.MustParseAddr("203.0.113.30")
	start := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	if !limit.allow(addr, start) {
		t.Fatal("首次心跳未获放行")
	}
	for i := range 29 {
		if !limit.allow(addr, start.Add(15*time.Minute)) {
			t.Fatalf("一小时内第 %d 次请求未获放行", i+2)
		}
	}
	if limit.allow(addr, start.Add(time.Hour-time.Nanosecond)) {
		t.Error("一小时内第 31 次请求获放行")
	}
	if !limit.allow(addr, start.Add(time.Hour)) {
		t.Error("满一小时后未归还第一个令牌")
	}
	if limit.allow(addr, start.Add(time.Hour)) {
		t.Error("满一小时后提前归还了其他令牌")
	}
	if !limit.allow(addr, start.Add(75*time.Minute)) {
		t.Error("后一批请求满一小时后未归还令牌")
	}
}

func TestInsightsCollectorServesSite(t *testing.T) {
	site := fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html><title>首页</title>")},
		"logo.svg":            {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>")},
		"fonts/display.woff2": {Data: []byte("wOF2")},
		"fonts/fetch.sh":      {Data: []byte("#!/bin/sh")},
		"README.md":           {Data: []byte("说明")},
	}
	h := NewHandler(newInsightsCollector(t), site)

	home := getInsightsCollector(h, "/")
	if home.Code != http.StatusOK || !strings.HasPrefix(home.Header().Get("Content-Type"), "text/html") || !strings.Contains(home.Body.String(), "首页") {
		t.Fatalf("GET / 返回 %d %q，期望门户首页", home.Code, home.Header().Get("Content-Type"))
	}
	if logo := getInsightsCollector(h, "/logo.svg"); logo.Code != http.StatusOK || logo.Header().Get("Content-Type") != "image/svg+xml" {
		t.Errorf("GET /logo.svg 返回 %d %q", logo.Code, logo.Header().Get("Content-Type"))
	}
	if font := getInsightsCollector(h, "/fonts/display.woff2"); font.Code != http.StatusOK || font.Header().Get("Content-Type") != "font/woff2" {
		t.Errorf("GET /fonts/display.woff2 返回 %d %q", font.Code, font.Header().Get("Content-Type"))
	}
	if stats := getInsightsCollector(h, "/stats"); stats.Code != http.StatusOK {
		t.Errorf("提供门户页面时 GET /stats 返回 %d", stats.Code)
	}
	for _, p := range []string{"/fonts/", "/fonts/fetch.sh", "/fonts/missing.woff2", "/README.md", "/index.html", "/other"} {
		if r := getInsightsCollector(h, p); r.Code != http.StatusNotFound && r.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s 返回 %d，期望不提供", p, r.Code)
		}
	}
}
