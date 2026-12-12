package pypi

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The background fetch of a remote file's provenance (formats/pypi.md R-PYPI-029, signatures.md R-SIG-026): a remote's fill of a
// distribution file queues the target `<file>.provenance` (hooks_remote.go); the job signature-fetch hands it here with the upstream of
// the repository for one run. The provenance is stored as a client's read of it is, a document of the page's period, and the commit hook
// detects its attestations (R-PYPI-027), which the worker checks.
//
//	fill of packages/p/f.whl ──▶ queue packages/p/f.whl.provenance ──▶ job: the stored page names it? ──▶ GET (integrity API) ──▶ stored
//	                                                                         └─ no: nothing asked

var _ formats.SignatureFetcher = remoteAdapter{}

// FetchSignatures implements [formats.SignatureFetcher]: the target is a file's provenance path. It is fetched through the engine when
// the stored page of the project, read without a request, names a provenance for the file; a 404 stores nothing, and a failure is the
// job's to try again. A target that is no provenance path names nothing to fetch.
func (remoteAdapter) FetchSignatures(ctx context.Context, u discover.Upstream, target string) error {
	d, ok := provenanceOf(target)
	if !ok || !storedPageNames(ctx, u, d.Project, pathBase(target[:len(target)-len(suffixProvenance)])) {
		return nil
	}
	_, _, err := u.Document(ctx, target, "")
	return err
}

// storedPageNames reads the stored page of the project of a remote, without a request, and reports whether it names a provenance for
// the file. An upstream of a run that cannot read a stored document names none.
func storedPageNames(ctx context.Context, u discover.Upstream, project, file string) bool {
	st, ok := u.(interface {
		StoredDocument(ctx context.Context, path, variant string) ([]byte, bool, error)
	})
	if !ok {
		return false
	}
	doc, found, err := st.StoredDocument(ctx, pagePath(project).Path, "")
	if err != nil || !found {
		return false
	}
	return namesProvenance(doc, file)
}
