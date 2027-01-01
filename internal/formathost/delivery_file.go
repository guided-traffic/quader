package formathost

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// Step 5a, the delivery rules before a fill (R-REPO-025): what a request of a client is asked before its upstream is. The decision of one
// file is formats.UndeliveredFile, which the serve point asks as well (rulesRefusal).

// undelivered is step 5a of a client's request (R-CUR-003, R-REPO-025): the refusal of the repository's delivery rules for the
// descriptor the format's classification gives the path, from the replica's snapshot. A path of no package (a search, a service
// index) is decided by none; a document or an artifact of no version is decided by the package's decision (an OCI blob, R-OCI-038).
// A file whose name does not carry the version its rules compare (a Debian pool file) is decided here by its package alone, one whose name
// does not say its package and an RPM package file not at all, and each once the format's gate has read the facts that name it
// (fileUndelivered).
func undelivered(rq *formats.Request, p formats.Path, info formats.PathInfo, kind proxy.Kind) error {
	rk := rules.KindDocument
	if kind == proxy.Artifact {
		rk = rules.KindArtifact
	}
	return formats.UndeliveredFile(rq, p, info, formats.ServeFacts{}, false, rk)
}

// fileUndelivered is step 5a for a file whose name does not carry what its rules compare (servefacts.Kind.VersionInFacts): decided by the
// package and the version the facts of the format's gate name, which it read from the format's rows and not from the upstream, before the
// upstream is asked for the file, and for a file whose version its row alone names (formats.PathInfo.VersionInRow) once the facts hold it:
// read from the stored row (rowFacts), or by the format's gate from what it read before the fetch (R-COMPOSER-027); nil for every other
// file, decided by undelivered alone (R-CUR-003, R-DEB-036, R-RPM-016). The requests of a background pass and of the upstream catalogue are
// not refused by the rules (R-CUR-014, R-CUR-008).
func (r *remote) fileUndelivered(ctx context.Context, rq *formats.Request, p formats.Path, facts formats.ServeFacts) error {
	info, ok := r.decidedByFacts(ctx, rq, p)
	if !ok && facts.RowVersion != "" {
		info, ok = r.clientsFile(ctx, rq, p)
	}
	if !ok {
		return nil
	}
	return formats.UndeliveredFile(rq, p, info, facts, true, rules.KindArtifact)
}

// decidedByFacts says that the rules decide the file of a client's request by what its facts name, and what the format classifies its path
// as. A source package's file of a Debian repository is none: no rule names it.
func (r *remote) decidedByFacts(ctx context.Context, rq *formats.Request, p formats.Path) (formats.PathInfo, bool) {
	key := serveKeyOf(rq.RepoRef(), p)
	if !key.Kind.VersionInFacts() {
		return formats.PathInfo{}, false
	}
	info, ok := r.clientsFile(ctx, rq, p)
	return info, ok && !servefacts.FileSubject(key, info.Package, info.Version, info.Unnamed, info.VersionInRow, formats.ServeFacts{}).Read
}

// clientsFile is what the format classifies the path as; ok is false for a request of a background pass or of the upstream catalogue, which
// the rules do not refuse.
func (r *remote) clientsFile(ctx context.Context, rq *formats.Request, p formats.Path) (info formats.PathInfo, ok bool) {
	if _, bg := backgroundFrom(ctx); bg || ctx.Value(catalogueFlow{}) != nil {
		return formats.PathInfo{}, false
	}
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok {
		return formats.PathInfo{}, false
	}
	return f.Classify(p), true
}

// decideStored adds the version its row names to the facts of a file the remote stores, where the rules decide a client's request by it
// (rowFacts): the serve point decides a cached file by it, and one whose object is lost is not fetched again for a version the rules refuse.
// A file that is not stored is left as it is.
func (r *remote) decideStored(ctx context.Context, rq *formats.Request, p formats.Path, preq *proxy.Request, hit *items.Item, cached, lost bool) error {
	if !cached && !lost || formats.Delivery(rq) == nil {
		return nil
	}
	info, ok := r.clientsFile(ctx, rq, p)
	if !ok {
		return nil
	}
	facts, err := r.h.rowFacts(ctx, *rq.Repo, p, info, hit.Facts)
	if err != nil {
		return err
	}
	hit.Facts = facts
	if lost && preq.Undelivered == nil && facts.RowVersion != "" {
		preq.Undelivered = r.fileUndelivered(ctx, rq, p, facts)
	}
	return nil
}

// waitsForFile says that the rules let a file pass by an index row its bytes are not held to: no digest is announced for it, or the
// checksum policy compares none. Its first byte then waits for the stored file, which they decide by its own control data or header
// (holdUndecided). For a request that stores nothing (reads) the row decides.
func (r *remote) waitsForFile(ctx context.Context, preq *proxy.Request, rq *formats.Request, p formats.Path) bool {
	if formats.Delivery(rq) == nil || preq.Held() || !reads(preq, rq) {
		return false
	}
	_, ok := r.decidedByFacts(ctx, rq, p)
	return ok
}

// reads says that the request stores the file, so that its control data or its header is read and decides it: not a HEAD, nor a request of a
// remote that stores no packages, whose answer is then that nothing names the file, without a request upstream.
func reads(preq *proxy.Request, rq *formats.Request) bool {
	return rq.Method != http.MethodHead && preq.Remote.Settings.Cache.StoreArtifacts
}

// holdUndecided makes the fill of a file wait for what the file itself says, where nothing read before it names its package, or an index row
// its bytes are not held to (waitsForFile; R-DEB-036, Q-DEB-17210, R-RPM-016): no byte leaves while it arrives, the commit links it to the package its control data or its header declares, and
// the serve point decides the stored file by it. A body the engine does not store never gets there, and is refused.
func holdUndecided(preq *proxy.Request, rq *formats.Request, path string) {
	repo := rq.Repo.Name
	preq.HoldFill = true
	preq.BodyGate = func(context.Context, [32]byte) error { return rules.FileUnknown(repo, servefacts.Subject{}, path) }
}
