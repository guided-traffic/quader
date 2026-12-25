package rpm

import (
	"context"
	"encoding/hex"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// MediaType is the type of a package file (R-RPM-014); a package is served as it is stored, without a transformation.
const MediaType = "application/x-rpm"

// KeyContentType is the media type of signing-key.asc and repomd.xml.key (R-RPM-006).
const KeyContentType = "application/pgp-keys"

// readTarget is the target of a request on a package file: the package and version its name says (Classify), the version with its
// epoch when the repository holds a row of the path, and the row.
func (f *Format) readTarget(ctx context.Context, st Store, repoID int64, p string, a formats.Action) (formats.Target, rows.Package, bool, error) {
	row, found, err := st.Package(ctx, nil, repoID, p)
	if err != nil {
		return formats.Target{}, rows.Package{}, false, err
	}
	info := f.Classify(formats.Path{Path: p})
	t := formats.Target{Package: info.Package, Version: info.Version, Path: p, Actions: []formats.Action{a}}
	if found && row.Name == info.Package {
		t.Version = row.EVR
	}
	return t, row, found, nil
}

// handlePackage is GET and HEAD of a package file (R-RPM-014): the stored item, as it was uploaded, with the ETag, the ranges and the
// conditional answers of every download, after the read permission on its name and version is decided. A file in the trash, and a path
// that holds none, is the one not found of a missing or hidden resource.
func (f *Format) handlePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.serveRemote(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualPackage(ctx, rq, w)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	target, row, found, err := f.readTarget(ctx, st, repo.ID, rq.Path.Path, formats.ActionRead)
	if err != nil {
		return err
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if !found || row.State != rows.StateLive {
		return errs.NotFoundBecause("the repository holds no package file " + rq.Path.Path)
	}
	it, found, err := rq.Host.Items().Stat(ctx, repo, rq.Path)
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the repository holds no package file " + rq.Path.Path)
	}
	return rq.Host.Items().Serve(ctx, rq, immutableWriter{ResponseWriter: w}, it, formats.ServeStored)
}

// immutableWriter gives a package file the headers of R-RPM-014: its media type and the cache rule of content that never changes
// (R-RPM-010), private because the anonymous principal's read cannot be asked at response time.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		h := w.Header()
		h.Set("Content-Type", MediaType)
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// The Cache-Control values of R-RPM-014: a root's repomd.xml and its signature are revalidated, a file by its SHA-256 never changes.
// Private, because the anonymous principal's read cannot be asked at response time.
const (
	cacheRevalidate = "private, no-cache"
	cacheImmutable  = "private, max-age=31536000, immutable"
)

// handleRepoMD is GET and HEAD of a root's repomd.xml and repomd.xml.asc (R-RPM-005, R-RPM-006), handleRepodata of a metadata file
// below repodata/: the generated items the index build published (R-RPM-012), after the read check of the path, with the ETag, the
// ranges and the conditional answers of every stored file. A root no build has published answers 404, the not found of a hidden item,
// so a caller learns nothing of a repository it may not read.
func (f *Format) handleRepoMD(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		return f.serveRemote(ctx, rq, w)
	}
	return f.serveGenerated(ctx, rq, w, cacheRevalidate)
}

func (f *Format) handleRepodata(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		return f.serveRemote(ctx, rq, w)
	}
	cache := cacheRevalidate
	if rp, ok := parsePath(rq.Path.Path); ok && hashedName(rp.file) {
		cache = cacheImmutable
	}
	return f.serveGenerated(ctx, rq, w, cache)
}

