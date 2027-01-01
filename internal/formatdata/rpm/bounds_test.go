package rpm

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_RPM_009_AFullFolderSaysWhatHelps: the refusals of an upload and of a change of the folder depth name the folder, the list that
// passed its bound, both numbers, whose limit it is and what helps, for each bound; a root at its bounds is taken. Microseconds.
func TestR_RPM_009_AFullFolderSaysWhatHelps(t *testing.T) {
	l := repodata.DefaultLimits().Root()
	at := repodata.RootSums{Packages: 1, Kept: l.KeptBytes - int64(repodata.MemberPathBytes), Frames: [3]int64{l.FileBytes, l.FileBytes, l.FileBytes}}
	at.Entries = [3]int64{l.ListBytes - int64(repodata.MemberPathBytes) - 1, l.ListBytes - 1, l.ListBytes - 1}
	if err := full("el10/x86_64", at); err != nil {
		t.Fatalf("a root at its bounds: %v", err)
	}
	if err := joins("el10/x86_64", 2, at); err != nil {
		t.Fatalf("a joined root at its bounds: %v", err)
	}
	for _, c := range []struct {
		name         string
		add          repodata.RootSums
		list         string
		holds, short string
	}{
		{"primary", repodata.RootSums{Entries: [3]int64{1, 0, 0}}, "primary", "its list of packages would hold 2147481601 bytes, more than the 2147481600 ", "its list of packages"},
		{"filelists", repodata.RootSums{Entries: [3]int64{0, 1, 0}}, "filelists", "its list of files would hold 2147481601 bytes, more than the 2147481600 ", "its list of files"},
		{"other", repodata.RootSums{Entries: [3]int64{0, 0, 1}}, "other", "its list of changelogs would hold 2147481601 bytes, more than the 2147481600 ", "its list of changelogs"},
		{"rows", repodata.RootSums{Kept: 1}, "rows", "the names, versions and paths of its packages together would hold 134217729 bytes, more than the 134217728 ", "the names, versions and paths of its packages together"},
		{"a stored file", repodata.RootSums{Frames: [3]int64{0, 1, 0}}, "filelists", "its list of files would take 268431361 bytes as stored, more than the 268431360 ", "its list of files"},
	} {
		err := full("el10/x86_64", at.Add(c.add))
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Conflict || e.Code != errs.CodeRPMRootFull || e.Extensions["root"] != "el10/x86_64" || e.Extensions["list"] != c.list || e.Extensions["limit"] == nil {
			t.Errorf("%s: %+v", c.name, err)
			continue
		}
		if want := `The folder "el10/x86_64" is full: with this package ` + c.holds + "Quader's metadata take of one folder. The limit is Quader's own; no setting raises it. " +
			"Delete packages the folder no longer needs, or publish into another folder."; !strings.Contains(e.Error(), want) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, e.Error(), want)
		}
		joined := joins("el10", 1, at.Add(c.add))
		if want := `At the depth 1 the folder "el10" would list more than Quader's metadata take of one folder (` + c.short + ")"; codeOf(joined) != errs.CodeRPMDepthConflict || !strings.Contains(joined.Error(), want) {
			t.Errorf("%s, joined: %v", c.name, joined)
		}
	}
	many := repodata.RootSums{Packages: l.Packages + 1}
	if err := full("", many); err == nil || !strings.Contains(err.Error(), "The repository is full: with this package it would hold 2000001 packages, more than the 2000000 ") ||
		!strings.Contains(err.Error(), "or publish into another repository.") {
		t.Errorf("the repository's top: %v", err)
	}
	if err := joins("", 0, many); err == nil || !strings.Contains(err.Error(), "At the depth 0 the repository would list more than Quader's metadata take of one folder (the number of its packages)") {
		t.Errorf("the repository's top, joined: %v", err)
	}
}

// TestR_RPM_013_ARestoreCountsWhatItsTransactionChanged: a transaction's own changes of a root add up until the commit step, what it takes
// out of the root included, and what a refused unit changed is taken back with its savepoint. Microseconds.
func TestR_RPM_013_ARestoreCountsWhatItsTransactionChanged(t *testing.T) {
	one := repodata.RootSums{Packages: 1, Kept: 5, Entries: [3]int64{10, 20, 30}, Frames: [3]int64{1, 2, 3}}
	tx := &meta.TxState{}
	ownOf(tx).add(7, "el10", one)
	unit := tx.Mark()
	ownOf(tx).add(7, "el10", one)
	ownOf(tx).dropped[7] = true
	ownOf(tx).held[rootKey{7, "el10"}] = true
	tx.Discard(unit)
	if ownOf(tx).held[rootKey{7, "el10"}] {
		t.Error("the refused unit holds the root")
	}
	if own := ownOf(tx).add(7, "el10", one); own.unsure || own.sums != one.Add(one) {
		t.Errorf("after a refused unit the root counts %+v", own)
	}
	ownOf(tx).dropped[7] = true
	if own := ownOf(tx).add(7, "el10", repodata.RootSums{}.Less(one)); !own.unsure || own.sums != one {
		t.Errorf("after a package left the root counts %+v", own)
	}
	if own := ownOf(tx).add(8, "el10", one); own.unsure || own.sums != one {
		t.Errorf("another repository's root of the name counts %+v", own)
	}
}
