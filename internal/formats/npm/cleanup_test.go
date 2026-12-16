package npm

import (
	"context"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestVersionLineIsTheSemVerNumbers: npm's version line is SemVer's three numbers in one line, a pre-release in its release's numbers,
// and a string that is no SemVer version is in no line (storage.md R-STOR-038, ADR-331). Unit, milliseconds, no data.
func TestVersionLineIsTheSemVerNumbers(t *testing.T) {
	for v, want := range map[string][4]string{
		"1.2.3": {"1", "2", "3"}, "0.0.1": {"0", "0", "1"}, "10.20.30": {"10", "20", "30"}, "2.0.0-beta.1": {"2", "0", "0"},
		"1.2.3+build.5": {"1", "2", "3"}, "v1.2.3": {}, "1.2": {}, "latest": {}, "": {},
	} {
		major, minor, patch, line, ok := New().VersionLine(v)
		if got := [4]string{major, minor, patch, line}; got != want || ok != (want != [4]string{}) {
			t.Errorf("VersionLine(%q) = %q, %v; want %q", v, got, ok, want)
		}
	}
}

// tagsPort is the data port with the dist-tags of its packages, by name; every other method panics on the nil interface.
type tagsPort struct {
	Store
	tags map[string]map[string]string
}

func (p tagsPort) DistTagsOf(_ context.Context, _ int64, names []string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, n := range names {
		if t, ok := p.tags[n]; ok {
			out[n] = t
		}
	}
	return out, nil
}

type portsOf struct{ data any }

func (p portsOf) FormatData(formats.ID) any { return p.data }

// TestCleanupProtectsEveryDistTagTarget: a cleanup rule keeps every version a dist-tag of a local package names, with the tag, read for
// a page of packages at once and answering as each package alone (formattest.CheckCleanupProtector, storage.md Q-STOR-829); a package
// without tags and a remote repository's cache protect nothing (R-NPM-016, storage.md R-STOR-038). Unit, milliseconds, no data.
func TestCleanupProtectsEveryDistTagTarget(t *testing.T) {
	ports := portsOf{tagsPort{tags: map[string]map[string]string{
		"lodash": {"latest": "2.0.0", "next": "3.0.0-rc.1", "stable": "2.0.0"},
		"react":  {"latest": "19.0.0"},
		"empty":  {},
	}}}
	local := formats.RepoRef{ID: 7, Class: formats.Local}
	got := formattest.CheckCleanupProtector(t, New(), ports, local, []string{"lodash", "react", "empty"})
	want := map[string]map[string][]formats.Protection{
		"lodash": {
			"2.0.0":      {{Kind: formats.ProtectedDistTag, Detail: "latest"}, {Kind: formats.ProtectedDistTag, Detail: "stable"}},
			"3.0.0-rc.1": {{Kind: formats.ProtectedDistTag, Detail: "next"}},
		},
		"react": {"19.0.0": {{Kind: formats.ProtectedDistTag, Detail: "latest"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got, err := New().CleanupProtected(context.Background(), ports, formats.RepoRef{ID: 7, Class: formats.Remote}, []string{"lodash"}); err != nil || len(got) != 0 {
		t.Fatalf("a remote: %v, %v", got, err)
	}
}
