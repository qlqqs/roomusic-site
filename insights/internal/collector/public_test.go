package collector

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"
)

func TestPublicSummaryJSON(t *testing.T) {
	generatedAt := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	summary := Summary{
		GeneratedAt: generatedAt,
		Active7d:    1,
		Active30d:   2,
		Versions:    distribution{"1.2.3": 2},
		Arch:        distribution{"amd64": 2},
		Container:   distribution{"true": 2},
		Library:     map[string]distribution{"tracks": {"0": 2}},
		Members:     distribution{"1": 2},
		Features:    FeatureSummary{ScheduledScan: 2},
		Devices30d:  map[string]distribution{"browser": {"0": 2}},
	}
	data, err := json.Marshal(Public(summary))
	if err != nil {
		t.Fatal(err)
	}
	got := decodePublicSummary(t, data)
	if !got.GeneratedAt.Equal(generatedAt) || got.Active7d != 1 || got.Active30d != 2 {
		t.Errorf("公开活跃汇总 = %+v，期望生成时间 %v，7 天 1 个，30 天 2 个", got, generatedAt)
	}
	want := []VersionCount{{Version: "1.2.3", Count: 2}}
	if !slices.Equal(got.Versions, want) {
		t.Errorf("公开版本分布 = %v，期望 %v", got.Versions, want)
	}
}

func TestPublicSummaryVersionSelection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		versions distribution
		want     []VersionCount
	}{
		{
			name: "top_four_with_tie",
			versions: distribution{
				"1.0.0": 9, "1.1.0": 6, "1.2.0": 4, "1.3.0": 4,
				"1.4.0": 4, "1.5.0": 1, "2.0.0": 2,
			},
			want: []VersionCount{
				{Version: "1.4.0", Count: 4},
				{Version: "1.3.0", Count: 4},
				{Version: "1.1.0", Count: 6},
				{Version: "1.0.0", Count: 9},
				{Version: "other", Count: 7},
			},
		},
		{
			name:     "fewer_than_four",
			versions: distribution{"0.9.1": 5, "0.10.0": 1, "dev": 8},
			want: []VersionCount{
				{Version: "0.10.0", Count: 1},
				{Version: "0.9.1", Count: 5},
				{Version: "dev", Count: 8},
			},
		},
		{
			name:     "exactly_four",
			versions: distribution{"1.0.0-alpha": 4, "1.0.0-beta": 3, "1.0.0-rc.1": 2, "1.0.0": 1},
			want: []VersionCount{
				{Version: "1.0.0", Count: 1},
				{Version: "1.0.0-rc.1", Count: 2},
				{Version: "1.0.0-beta", Count: 3},
				{Version: "1.0.0-alpha", Count: 4},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Public(Summary{Versions: tc.versions}).Versions
			if !slices.Equal(got, tc.want) {
				t.Errorf("公开版本分布 = %v，期望 %v", got, tc.want)
			}
		})
	}
}

func TestPublicSummaryEmptyVersions(t *testing.T) {
	data, err := json.Marshal(Public(Summary{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := decodePublicSummary(t, data).Versions; got == nil || len(got) != 0 {
		t.Errorf("空汇总的 versions 应为 []，实际 JSON 为 %s", data)
	}
}

func decodePublicSummary(t *testing.T, data []byte) PublicSummary {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	want := []string{"active_30d", "active_7d", "generated_at", "versions"}
	if keys := slices.Sorted(maps.Keys(fields)); !slices.Equal(keys, want) {
		t.Errorf("公开 JSON 的键 = %v，期望 %v", keys, want)
	}
	var summary PublicSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	return summary
}
