package collector

import (
	_ "embed"
	"fmt"
	"html/template"
	"math"

	"github.com/qlqq/roomusic-site/insights/internal/heartbeat"
)

//go:embed summary.html
var pageHTML string

var summaryPage = template.Must(template.New("summary").Parse(pageHTML))

// 首屏唱片外圈的半径，金色弧长按本周仍活跃的占比计算。
const discRadius = 214

type versionLine struct {
	Label, Share string
	Bar          template.CSS
}

type pageView struct {
	Active7d, Active30d       int
	GeneratedAt, GeneratedISO string
	WeekShare                 string
	// WeekArc 是唱片金色弧的 stroke-dasharray。
	WeekArc  string
	Versions []versionLine
}

func share(n, total int) string {
	if total == 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(total))
}

func newPageView(p PublicSummary) pageView {
	a := p.Active30d
	circumference := 2 * math.Pi * discRadius
	arc := 0.0
	if a > 0 {
		arc = circumference * float64(p.Active7d) / float64(a)
	}
	v := pageView{
		Active7d: p.Active7d, Active30d: a,
		GeneratedAt: p.GeneratedAt.Format("2006-01-02 15:04 UTC"), GeneratedISO: p.GeneratedAt.Format("2006-01-02T15:04:05Z"),
		WeekShare: share(p.Active7d, a), WeekArc: fmt.Sprintf("%.1f %.1f", arc, circumference),
	}
	for _, c := range p.Versions {
		label := c.Version
		switch c.Version {
		case "other":
			label = "其他"
		case heartbeat.DevVersion:
			label = "开发版本"
		}
		w := 0.0
		if a > 0 {
			w = 100 * float64(c.Count) / float64(a)
		}
		v.Versions = append(v.Versions, versionLine{Label: label, Share: share(c.Count, a), Bar: template.CSS(fmt.Sprintf("--w:%.2f%%", w))})
	}
	return v
}
