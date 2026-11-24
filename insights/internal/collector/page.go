package collector

import (
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

//go:embed summary.html
var pageHTML string

var summaryPage = template.Must(template.New("summary").Parse(pageHTML))

// 版本最多单列的个数，其余并入“其他”。
const versionParts = 4

// 首屏唱片外圈的半径，金色弧长按本周仍活跃的占比计算。
const discRadius = 214

type band struct {
	key, label string
}

var (
	libraryBands = []band{{heartbeat.Zero, "0"}, {heartbeat.OneTo999, "1–999"}, {heartbeat.OneTo10k, "1 千–1 万"},
		{heartbeat.TenTo50k, "1 万–5 万"}, {heartbeat.FiftyKPlus, "5 万以上"}}
	memberBands = []band{{heartbeat.One, "1 人"}, {heartbeat.TwoToFive, "2–5 人"}, {heartbeat.SixTo20, "6–20 人"},
		{heartbeat.TwentyOnePlus, "21 人以上"}}
	pluginBands = []band{{heartbeat.Zero, "无"}, {heartbeat.One, "1 个"}, {heartbeat.TwoToFive, "2–5 个"},
		{heartbeat.SixPlus, "6 个以上"}}
	deviceBands = []band{{heartbeat.Zero, "无"}, {heartbeat.One, "1 台"}, {heartbeat.TwoToFive, "2–5 台"},
		{heartbeat.SixPlus, "6 台以上"}}
	archBands      = []band{{"amd64", "amd64"}, {"arm64", "arm64"}}
	containerBands = []band{{"true", "容器"}, {"false", "其他方式"}}
)

// 有序档位在金色色阶上的级数（1 最浅，5 最深）；档位越高越深。
var steps = map[int][]int{0: {}, 1: {4}, 2: {2, 4}, 3: {2, 3, 5}, 4: {2, 3, 4, 5}, 5: {1, 2, 3, 4, 5}}

// ranked 是排行榜或大数字的一项。
type ranked struct {
	Rank, Label, Share, Note string
	Count, Total             int
	Bar                      template.CSS
}

// part 是一个档位：频谱里的一根柱子，也是“全部数字”表格里的一行。
type part struct {
	Label  string
	Count  int
	Share  string
	Height template.CSS
	Step   int
	Folded bool
}

// split 是一项按档位分开的分布，Total 为上报这一项的实例数。
type split struct {
	Title, Basis, Summary string
	Total                 int
	Parts                 []part
}

// ratio 是两段式的分布，只突出第一段。
type ratio struct {
	Title, Share, Caption string
}

type pageView struct {
	Active7d, Active30d int
	GeneratedAt         time.Time
	WeekShare           string
	// WeekArc 是唱片金色弧的 stroke-dasharray。
	WeekArc           string
	Features, Outputs []ranked
	Scale             []split
	Versions          split
	Arch, Container   ratio
	// Tables 是“全部数字”里的表格：设备台数、规模、版本、架构与部署方式。
	Tables []split
}

func share(n, total int) string {
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(total))
}

func width(n, total int) template.CSS {
	w := 0.0
	if total > 0 {
		w = 100 * float64(n) / float64(total)
	}
	return template.CSS(fmt.Sprintf("--w:%.2f%%", w))
}

func sum(d distribution) int {
	total := 0
	for _, n := range d {
		total += n
	}
	return total
}

// basis 在上报这一项的实例少于 30 天活跃实例时说明分母。
func basis(total, active int) string {
	if total > 0 && total < active {
		return fmt.Sprintf("按上报这一项的 %d 个实例", total)
	}
	return ""
}

// finish 计算柱高（相对最高的一根）与读屏说明。
func finish(s split) split {
	highest := 0
	for _, p := range s.Parts {
		highest = max(highest, p.Count)
	}
	for i, p := range s.Parts {
		h := 0.0
		if highest > 0 {
			h = 100 * float64(p.Count) / float64(highest)
		}
		s.Parts[i].Height = template.CSS(fmt.Sprintf("--h:%.2f%%", h))
	}
	if s.Total == 0 {
		s.Summary = s.Title + "：暂无上报"
		return s
	}
	items := make([]string, 0, len(s.Parts))
	for _, p := range s.Parts {
		items = append(items, p.Label+" 占 "+p.Share)
	}
	s.Summary = s.Title + "：" + strings.Join(items, "，")
	return s
}

func newSplit(title string, d distribution, bands []band, active int) split {
	total := sum(d)
	s := split{Title: title, Total: total, Basis: basis(total, active)}
	ladder := steps[len(bands)]
	for i, b := range bands {
		n := d[b.key]
		s.Parts = append(s.Parts, part{Label: b.label, Count: n, Share: share(n, total), Step: ladder[i]})
	}
	return finish(s)
}

