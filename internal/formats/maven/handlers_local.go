package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/layout"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// handleFile is GET and HEAD of a file of the layout, its signature and their checksum files (R-MVN-002): the stored item, with the
// ETag and the conditional answers of every download; a checksum file is the file's digest in lowercase hex (R-MVN-012).
func (f *Format) handleFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Params.Get(paramPath)
	lp, err := layout.Parse(p)
	if err != nil || lp.Kind != layout.KindFile {
		return notFound(p)
	}
	file, alg := p, sidecar.Algorithm("")
	if lp.Checksum != "" {
		file = strings.TrimSuffix(p, "."+lp.Checksum)
		alg = sidecar.Algorithm(lp.Checksum)
	}
	target := formats.Target{Package: lp.File.Package(), Version: lp.File.Version, Path: file, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: file})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return notFound(p)
	}
	if alg != "" {
		writeDigest(rq, w, alg, it.Digests)
		return nil
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
}

// handleDocument is GET and HEAD of a maven-metadata.xml, a snapshot's base-version name and their checksum files (R-MVN-002). The
// documents are computed from the rows (R-MVN-010) and the base-version name is read as the newest build's file (R-MVN-008); until
// they are, every read answers 404, which Maven and Gradle take for a document that does not exist yet: a deploy starts the version's
// list and a snapshot's build numbers anew. The read needs read on the path, so a caller learns nothing of a package it may not read.
func (f *Format) handleDocument(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	p := rq.Params.Get(paramPath)
	target := formats.Target{Package: rq.Params.Get(paramPackage), Path: p, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	return notFound(p)
}

// writeDigest answers a checksum file with Quader's digest of a stored file, as storage.md R-STOR-010 answers it through /files/: the
// file's metadata, so no download counts and no gate applies. Its ETag is the SHA-256 of the text, which a 304 answers.
func writeDigest(rq *formats.Request, w http.ResponseWriter, alg sidecar.Algorithm, d formats.Digests) {
	body := sidecar.Body(alg, sidecar.Digests{SHA256: d.SHA256, SHA512: d.SHA512, SHA1: d.SHA1, MD5: d.MD5})
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", sidecar.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: the hex of a digest Quader computed, written as text/plain with nosniff
	}
}

// ifNoneMatch reports whether an If-None-Match header names the ETag, by the weak comparison of RFC 9110 section 13.1.2, or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}
