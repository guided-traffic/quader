package conan

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CONAN_017_ARevisionTheUpstreamNoLongerListsCarriesTheFactUntilItIsListedAgain: a stored revisions answer marks the held revision
// it leaves out and clears the ones it names, latest clears the one it names, an answer the engine keeps older says nothing, the 404 of a
// revision's files or of a binary's latest marks what it took, and a revisions answer that lists none marks the version (R-REPO-079,
// Q-CONAN-78, Q-CONAN-79). Unit over the data port's twin, answers below a kilobyte.
func TestR_CONAN_017_ARevisionTheUpstreamNoLongerListsCarriesTheFactUntilItIsListedAgain(t *testing.T) {
	ctx := t.Context()
	const at = "2026-12-01T10:00:00Z"
	older, newer := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/1.0.0", "two")
	binary := conantest.Binary(older, "Linux", "one")
	repo := formats.RepoRef{ID: 7}
	st := newTwin()
	for i, r := range []conantest.Revision{older, newer, binary} {
		st.revisions = append(st.revisions, &twinRevision{
			key:   rows.Key{RepoID: repo.ID, Name: r.Ref.Name, Version: r.Ref.VersionText(), RRev: r.RRev, PackageID: r.PkgID, PRev: r.PRev},
			row:   rows.Revision{ID: int64(i + 1), Complete: true, RevisedAt: time.Date(2026, 12, 1, i, 0, 0, 0, time.UTC)},
			files: []rows.File{{ItemID: int64(i + 1), Path: "conanmanifest.txt"}},
		})
	}
	ref := "v2/conans/acme-core/1.0.0/_/_"
	fill := func(p string, body []byte, kept bool) {
		t.Helper()
		ev := formats.FillEvent{Repo: repo, Path: formats.Path{Path: p}, Prepared: formats.Prepared{Data: answerOf(t, p, body)}, FetchedAt: time.Now(), Data: st}
		if kept {
			ev.StoredAt = ev.FetchedAt.Add(time.Second)
		}
		if _, err := (remoteAdapter{}).OnFill(ctx, nil, ev); err != nil {
			t.Fatal(err)
		}
	}
	deleted := func(p string) {
		t.Helper()
		if !(remoteAdapter{}).DeletesRevisions(formats.Path{Path: p}, "") {
			t.Fatalf("the 404 of %s takes no revision", p)
		}
		if err := (remoteAdapter{}).RevisionsDeleted(ctx, nil, formats.DeletionEvent{Repo: repo, Path: formats.Path{Path: p}, Data: st}); err != nil {
			t.Fatal(err)
		}
	}
	marked := func(want ...conantest.Revision) {
		t.Helper()
		var got, names []string
		for _, r := range st.revisions {
			if !r.goneAt.IsZero() {
				got = append(got, r.key.RRev+r.key.PRev)
			}
		}
		for _, r := range want {
			names = append(names, r.RRev+r.PRev)
		}
		if strings.Join(got, ",") != strings.Join(names, ",") {
			t.Fatalf("marked %v, want %v", got, names)
		}
	}

	fill(ref+"/revisions", conantest.RevisionsJSON(conantest.Dated{Revision: newer.RRev, Time: at}), false)
	marked(older)
	first := st.revisions[0].goneAt
	fill(ref+"/revisions", conantest.RevisionsJSON(conantest.Dated{Revision: newer.RRev, Time: at}), false)
	if st.revisions[0].goneAt != first {
		t.Error("a mark must keep the time it was first set")
	}
	fill(ref+"/latest", conantest.LatestJSON(conantest.Dated{Revision: older.RRev, Time: at}), true)
	marked(older) // the engine keeps the stored answer, which is newer
	fill(ref+"/latest", conantest.LatestJSON(conantest.Dated{Revision: older.RRev, Time: at}), false)
	marked()

	deleted(older.Dir() + "/files")
	marked(older)
	deleted(older.Dir() + "/packages/" + binary.PkgID + "/latest")
	marked(older, binary)
	fill(older.Dir()+"/packages/"+binary.PkgID+"/revisions", conantest.RevisionsJSON(conantest.Dated{Revision: binary.PRev, Time: at}), false)
	marked(older)
	deleted(ref + "/latest")
	marked(older, newer)
	if (remoteAdapter{}).DeletesRevisions(formats.Path{Path: older.Dir() + "/search"}, "") {
		t.Error("a binary search's 404 says nothing of a revision")
	}

	// The view's revisions carry the mark in the form of the version's upstreamGone.
	revs, err := st.Revisions(ctx, nil, rows.Key{RepoID: repo.ID, Name: "acme-core", Version: "1.0.0"}, maxViewRevisions)
	if err != nil || len(revs) != 2 || revs[0].GoneAt.IsZero() || goneOf(revs[0].GoneAt) == nil || goneOf(time.Time{}) != nil {
		t.Errorf("the held revisions %+v, %v", revs, err)
	}

	// A version stays unmarked while its upstream lists one revision of it; a revisions answer that lists none speaks for it alone.
	l, ok := (remoteAdapter{}).ListedVersions(formats.Path{}, "", answerOf(t, ref+"/revisions", conantest.RevisionsJSON(conantest.Dated{Revision: newer.RRev, Time: at})))
	if !ok || !l.Partial || l.Packages[0].Versions[0] != "1.0.0" {
		t.Errorf("a list of one revision: %+v %v", l, ok)
	}
	l, ok = (remoteAdapter{}).ListedVersions(formats.Path{}, "", answerOf(t, ref+"/revisions", []byte(`{"revisions":[]}`)))
	if p := l.Packages; !ok || l.Partial || len(p) != 1 || len(p[0].Versions) != 0 || !p[0].Covers("1.0.0") || p[0].Covers("1.1.0") {
		t.Errorf("a list of no revision: %+v %v", l, ok)
	}
}

