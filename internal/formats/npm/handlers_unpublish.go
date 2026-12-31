package npm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Unpublish (R-NPM-017, flow F6). npm removes a version in three requests: the
// document without the version (PUT {name}/-rev/{rev}), then the version's tarball
// (DELETE .../-rev/{rev}), which this answers as the no-op it is; the removal of a
// whole package is a DELETE of the document. Each needs delete, which is decided before a
// byte of a body is read (Q-NPM-137), and the ownership of the name and the current
// revision (R-NPM-009), which are checked in the transaction under the package row lock.
//
// The files of the removed versions go through the package writer (R-STOR-018,
// permanently while the trash can does not exist), and OnItemsRemoved does the rest,
// so this route and a raw delete through /files/ unpublish the same way (Q-NPM-27).
//
// A removal is decided on every file it removes, the tarball and the provenance bundle
// of each removed version, whether or not a bundle is there, so the answer tells
// nothing of the files a caller cannot see; the first that the caller may not delete
// refuses the whole request (Q-AUTHZ-256, Q-NPM-83).

// The bounds of the document an unpublish sends back, beside its bytes (MaxDocumentBytes, Q-NPM-139). They count what is kept of it.
const (
	// maxKeptVersions bounds the version numbers of the document: the public registry's largest packages hold a few thousand.
	maxKeptVersions = 100_000
	// maxVersionBytes is the longest version there is (npm's own bound).
	maxVersionBytes = 256
)

// handleUnpublishPut is PUT {name}/-rev/{rev} with the document as the client wants it
// to be: every live version absent from `versions` is removed. Nothing else of the body
// is applied (dist-tags are recomputed, R-NPM-016), and a version the body names that
// the package does not hold is a 400. The body is read once the caller may delete.
func (f *Format) handleUnpublishPut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	u, err := f.mayUnpublish(ctx, rq)
	if err != nil {
		return err
	}
	keep, err := keptVersions(http.MaxBytesReader(w, rq.Body, MaxDocumentBytes), maxKeptVersions)
	if err != nil {
		return err
	}
	return f.unpublish(ctx, rq, w, u, func(live []rows.LiveVersion) ([]string, error) { return absent(live, keep) })
}

// absent returns the live versions that keep leaves out. A version of keep that is not live is a 400.
func absent(live []rows.LiveVersion, keep map[string]struct{}) ([]string, error) {
	var remove []string
	held := make(map[string]struct{}, len(live))
	for _, v := range live {
		held[v.Version] = struct{}{}
		if _, ok := keep[v.Version]; !ok {
			remove = append(remove, v.Version)
		}
	}
	if len(live)-len(remove) == len(keep) {
		return remove, nil
	}
	unknown := "" // the first in the order of their text, so that a repeated request reads the same answer
	for k := range keep {
		if _, ok := held[k]; !ok && (unknown == "" || k < unknown) {
			unknown = k
		}
	}
	return nil, manifest.BadPublish("the document names the version " + unknown + ", which the package does not hold")
}

// handleUnpublishPackage is DELETE {name}/-rev/{rev}: every live version is removed
// and with them all dist-tags. The packages row stays, and rev_seq never decreases.
func (f *Format) handleUnpublishPackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	u, err := f.mayUnpublish(ctx, rq)
	if err != nil {
		return err
	}
	return f.unpublish(ctx, rq, w, u, func(live []rows.LiveVersion) ([]string, error) {
		out := make([]string, len(live))
		for i, v := range live {
			out[i] = v.Version
		}
		return out, nil
	})
}

// handleUnpublishTarball is DELETE {name}/-/{file}.tgz/-rev/{rev}, which npm sends after
// the PUT. The PUT removed the version with its tarball, so there is nothing to do: a
// version that is gone answers 200 and one that is still published 400. The revision
// is not compared, because nothing changes.
func (f *Format) handleUnpublishTarball(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	n, err := name.Parse(rq.Params.Get("name"))
	if err != nil {
		return err
	}
	version, ok := VersionOfFile(n, rq.Params.Get("file"), tarballSuffix)
	if !ok {
		return notFound()
	}
	if err := rq.Host.Authorize(ctx, rq, tarballTarget(n, version, formats.ActionDelete)); err != nil {
		return err
	}
	st, repo, err := f.writeTarget(ctx, rq, n)
	if err != nil {
		return err
	}
	facts, err := st.VersionFacts(ctx, repo.ID, n.String(), version)
	if err != nil {
		return err
	}
	if facts.Live && !facts.Tombstoned {
		return manifest.BadPublish("the version " + version + " is still published; remove it with the package document first")
	}
	row, _, err := rq.Host.Packages().Package(ctx, repo, n.String())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": Rev(repo.ID, row.Ref.ID, row.Ref.RevSeq)})
}

// unpublishing is a write of the document that its caller may make: the package, the revision the client read and where it is stored.
type unpublishing struct {
	name name.Name
	rev  string
	st   Store
	repo formats.RepoRef
}

// mayUnpublish decides what a write of the document needs before anything of its body is read (Q-NPM-137): delete on the name, a
// revision that is not one of a virtual repository's merged document (Q-NPM-68 (d)), and a package that exists.
func (f *Format) mayUnpublish(ctx context.Context, rq *formats.Request) (unpublishing, error) {
	n, err := name.Parse(rq.Params.Get("name"))
	if err != nil {
		return unpublishing{}, err
	}
	if err := rq.Host.Authorize(ctx, rq, documentTarget(n, "", formats.ActionDelete)); err != nil {
		return unpublishing{}, err
	}
	rev := rq.Params.Get("rev")
	if err := refuseMergedRev(rq, rev); err != nil {
		return unpublishing{}, err
	}
	st, repo, err := f.writeTarget(ctx, rq, n)
	if err != nil {
		return unpublishing{}, err
	}
	return unpublishing{name: n, rev: rev, st: st, repo: repo}, nil
}

