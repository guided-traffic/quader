package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// Step 5a, the delivery rules before a fill (R-REPO-025): what a request of a client is asked before its upstream is. The decision of one
// file is formats.UndeliveredFile, which the serve point asks as well (rulesRefusal).

// undelivered is step 5a of a client's request (R-CUR-003, R-REPO-025): the refusal of the repository's delivery rules for the
// descriptor the format's classification gives the path, from the replica's snapshot. A path of no package (a search, a service
// index) is decided by none; a document or an artifact of no version is decided by the package's decision (an OCI blob, R-OCI-038).
// A file whose name does not carry the version its rules compare (a Debian pool file) is decided here by its package alone, and by its
// version once the format's gate has read the facts that name it (fileUndelivered).
func undelivered(rq *formats.Request, p formats.Path, info formats.PathInfo, kind proxy.Kind) error {
	rk := rules.KindDocument
	if kind == proxy.Artifact {
		rk = rules.KindArtifact
	}
	return formats.UndeliveredFile(rq, p, info, formats.ServeFacts{}, false, rk)
}

// fileUndelivered is step 5a for a file whose name does not carry the version its rules compare (servefacts.Kind.VersionInFacts):
// decided by the version the facts of the format's gate name, which it read from the format's rows and not from the upstream, before the
// upstream is asked for the file; nil for every other file, decided by undelivered alone (R-CUR-003, R-DEB-036). The requests of a
// background pass and of the upstream catalogue are not refused by the rules (R-CUR-014, R-CUR-008).
func (r *remote) fileUndelivered(ctx context.Context, rq *formats.Request, p formats.Path, facts formats.ServeFacts) error {
	if !serveKeyOf(rq.RepoRef(), p).Kind.VersionInFacts() || ctx.Value(catalogueFlow{}) != nil {
		return nil
	}
	if _, bg := backgroundFrom(ctx); bg {
		return nil
	}
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok {
		return nil
	}
	return formats.UndeliveredFile(rq, p, f.Classify(p), facts, true, rules.KindArtifact)
}
