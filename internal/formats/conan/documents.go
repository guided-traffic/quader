package conan

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The documents of a remote (R-CONAN-017, Q-CONAN-20): every JSON answer of the upstream is stored at its own path, read within bounds and
// rendered anew in the form every class answers, with what the remote holds and the upstream no longer lists.
//
//	…/latest               ─▶ readAnswer ─▶ the upstream's newest revision, the newest held one where the upstream has none
//	…/revisions            ─▶ readAnswer ─▶ the upstream's revisions and the held ones it does not list, newest first
//	…/revisions/<r>/files  ─▶ readAnswer ─▶ the upstream's files that Quader serves, the held ones where the upstream has none
//	…/search               ─▶ readAnswer ─▶ the upstream's binaries by conaninfo.txt, and the held ones it does not list
//	…/files/metadata/…     ─▶ the bytes as they came

// maxAnswerBytes bounds an upstream's JSON answer (R-CONAN-017), a binary search apart, which has the bound of the side that answers it
// (maxSearchBytes); a variable for the tests.
var maxAnswerBytes int64 = 4 << 20

// maxAnswerEntries bounds what one of them lists; a variable for the tests.
var maxAnswerEntries = 100_000

// docKind is what a document of a remote is.
type docKind int

const (
	docNone docKind = iota
	docLatest
	docRevisions
	docFiles
	docBinaries
	docMetadata
)

// document is a document of a remote by its path: its kind and what it speaks of.
type document struct {
	kind docKind
	l    location
}

// documentOf reads the path of a document; ok is false for any other path.
func documentOf(p formats.Path) (document, bool) {
	if p.Folder {
		return document{}, false
	}
	if l, ok := parseStored(p.Path); ok {
		return document{kind: docMetadata, l: l}, l.kind() == fileMetadata
	}
	res, params := parseClient((&url.URL{Path: p.Path}).EscapedPath())
	if res == resNone {
		return document{}, false
	}
	l, err := locate(params)
	if err != nil {
		return document{}, false
	}
	d := document{l: l}
	switch res {
	case resLatest, resPackageLatest:
		d.kind = docLatest
	case resRevisions, resPackageRevisions:
		d.kind = docRevisions
	case resRecipeFiles, resPackageFiles:
		d.kind = docFiles
	case resBinaries, resRevisionBinaries:
		d.kind = docBinaries
	}
	return d, d.kind != docNone
}

// seg is the last segment of a JSON answer's path.
func (d document) seg() string {
	return map[docKind]string{docLatest: segLatest, docRevisions: segRevisions, docFiles: segFiles, docBinaries: segSearch}[d.kind]
}

// json tells a JSON answer from a metadata file.
func (d document) json() bool { return d.kind != docMetadata }

// docAnswer is what an upstream's document says, read and checked; the member of the document's kind is set.
type docAnswer struct {
	// revisions are those of latest, one, and of revisions, newest first.
	revisions []rows.Dated
	files     []string
	binaries  []rows.Binary
}

// entryCost is what a revision or a binary costs beside its texts.
const entryCost = 128

// cost is what the answer weighs, which its fill holds until its commit (Q-ARCH-1566).
func (a docAnswer) cost() int64 {
	n := entryCost * (len(a.revisions) + len(a.binaries))
	for _, r := range a.revisions {
		n += len(r.Revision)
	}
	for _, b := range a.binaries {
		n += len(b.PackageID) + len(b.Conaninfo)
	}
	return int64(n) + workmem.Texts(a.files)
}

// badAnswer is the 502 of an upstream's document that is none of its path's: nothing is stored, and the document stored before stays.
func badAnswer(d document, why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer about "+d.l.ref.String()+" is not one of a Conan remote: "+why+".", opts...)
}

// tooManyEntries is the 502 of a document that lists n of what, above the bound.
func tooManyEntries(d document, what string, n int) error {
	return badAnswer(d, "it lists more than "+strconv.Itoa(maxAnswerEntries)+" "+what, pastEntries(n))
}

// pastEntries names the bound an answer of n entries crossed.
func pastEntries(n int) errs.Option {
	return errs.WithBound(errs.BoundUpstreamListEntries, int64(maxAnswerEntries), int64(n))
}

// maxBytes bounds the document's JSON answer.
func (d document) maxBytes() int64 {
	if d.kind == docBinaries {
		return maxSearchBytes
	}
	return maxAnswerBytes
}

