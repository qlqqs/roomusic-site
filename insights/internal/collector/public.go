package collector

import (
	"cmp"
	"slices"
	"time"
)

// 公开版本分布里单列的版本数，其余并入 "other"。
const publicVersions = 4

// PublicSummary 是公开的使用统计：只有活跃实例数与版本分布。
// 心跳里的其他字段只供维护者用 roomusic-insights -summary 在本地查看。
type PublicSummary struct {
	GeneratedAt time.Time      `json:"generated_at"`
	Active7d    int            `json:"active_7d"`
	Active30d   int            `json:"active_30d"`
	Versions    []VersionCount `json:"versions"` // 实例最多的几个版本，从新到旧，末尾可能有 "other"
}

type VersionCount struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
}

func Public(s Summary) PublicSummary {
	return PublicSummary{GeneratedAt: s.GeneratedAt, Active7d: s.Active7d, Active30d: s.Active30d, Versions: publicVersionCounts(s.Versions)}
}

func publicVersionCounts(d distribution) []VersionCount {
	keys := make([]string, 0, len(d))
	for key := range d {
		keys = append(keys, key)
	}
	newestFirst := func(a, b string) int {
		switch {
		case newer(a, b):
			return -1
		case newer(b, a):
			return 1
		default:
			return cmp.Compare(b, a)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		if byCount := cmp.Compare(d[b], d[a]); byCount != 0 {
			return byCount
		}
		return newestFirst(a, b)
	})
	other := 0
	if len(keys) > publicVersions {
		for _, key := range keys[publicVersions:] {
			other += d[key]
		}
		keys = keys[:publicVersions]
	}
	slices.SortFunc(keys, newestFirst)
	counts := make([]VersionCount, 0, len(keys)+1)
	for _, key := range keys {
		counts = append(counts, VersionCount{Version: key, Count: d[key]})
	}
	if other > 0 {
		counts = append(counts, VersionCount{Version: "other", Count: other})
	}
	return counts
}
