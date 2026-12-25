package formats

import "testing"

// TestR_REPO_023_OnlyVersionsThatAreNoUpstreamsCountAsOwn: a package of marked versions alone holds none of the repository's own.
// Unit tier, microseconds, no data.
func TestR_REPO_023_OnlyVersionsThatAreNoUpstreamsCountAsOwn(t *testing.T) {
	marked, own := VersionRow{ID: 1, Upstream: true}, VersionRow{ID: 2}
	for _, c := range []struct {
		name string
		live []VersionRow
		want int
	}{
		{"no version", nil, 0},
		{"an upstream's alone", []VersionRow{marked, marked}, 0},
		{"one of its own beside", []VersionRow{marked, own}, 1},
		{"its own alone", []VersionRow{own, own}, 2},
	} {
		if got := OwnVersions(c.live); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
