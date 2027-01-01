package conan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The JSON answers of a reference (R-CONAN-006): latest, revisions and files of a recipe revision or of a binary, and the binaries of a
// recipe revision. A local's are rendered from the rows at the request, a remote's from its upstream's document (documents.go); writeJSON
// writes both.
//
//	GET …/latest, …/revisions, …/files, …/search ─▶ locate ─▶ readReference ─▶ the rows ─▶ render… ─▶ ETag? 304
//	                                                                        └▶ a remote: the stored document and the rows ─┘

// mediaJSON is the type of every JSON answer, without a parameter: the client takes no other text (R-CONAN-006).
const mediaJSON = "application/json"

// jsonCacheControl has a client and a proxy between ask again each time, which the ETag makes a 304.
const jsonCacheControl = "private, no-cache"

// maxSearchBytes bounds the body of a binary search, for the side that answers it and for the remote that reads it (Q-CONAN-46); a
// variable for the tests.
var maxSearchBytes int64 = maxDocumentBytes

// timeLayout is a revision's time as every answer writes it: UTC with microseconds and Z (Q-CONAN-19).
const timeLayout = "2006-01-02T15:04:05.000000Z"

// datedJSON is a revision as the answers latest and revisions write it.
type datedJSON struct {
	Revision string `json:"revision"`
	Time     string `json:"time"`
}

func jsonOf(d rows.Dated) datedJSON {
	return datedJSON{Revision: d.Revision, Time: d.RevisedAt.UTC().Truncate(time.Microsecond).Format(timeLayout)}
}

// renderLatest is the body of latest.
func renderLatest(d rows.Dated) ([]byte, error) { return encode(jsonOf(d)) }

// renderRevisions is the body of revisions; the order is the caller's, the newest first.
func renderRevisions(ds []rows.Dated) ([]byte, error) {
	out := make([]datedJSON, len(ds))
	for i, d := range ds {
		out[i] = jsonOf(d)
	}
	return encode(map[string]any{"revisions": out})
}

// renderFiles is the body of files: each path of the revision with an empty object, by path.
func renderFiles(paths []string) ([]byte, error) {
	out := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		out[p] = struct{}{}
	}
	return encode(map[string]any{"files": out})
}

// renderBinaries is the body of a binary search: each binary's conaninfo.txt by its package ID.
func renderBinaries(bs []rows.Binary) ([]byte, error) {
	type content struct {
		Content string `json:"content"`
	}
	out := make(map[string]content, len(bs))
	for _, b := range bs {
		out[b.PackageID] = content{string(b.Conaninfo)}
	}
	return encode(out)
}

// encode is v as JSON without the escapes of HTML's characters, which a conaninfo.txt holds in its version ranges.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// writeJSON writes a JSON answer with the strong ETag of its bytes; If-None-Match answers 304.
func writeJSON(w http.ResponseWriter, rq *formats.Request, body []byte) error {
	return writeBody(w, rq, mediaJSON, body)
}

// writeBody writes an answer that a client asks for again each time.
func writeBody(w http.ResponseWriter, rq *formats.Request, mediaType string, body []byte) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", jsonCacheControl)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}

// ifNoneMatch reports whether an If-None-Match names the ETag, weakly compared (RFC 9110 section 13.1.2), or is "*".
func ifNoneMatch(header, etag string) bool {
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}

// reading is a read of what one reference holds, once the caller may read the reference.
type reading struct {
	rq *formats.Request
	st Store
	l  location
}

func newReading(ctx context.Context, rq *formats.Request) (*reading, error) {
	l, err := locate(rq.Params)
	if err != nil {
		return nil, err
	}
	if err := readReference(ctx, rq, l.ref); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return &reading{rq: rq, st: st, l: l}, nil
}

func (r *reading) key() rows.Key { return r.l.key(r.rq.RepoRef().ID) }

// remote reports that the repository answers from its upstream's documents (documents.go).
func (r *reading) remote() bool { return r.rq.RepoRef().Class == formats.Remote }

// virtual reports that the repository answers the merge of its members (virtual_read.go).
func (r *reading) virtual() bool { return r.rq.RepoRef().Class == formats.Virtual }

// revisions are the revisions of the reference, or of the binary the path names, at most limit, the newest first; 404 where the repository
// holds none. A binary has none without its recipe revision.
func (r *reading) revisions(ctx context.Context, limit int) ([]rows.Dated, error) {
	if !r.l.isRecipe() {
		if err := r.holds(ctx, r.key().Recipe()); err != nil {
			return nil, err
		}
	}
	ds, err := r.st.Revisions(ctx, nil, r.key(), limit)
	if err == nil && len(ds) == 0 {
		err = r.absent()
	}
	return ds, err
}

// holds refuses with 404 a revision the repository does not hold: one it never took, an unfinished one (R-CONAN-014) and one that was
// removed.
func (r *reading) holds(ctx context.Context, k rows.Key) error {
	row, _, err := r.st.Revision(ctx, nil, k)
	if err == nil && !row.Held {
		err = r.absent()
	}
	return err
}

