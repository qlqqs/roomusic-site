package collector

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

func TestNewPageViewLibraryBuckets(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 10,
		Library: map[string]distribution{"tracks": {
			heartbeat.FiftyKPlus: 3,
			heartbeat.Zero:       2,
			heartbeat.OneTo10k:   5,
		}},
	})
	want := []meterRow{
		{Label: "0", Count: 2, Share: "20%", Bar: "--w:20.00%"},
		{Label: "1–999", Count: 0, Share: "0%", Bar: "--w:0.00%"},
		{Label: "1 千–1 万", Count: 5, Share: "50%", Bar: "--w:50.00%"},
		{Label: "1 万–5 万", Count: 0, Share: "0%", Bar: "--w:0.00%"},
		{Label: "5 万以上", Count: 3, Share: "30%", Bar: "--w:30.00%"},
	}
	index := slices.IndexFunc(view.Scale, func(dist distView) bool { return dist.Title == "曲目数" })
	if index == -1 {
		t.Fatal("页面视图缺少曲目数分布")
	}
	if got := view.Scale[index].Rows; !slices.Equal(got, want) {
		t.Errorf("曲目数行 = %+v，期望 %+v", got, want)
	}
}

func TestNewPageViewVersions(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 32,
		Versions: distribution{
			"1.0.0":              4,
			"1.1.0":              9,
			"2.10.0":             5,
			"2.9.0":              5,
			"3.0.0":              1,
			"4.0.0":              2,
			heartbeat.DevVersion: 6,
		},
	})
	want := []struct {
		label string
		count int
	}{
		{"1.1.0", 9},
		{"开发版本", 6},
		{"2.9.0", 5},
		{"2.10.0", 5},
		{"1.0.0", 4},
		{"其他", 3},
	}
	if got := len(view.Versions.Rows); got != len(want) {
		t.Fatalf("版本行数 = %d，期望 %d", got, len(want))
	}
	for i, expected := range want {
		got := view.Versions.Rows[i]
		if got.Label != expected.label || got.Count != expected.count {
			t.Errorf("版本第 %d 行为 %q、%d，期望 %q、%d", i+1, got.Label, got.Count, expected.label, expected.count)
		}
	}
}

func TestNewPageViewCast(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cast  distribution
		basis string
		aside string
		rows  int
	}{
		{
			name:  "partial_reporting",
			cast:  distribution{heartbeat.Zero: 1, heartbeat.One: 2, heartbeat.TwoToFive: 1},
			basis: "按上报这一项的 4 个实例",
			aside: "75% 用过",
			rows:  4,
		},
		{name: "zero_total", cast: distribution{heartbeat.Zero: 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := newPageView(Summary{
				Active30d: 10,
				Devices30d: map[string]distribution{
					"cast": tc.cast,
				},
			})
			index := slices.IndexFunc(view.Devices, func(dist distView) bool { return dist.Title == "Google Cast" })
			if index == -1 {
				t.Fatal("页面视图缺少 Google Cast 分布")
			}
			cast := view.Devices[index]
			if cast.Basis != tc.basis {
				t.Errorf("Google Cast 分母说明 = %q，期望 %q", cast.Basis, tc.basis)
			}
			if cast.Aside != tc.aside {
				t.Errorf("Google Cast 使用占比 = %q，期望 %q", cast.Aside, tc.aside)
			}
			if got := len(cast.Rows); got != tc.rows {
				t.Errorf("Google Cast 行数 = %d，期望 %d", got, tc.rows)
			}
		})
	}
}

func TestNewPageViewZeroActiveShare(t *testing.T) {
	view := newPageView(Summary{})
	if len(view.Features) == 0 {
		t.Fatal("页面视图缺少功能行")
	}
	for _, feature := range view.Features {
		if feature.Share != "—" {
			t.Errorf("%q 的占比 = %q，期望 %q", feature.Label, feature.Share, "—")
		}
	}
}

func TestInsightsCollectorEmptyPage(t *testing.T) {
	page := getInsightsCollector(NewHandler(newInsightsCollector(t)), "/")
	if page.Code != http.StatusOK {
		t.Fatalf("HTML 汇总返回 %d，期望 200", page.Code)
	}
	html := page.Body.String()
	if !strings.Contains(html, "还没有实例上报") {
		t.Error("空汇总页缺少未上报提示")
	}
	if strings.Contains(html, ">功能</h2>") {
		t.Error("空汇总页显示了功能分区标题")
	}
}