// unpublish is the transaction of both writes of the document. pick chooses the
// versions to remove among those the document holds. A request whose rev is not the
// current one still succeeds when it removes nothing (R-NPM-009): npm retries a
// request whose answer was lost, and the retry carries the revision of the attempt
// that already committed.
func (f *Format) unpublish(ctx context.Context, rq *formats.Request, w http.ResponseWriter, u unpublishing,
	pick func(live []rows.LiveVersion) ([]string, error),
) error {
	n, st, repo := u.name, u.st, u.repo
	var newRev string
	rm := removal{source: "unpublish", purge: true, by: rq.Subject.ID, audit: auditOf(rq)}
	if rm.by == "" {
		rm.by = noActor
	}
	err := rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		pkg, _, err := pw.EnsureLocked(ctx, repo, n.String(), n.String())
		if err != nil {
			return err
		}
		if err := f.claim(ctx, pw, opUnpublish, n.String(), "", false); err != nil {
			return err
		}
		live, err := st.LiveVersions(ctx, tx, int64(pkg.ID))
		if err != nil {
			return err
		}
		remove, err := pick(live)
		if err != nil {
			return err
		}
		current := Rev(repo.ID, pkg.ID, pkg.RevSeq)
		if len(remove) == 0 {
			newRev = current // nothing to remove: the request changes nothing, whatever its rev
			return nil
		}
		if u.rev != current {
			return errs.E(errs.Conflict, errs.CodeNPMStaleRev, "The package changed after the document was read; read it again with ?write=true.")
		}
		paths := make([]string, 0, 2*len(remove))
		for _, v := range remove {
			paths = append(paths, TarballPath(n, v), SigstorePath(n, v))
		}
		// The versions to remove are read under the package row lock, so their files are
		// decided here, before anything is removed, on the index of the commit-time decision.
		if err := mayDelete(ctx, rq, n, paths); err != nil {
			return err
		}
		if err := pw.DeleteItems(ctx, repo, paths...); err != nil {
			return err
		}
		// A version whose files were not there to remove (rows without an item) is
		// removed all the same.
		left, err := st.LiveVersions(ctx, tx, int64(pkg.ID))
		if err != nil {
			return err
		}
		gone := make(map[string]struct{}, len(remove))
		for _, v := range remove {
			gone[v] = struct{}{}
		}
		var rest []string
		for _, v := range left {
			if _, ok := gone[v.Version]; ok {
				rest = append(rest, v.Version)
			}
		}
		if _, err := f.removeVersions(ctx, tx, st, pw, repo, pkg, rest, rm); err != nil {
			return err
		}
		after, _, err := pw.BumpRevision(ctx, pkg)
		if err != nil {
			return err
		}
		newRev = Rev(repo.ID, pkg.ID, after)
		return nil
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rev": newRev})
}

// mayDelete decides delete on every path a removal takes, with the listing form of the
// decision (no audit event for the paths allowed), and refuses the whole removal with
// the refusal of the first path that is not allowed, which the decision point records
// (R-AUTHZ-016, Q-NPM-83).
func mayDelete(ctx context.Context, rq *formats.Request, n name.Name, paths []string) error {
	ok, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionDelete, paths)
	if err != nil {
		return err
	}
	for i, allowed := range ok {
		if allowed {
			continue
		}
		t := formats.Target{Package: n.String(), Path: paths[i], Actions: []formats.Action{formats.ActionDelete}}
		if err := rq.Host.Authorize(ctx, rq, t); err != nil {
			return err
		}
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The removal would also take "+paths[i]+", which the caller may not delete.")
	}
	return nil
}

// keptVersions reads the version numbers of the `versions` member of the document an
// unpublish sends back. The document may be megabytes (npm sends the whole of it), so it
// is read as a stream and only the keys are kept, each once and at most max of them.
func keptVersions(body io.Reader, max int) (map[string]struct{}, error) {
	dec := json.NewDecoder(body)
	var keep map[string]struct{}
	// The members beside versions are passed and nothing of them is kept, so their number needs no bound of its own.
	err := untrusted.WalkObject(dec, math.MaxInt, func(member string) error {
		if member != "versions" {
			return nil
		}
		if keep != nil {
			return manifest.BadPublish("the document holds two versions members")
		}
		keep = map[string]struct{}{}
		return untrusted.WalkObject(dec, max, func(version string) error {
			if len(version) > maxVersionBytes {
				return manifest.BadPublish("the document names a version that is longer than a version can be")
			}
			if _, twice := keep[version]; twice {
				return manifest.BadPublish("the document names the version " + version + " twice")
			}
			keep[version] = struct{}{}
			return nil
		})
	})
	switch _, bound := errs.BoundIs(err, errs.BoundUpstreamListEntries); {
	case bound:
		return nil, manifest.TooLarge("the document names more versions than an unpublish reads")
	case errors.As(err, new(*http.MaxBytesError)):
		return nil, manifest.TooLarge("the document is larger than the limit of documents held in memory")
	case untrusted.IsRefused(err):
		return nil, manifest.BadPublish("the document is not a JSON object with an object of versions", errs.WithCause(err))
	case err != nil:
		if _, ok := errs.As(err); ok {
			return nil, err
		}
		return nil, manifest.BadPublish("the document could not be read", errs.WithCause(err))
	case keep == nil:
		return nil, manifest.BadPublish("the document holds no versions object")
	}
	return keep, nil
}
