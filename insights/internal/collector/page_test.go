package collector

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

func TestNewPageViewFeatures(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 10,
		Features: FeatureSummary{
			AutoCuration: 2, ScheduledScan: 7, StewardModel: 7,
			LANDevices: 4, DSP: 2, MCPToken: 9,
		},
	})
	want := []struct {
		label, rank, share string
		count              int
	}{
		{"MCP 令牌", "01", "90%", 9},
		{"定时扫描", "02", "70%", 7},
		{"管家模型", "03", "70%", 7},
		{"局域网设备", "04", "40%", 4},
		{"自动整理", "05", "20%", 2},
		{"参数均衡或卷积", "06", "20%", 2},
	}
	if len(view.Features) != len(want) {
		t.Fatalf("功能数量 = %d，期望 %d", len(view.Features), len(want))
	}
	for i, expected := range want {
		got := view.Features[i]
		if got.Label != expected.label || got.Rank != expected.rank || got.Share != expected.share || got.Count != expected.count {
			t.Errorf("第 %d 项功能（名称、名次、占比、数量）= (%q, %q, %q, %d)，期望 %+v",
				i+1, got.Label, got.Rank, got.Share, got.Count, expected)
		}
	}
}

func TestNewPageViewOutputs(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 10,
		Devices30d: map[string]distribution{
			"browser": {heartbeat.Zero: 2, heartbeat.One: 1, heartbeat.TwoToFive: 2, heartbeat.SixPlus: 3},
			"upnp":    {heartbeat.Zero: 10},
			"cast":    {heartbeat.Zero: 0},
			"airplay": {heartbeat.TwoToFive: 3},
		},
	})
	want := []struct {
		label        string
		count, total int
		share, note  string
	}{
		{"浏览器", 6, 8, "75%", "8 个实例上报"},
		{"UPnP / DLNA", 0, 10, "0%", "10 个实例上报"},
		{"Google Cast", 0, 0, "—", "还没有实例上报"},
		{"AirPlay", 3, 3, "100%", "3 个实例上报"},
	}
	if len(view.Outputs) != len(want) {
		t.Fatalf("输出端数量 = %d，期望 %d", len(view.Outputs), len(want))
	}
	for i, expected := range want {
		got := view.Outputs[i]
		if got.Label != expected.label || got.Count != expected.count || got.Total != expected.total ||
			got.Share != expected.share || got.Note != expected.note {
			t.Errorf("第 %d 项输出端（名称、使用数、上报数、占比、说明）= (%q, %d, %d, %q, %q)，期望 %+v",
				i+1, got.Label, got.Count, got.Total, got.Share, got.Note, expected)
		}
	}
}

func TestNewPageViewWeekShareAndArc(t *testing.T) {
	circumference := 2 * math.Pi * 214
	for _, tc := range []struct {
		name                string
		active7d, active30d int
		share               string
		arc                 float64
	}{
		{"active", 7, 30, "23%", circumference * 7 / 30},
		{"inactive_this_week", 0, 30, "0%", 0},
		{"no_active_instances", 0, 0, "—", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := newPageView(Summary{Active7d: tc.active7d, Active30d: tc.active30d})
			if view.WeekShare != tc.share {
				t.Errorf("7 天活跃占比 = %q，期望 %q", view.WeekShare, tc.share)
			}
			if want := fmt.Sprintf("%.1f %.1f", tc.arc, circumference); view.WeekArc != want {
				t.Errorf("7 天活跃弧 = %q，期望 %q", view.WeekArc, want)
			}
		})
	}
}

func TestNewPageViewScale(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 20,
		Library: map[string]distribution{"tracks": {
			heartbeat.FiftyKPlus: 3,
			heartbeat.Zero:       1,
			heartbeat.OneTo999:   10,
		}},
		Members: distribution{heartbeat.One: 4, heartbeat.TwoToFive: 10, heartbeat.SixTo20: 6},
	})
	scale := make(map[string]split, len(view.Scale))
	for _, section := range view.Scale {
		scale[section.Title] = section
	}

	tracks := scale["曲目数"]
	assertPageParts(t, tracks, []part{
		{Label: "0", Count: 1, Share: "7%", Height: "--h:10.00%", Step: 1},
		{Label: "1–999", Count: 10, Share: "71%", Height: "--h:100.00%", Step: 2},
		{Label: "1 千–1 万", Share: "0%", Height: "--h:0.00%", Step: 3},
		{Label: "1 万–5 万", Share: "0%", Height: "--h:0.00%", Step: 4},
		{Label: "5 万以上", Count: 3, Share: "21%", Height: "--h:30.00%", Step: 5},
	})
	if want := "曲目数：0 占 7%，1–999 占 71%，1 千–1 万 占 0%，1 万–5 万 占 0%，5 万以上 占 21%"; tracks.Summary != want {
		t.Errorf("曲目数读屏说明 = %q，期望 %q", tracks.Summary, want)
	}
	if want := "按上报这一项的 14 个实例"; tracks.Basis != want {
		t.Errorf("曲目数分母说明 = %q，期望 %q", tracks.Basis, want)
	}

	members := scale["启用的成员"]
	assertPageParts(t, members, []part{
		{Label: "1 人", Count: 4, Share: "20%", Height: "--h:40.00%", Step: 2},
		{Label: "2–5 人", Count: 10, Share: "50%", Height: "--h:100.00%", Step: 3},
		{Label: "6–20 人", Count: 6, Share: "30%", Height: "--h:60.00%", Step: 4},
		{Label: "21 人以上", Share: "0%", Height: "--h:0.00%", Step: 5},
	})
	if members.Basis != "" {
		t.Errorf("全部实例上报时的成员分母说明 = %q，期望为空", members.Basis)
	}

	releases := scale["发行数"]
	if want := "发行数：暂无上报"; releases.Summary != want {
		t.Errorf("发行数读屏说明 = %q，期望 %q", releases.Summary, want)
	}
}

