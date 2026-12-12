package version

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestR_HELM_004_VersionsAreReadAsHelmReadsThem: the canonical form of the short, the `v` and the build forms; what Helm's validation
// refuses (`1.0.0.0`, a word, a leading `-`); 128 and 129 bytes. Unit, strings only.
func TestR_HELM_004_VersionsAreReadAsHelmReadsThem(t *testing.T) {
	long := "1.0.0-" + strings.Repeat("a", MaxLength-6)
	for _, c := range []struct{ in, canonical string }{
		{"1.2.3", "1.2.3"},
		{"v1.2", "1.2.0"},
		{"1", "1.0.0"},
		{"v1.22.0-beta.0", "1.22.0-beta.0"},
		{"1.2.3-rc.1+build.7", "1.2.3-rc.1+build.7"},
		{"0.1.0+build.7", "0.1.0+build.7"},
		{"01.02.03", "1.2.3"},
		{long, long},
	} {
		v, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q) = %v", c.in, err)
			continue
		}
		if v.Canonical() != c.canonical || v.Original() != c.in {
			t.Errorf("Parse(%q): canonical %q, original %q; want %q, %q", c.in, v.Canonical(), v.Original(), c.canonical, c.in)
		}
	}
	for _, in := range []string{"", "1.0.0.0", "latest", "-1.0.0", "1.0.0-", "1.0.0+", "1.0.0-01", "1.0.0 ", long + "a"} {
		if _, err := Parse(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %v, want ErrInvalid", in, err)
		}
	}
	a, _ := Parse("v1.2")
	b, _ := Parse("1.2.0")
	if a.Canonical() != b.Canonical() {
		t.Error("v1.2 and 1.2.0 are not one version")
	}
	a, _ = Parse("1.2.3+a")
	b, _ = Parse("1.2.3+b")
	if a.Canonical() == b.Canonical() || Compare(a, b) != 0 {
		t.Error("1.2.3+a and 1.2.3+b are not two versions of equal precedence")
	}
}

// TestR_HELM_004_TheOrderIsPrecedenceThenTheNewerUpload: a list with pre-releases, short forms and build metadata sorts newest first,
// two builds of one precedence the newer upload first. Unit, strings only.
func TestR_HELM_004_TheOrderIsPrecedenceThenTheNewerUpload(t *testing.T) {
	type row struct {
		v  Version
		at time.Time
	}
	t0 := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	var rows []row
	for i, s := range []string{"1.0.0-rc.1", "1.2.3+a", "v1.10", "1.0.0", "1.2.3+b", "1.0.0-beta.2", "1.0.0-beta.11", "2.0.0-alpha", "1.2"} {
		v, err := Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row{v, t0.Add(time.Duration(i) * time.Minute)})
	}
	slices.SortFunc(rows, func(a, b row) int { return Order(a.v, a.at, b.v, b.at) })
	var got []string
	for _, r := range rows {
		got = append(got, r.v.Original())
	}
	want := []string{"2.0.0-alpha", "v1.10", "1.2.3+b", "1.2.3+a", "1.2", "1.0.0", "1.0.0-rc.1", "1.0.0-beta.11", "1.0.0-beta.2"}
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

// TestR_HELM_004_SelectChoosesAsHelmInstallDoes: `--version` takes the version written exactly first, else the first in the index's
// order the constraint admits (the newest build of a precedence); no `--version` takes the newest version without a pre-release; a
// constraint that names a pre-release admits one. Unit, strings only.
func TestR_HELM_004_SelectChoosesAsHelmInstallDoes(t *testing.T) {
	listed := []string{"2.0.0-rc.1", "1.2.3+b", "1.2.3+a", "1.2.3", "v1.1.0", "1.0.0"}
	for _, c := range []struct{ want, got string }{
		{"", "1.2.3+b"},
		{"1.2.3", "1.2.3"},
		{"1.2.3+a", "1.2.3+a"},
		{"v1.1.0", "v1.1.0"},
		{"1.1.0", "v1.1.0"},
		{"~1.0", "1.0.0"},
		{">=2.0.0-0", "2.0.0-rc.1"},
		{"^1", "1.2.3+b"},
	} {
		got, ok, err := Select(listed, c.want)
		if err != nil || !ok || got != c.got {
			t.Errorf("Select(%q) = %q, %v, %v; want %q", c.want, got, ok, err, c.got)
		}
	}
	if got, ok, err := Select([]string{"1.2.3+b", "1.2.3+a"}, "1.2.3"); err != nil || !ok || got != "1.2.3+b" {
		t.Errorf("Select(1.2.3) over two builds = %q, %v, %v; want the newer build", got, ok, err)
	}
	if _, ok, err := Select(listed, "3.x"); ok || err != nil {
		t.Errorf("Select(3.x) found a version or failed: %v, %v", ok, err)
	}
	if _, _, err := Select(listed, "not a constraint"); !errors.Is(err, ErrInvalid) {
		t.Errorf("Select of a malformed constraint = %v, want ErrInvalid", err)
	}
	c, err := ParseConstraint(">=1.29.0-0")
	v, _ := Parse("v1.30.2-eks.1")
	if err != nil || !c.Admits(v) {
		t.Errorf("a kubeVersion constraint does not admit a provider's pre-release: %v", err)
	}
}

// TestR_HELM_004_TheSortKeyOrdersAsCompare: the stored sort key's bytewise order is Compare's over pre-releases, numeric and alphanumeric
// identifiers and lists of two lengths (api-and-ui.md R-API-029); two builds of one version have two keys, and a string that is no
// version sorts before every version. Unit, strings only.
func TestR_HELM_004_TheSortKeyOrdersAsCompare(t *testing.T) {
	asc := []string{
		"0.9.0", "1.0.0-0", "1.0.0-2", "1.0.0-11", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "v1.0.0", "1.2", "1.2.3+a", "1.10.0", "10.0.0",
	}
	for i := range asc {
		for j := range asc {
			a, _ := Parse(asc[i])
			b, _ := Parse(asc[j])
			if want, got := Compare(a, b), bytes.Compare(SortKey(asc[i]), SortKey(asc[j])); want != got {
				t.Errorf("%s against %s: the keys compare %d, Compare says %d", asc[i], asc[j], got, want)
			}
		}
	}
	if bytes.Equal(SortKey("1.2.3+a"), SortKey("1.2.3+b")) {
		t.Error("two builds of one version have one key")
	}
	if bytes.Compare(SortKey("latest"), SortKey("0.0.0-0")) >= 0 {
		t.Error("a string that is no version does not sort before every version")
	}
}
