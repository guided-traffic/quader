package formathost

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

// checkedRow is storedRow as a replica's reader has it: a copy that may be behind the stored row, and the record of the shadowing check,
// whose reads it counts. record is the version recorded, 0 for none that holds now.
type checkedRow struct {
	storedRow
	stored  repository.Repository
	record  int64
	fails   error
	records int
}

func (c *checkedRow) ByIDAfter(context.Context, int64, int64) (repository.Repository, error) {
	c.repo = c.stored
	return c.stored, nil
}

func (c *checkedRow) CheckFill(context.Context, int64) (int64, bool, error) {
	c.records++
	return c.record, c.record != 0, c.fails
}

// TestR_REPO_048_AFillOfTheCheckReadsARemoteThatAChangeEnables: the upstream of a fill the shadowing check queued takes a remote that is
// stored disabled as switched on where a try of the enabling change recorded the version stored, also when the replica's copy is behind it;
// for another version, a record that ended and none it is refused as every background run's, which never reads a record. While it runs, a
// row that is stored again is taken as at its start (Q-REPO-142090). Unit, fakes, milliseconds.
func TestR_REPO_048_AFillOfTheCheckReadsARemoteThatAChangeEnables(t *testing.T) {
	const at = "https://registry.example.org/"
	row := func(version int64, disabled bool) repository.Repository {
		r := storedRepo(t, version, at)
		r.Disabled = disabled
		return r
	}
	deleting := row(2, true)
	deleting.Lifecycle = repository.Deleting
	ref := formats.RepoRef{ID: 7}

	for _, tc := range []struct {
		name         string
		copied, kept repository.Repository
		record       int64
		disabled     bool // as the fill's upstream holds it
		version      int64
	}{
		{"recorded in the version stored", row(2, true), row(2, true), 2, false, 2},
		{"recorded in the version stored, of which the copy is behind", row(1, true), row(2, true), 2, false, 2},
		{"recorded in an earlier version", row(2, true), row(2, true), 1, true, 2},
		{"enabled since the copy, whose version the engine refuses", row(1, true), row(2, false), 1, false, 1},
		{"no record that holds", row(2, true), row(2, true), 0, true, 2},
		{"a remote that is on", row(2, false), row(2, false), 0, false, 2},
		{"a remote being deleted", deleting, deleting, 2, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &checkedRow{storedRow: storedRow{repo: tc.copied}, stored: tc.kept, record: tc.record}
			h := backgroundTestHost(t, &versionEngine{stored: 2}, r)
			u, err := h.CheckFillUpstream(t.Context(), ref)
			if err != nil {
				t.Fatal(err)
			}
			if got := u.(*backgroundUpstream).now().repo; got.Disabled != tc.disabled || got.Version != tc.version {
				t.Errorf("the fill holds version %d, disabled %v; want %d, %v", got.Version, got.Disabled, tc.version, tc.disabled)
			}
			r.repo, r.records = tc.copied, 0
			for _, plain := range []func(context.Context, formats.RepoRef) (discover.Upstream, error){h.BackgroundUpstream, h.BackgroundUpstreamIgnoringYield} {
				u, err := plain(t.Context(), ref)
				if err != nil {
					t.Fatal(err)
				}
				if got := u.(*backgroundUpstream).now().repo; got.Disabled != tc.copied.Disabled || r.records != 0 {
					t.Errorf("another run holds disabled %v after %d reads of the record, want the row as it is and none", got.Disabled, r.records)
				}
			}
		})
	}

	t.Run("a record that cannot be read fails the run", func(t *testing.T) {
		down := errors.New("no database")
		h := backgroundTestHost(t, &versionEngine{}, &checkedRow{storedRow: storedRow{repo: row(2, true)}, fails: down})
		if _, err := h.CheckFillUpstream(t.Context(), ref); !errors.Is(err, down) {
			t.Errorf("the fill starts with %v, want %v", err, down)
		}
	})

	target, _ := url.Parse(at + "x")
	for _, tc := range []struct {
		name   string
		then   repository.Repository
		record int64
		asked  []int64 // the versions the engine was asked with
		over   bool
	}{
		{"enabled meanwhile, it goes on with the row enabled", row(3, false), 2, []int64{2, 3}, false},
		{"stored disabled in another version that a try recorded, it goes on", row(3, true), 3, []int64{2, 3}, false},
		{"stored disabled in another version, it ends", row(3, true), 2, []int64{2}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := &versionEngine{stored: 2}
			r := &checkedRow{storedRow: storedRow{repo: row(2, true)}, stored: row(2, true), record: 2}
			u, err := backgroundTestHost(t, eng, r).CheckFillUpstream(t.Context(), ref)
			if err != nil {
				t.Fatal(err)
			}
			r.stored, r.record, eng.stored = tc.then, tc.record, tc.then.Version
			_, err = u.Get(t.Context(), target, "", 0)
			if errors.Is(err, errRunOver) != tc.over || (err != nil) != tc.over || !slices.Equal(eng.asked, tc.asked) {
				t.Errorf("%v: versions asked %v, want %v and the run over %v", err, eng.asked, tc.asked, tc.over)
			}
		})
	}
}
