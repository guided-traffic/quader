package npm

import (
	"context"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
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

// tagsPort is the data port with the dist-tags of one package; every other method panics on the nil interface.
type tagsPort struct {
	Store
	tags map[string]string
}

func (p tagsPort) DistTags(context.Context, int64, string) (rows.LocalTags, bool, error) {
	return rows.LocalTags{Tags: p.tags}, p.tags != nil, nil
}

type portsOf struct{ data any }

func (p portsOf) FormatData(formats.ID) any { return p.data }

// TestCleanupProtectsEveryDistTagTarget: a cleanup rule keeps every version a dist-tag of a local package names, with the tag, and a
// remote repository's cache protects nothing (R-NPM-016, storage.md R-STOR-038). Unit, milliseconds, no data.
func TestCleanupProtectsEveryDistTagTarget(t *testing.T) {
	ports := portsOf{tagsPort{tags: map[string]string{"latest": "2.0.0", "next": "3.0.0-rc.1", "stable": "2.0.0"}}}
	got, err := New().CleanupProtected(context.Background(), ports, formats.RepoRef{ID: 7, Class: formats.Local}, "lodash")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]formats.Protection{
		"2.0.0":      {{Kind: formats.ProtectedDistTag, Detail: "latest"}, {Kind: formats.ProtectedDistTag, Detail: "stable"}},
		"3.0.0-rc.1": {{Kind: formats.ProtectedDistTag, Detail: "next"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got, err := New().CleanupProtected(context.Background(), portsOf{tagsPort{}}, formats.RepoRef{ID: 7, Class: formats.Local}, "absent"); err != nil || len(got) != 0 {
		t.Fatalf("a package without tags: %v, %v", got, err)
	}
	if got, err := New().CleanupProtected(context.Background(), ports, formats.RepoRef{ID: 7, Class: formats.Remote}, "lodash"); err != nil || len(got) != 0 {
		t.Fatalf("a remote: %v, %v", got, err)
	}
}