// answerTooLarge is the 502 of an upstream's JSON answer of size bytes, above bound.
func answerTooLarge(size, bound int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The upstream's answer is larger than "+sizeText(bound)+", the most a Conan remote reads of it.",
		errs.WithBound(errs.BoundUpstreamDocumentBytes, bound, size))
}

// readAnswer reads an upstream's JSON answer within the bounds. A revision, a package ID or a file name of another form than Conan's is
// left out, as no client could ask for it here; latest must name its revision and its time.
func readAnswer(d document, body []byte) (docAnswer, error) {
	switch d.kind {
	case docLatest:
		var in datedJSON
		if err := unmarshalAnswer(d, body, &in); err != nil {
			return docAnswer{}, err
		}
		r, ok := d.dated(in)
		if !ok {
			return docAnswer{}, badAnswer(d, "it names no revision with a time")
		}
		return docAnswer{revisions: []rows.Dated{r}}, nil
	case docRevisions:
		return readRevisions(d, body)
	case docFiles:
		return readFiles(d, body)
	case docBinaries:
		return readBinaries(d, body)
	}
	return docAnswer{}, errs.E(errs.Internal, errs.CodeInternal, "conan: the document has no JSON answer")
}

func unmarshalAnswer(d document, body []byte, v any) error {
	if n := int64(len(body)); n > d.maxBytes() {
		return answerTooLarge(n, d.maxBytes())
	}
	lim := untrusted.DefaultLimits()
	lim.DocumentBytes = d.maxBytes()
	if err := untrusted.UnmarshalJSON(body, lim, v); err != nil {
		return badAnswer(d, "its JSON does not read", errs.WithCause(err))
	}
	return nil
}

// dated reads a revision of the document's level with its time.
func (d document) dated(in datedJSON) (rows.Dated, bool) {
	valid := recipeRevision
	if !d.l.isRecipe() {
		valid = packageRevision
	}
	at, ok := parseTime(in.Time)
	return rows.Dated{Revision: in.Revision, RevisedAt: at}, ok && valid(in.Revision)
}

func readRevisions(d document, body []byte) (docAnswer, error) {
	var in struct {
		Revisions []datedJSON `json:"revisions"`
	}
	if err := unmarshalAnswer(d, body, &in); err != nil {
		return docAnswer{}, err
	}
	switch {
	case in.Revisions == nil:
		return docAnswer{}, badAnswer(d, "it has no list of revisions")
	case len(in.Revisions) > maxAnswerEntries:
		return docAnswer{}, tooManyEntries(d, "revisions", len(in.Revisions))
	}
	out := make([]rows.Dated, 0, len(in.Revisions))
	for _, x := range in.Revisions {
		if r, ok := d.dated(x); ok {
			out = append(out, r)
		}
	}
	return docAnswer{revisions: joinRevisions(out, nil)}, nil
}

