package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What a client sees of a remote (R-RPM-014, R-RPM-015, R-RPM-016): the routes of every class hand a request of a remote here, after
// the read permission is decided on the path, or on the package and version a package file's name says.

// remoteRead decides the read of a remote's path: a package file on its name and version, any other file on its path.
func (f *Format) remoteRead(ctx context.Context, rq *formats.Request) error {
	info := f.Classify(rq.Path)
	return rq.Host.Authorize(ctx, rq, formats.Target{
		Package: info.Package, Version: info.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead},
	})
}

// serveRemote answers GET and HEAD of any path of a remote by what it is (R-RPM-014).
func (f *Format) serveRemote(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rp, ok := parsePath(rq.Path.Path)
	if !ok {
		return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	if err := f.remoteRead(ctx, rq); err != nil {
		return err
	}
	switch {
	case rp.kind == kindKey:
		return serveUpstreamKeys(rq, w)
	case isRepoMD(rp):
		return f.serveSnapshot(ctx, rq, w, rp)
	case rp.kind == kindPackage, isMetadataFile(rp) && hashedName(rp.file):
		return f.serveRemoteArtifact(ctx, rq, w, rp)
	case rp.kind == kindMember:
		return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	return serveRemoteDocument(ctx, rq, w, rp)
}

// serveSnapshot answers repomd.xml and repomd.xml.asc of a root from its snapshot (remote_snapshot.go), with the ETag of their SHA-256
// and the fetch time as Last-Modified; no-cache, so that a cache in between asks again every time (R-RPM-014). A root whose upstream
// serves no signature has no repomd.xml.asc: 404.
func (f *Format) serveSnapshot(ctx context.Context, rq *formats.Request, w http.ResponseWriter, rp rpmPath) error {
	snap, cacheStatus, err := f.snapshot(ctx, rq, rp.root)
	if err != nil {
		return err
	}
	if rp.file == RepoMDSig {
		if snap.Signature == nil {
			return errs.NotFoundBecause("the upstream serves no repomd.xml.asc in " + rootName(rp.root))
		}
		return writeDoc(rq, w, snap.SignatureSHA256, snap.FetchedAt, cacheStatus, snap.Signature, "application/pgp-signature")
	}
	return writeDoc(rq, w, snap.RepoMDSHA256, snap.FetchedAt, cacheStatus, snap.RepoMD, "text/xml; charset=utf-8")
}

// serveRemoteArtifact answers a package or a metadata file whose name carries its SHA-256: the stored item, or one fetch held to the
// digests BeforeArtifact announces, immutable (R-RPM-016). A HEAD of a package file names its version without fetching more: a probe
// (R-REPO-065).
func (f *Format) serveRemoteArtifact(ctx context.Context, rq *formats.Request, w http.ResponseWriter, rp rpmPath) error {
	var out http.ResponseWriter = cacheWriter{ResponseWriter: w, cache: cacheImmutable}
	if rp.kind == kindPackage {
		out = immutableWriter{ResponseWriter: w}
	}
	if err := rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, out); err != nil {
		return err
	}
	// A HEAD of a package file is the declared probe (R-REPO-065); a GET downloads the file and is none.
	if info := f.Classify(rq.Path); rp.kind == kindPackage && info.Package != "" && rq.Method == http.MethodHead {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: info.Package, Version: info.Version, Files: []formats.Path{rq.Path}})
	}
	return nil
}

// serveRemoteDocument answers a document of the remote's period (Q-RPM-19): an older upstream's metadata file without a digest in its
// name, held to its snapshot's checksum when it was filled (PrepareFill); comps.xml beside the packages; a key file or .treeinfo, each
// under the media type Quader read it as (remote_files.go), never the upstream's. A file the upstream does not have is the 404 of a
// negative entry.
func serveRemoteDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, rp rpmPath) error {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, rq.Path, "")
	if err == nil && doc.Status.Negative {
		err = errs.NotFoundBecause("the upstream has no such file", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	if err != nil {
		return err
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	media, sum := "application/octet-stream", doc.Digest
	switch {
	case isTreeFile(rp):
		if body, err = treeFileBytes(rp.file, body); err != nil {
			return err
		}
		media, sum = treeFileMedia(rp.file), sha256.Sum256(body)
	case rp.kind == kindDocument:
		media = documentMedia(rp.file)
	}
	return writeDoc(rq, w, sum, doc.FetchedAt, doc.Status.Header, body, media)
}

// serveUpstreamKeys answers signing-key.asc of a remote: the certificates of rpm.upstreamKeys as one armoured block, so that a client's
// setup takes a distribution's keys from the same place as a local repository's (R-RPM-017); 404 without keys.
func serveUpstreamKeys(rq *formats.Request, w http.ResponseWriter) error {
	keys, err := keysOf(rpmMember(rq.Repo.Config))
	if err != nil {
		return err
	}
	if !keys.set() {
		return errs.NotFoundBecause("the remote has no rpm.upstreamKeys to serve")
	}
	block := openpgp.ArmorCertificates(keys.certs...)
	return writeDoc(rq, w, keys.sum, time.Time{}, "", block, KeyContentType)
}

// writeDoc answers a document byte for byte with the ETag of its SHA-256 and its fetch time as Last-Modified; a client that holds it
// gets 304. private, no-cache: a cache in between asks again every time, and the anonymous principal's read cannot be asked at response
// time (R-RPM-014).
func writeDoc(rq *formats.Request, w http.ResponseWriter, sum [32]byte, fetchedAt time.Time, cacheStatus string, body []byte, media string) error {
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", media)
	h.Set("Cache-Control", cacheRevalidate)
	if cacheStatus != "" {
		h.Set("Cache-Status", cacheStatus)
	}
	modified := fetchedAt.UTC().Truncate(time.Second)
	if !modified.IsZero() {
		h.Set("Last-Modified", modified.Format(http.TimeFormat))
	}
	notModified := false
	if inm := rq.Header.Get("If-None-Match"); inm != "" {
		notModified = ifNoneMatch(inm, etag)
	} else if ims, err := http.ParseTime(rq.Header.Get("If-Modified-Since")); err == nil && !modified.IsZero() {
		notModified = !modified.After(ims)
	}
	if notModified {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, err := w.Write(body)
		return err
	}
	return nil
}
