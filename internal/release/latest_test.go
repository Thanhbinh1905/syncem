package release

import "testing"

func TestNewerStableRelease(t *testing.T) {
	for _, tc := range []struct {
		candidate, installed string
		want                 bool
	}{
		{"v2.10.0", "v2.9.99", true},
		{"v10.0.0", "v9.100.100", true},
		{"v2.6.10", "v2.6.9", true},
		{"v2.6.1", "v2.6.1", false},
		{"v2.6.1", "v2.6.2", false},
		{"v2.6.1", "dev", false},
		{"v2.6.1", "", false},
		{"v2.6.1-rc.1", "v2.5.0", false},
		{"v2.06.1", "v2.5.0", false},
	} {
		if got := Newer(tc.candidate, tc.installed); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.candidate, tc.installed, got, tc.want)
		}
	}
}