func readFiles(d document, body []byte) (docAnswer, error) {
	var in struct {
		Files map[string]json.RawMessage `json:"files"`
	}
	if err := unmarshalAnswer(d, body, &in); err != nil {
		return docAnswer{}, err
	}
	switch {
	case in.Files == nil:
		return docAnswer{}, badAnswer(d, "it has no list of files")
	case len(in.Files) > maxAnswerEntries:
		return docAnswer{}, tooManyEntries(d, "files", len(in.Files))
	}
	out := make([]string, 0, len(in.Files))
	for name := range in.Files {
		l := d.l
		if l.file = name; l.kind() != fileUnknown {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return docAnswer{files: out}, nil
}

// listedFiles is what the upstream lists of a revision's files, by the `files` answer the remote stores; known is false where it stores
// none that reads. sum is the digest of the answer that was read.
func listedFiles(ctx context.Context, st Store, repoID int64, l location) (names []string, known bool, sum [32]byte, err error) {
	body, sum, found, err := st.StoredDocument(ctx, repoID, l.document(segFiles), maxAnswerBytes)
	if err != nil || !found {
		return nil, false, sum, err
	}
	a, err := readAnswer(document{kind: docFiles, l: l}, body)
	if err != nil {
		return nil, false, sum, nil //nolint:nilerr // stored by a release that read it otherwise: as if none were stored
	}
	return a.files, true, sum, nil
}

// binaryJSON is an entry of an upstream's binary search: conaninfo.txt as content, or the facts it would hold (ConanCenter sends both).
type binaryJSON struct {
	Content  *string                    `json:"content"`
	Settings map[string]json.RawMessage `json:"settings"`
	Options  map[string]json.RawMessage `json:"options"`
	Requires []string                   `json:"requires"`
}

func readBinaries(d document, body []byte) (docAnswer, error) {
	var in map[string]binaryJSON
	if err := unmarshalAnswer(d, body, &in); err != nil {
		return docAnswer{}, err
	}
	switch {
	case in == nil:
		return docAnswer{}, badAnswer(d, "it lists no binaries")
	case len(in) > maxAnswerEntries:
		return docAnswer{}, tooManyEntries(d, "binaries", len(in))
	}
	out := make([]rows.Binary, 0, len(in))
	for id, b := range in {
		if !packageID(id) {
			continue
		}
		if b.Content != nil {
			out = append(out, rows.Binary{PackageID: id, Conaninfo: []byte(*b.Content)})
			continue
		}
		out = append(out, rows.Binary{PackageID: id, Conaninfo: b.conaninfo()})
	}
	slices.SortFunc(out, func(a, b rows.Binary) int { return cmp.Compare(a.PackageID, b.PackageID) })
	return docAnswer{binaries: out}, nil
}

// conaninfo is the entry's facts as the sections of a conaninfo.txt, by key; a fact that is no single line has no place in one.
func (b binaryJSON) conaninfo() []byte {
	var out strings.Builder
	section := func(name string, lines []string) {
		lines = slices.DeleteFunc(lines, func(l string) bool { return l == "" || strings.ContainsAny(l, "\r\n") })
		if len(lines) == 0 {
			return
		}
		out.WriteString("[" + name + "]\n" + strings.Join(lines, "\n") + "\n")
	}
	section("settings", keyValues(b.Settings))
	section("options", keyValues(b.Options))
	section("requires", slices.Clone(b.Requires))
	return []byte(out.String())
}

// keyValues are the lines key=value of a section, by key: a text as it is, a number as JSON writes it, a boolean as Python does.
func keyValues(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k, raw := range m {
		var v any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&v) != nil {
			continue
		}
		switch x := v.(type) {
		case string:
			out = append(out, k+"="+x)
		case json.Number:
			out = append(out, k+"="+x.String())
		case bool:
			out = append(out, k+"="+map[bool]string{true: "True", false: "False"}[x])
		}
	}
	sort.Strings(out)
	return out
}

// parseTime reads a revision's time as Conan's remotes write it: ISO 8601 with Z, +00:00 or +0000 (ConanCenter), or without an offset,
// which Conan reads as UTC. Its precision is the microsecond (Q-CONAN-19).
func parseTime(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Truncate(time.Microsecond), true
		}
	}
	return time.Time{}, false
}

// joinRevisions are the revisions of up and those of held that up does not name, each once, the newest first and of two with one time the
// one whose text is later, as the rows list them.
func joinRevisions(up, held []rows.Dated) []rows.Dated {
	out := make([]rows.Dated, 0, len(up)+len(held))
	seen := make(map[string]bool, len(up)+len(held))
	for _, r := range slices.Concat(up, held) {
		if !seen[r.Revision] {
			seen[r.Revision] = true
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b rows.Dated) int {
		return cmp.Or(b.RevisedAt.Compare(a.RevisedAt), cmp.Compare(b.Revision, a.Revision))
	})
	return out
}

// joinBinaries are the binaries of up and those of held that up does not name.
func joinBinaries(up, held []rows.Binary) []rows.Binary {
	seen := make(map[string]bool, len(up))
	for _, b := range up {
		seen[b.PackageID] = true
	}
	out := slices.Clone(up)
	for _, b := range held {
		if !seen[b.PackageID] {
			out = append(out, b)
		}
	}
	return out
}

// render is the body of the document d as every class answers it.
func (a docAnswer) render(d document) ([]byte, error) {
	switch d.kind {
	case docLatest:
		return renderLatest(a.revisions[0])
	case docRevisions:
		return renderRevisions(a.revisions)
	case docFiles:
		return renderFiles(a.files)
	case docBinaries:
		return renderSearch(d.l, a.binaries)
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "conan: the document has no JSON answer")
}

