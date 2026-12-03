package ansible

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// commitArchiveFill runs the hook of a remote's fill of a collection archive the way the item store does: the inspection of the fill
// travels to OnCommit, in the fill's transaction.
func commitArchiveFill(t *testing.T, h *formattest.Host, f *Format, st *ansibletest.Store, ns, name, ver string) {
	t.Helper()
	path := ArtifactPath(ns, name, ver)
	archive := collectiontest.Build(collectiontest.Spec{Namespace: ns, Name: name, Version: ver})
	ins, err := remoteAdapter{f: f}.InspectFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: path}, spooled{archive})
	if err != nil {
		t.Fatal(err)
	}
	item := h.PutItem(path, "application/gzip", archive)
	if err := h.Write(context.Background(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
		return f.OnCommit(context.Background(), tx, formats.CommitEvent{
			Origin: formats.OriginFill, Repo: h.Ref(), Item: item, Path: formats.Path{Path: path}, Size: int64(len(archive)),
			Inspection: ins, Packages: w, Data: st,
		})
	}); err != nil {
		t.Fatal(err)
	}
}

// TestR_ANS_060_AFillOfACollectionArchiveQueuesTheDescriptionOfItsCollection: the fill of a collection archive queues
// ansible-remote-describe of its collection in the fill's transaction, one per repository and collection while it waits, and the fill of
// a version fetched again after an eviction queues it again. Unit, the twin, archives of a few hundred bytes, milliseconds.
func TestR_ANS_060_AFillOfACollectionArchiveQueuesTheDescriptionOfItsCollection(t *testing.T) {
	f, st := New(), &ansibletest.Store{}
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: st, Resolver: noShadow{}})
	repo := h.Ref().ID
	for _, c := range []struct{ name, ver string }{{"tools", "1.0.0"}, {"tools", "1.1.0"}, {"other", "2.0.0"}} {
		commitArchiveFill(t, h, f, st, "acme", c.name, c.ver)
	}
	want := []ansibletest.DescribeJob{{RepoID: repo, Name: "acme.tools"}, {RepoID: repo, Name: "acme.other"}}
	if got := st.TakeDescribes(); !slices.Equal(got, want) {
		t.Errorf("the jobs of three fills of two collections: %+v, want %+v", got, want)
	}
	commitArchiveFill(t, h, f, st, "acme", "tools", "1.0.0")
	if got := st.TakeDescribes(); !slices.Equal(got, want[:1]) {
		t.Errorf("the jobs of a version fetched again: %+v, want %+v", got, want[:1])
	}
}

// countedDocuments is a lent upstream that answers documents by path and logs the paths asked.
type countedDocuments struct {
	documents
	asked []string
}

func (d *countedDocuments) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	d.asked = append(d.asked, path)
	return d.documents.Document(ctx, path, variant)
}

// TestR_ANS_060_TheDescriptionRecordsTheFlagTheCollectionDocumentStates: the job reads the collection document through the remote and
// records the upstream's flag of a collection the repository holds: set where the document says deprecated, cleared where it says not.
// A collection the repository does not hold asks for nothing, an upstream without the document changes nothing, and the document of
// another collection is refused and records nothing. Unit, the twin and stub documents of a hundred bytes, milliseconds.
func TestR_ANS_060_TheDescriptionRecordsTheFlagTheCollectionDocumentStates(t *testing.T) {
	ctx := context.Background()
	f, st := New(), &ansibletest.Store{}
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: st, Resolver: noShadow{}})
	repo := h.Ref().ID
	commitArchiveFill(t, h, f, st, "acme", "tools", "1.0.0")
	deprecated := func() bool {
		t.Helper()
		_, found, err := st.CollectionDeprecation(ctx, nil, repo, "acme.tools")
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	docPath := CollectionDocumentPath("acme", "tools")
	up := &countedDocuments{documents: documents{docs: map[string][]byte{
		docPath: []byte(`{"namespace":"acme","name":"tools","deprecated":true}`),
	}}}
	if err := DescribeCached(ctx, up, st, repo, "acme.tools"); err != nil || !deprecated() {
		t.Fatalf("a document that says deprecated: %v, recorded %v", err, deprecated())
	}
	if !slices.Equal(up.asked, []string{docPath}) {
		t.Errorf("documents asked %v, want the collection document alone", up.asked)
	}

	up.docs[docPath] = []byte(`{"namespace":"acme","name":"other","deprecated":false}`)
	if err := DescribeCached(ctx, up, st, repo, "acme.tools"); err == nil || !deprecated() {
		t.Errorf("the document of another collection: %v, recorded %v; want a refusal and the flag kept", err, deprecated())
	}
	delete(up.docs, docPath)
	if err := DescribeCached(ctx, up, st, repo, "acme.tools"); err != nil || !deprecated() {
		t.Errorf("an upstream without the document: %v, recorded %v; want the flag kept", err, deprecated())
	}
	up.docs[docPath] = []byte(`{"namespace":"acme","name":"tools","deprecated":false}`)
	if err := DescribeCached(ctx, up, st, repo, "acme.tools"); err != nil || deprecated() {
		t.Errorf("a document that says not deprecated: %v, recorded %v; want it cleared", err, deprecated())
	}

	up.asked = nil
	if err := DescribeCached(ctx, up, st, repo, "acme.none"); err != nil || len(up.asked) != 0 {
		t.Errorf("a collection the repository does not hold: %v, documents asked %v", err, up.asked)
	}
}
