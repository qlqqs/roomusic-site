package collector

import (
	_ "embed"
	"fmt"
	"html/template"
	"sort"
	"time"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

//go:embed summary.html
var pageHTML string

var summaryPage = template.Must(template.New("summary").Parse(pageHTML))

// 版本分布最多列出的行数，其余并入“其他”。
const versionRows = 5

type band struct {
	key, label string
}

var (
	libraryBuckets = []band{{heartbeat.Zero, "0"}, {heartbeat.OneTo999, "1–999"}, {heartbeat.OneTo10k, "1 千–1 万"},
		{heartbeat.TenTo50k, "1 万–5 万"}, {heartbeat.FiftyKPlus, "5 万以上"}}
	memberBuckets = []band{{heartbeat.One, "1 人"}, {heartbeat.TwoToFive, "2–5 人"}, {heartbeat.SixTo20, "6–20 人"},
		{heartbeat.TwentyOnePlus, "21 人以上"}}
	pluginBuckets = []band{{heartbeat.Zero, "无"}, {heartbeat.One, "1 个"}, {heartbeat.TwoToFive, "2–5 个"},
		{heartbeat.SixPlus, "6 个以上"}}
	deviceBuckets = []band{{heartbeat.Zero, "无"}, {heartbeat.One, "1 台"}, {heartbeat.TwoToFive, "2–5 台"},
		{heartbeat.SixPlus, "6 台以上"}}
	containerBuckets = []band{{"true", "容器"}, {"false", "其他"}}
)

// meterRow 是一行“名称、条、数量、占比”。条宽相对所在分组的总数。
type meterRow struct {
	Label string
	Count int
	Share string
	Bar   template.CSS
}

type distView struct {
	Title string
	// Aside 是标题旁的一句概括，例如设备“用过的实例占比”。
	Aside string
	// Basis 在上报这一项的实例数少于 30 天活跃实例时说明分母。
	Basis string
	Rows  []meterRow
}

type pageView struct {
	Active7d, Active30d int
	GeneratedAt         time.Time
	Features            []meterRow
	Devices, Scale      []distView
	// 运行环境：版本单独一列，架构与部署方式叠在另一列。
	Versions distView
	EnvSide  []distView
}

func share(n, total int) string {
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(total))
}

func row(label string, n, total int) meterRow {
	width := 0.0
	if total > 0 {
		width = 100 * float64(n) / float64(total)
	}
	return meterRow{Label: label, Count: n, Share: share(n, total), Bar: template.CSS(fmt.Sprintf("--w:%.2f%%", width))}
}

func sum(d distribution) int {
	total := 0
	for _, n := range d {
		total += n
	}
	return total
}

func ordered(title string, d distribution, buckets []band, active int) distView {
	total := sum(d)
	view := distView{Title: title}
	if total == 0 {
		return view
	}
	if total < active {
		view.Basis = fmt.Sprintf("按上报这一项的 %d 个实例", total)
	}
	for _, b := range buckets {
		view.Rows = append(view.Rows, row(b.label, d[b.key], total))
	}
	return view
}

func devices(title string, d distribution, active int) distView {
	view := ordered(title, d, deviceBuckets, active)
	if total := sum(d); total > 0 {
		view.Aside = share(total-d[heartbeat.Zero], total) + " 用过"
	}
	return view
}

func versions(d distribution, active int) distView {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if d[keys[i]] != d[keys[j]] {
			return d[keys[i]] > d[keys[j]]
		}
		return keys[i] > keys[j]
	})
	total := sum(d)
	view := distView{Title: "应用版本"}
	rest := 0
	for i, k := range keys {
		if i >= versionRows {
			rest += d[k]
			continue
		}
		label := k
		if k == heartbeat.DevVersion {
			label = "开发版本"
		}
		view.Rows = append(view.Rows, row(label, d[k], total))
	}
	if rest > 0 {
		view.Rows = append(view.Rows, row("其他", rest, total))
	}
	return view
}

func newPageView(s Summary) pageView {
	a := s.Active30d
	f := s.Features
	return pageView{
		Active7d: s.Active7d, Active30d: a, GeneratedAt: s.GeneratedAt,
		Features: []meterRow{
			row("自动整理", f.AutoCuration, a), row("管家模型", f.StewardModel, a), row("MCP 令牌", f.MCPToken, a),
			row("局域网设备", f.LANDevices, a), row("参数均衡或卷积", f.DSP, a), row("定时扫描", f.ScheduledScan, a),
		},
		Devices: []distView{
			devices("浏览器", s.Devices30d["browser"], a), devices("UPnP / DLNA", s.Devices30d["upnp"], a),
			devices("Google Cast", s.Devices30d["cast"], a), devices("AirPlay", s.Devices30d["airplay"], a),
		},
		Scale: []distView{
			ordered("曲目数", s.Library["tracks"], libraryBuckets, a), ordered("发行数", s.Library["releases"], libraryBuckets, a),
			ordered("启用的成员", s.Members, memberBuckets, a), ordered("启用的插件", f.Plugins, pluginBuckets, a),
		},
		Versions: versions(s.Versions, a),
		EnvSide: []distView{
			ordered("CPU 架构", s.Arch, []band{{"amd64", "amd64"}, {"arm64", "arm64"}}, a),
			ordered("部署方式", s.Container, containerBuckets, a),
		},
	}
}