// handleDocument answers a JSON document of a reference on a remote (R-CONAN-017), once the caller may read the reference: the upstream's,
// with what the remote holds beside it. Of a document the upstream deleted the remote answers what it holds, and the stored copy only where
// it holds nothing: the copy may name a revision nobody can fetch any more. 404 where neither has it.
func (r *reading) handleDocument(ctx context.Context, w http.ResponseWriter, seg string) error {
	p := formats.Path{Path: r.l.document(seg)}
	d, ok := documentOf(p)
	if !ok {
		return r.absent()
	}
	doc, found, err := fetchDocument(ctx, r.rq, w, p)
	if err != nil {
		return err
	}
	var a docAnswer
	offered := found && doc.GoneAt.IsZero()
	if offered {
		if a, err = readDocument(ctx, d, doc); err != nil {
			return err
		}
	}
	has, err := r.withHeld(ctx, d, &a, offered)
	if err == nil && !has && found {
		has = true
		a, err = readDocument(ctx, d, doc)
	}
	if err != nil {
		return err
	}
	if !has {
		return r.absent()
	}
	body, err := a.render(d)
	if err != nil {
		return err
	}
	return writeJSON(w, r.rq, body)
}

// readDocument reads a stored JSON answer.
func readDocument(ctx context.Context, d document, doc *formats.RemoteDocument) (docAnswer, error) {
	body, err := doc.Bytes(ctx)
	if err != nil {
		return docAnswer{}, err
	}
	return readAnswer(d, body)
}

// fetchDocument reads a document of the request's remote through the engine, with the Cache-Status of the read on w; found is false for
// one the upstream does not have.
func fetchDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p formats.Path) (*formats.RemoteDocument, bool, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, p, "")
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if doc.Status.Header != "" {
		w.Header().Set("Cache-Status", doc.Status.Header)
	}
	return doc, !doc.Status.Negative, nil
}

// withHeld adds to a document what the remote holds and the upstream does not name (R-REPO-079, Q-REPO-494), and reports whether there is
// anything to answer. latest and files are the upstream's as long as it has them.
func (r *reading) withHeld(ctx context.Context, d document, a *docAnswer, found bool) (bool, error) {
	switch d.kind {
	case docLatest:
		if found {
			return true, nil
		}
		held, err := r.st.Revisions(ctx, nil, r.key(), 1)
		a.revisions = held
		return len(held) > 0, err
	case docRevisions:
		held, err := r.st.Revisions(ctx, nil, r.key(), maxAnswerEntries)
		a.revisions = joinRevisions(a.revisions, held)
		return len(a.revisions) > 0, err
	case docFiles:
		if found {
			return true, nil
		}
		row, _, err := r.st.Revision(ctx, nil, r.key())
		if err != nil || !row.Held {
			return false, err
		}
		files, err := r.st.Files(ctx, nil, row.ID)
		for _, f := range files {
			a.files = append(a.files, f.Path)
		}
		return true, err
	case docBinaries:
		return r.withHeldBinaries(ctx, a, found)
	}
	return false, nil
}

// withHeldBinaries adds the held binaries of the recipe revision the path names; of a reference alone the upstream picks the revision, and
// the newest held one answers only where the upstream has none.
func (r *reading) withHeldBinaries(ctx context.Context, a *docAnswer, found bool) (bool, error) {
	key := r.key()
	if key.RRev == "" {
		if found {
			return true, nil
		}
		held, err := r.st.Revisions(ctx, nil, key, 1)
		if err != nil || len(held) == 0 {
			return false, err
		}
		key.RRev = held[0].Revision
	}
	held, err := r.st.Binaries(ctx, key, maxSearchBytes)
	if err != nil {
		return false, err
	}
	a.binaries = joinBinaries(a.binaries, held)
	if found || len(held) > 0 {
		return true, nil
	}
	row, _, err := r.st.Revision(ctx, nil, key)
	return row.Held, err
}

// handleMetadataFile is GET of a file below metadata/ on a remote (R-CONAN-018): a document with the metadata period, since it may change
// upstream without a new revision, answered as bytes of no type. The caller has decided the read.
func handleMetadataFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p formats.Path) error {
	doc, found, err := fetchDocument(ctx, rq, w, p)
	if err != nil {
		return err
	}
	if !found {
		return notFound("file " + p.Path)
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return err
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	return writeBody(w, rq, mediaArchive, body)
}
