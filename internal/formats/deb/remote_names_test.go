package deb

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// namesPort is a data port that answers the shadowing check: what the rows say, and the jobs it was asked to queue. Its rules are tested
// against PostgreSQL (test/integration/debremote).
type namesPort struct {
	restStore
	answer  rows.NameAnswer
	ensured int
	renewed []string
	scope   rows.NameScope
}

func (p *namesPort) ServesName(context.Context, rows.NameScope) (rows.NameAnswer, error) {
	return p.answer, nil
}

func (p *namesPort) ServesStoredName(context.Context, rows.NameScope) (served, known bool, err error) {
	return false, false, nil
}

func (p *namesPort) EnsureParsed(context.Context, rows.NameScope) (bool, error) {
	p.ensured++
	return true, nil
}

func (p *namesPort) RenewReleases(_ context.Context, sc rows.NameScope, dirs []string) error {
	p.scope, p.renewed = sc, dirs
	return nil
}

// TestR_DEB_023_AnAnswerNamesItsReleasesAndTheIndexesParsedBefore: an answer that a name is not served names the stored release of each suite,
// and one that is not known the indexes whose rows are of the file before, with their time, while the parse is queued; a remote that is
// offline names no release. A renewal is asked for by the directories of the releases, in the scope of the virtual repository (R-DEB-023,
// R-REPO-048). Microseconds, no data.
func TestR_DEB_023_AnAnswerNamesItsReleasesAndTheIndexesParsedBefore(t *testing.T) {
	const stable, testing = "dists/stable/InRelease", "dists/testing/Release"
	at := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	p := &namesPort{answer: rows.NameAnswer{
		Releases: []string{stable, testing}, Former: []rows.FormerIndex{{Path: "dists/stable/main/binary-amd64/Packages", ParsedAt: at}},
	}}
	h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: p})
	q := formats.NameQuery{Remote: h.Ref(), Name: "mine", ViaSettings: json.RawMessage(`{"suites":["stable","testing"]}`)}
	docs := []formats.Path{{Path: stable}, {Path: testing}}
	former := []formats.FormerList{{Path: formats.Path{Path: "dists/stable/main/binary-amd64/Packages"}, ParsedAt: at}}
	for _, offline := range []bool{false, true} {
		q.Offline = offline
		rests := docs
		if offline {
			rests = nil
		}
		a, err := remoteAdapter{}.ServesName(t.Context(), h, q)
		if err != nil || a.Served || a.Known || !slices.Equal(a.Rests, rests) || !slices.Equal(a.Former, former) {
			t.Errorf("offline %v: %+v, %v; want not known, resting on %v, with the former lists %v", offline, a, err, rests, former)
		}
	}
	if p.ensured != 2 {
		t.Errorf("%d parses queued, want one per question", p.ensured)
	}
	if err := (remoteAdapter{}).RenewNames(t.Context(), h, q, docs); err != nil || !slices.Equal(p.renewed, []string{"dists/stable", "dists/testing"}) ||
		!slices.Equal(p.scope.Suites, []string{"stable", "testing"}) {
		t.Errorf("the renewal of %v in the suites %v, %v; want both directories", p.renewed, p.scope.Suites, err)
	}
}

// TestR_REPO_048_TheNameScopeIsWhatTheNameServerReads: the scope the shadowing check compares, by the settings the descriptor declares
// (catalog.Facts.NameScope), is the one a question reads, for a repository that sets nothing as for one that sets every list. No data.
func TestR_REPO_048_TheNameScopeIsWhatTheNameServerReads(t *testing.T) {
	e := entry(t)
	for _, member := range []string{"", `{"suites":["stable","testing"],"components":["contrib"],"architectures":["riscv64"],"label":"x"}`} {
		read := nameScope(formats.NameQuery{ViaSettings: json.RawMessage(member)})
		want := catalog.Scope{"suites": append([]string{}, read.Suites...), "components": read.Components, "architectures": read.Architectures}
		if got := e.ScopeOf(json.RawMessage(member)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: compared %v, read %v", member, got, want)
		}
	}
}