// TestR_CONAN_017_AFetchedFilesRevisionIsMarkedWhereTheStoredListLeavesItOut: a revision whose file is committed after a list of its level
// that leaves it out carries the mark, and keeps its time over the next file, also of a complete revision; one that latest or the list
// names, or of which nothing is stored, carries none; and the version is stored as one the upstream no longer offers only where the list
// names no revision at all (R-REPO-079, Q-CONAN-78, Q-CONAN-79). In process, three files per case, below a kilobyte each.
func TestR_CONAN_017_AFetchedFilesRevisionIsMarkedWhereTheStoredListLeavesItOut(t *testing.T) {
	recipe, other := conantest.Recipe("acme-core/1.0.0", "one"), conantest.Recipe("acme-core/1.0.0", "two")
	at := func(r conantest.Revision) conantest.Dated {
		return conantest.Dated{Revision: r.RRev, Time: "2026-12-01T10:00:00Z"}
	}
	for _, c := range []struct {
		name              string
		latest, revisions []byte
		marked, version   bool
	}{
		{"nothing stored", nil, nil, false, false},
		{"latest names another, no list stored", conantest.LatestJSON(at(other)), nil, false, false},
		{"the list names another", conantest.LatestJSON(at(other)), conantest.RevisionsJSON(at(other)), true, false},
		{"the list names it", conantest.LatestJSON(at(other)), conantest.RevisionsJSON(at(other), at(recipe)), false, false},
		{"latest names it, the list another", conantest.LatestJSON(at(recipe)), conantest.RevisionsJSON(at(other)), false, false},
		{"the list names none", nil, []byte(`{"revisions":[]}`), true, true},
		{"the list does not read", nil, []byte(`{"revisions":1}`), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, st := remoteHost(t, &formattest.MemRemote{})
			l, _ := parseStored(recipe.Stored("conanfile.py"))
			for seg, body := range map[string][]byte{segLatest: c.latest, segRevisions: c.revisions} {
				if body != nil {
					st.documents[l.document(seg)] = body
				}
			}
			var first time.Time
			for i, name := range []string{"conanmanifest.txt", "conanfile.py", "conan_sources.tgz"} { // complete with the second
				if err := fetched(recipe, name)(h); err != nil {
					t.Fatal(err)
				}
				gone := st.revisions[0].goneAt
				if i == 0 {
					first = gone
				}
				if gone.IsZero() == c.marked || gone != first {
					t.Errorf("after %s the mark is of %v, first of %v, want one %t", name, gone, first, c.marked)
				}
			}
			if vs := h.StoredVersions(); len(vs) != 1 || vs[0].Unlisted != c.version {
				t.Errorf("stored %+v, want the version unlisted %t", vs, c.version)
			}
		})
	}
}

// answerOf is the fill data of an upstream's document.
func answerOf(t *testing.T, p string, body []byte) *docFill {
	t.Helper()
	d := documentAt(t, p)
	a, err := readAnswer(d, body)
	if err != nil {
		t.Fatal(err)
	}
	return &docFill{d: d, a: a}
}
