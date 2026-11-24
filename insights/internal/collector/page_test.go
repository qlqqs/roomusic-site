package collector

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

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
			view := newPageView(PublicSummary{Active7d: tc.active7d, Active30d: tc.active30d})
			if view.WeekShare != tc.share {
				t.Errorf("7 天活跃占比 = %q，期望 %q", view.WeekShare, tc.share)
			}
			if want := fmt.Sprintf("%.1f %.1f", tc.arc, circumference); view.WeekArc != want {
				t.Errorf("7 天活跃弧 = %q，期望 %q", view.WeekArc, want)
			}
		})
	}
}

func TestNewPageViewVersions(t *testing.T) {
	view := newPageView(PublicSummary{
		Active30d: 30,
		Versions: []VersionCount{
			{Version: "1.2.3", Count: 16},
			{Version: "dev", Count: 7},
			{Version: "other", Count: 7},
		},
	})
	want := []versionLine{
		{Label: "1.2.3", Share: "53%", Bar: "--w:53.33%"},
		{Label: "开发版本", Share: "23%", Bar: "--w:23.33%"},
		{Label: "其他", Share: "23%", Bar: "--w:23.33%"},
	}
	if !slices.Equal(view.Versions, want) {
		t.Errorf("版本行 = %+v，期望 %+v", view.Versions, want)
	}
}