func TestNewPageViewVersions(t *testing.T) {
	view := newPageView(Summary{
		Active30d: 31,
		Versions: distribution{
			"0.8.0":              1,
			"0.9.1":              8,
			"0.10.0":             4,
			"0.10.0-rc.1":        6,
			"0.11.0":             2,
			heartbeat.DevVersion: 10,
		},
	})
	assertPageParts(t, view.Versions, []part{
		{Label: "0.10.0", Count: 4, Share: "13%", Height: "--h:40.00%", Step: 5},
		{Label: "0.10.0-rc.1", Count: 6, Share: "19%", Height: "--h:60.00%", Step: 4},
		{Label: "0.9.1", Count: 8, Share: "26%", Height: "--h:80.00%", Step: 3},
		{Label: "开发版本", Count: 10, Share: "32%", Height: "--h:100.00%", Step: 2},
		{Label: "其他", Count: 3, Share: "10%", Height: "--h:30.00%", Folded: true},
	})
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		name, latest, oldest string
	}{
		{"minor", "0.10.0", "0.9.1"},
		{"release", "1.0.0", "1.0.0-rc.10"},
		{"numeric_prerelease", "1.0.0-rc.10", "1.0.0-rc.2"},
		{"rc", "1.0.0-rc.2", "1.0.0-beta"},
		{"beta", "1.0.0-beta", "1.0.0-alpha.1"},
		{"longer_prerelease", "1.0.0-alpha.1", "1.0.0-alpha"},
		{"beyond_int64", "9223372036854775808.0.0", "9223372036854775807.1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !newer(tc.latest, tc.oldest) {
				t.Errorf("newer(%q, %q) = false，期望 true", tc.latest, tc.oldest)
			}
			if newer(tc.oldest, tc.latest) {
				t.Errorf("newer(%q, %q) = true，期望 false", tc.oldest, tc.latest)
			}
		})
	}
}

func TestNewPageViewRatios(t *testing.T) {
	for _, tc := range []struct {
		name                string
		arch, container     distribution
		wantArch, wantSetup ratio
	}{
		{
			name:      "reported",
			arch:      distribution{"amd64": 3, "arm64": 1},
			container: distribution{"true": 1, "false": 4},
			wantArch:  ratio{Title: "CPU 架构", Share: "75%", Caption: "amd64；其余 25% 是 arm64"},
			wantSetup: ratio{Title: "部署方式", Share: "20%", Caption: "在容器里运行"},
		},
		{
			name:      "unreported",
			arch:      distribution{"amd64": 0, "arm64": 0},
			container: distribution{"true": 0, "false": 0},
			wantArch:  ratio{Title: "CPU 架构", Share: "—", Caption: "暂无上报"},
			wantSetup: ratio{Title: "部署方式", Share: "—", Caption: "暂无上报"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := newPageView(Summary{Active30d: 10, Arch: tc.arch, Container: tc.container})
			if view.Arch != tc.wantArch {
				t.Errorf("架构占比摘要 = %+v，期望 %+v", view.Arch, tc.wantArch)
			}
			if view.Container != tc.wantSetup {
				t.Errorf("部署方式占比摘要 = %+v，期望 %+v", view.Container, tc.wantSetup)
			}
		})
	}
}

func TestNewPageViewTables(t *testing.T) {
	view := newPageView(Summary{Active30d: 1})
	titles := make([]string, 0, len(view.Tables))
	for _, table := range view.Tables {
		titles = append(titles, table.Title)
	}
	want := []string{
		"浏览器输出端数", "UPnP / DLNA 输出端数", "Google Cast 输出端数", "AirPlay 输出端数",
		"曲目数", "发行数", "启用的成员", "启用的插件", "应用版本", "CPU 架构", "部署方式",
	}
	if !slices.Equal(titles, want) {
		t.Errorf("表格标题顺序 = %q，期望 %q", titles, want)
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

func assertPageParts(t *testing.T, section split, want []part) {
	t.Helper()
	if len(section.Parts) != len(want) {
		t.Fatalf("%q 的档位数 = %d，期望 %d", section.Title, len(section.Parts), len(want))
	}
	for i, expected := range want {
		if got := section.Parts[i]; got != expected {
			t.Errorf("%q 第 %d 档 = %+v，期望 %+v", section.Title, i+1, got, expected)
		}
	}
}
