package apk

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// serveRemoteIndex answers GET and HEAD of an index of a remote (R-APK-015): the upstream's bytes as the engine stored them (fresh,
// revalidated or fetched and verified by PrepareFill), with the ETag of their SHA-256, the fetch time as Last-Modified and a 304 for a
// client that holds them. An index whose record names other keys than the ones now in force is verified again with them first, not decoded
// (Q-APK-37, Q-APK-81): the record then names them, or the index is fetched again (indexAgain), and the answer is 502
// apk_upstream_signature_invalid when the keys do not verify what the upstream serves either. A detached `.adb.asc` is passed through as it
// came.
func (f *Format) serveRemoteIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, ap apkPath) error {
	doc, err := f.indexForm(ctx, rq, rq.Path)
	if err == nil && doc.Status.Negative {
		err = errs.NotFoundBecause("the upstream has no such index", errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	if err != nil {
		return err
	}
	if doc, err = verifiedNow(ctx, rq, rq.Path.Path, doc); err != nil {
		return err
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	contentType := "application/octet-stream"
	if strings.HasSuffix(ap.file, ".asc") {
		contentType = "text/plain; charset=utf-8"
	}
	return writeDoc(rq, w, doc.Digest, doc.FetchedAt, doc.Status.Header, body, contentType)
}

// verifiedNow is the index at path of the remote rq addresses as the keys now in force verify it: doc, the stored one, or the one the
// upstream serves now where they do not verify doc (indexAgain). Neither is the refusal, 502 apk_upstream_signature_invalid.
func verifiedNow(ctx context.Context, rq *formats.Request, path string, doc *formats.RemoteDocument) (*formats.RemoteDocument, error) {
	err := heldIndex(ctx, rq, path, doc)
	if !notVerified(err) {
		return doc, err
	}
	again, aerr := indexAgain(ctx, rq, path, doc.Digest)
	switch {
	case aerr != nil:
		return nil, aerr
	case again == nil:
		return nil, err
	}
	return again, heldIndex(ctx, rq, path, again)
}

// heldIndex holds the document at path to the keys now in force where it is an index the remote verifies. It is read only when its record
// names other keys.
func heldIndex(ctx context.Context, rq *formats.Request, path string, doc *formats.RemoteDocument) error {
	_, v3, ok := remoteIndex(formats.Path{Path: path})
	if !ok {
		return nil
	}
	return currentKeys(ctx, rq, path, doc.Digest, func(keys upstreamKeys) error {
		body, err := doc.Bytes(ctx)
		if err != nil {
			return err
		}
		work := workmem.NewMeter(ctx, workStep)
		defer work.Release()
		frame, err := openIndex(body, v3, indexLimits, work.Add)
		if err == nil {
			_, err = frame.verify(keys)
		}
		return err
	})
}

// keysSpread is how long after a change of the keys another replica may still fetch an index and check it with the keys before it: more
// than a change of a repository takes to be in force on every replica.
const keysSpread = 10 * time.Second

// indexAgain is the index at path of the remote rq addresses as the upstream serves it now, for a stored one of digest that the keys in
// force do not verify (R-APK-016, Q-APK-22661), or nil when that is still the one the remote has. The stored index counts as expired until
// the upstream confirmed it after the last change of the settings, and waits for its period from then on; an answer the keys refuse too
// stores nothing and is remembered as every refused one (Q-REPO-744).
func indexAgain(ctx context.Context, rq *formats.Request, path string, digest [32]byte) (*formats.RemoteDocument, error) {
	doc, err := rq.Host.Remote().MetadataSince(ctx, rq, formats.Path{Path: path}, "", rq.Repo.UpdatedAt.Add(keysSpread))
	if err != nil || doc.Status.Negative || doc.Digest == digest {
		return nil, err
	}
	return doc, nil
}

// notVerified reports whether err is the refusal of an index no key of apk.upstreamKeys verifies.
func notVerified(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeAPKUpstreamSignatureInvalid
}

// currentKeys holds the stored index at path of the remote rq addresses to the keys now in force (R-APK-016, Q-APK-37): a record of these
// bytes that names these keys passes without a read; otherwise verify checks the bytes with the keys, and the record is told that they
// verify. A virtual repository holds a remote member's index to them the same way before it merges it (R-APK-018).
func currentKeys(ctx context.Context, rq *formats.Request, path string, digest [32]byte, verify func(upstreamKeys) error) error {
	keys, err := keysOf(apkMember(rq.Repo.Config))
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	rec, found, err := st.RemoteIndex(ctx, nil, repoID, path)
	if err != nil {
		return err
	}
	if found && rec.DocSHA256 == digest && rec.KeysSHA256 == keys.sum {
		return nil
	}
	if err := verify(keys); err != nil {
		return err
	}
	if found && rec.DocSHA256 == digest {
		return st.SetRemoteIndexKeys(ctx, repoID, path, digest, keys.sum)
	}
	return nil
}

// writeDoc answers a document of a remote byte for byte with the ETag of its SHA-256 and its fetch time as Last-Modified, which apk's
// If-Modified-Since compares (R-APK-006); a client that holds it gets 304. no-cache: a cache in between asks again every time.
func writeDoc(rq *formats.Request, w http.ResponseWriter, sum [32]byte, fetchedAt time.Time, cacheStatus string, body []byte, contentType string) error {
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-cache")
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

// serveRemotePackage answers GET and HEAD of a remote's package file (R-APK-015): the stored item, or one fetch checked against the
// identity its directory's index names (BeforeArtifact, InspectFill). A HEAD names its version without fetching more of it: a probe
// (R-APK-017, R-REPO-065).
func serveRemotePackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter, ap apkPath) error {
	if err := rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, mediaWriter{ResponseWriter: w}); err != nil {
		return err
	}
	if rq.Method == http.MethodHead && ap.name != "" {
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: ap.name, Version: ap.version, Files: []formats.Path{rq.Path}})
	}
	return nil
}

// apkMember is the apk member of a stored repository document, nil without one.
func apkMember(config []byte) json.RawMessage {
	var doc struct {
		APK json.RawMessage `json:"apk"`
	}
	_ = json.Unmarshal(config, &doc) //nolint:errcheck // a document the service stored reads; one written around it has no keys
	return doc.APK
}
