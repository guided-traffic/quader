package hex

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
)

// The documentation of a release (R-HEX-013): a gzipped tar beside the tarball, published by `mix hex.publish docs`, read by `mix
// hex.docs fetch` and never rendered (Q-HEX-17). It belongs to its release's version, so a delete, a copy and a restore of the version
// take it along; unlike the tarball it may be published again.

// MediaDocs is the media type a documentation tarball is stored and served with.
const MediaDocs = "application/gzip"

// docsUpload travels from a documentation's publish through the item store to OnCommit.
type docsUpload struct{ name, version string }

// docsTarget is an action on a release's documentation.
func docsTarget(name, version string, a formats.Action) formats.Target {
	return formats.Target{Package: name, Version: version, Path: DocsPath(name, version), Actions: []formats.Action{a}}
}

// handleDocs is GET and HEAD of docs/<name>-<version>.tar.gz (R-HEX-013): the stored documentation with the strong ETag of its content.
// A publish replaces it, so a client asks again before it uses its copy (Q-HEX-61).
func (f *Format) handleDocs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l := parsePath(rq.Path.Path)
	if err := rq.Host.Authorize(ctx, rq, docsTarget(l.name, l.version, formats.ActionRead)); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notServed("documentation at " + short(rq.Path.Path))
	}
	return rq.Host.Items().Serve(ctx, rq, fileWriter{ResponseWriter: w, media: MediaDocs, cache: docCacheControl}, it, formats.ServeStored)
}

// handleDocsPublish is POST api/packages/<name>/releases/<version>/docs with the tarball as the body (R-HEX-013): 201 with {"url"}, the
// documentation's address, and in Location the page Mix sends its user to ("Docs will soon be available at …", Q-HEX-63).
func (f *Format) handleDocsPublish(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l := parsePath(rq.Path.Path)
	to, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	if err := f.publishDocs(ctx, to, l.name, l.version); err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	address := links.Path(DocsPath(l.name, l.version))
	page := releasePage(links, to.Repo.Name.Project, l.name, l.version)
	if page == "" {
		page = address
	}
	w.Header().Set("Location", page)
	return writeTerm(w, http.StatusCreated, etf.Map{{Key: "url", Value: address}})
}

// publishDocs checks and stores a release's documentation: deploy on it, a release the repository serves (404 without one, before the
// body is read), the caller's write of the package, the body spooled within its bound and read as an archive the client unpacks, and the
// commit, which may replace the documentation found before it and nothing else (Q-HEX-61). OnCommit asks for the release again.
func (f *Format) publishDocs(ctx context.Context, rq *formats.Request, name, version string) error {
	target := docsTarget(name, version, formats.ActionDeploy)
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	if _, err := served(ctx, st, nil, repo.ID, name, version); err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{}); err != nil {
		return err
	}
	lim := tarball.DefaultLimits()
	if rq.ContentLength > lim.Bytes {
		return docsTooLarge(lim.Bytes, rq.ContentLength)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, &bounded{r: rq.Body, max: lim.Bytes, over: docsTooLarge},
		formats.IngestOptions{MediaType: MediaDocs, Length: rq.ContentLength})
	if err != nil {
		return ioError(err)
	}
	if err := checkDocs(ctx, sp, lim); err != nil {
		return refusedArchive(err, fieldDocs)
	}
	p := formats.Path{Path: target.Path}
	held, found, err := rq.Host.Items().Stat(ctx, repo, p)
	if err != nil {
		return err
	}
	c := formats.Commit{
		Path: p, MediaType: MediaDocs, CreateOnly: false, Payload: &docsUpload{name: name, version: version},
		Inspection: &formats.Inspection{Package: name, Version: version},
	}
	if found {
		c.MayReplace = held.Digests.SHA256
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, sp, c); err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && e.Code == errs.CodeForbidden {
			return docsReplaced(ctx, rq, p, held.Digests.SHA256, err)
		}
		return err
	}
	return nil
}

// checkDocs reads the spooled documentation as an archive the client unpacks.
func checkDocs(ctx context.Context, sp formats.Spooled, lim tarball.Limits) error {
	r, err := sp.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	_, err = tarball.CheckDocs(ctx, r, lim)
	return err
}

// docsTooLarge is the 413 of a documentation past its bound (R-HEX-013).
func docsTooLarge(limit, n int64) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The documentation is larger than "+strconv.FormatInt(limit, 10)+" bytes.",
		errs.WithBound(errs.BoundHexDocsBytes, limit, n))
}

// handleDocsDelete is DELETE api/packages/<name>/releases/<version>/docs, `mix hex.publish docs --revert <version>` (R-HEX-013): the
// documentation goes to the trash and the release stays; 204, and 404 for a release without documentation.
func (f *Format) handleDocsDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	l := parsePath(rq.Path.Path)
	target := docsTarget(l.name, l.version, formats.ActionDelete)
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	repo := rq.RepoRef()
	it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: target.Path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return missing(l.name + " " + l.version + " has no documentation.")
	}
	err = rq.Host.Write(ctx, rq, func(_ formats.Tx, pw formats.PackageWriter) error {
		if _, _, err := pw.EnsureLocked(ctx, repo, l.name, l.name); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		return pw.DeleteItems(ctx, repo, target.Path)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// commitDocs runs in the transaction that stored a release's documentation (R-HEX-013): under the package's lock the caller must still be
// one who may write the package (R-AUTHZ-018) and the release be served, since a removal takes the same lock first; the file joins the
// release's version and its row names it.
func (f *Format) commitDocs(ctx context.Context, tx formats.Tx, c formats.CommitEvent, p *docsUpload) error {
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, p.name, p.name)
	if err != nil {
		return err
	}
	if err := c.Packages.Claim(ctx, docsTarget(p.name, p.version, formats.ActionDeploy), formats.OwnershipWrite{}); err != nil {
		return err
	}
	return joinDocs(ctx, tx, st, c.Packages, pkg, c.Item, p.version)
}

// joinDocs makes a stored file the documentation of a release the repository serves: the item of its version and its row's. pkg is the
// package's row, locked.
func joinDocs(ctx context.Context, tx formats.Tx, st Store, pw formats.PackageWriter, pkg formats.PackageRef, docs formats.ItemRef, version string) error {
	if _, err := served(ctx, st, tx, pkg.Repo.ID, pkg.Name, version); err != nil {
		return err
	}
	live, err := pw.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version != version {
			continue
		}
		if err := pw.LinkItem(ctx, docs, v.ID, false); err != nil {
			return err
		}
		_, err := st.SetDocs(ctx, tx, pkg.Repo.ID, pkg.Name, version, docs.ID)
		return err
	}
	return noRelease(pkg.Name, version)
}

// docsReplaced is the answer of a commit the item store refused as an overwrite: another publish of the documentation came between the
// read of the one to replace (held, nil for none) and the commit, which is a conflict and no lack of a permission; any other refusal
// stays.
func docsReplaced(ctx context.Context, rq *formats.Request, p formats.Path, held []byte, refusal error) error {
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), p)
	if err != nil {
		return err
	}
	if found && string(it.Digests.SHA256) != string(held) {
		return errs.E(errs.Conflict, errs.CodeConflict, "Another publish of this documentation ran at the same time; publish it again.",
			errs.WithCause(refusal))
	}
	return refusal
}