func (r *reading) absent() error {
	what := "revision of " + r.l.ref.String()
	if rev := r.l.revision(); rev != "" {
		what = "revision " + rev + " of " + r.l.ref.String()
	}
	if !r.l.isRecipe() {
		what = "binary " + r.l.pkgid + " of " + r.l.ref.String()
	}
	return notFound(what)
}

// handleLatest is GET …/latest of a reference or of a binary: its newest revision.
func (f *Format) handleLatest(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	r, err := newReading(ctx, rq)
	if err != nil {
		return err
	}
	switch {
	case r.virtual():
		return r.handleVirtual(ctx, w, segLatest)
	case r.remote():
		return r.handleDocument(ctx, w, segLatest)
	}
	ds, err := r.revisions(ctx, 1)
	if err != nil {
		return err
	}
	body, err := renderLatest(ds[0])
	if err != nil {
		return err
	}
	return writeJSON(w, rq, body)
}

// handleRevisions is GET …/revisions of a reference or of a binary: every revision, the newest first, where a client finds the one its
// lockfile pins (R-CONAN-024) and an upload the ones it skips.
func (f *Format) handleRevisions(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	r, err := newReading(ctx, rq)
	if err != nil {
		return err
	}
	switch {
	case r.virtual():
		return r.handleVirtual(ctx, w, segRevisions)
	case r.remote():
		return r.handleDocument(ctx, w, segRevisions)
	}
	ds, err := r.revisions(ctx, math.MaxInt32)
	if err != nil {
		return err
	}
	body, err := renderRevisions(ds)
	if err != nil {
		return err
	}
	return writeJSON(w, rq, body)
}

// handleFiles is GET …/files of a recipe revision or of a package revision: every file it holds, its metadata/ files included.
func (f *Format) handleFiles(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	r, err := newReading(ctx, rq)
	if err != nil {
		return err
	}
	switch {
	case r.virtual():
		return r.handleVirtual(ctx, w, segFiles)
	case r.remote():
		return r.handleDocument(ctx, w, segFiles)
	}
	row, _, err := r.st.Revision(ctx, nil, r.key())
	if err != nil {
		return err
	}
	if !row.Held {
		return r.absent()
	}
	files, err := r.st.Files(ctx, nil, row.ID)
	if err != nil {
		return err
	}
	paths := make([]string, len(files))
	for i, x := range files {
		paths[i] = x.Path
	}
	body, err := renderFiles(paths)
	if err != nil {
		return err
	}
	return writeJSON(w, rq, body)
}

// handleBinaries is GET …/search of a recipe revision, and of a reference, whose newest recipe revision it reads: its binaries, {} for a
// recipe nobody uploaded a binary of. The parameter list_only changes nothing, since content is the whole answer.
func (f *Format) handleBinaries(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	r, err := newReading(ctx, rq)
	if err != nil {
		return err
	}
	switch {
	case r.virtual():
		return r.handleVirtualBinaries(ctx, w)
	case r.remote():
		return r.handleDocument(ctx, w, segSearch)
	}
	if r.l.rrev == "" {
		ds, err := r.revisions(ctx, 1)
		if err != nil {
			return err
		}
		r.l.rrev = ds[0].Revision
	} else if err := r.holds(ctx, r.key()); err != nil {
		return err
	}
	bs, err := r.st.Binaries(ctx, r.key(), maxSearchBytes)
	if err != nil {
		return err
	}
	body, err := renderSearch(r.l, bs)
	if err != nil {
		return err
	}
	return writeJSON(w, rq, body)
}

// renderSearch is the body of the binary search of l, refused where it passes its bound (Q-CONAN-46). The texts alone are held to it
// first: a body is never shorter than they are.
func renderSearch(l location, bs []rows.Binary) ([]byte, error) {
	if err := checkTexts(l, bs); err != nil {
		return nil, err
	}
	body, err := renderBinaries(bs)
	if err == nil && int64(len(body)) > maxSearchBytes {
		err = binariesTooLarge(l)
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}

// checkTexts refuses binaries whose conaninfo.txt texts alone pass the bound of a binary search.
func checkTexts(l location, bs []rows.Binary) error {
	var n int64
	for _, b := range bs {
		n += int64(len(b.Conaninfo))
	}
	if n > maxSearchBytes {
		return binariesTooLarge(l)
	}
	return nil
}

// binariesTooLarge is the refusal of a binary search whose answer would pass its bound (Q-CONAN-46).
func binariesTooLarge(l location) error {
	of := "the recipe revision " + l.rrev
	if l.rrev == "" {
		of = "the newest recipe revision of " + l.ref.String()
	}
	return errs.E(errs.Invalid, errs.CodeConanSearchTooLarge,
		"The binaries of "+of+" make a search answer of more than "+sizeText(maxSearchBytes)+"; ask for one binary by its package ID.")
}

// sizeText writes a bound: a whole number of MiB or KiB.
func sizeText(n int64) string {
	if n >= 1<<20 {
		return strconv.FormatInt(n>>20, 10) + " MiB"
	}
	return strconv.FormatInt(n>>10, 10) + " KiB"
}
