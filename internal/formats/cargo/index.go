package cargo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// The media types of the documents (R-CARGO-003, R-CARGO-006, R-CARGO-014).
const (
	mediaIndex = "text/plain; charset=utf-8"
	mediaJSON  = "application/json"
)

// docCacheControl is the Cache-Control of every document of the format (R-CARGO-003, R-CARGO-006): computed from the rows at each
// request, so a client revalidates every time, which the ETag makes a 304.
const docCacheControl = "no-cache"

// handleIndex is GET and HEAD of `<dir>/<lname>`, a crate's index file (R-CARGO-006): one line per version the caller may read, in the
// order of the publishes, rendered from the rows at each request, so it is current after every commit. The path must name the crate's
// spelling in lower case; Cargo asks the other spellings of - and _ itself (R-CARGO-004). A crate the repository does not hold, or that
// the caller may not read, is 404 only: Cargo takes no other status for an absent crate. A remote's is its upstream's (handleRemoteIndex), a
// virtual's its members' merge (handleVirtualIndex).
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	canonical, lname := rq.Params.Get(paramName), rq.Params.Get(paramCrate)
	target := formats.Target{Package: canonical, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteIndex(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualIndex(ctx, rq, w)
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	name, found, err := st.Spelling(ctx, nil, repoID, canonical)
	switch {
	case err != nil:
		return err
	case !found || strings.ToLower(name) != lname:
		return notFound("crate " + lname)
	}
	lines, err := st.Lines(ctx, nil, repoID, canonical)
	if err != nil {
		return err
	}
	vs := make([]listed, len(lines))
	for i, l := range lines {
		vs[i] = listed{canonical: canonical, name: name, version: l.Version}
	}
	ok, err := readable(ctx, rq, vs, false)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	var changed time.Time
	for i, l := range lines {
		if ok[i] {
			body.Write(l.Line)
			if l.ChangedAt.After(changed) {
				changed = l.ChangedAt
			}
		}
	}
	if body.Len() == 0 {
		return notFound("crate " + lname)
	}
	return writeDoc(w, rq, mediaIndex, body.Bytes(), changed)
}

// writeDoc answers a computed document with a strong ETag of its SHA-256, Last-Modified when modified is known, and 304 to an
// If-None-Match that names the ETag.
func writeDoc(w http.ResponseWriter, rq *formats.Request, contentType string, body []byte, modified time.Time) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", docCacheControl)
	if !modified.IsZero() {
		h.Set("Last-Modified", modified.UTC().Format(http.TimeFormat))
	}
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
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
