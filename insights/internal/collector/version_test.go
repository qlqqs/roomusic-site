package collector

import "testing"

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		name, newerVersion, olderVersion string
	}{
		{"minor", "0.10.0", "0.9.1"},
		{"release", "1.0.0", "1.0.0-rc.10"},
		{"numeric_prerelease", "1.0.0-rc.10", "1.0.0-rc.2"},
		{"rc", "1.0.0-rc.2", "1.0.0-beta"},
		{"beta", "1.0.0-beta", "1.0.0-alpha.1"},
		{"longer_prerelease", "1.0.0-alpha.1", "1.0.0-alpha"},
		{"numeric_before_text", "1.0.0-alpha", "1.0.0-2"},
		{"beyond_int64", "9223372036854775808.0.0", "9223372036854775807.1.0"},
		{"beyond_uint64_prerelease", "1.0.0-rc.18446744073709551616", "1.0.0-rc.18446744073709551615"},
		{"dev_after_release", "0.0.0", "dev"},
		{"dev_after_prerelease", "0.0.0-alpha", "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !newer(tc.newerVersion, tc.olderVersion) {
				t.Errorf("newer(%q, %q) = false，期望 true", tc.newerVersion, tc.olderVersion)
			}
			if newer(tc.olderVersion, tc.newerVersion) {
				t.Errorf("newer(%q, %q) = true，期望 false", tc.olderVersion, tc.newerVersion)
			}
		})
	}
}

func TestNewerNumericLeadingZero(t *testing.T) {
	for _, pair := range [][2]string{{"1.0.0-02", "1.0.0-2"}, {"1.0.0-2", "1.0.0-02"}} {
		if newer(pair[0], pair[1]) {
			t.Errorf("newer(%q, %q) = true，期望 false", pair[0], pair[1])
		}
	}
}
