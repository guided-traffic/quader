package apk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
)

// The key files of a repository (R-APK-011): GET <repo>/-/keys/ lists the file names of its signing keys, the active one first and the
// next one during a rotation, one per line; GET <repo>/-/keys/<keyfile> is one public key as PEM SubjectPublicKeyInfo, the file apk
// reads from /etc/apk/keys/ under that name.
const (
	// KeyContentType is the media type of a key file, KeyListContentType the one of the list.
	KeyContentType     = "application/x-pem-file"
	KeyListContentType = "text/plain; charset=utf-8"
)

// handleKeys answers the key list and a key file. Read without package restriction: the target names the path and no package, so a
// grant limited to packages does not reach the keys, and a pattern on paths decides on the path itself. A remote serves no keys and
// answers 404 apk_no_keys after the check: its clients trust the upstream's keys. A local or virtual repository whose keys are withheld
// (a journal's replay) or that names no such key answers the platform's 404 after the check, as a hidden item does.
func (f *Format) handleKeys(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	if rq.Repo.Class != formats.Local && rq.Repo.Class != formats.Virtual {
		return errs.E(errs.NotFound, errs.CodeAPKNoKeys,
			"A remote apk repository serves no keys: its clients trust the upstream's keys, which Alpine's and OpenWrt's images already hold.")
	}
	// The list's path reaches the handler as the folder -/keys, a key file's as -/keys/<keyfile>.
	file, _ := strings.CutPrefix(strings.TrimSuffix(rq.Path.Path, "/"), reserved+"/"+keysDir)
	file = strings.TrimPrefix(file, "/")
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	keys, err := st.Keys(ctx, rq.Repo.NumericID())
	if err != nil {
		return err
	}
	if file == "" {
		if len(keys) == 0 {
			return errs.NotFoundBecause("the repository has no signing key to serve")
		}
		names := make([]string, len(keys))
		for i, k := range keys {
			names[i] = k.Name
		}
		return writeKeyBody(rq, w, []byte(strings.Join(names, "\n")+"\n"), KeyListContentType)
	}
	i := slices.IndexFunc(keys, func(k rows.KeyFile) bool { return k.Name == file })
	if i < 0 {
		return errs.NotFoundBecause("the repository has no signing key " + file)
	}
	return writeKeyBody(rq, w, []byte(keys[i].Public), KeyContentType)
}

// writeKeyBody answers a body Quader computes with its SHA-256 as the ETag and a 304 for a client that holds it. Like every computed
// answer it carries no Content-Disposition (R-ARCH-007): the setup's command names the file it writes (R-APK-021).
func writeKeyBody(rq *formats.Request, w http.ResponseWriter, body []byte, contentType string) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "private, max-age=0, must-revalidate")
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}

// ifNoneMatch reports whether a client's If-None-Match names the ETag (weak comparison) or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}
