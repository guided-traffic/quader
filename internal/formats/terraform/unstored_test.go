package terraform

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// fullRemote is a remote whose documents the object store does not take: an answer of the upstream comes with the refusal of what only
// the store could answer.
type fullRemote struct{ *storedRemote }

func (f fullRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	doc, err := f.MemRemote.Metadata(ctx, rq, p, variant)
	if err == nil && !doc.Status.Negative {
		doc.NotStored = errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "the object store is full", errs.WithMemberFailure())
	}
	return doc, err
}

func (f fullRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, _ time.Time) (*formats.RemoteDocument, error) {
	return f.Metadata(ctx, rq, p, variant)
}

// TestR_TF_017_AModuleWhoseLocationTheObjectStoreDidNotTake: the download answer of a module version reaches the client; the archive,
// whose upstream request is built from the stored answer, is refused as not stored, and passes the gate where an earlier answer is
// stored. Unit, documents of a few hundred bytes.
func TestR_TF_017_AModuleWhoseLocationTheObjectStoreDidNotTake(t *testing.T) {
	ctx := context.Background()
	base := "v1/modules/" + moduleUpstreamPkg + "/" + moduleGitHub
	h, sr := moduleRemoteStore(moduleUpstream(), func(o *formattest.HostOptions) { o.Remote = fullRemote{o.Remote.(*storedRemote)} })
	if r, err := h.Serve(ctx, http.MethodGet, base+"/download", nil, false); err != nil || r.Code != http.StatusNoContent {
		t.Errorf("the download answer: %d %v, want it passed on", r.Code, err)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, base+"/archive.tar.gz", nil)
	if err != nil {
		t.Fatal(err)
	}
	archive := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	if _, err := (remoteAdapter{}).BeforeArtifact(ctx, h, rq, archive); errs.KindOf(err) != errs.InsufficientStorage {
		t.Errorf("the archive without a stored location: %v, want it refused as not stored", err)
	}
	sr.stored[LocationPath(moduleUpstreamPkg, moduleGitHub)] = locationDoc(moduleGitHubLoc)
	if _, err := (remoteAdapter{}).BeforeArtifact(ctx, h, rq, archive); err != nil {
		t.Errorf("the archive over a stored location: %v, want it fetched", err)
	}
}
