package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// deletionLister answers every deleted document with the package its kind names.
type deletionLister struct{ pkg string }

func (l deletionLister) ListedVersions(formats.Path, string, any) (formats.VersionListing, bool) {
	return formats.VersionListing{}, false
}

func (l deletionLister) DeletedVersions(formats.Path, string) (string, string, bool) {
	return l.pkg, "", l.pkg != ""
}

func (l deletionLister) DeletedStoredVersions(formats.Path, string) (string, string, bool) {
	return "stored", "", true
}

// TestR_REPO_079_AStoredDocumentsDeletionIsAskedOfTheFormatsStoredDeletion: the upstream's 404 of a document the cache held asks the
// format's StoredDeletion where it has one, every other 404 its VersionLister (Q-REPO-661). Unit, no I/O.
func TestR_REPO_079_AStoredDocumentsDeletionIsAskedOfTheFormatsStoredDeletion(t *testing.T) {
	both := formats.RemoteCaps{Versions: deletionLister{}, StoredDeletion: deletionLister{}}
	lister := formats.RemoteCaps{Versions: deletionLister{pkg: "listed"}}
	for _, c := range []struct {
		name   string
		caps   formats.RemoteCaps
		stored bool
		want   string // the package marked; "" for none
	}{
		{"a stored document asks StoredDeletion", both, true, "stored"},
		{"a document never stored asks the VersionLister", both, false, ""},
		{"without StoredDeletion a stored document asks the VersionLister", lister, true, "listed"},
		{"no VersionLister marks nothing", formats.RemoteCaps{}, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := &adapter{caps: c.caps}
			pkg, _, ok := a.deleted("doc", "", c.stored)
			if ok != (c.want != "") || pkg != c.want || a.DeletesVersions("doc", "", c.stored) != ok {
				t.Fatalf("deleted: %q %v, want %q", pkg, ok, c.want)
			}
		})
	}
}

// revisionDeleter takes single revisions with a document named "rev", and records the deletions it was asked to mark.
type revisionDeleter struct {
	deletionLister
	marked *[]formats.DeletionEvent
}

func (r revisionDeleter) DeletesRevisions(p formats.Path, _ string) bool { return p.Path == "rev" }

func (r revisionDeleter) RevisionsDeleted(_ context.Context, _ formats.Tx, ev formats.DeletionEvent) error {
	*r.marked = append(*r.marked, ev)
	return nil
}

// TestR_REPO_079_ADeletedDocumentOfOneRevisionIsTheFormatsToMark: the 404 of a document that takes single revisions with it and no version
// (Conan's files of a revision, Q-REPO-727) is handed to the format's RevisionDeletion with its data port; any other leaves it alone. Unit,
// no I/O.
func TestR_REPO_079_ADeletedDocumentOfOneRevisionIsTheFormatsToMark(t *testing.T) {
	var marked []formats.DeletionEvent
	a := &adapter{caps: formats.RemoteCaps{Versions: deletionLister{}, Revisions: revisionDeleter{marked: &marked}}, data: "port"}
	if !a.DeletesVersions("rev", "", false) || a.DeletesVersions("doc", "", false) {
		t.Fatal("the revision's document must be one whose deletion is recorded, another not")
	}
	for _, p := range []string{"rev", "doc"} {
		if err := a.DocumentDeleted(t.Context(), nil, p, "", false); err != nil {
			t.Fatal(err)
		}
	}
	if len(marked) != 1 || marked[0].Path.Path != "rev" || marked[0].Data != "port" {
		t.Fatalf("the format marked %+v, want the revision's document with its data port", marked)
	}
}
