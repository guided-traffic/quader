package requests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
)

// plainRunner runs a transaction function without a database.
type plainRunner struct{ meta.Runner }

func (plainRunner) InTx(_ context.Context, fn func(meta.Tx) error) error { return fn(nil) }

// tagRules deliver every version but rc, and decide the versions of the names they hold apart from the package.
type tagRules map[string]bool

func (tagRules) Decide(name, version string) rc.Decision {
	return rc.Decision{Delivered: version != "rc" && name != "whole"}
}

func (tagRules) Package(name string) rc.Decision    { return rc.Decision{Delivered: name != "whole"} }
func (r tagRules) NarrowsVersions(name string) bool { return r[name] }

// TestR_CUR_015_ContentIsReadAtTheFirstQuestion: what no delivered tag holds is read once per set, at the first question about a file without a
// version, for the pending names whose tags the rules decide one by one: not for one the rules deliver whole, nor for one withheld whole
// (Q-CUR-108150). What the package view, the suggestions and the queue ask reads nothing. A read that fails answers its error to every
// question. Unit, microseconds.
func TestR_CUR_015_ContentIsReadAtTheFirstQuestion(t *testing.T) {
	var reads [][]string
	var fails error
	s := &Service{o: Options{Runner: plainRunner{}, Content: func(_ context.Context, _ meta.Tx, _ int64, names []string, _ func(name, version string) bool) (map[string][]string, error) {
		reads = append(reads, names)
		return map[string][]string{"app": {"app/_blobs/sha256:a"}}, fails
	}}}
	stored := []q.CatalogueStoredVersionsRow{
		{Name: "app", Version: "1.0", VersionID: 1}, {Name: "app", Version: "rc", VersionID: 2}, {Name: "free", Version: "1.0", VersionID: 3}, {Name: "whole", Version: "1.0", VersionID: 4},
	}
	set := func() rc.Withheld {
		return s.withheldOf(7, []string{"app", "free", "whole"}, stored, nil, tagRules{"app": true, "whole": true})
	}
	w := set()
	if !w.Version("app", "rc") || !w.Package("whole") || w.Package("free") || !slices.Equal(w.IDs(), []int64{2, 4}) || len(w.Names()) != 3 || len(w.Versions("app")) != 1 || w.Empty() {
		t.Error("the versions, ids and packages withheld are not those the rules refuse")
	}
	if len(reads) != 0 {
		t.Errorf("the questions of the package view read the content %d times", len(reads))
	}
	for range 2 {
		held, err := w.Content(t.Context(), "app/_blobs/sha256:a")
		above, err2 := w.Above(t.Context(), "app/_blobs")
		of, err3 := w.ContentOf(t.Context(), "app")
		if !held || !above || len(of) != 1 || err != nil || err2 != nil || err3 != nil {
			t.Errorf("content %v, above %v, of %v; %v %v %v", held, above, of, err, err2, err3)
		}
	}
	if len(reads) != 1 || !slices.Equal(reads[0], []string{"app"}) {
		t.Errorf("read for %v, want once, for app alone", reads)
	}
	reads, fails = nil, errors.New("no connection")
	w = set()
	for range 2 {
		if _, err := w.Content(t.Context(), "app/_blobs/sha256:b"); !errors.Is(err, fails) {
			t.Errorf("a failed read answers %v", err)
		}
	}
	if len(reads) != 1 {
		t.Errorf("a failed read is repeated: %d", len(reads))
	}
}