// compareNumeric 按数值比较两个十进制数字串，不受整数位宽限制；心跳校验允许预发布标识带前导零。
func compareNumeric(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func numeric(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// comparePre 按语义化版本规则比较预发布标识：数字按数值、数字低于字母、前缀相同时短的更旧。
func comparePre(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		nx, ny := numeric(x[i]), numeric(y[i])
		var c int
		switch {
		case nx && ny:
			c = compareNumeric(x[i], y[i])
		case nx:
			c = -1
		case ny:
			c = 1
		default:
			c = strings.Compare(x[i], y[i])
		}
		if c != 0 {
			return c
		}
	}
	return len(x) - len(y)
}

// newer 报告 a 是否比 b 新；开发版本排在所有正式版本之后。版本号已由心跳校验保证格式。
func newer(a, b string) bool {
	if a == heartbeat.DevVersion || b == heartbeat.DevVersion {
		return b == heartbeat.DevVersion && a != heartbeat.DevVersion
	}
	coreA, preA, _ := strings.Cut(a, "-")
	coreB, preB, _ := strings.Cut(b, "-")
	na, nb := strings.Split(coreA, "."), strings.Split(coreB, ".")
	for i := range 3 {
		if c := compareNumeric(na[i], nb[i]); c != 0 {
			return c > 0
		}
	}
	if (preA == "") != (preB == "") {
		return preA == ""
	}
	return comparePre(preA, preB) > 0
}

// versions 取实例最多的几个版本，从新到旧排列，最新的最深；其余并入“其他”。
func versions(d distribution, active int) split {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if d[keys[i]] != d[keys[j]] {
			return d[keys[i]] > d[keys[j]]
		}
		return newer(keys[i], keys[j])
	})
	rest := 0
	if len(keys) > versionParts {
		for _, k := range keys[versionParts:] {
			rest += d[k]
		}
		keys = keys[:versionParts]
	}
	sort.Slice(keys, func(i, j int) bool { return newer(keys[i], keys[j]) })
	total := sum(d)
	s := split{Title: "应用版本", Total: total, Basis: basis(total, active)}
	ladder := steps[len(keys)]
	for i, k := range keys {
		label := k
		if k == heartbeat.DevVersion {
			label = "开发版本"
		}
		s.Parts = append(s.Parts, part{Label: label, Count: d[k], Share: share(d[k], total), Step: ladder[len(keys)-1-i]})
	}
	if rest > 0 {
		s.Parts = append(s.Parts, part{Label: "其他", Count: rest, Share: share(rest, total), Folded: true})
	}
	return finish(s)
}

func output(label string, d distribution) ranked {
	total := sum(d)
	used := total - d[heartbeat.Zero]
	r := ranked{Label: label, Count: used, Total: total, Share: share(used, total), Bar: width(used, total), Note: "还没有实例上报"}
	if total > 0 {
		r.Note = fmt.Sprintf("%d 个实例上报", total)
	}
	return r
}

// rank 按实例数从高到低排列，同数时保持原顺序，并编上名次。
func rank(items []ranked) []ranked {
	sort.SliceStable(items, func(i, j int) bool { return items[i].Count > items[j].Count })
	for i := range items {
		items[i].Rank = fmt.Sprintf("%02d", i+1)
	}
	return items
}

func newPageView(s Summary) pageView {
	a := s.Active30d
	f := s.Features
	feature := func(label string, n int) ranked {
		return ranked{Label: label, Count: n, Total: a, Share: share(n, a), Bar: width(n, a)}
	}
	circumference := 2 * math.Pi * discRadius
	arc := 0.0
	if a > 0 {
		arc = circumference * float64(s.Active7d) / float64(a)
	}
	scale := []split{
		newSplit("曲目数", s.Library["tracks"], libraryBands, a), newSplit("发行数", s.Library["releases"], libraryBands, a),
		newSplit("启用的成员", s.Members, memberBands, a), newSplit("启用的插件", f.Plugins, pluginBands, a),
	}
	v := versions(s.Versions, a)
	tables := []split{
		newSplit("浏览器输出端数", s.Devices30d["browser"], deviceBands, a),
		newSplit("UPnP / DLNA 输出端数", s.Devices30d["upnp"], deviceBands, a),
		newSplit("Google Cast 输出端数", s.Devices30d["cast"], deviceBands, a),
		newSplit("AirPlay 输出端数", s.Devices30d["airplay"], deviceBands, a),
	}
	tables = append(tables, scale...)
	tables = append(tables, v, newSplit("CPU 架构", s.Arch, archBands, a), newSplit("部署方式", s.Container, containerBands, a))
	arch := ratio{Title: "CPU 架构", Share: "—", Caption: "暂无上报"}
	if n := sum(s.Arch); n > 0 {
		arch.Share, arch.Caption = share(s.Arch["amd64"], n), "amd64；其余 "+share(s.Arch["arm64"], n)+" 是 arm64"
	}
	container := ratio{Title: "部署方式", Share: "—", Caption: "暂无上报"}
	if n := sum(s.Container); n > 0 {
		container.Share, container.Caption = share(s.Container["true"], n), "在容器里运行"
	}
	return pageView{
		Active7d: s.Active7d, Active30d: a, GeneratedAt: s.GeneratedAt,
		WeekShare: share(s.Active7d, a), WeekArc: fmt.Sprintf("%.1f %.1f", arc, circumference),
		Features: rank([]ranked{
			feature("自动整理", f.AutoCuration), feature("定时扫描", f.ScheduledScan), feature("管家模型", f.StewardModel),
			feature("局域网设备", f.LANDevices), feature("参数均衡或卷积", f.DSP), feature("MCP 令牌", f.MCPToken),
		}),
		Outputs: []ranked{
			output("浏览器", s.Devices30d["browser"]), output("UPnP / DLNA", s.Devices30d["upnp"]),
			output("Google Cast", s.Devices30d["cast"]), output("AirPlay", s.Devices30d["airplay"]),
		},
		Scale: scale, Versions: v, Arch: arch, Container: container, Tables: tables,
	}
}