// serveGenerated authorizes the read of the requested path, which belongs to no package, finds the generated item and serves it with the
// media type the build stored and the format's cache rule. A remote's metadata are its upstream's (serveRemote); a virtual's are its
// merge's, read after the gate of its members (R-RPM-019). An endpoint with exposure rules, and a virtual repository's caller who may not
// fill a remote member, read the generation cut to what they can be shown (serveCut, R-RPM-029).
func (f *Format) serveGenerated(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cache string) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		if err := f.virtualGate(ctx, rq); err != nil {
			return err
		}
	}
	rp, ok := parsePath(rq.Path.Path)
	meta := ok && rp.kind == kindRepodata
	if rq.Endpoint.Exposure != nil && !meta {
		return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	if rq.Endpoint.Exposure != nil || meta && rq.Repo.Class == formats.Virtual && (rp.file == RepoMD || rp.file == RepoMDSig) {
		if served, err := f.serveCut(ctx, rq, w, rp); served || err != nil {
			return err
		}
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if found && !it.Folder {
		return rq.Host.Items().Serve(ctx, rq, cacheWriter{ResponseWriter: w, cache: cache}, it, formats.ServeStored)
	}
	if meta && rq.Repo.Class == formats.Virtual && hashedName(rp.file) {
		// A file of a cut a caller who may not fill a remote member read (Q-RPM-98).
		if served, err := f.serveCut(ctx, rq, w, rp); served || err != nil {
			return err
		}
	}
	return errs.NotFoundBecause("no build has published " + rq.Path.Path)
}

// cacheWriter sets the Cache-Control of R-RPM-014 on the answers that carry content.
type cacheWriter struct {
	http.ResponseWriter
	cache string
}

func (w cacheWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", w.cache)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w cacheWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// handleFile is GET and HEAD of any other file (R-RPM-014, Q-RPM-680): a remote passes its upstream's key files, .treeinfo and
// .discinfo through and answers 404 for the rest (remote_files.go); a virtual answers from its first member that has the file; a local
// repository holds none. zypper's media.1/media is a 404 everywhere.
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch {
	case rq.Repo.Class == formats.Remote:
		return f.serveRemote(ctx, rq, w)
	case rq.Repo.Class == formats.Virtual && rq.Endpoint.Exposure == nil:
		// On an endpoint with rules a virtual repository serves no file of its members' trees, as it serves no attached document: such a
		// file is no metadata cut to what the endpoint exposes (Q-RPM-93).
		return f.serveVirtualFile(ctx, rq, w, treeFileMedia(path.Base(rq.Path.Path)))
	}
	return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
}

// notLocal is a write that reached a repository of another class: the write routes serve the class local, and the dispatcher sends a
// write to a virtual repository to its deploy target (R-RPM-022), so no request comes here.
func notLocal() error {
	return errs.E(errs.Internal, errs.CodeInternal, "An RPM repository takes writes in a local repository only.")
}

// handleKey is GET and HEAD of the repository's public keys (R-RPM-006): signing-key.asc at the top and repomd.xml.key of every root,
// the same bytes, one armoured block of the primary and, while one exists, the next key (R-RPM-008), with the SHA-256 of the block as its
// ETag. A reader of the repository reads it; the target names the file and no package, so a grant limited to packages does not reach
// it, and a pattern on paths decides on the file's own path. A repository whose keys are withheld has nothing to serve: 404.
func (f *Format) handleKey(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		// A remote serves rpm.upstreamKeys at the top and its upstream's repomd.xml.key beside the metadata (R-RPM-014).
		return f.serveRemote(ctx, rq, w)
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	ks, ok := rq.Host.FormatData(ID).(KeyStore)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The RPM data port is not bound.")
	}
	block, sum, err := ks.PublicKeys(ctx, rq.RepoRef().ID)
	if err != nil {
		return err
	}
	if len(block) == 0 {
		return errs.NotFoundBecause("the repository has no signing key to serve")
	}
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", KeyContentType)
	h.Set("Cache-Control", "private, max-age=0, must-revalidate")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(block)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(block)
	}
	return nil
}

// ifNoneMatch reports whether a client's If-None-Match names the ETag (weak comparison) or is "*".
func ifNoneMatch(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// handleDelete is DELETE of a package file (R-RPM-013): the permission on its name and version and the ownership are decided first; the
// file goes to the trash through the package writer, under the package row lock every writer of the name takes, so the storage hook
// (OnItemsRemoved) moves its row to the trash, marks its root changed and trashes the version with its last file. A path below
// repodata/ is Quader's: 409 generated_item.
func (f *Format) handleDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class != formats.Local {
		return notLocal()
	}
	p := rq.Path.Path
	rp, ok := parsePath(p)
	if !ok {
		return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	if rp.kind == kindRepodata {
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: p, Actions: []formats.Action{formats.ActionDelete}}); err != nil {
			return err
		}
		return generated(p)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	target, row, found, err := f.readTarget(ctx, st, repo.ID, p, formats.ActionDelete)
	if err != nil {
		return err
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if !found || row.State != rows.StateLive {
		return errs.NotFoundBecause("the repository holds no package file " + p)
	}
	err = rq.Host.Write(ctx, rq, func(_ formats.Tx, pw formats.PackageWriter) error {
		// The package row lock first, as every writer of the name takes it.
		if _, _, err := pw.EnsureLocked(ctx, repo, row.Name, row.Name); err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		return pw.DeleteItems(ctx, repo, p)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
