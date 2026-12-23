package huggingface

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The LFS write path of a local model (R-HF-027, R-HF-028): huggingface_hub asks the batch how each file that preupload sent by LFS
// travels, sends it to the URLs the answer names, without its credential, and names it by its SHA-256 in the commit's lfsFile line
// (R-HF-025). Each object is an upload session of the platform (storage.md R-STOR-011, ADR-537): it starts with the first request that
// carries bytes, takes the parts in order, is assembled by the completion and waits for the commit that names it, which links it.
//
//	batch (token) ──▶ PUT object or parts (grant) ──▶ POST completion (grant) ──▶ POST verify (token) ──▶ commit (token)

// The bounds and the waits of the LFS routes (R-HF-038, Q-HF-71).
const (
	maxBatchBody    = 1 << 20
	maxBatchObjects = 1_000
	// maxBatchParts is the most parts one batch gets addresses for, all its objects together (Q-HF-187).
	maxBatchParts     = 100_000
	maxCompletionBody = 1 << 20
	// mediaLFS is the media type of the batch's question and answer.
	mediaLFS = "application/vnd.git-lfs+json"
	// partPollFirst and partPollMax pace a part that waits for its predecessor.
	partPollFirst = 50 * time.Millisecond
	partPollMax   = time.Second
	// grantRoom is about what a part's number and an upload grant add to a URL, and addressCopies how often an entry's addresses are in
	// memory while it is encoded: signed, in the encoder's buffer and in the ones that buffer grew from.
	grantRoom     = 160
	addressCopies = 4
)

// partWait is how long a part that arrives before its predecessor waits for its turn (Q-HF-71); a test shortens it.
var partWait = 5 * time.Minute

// The hash algorithms a batch may name: huggingface_hub's and huggingface.js's spelling of SHA-256.
const (
	hashSHA256   = "sha256"
	hashSHA256JS = "sha_256"
)

// lfsObjectRef is the object a request of R-HF-028 names in its path: the model, the SHA-256 and the size.
type lfsObjectRef struct {
	id   string
	oid  string
	sum  [32]byte
	size int64
}

// lfsObjectOf reads the object of the request's path; matchLFS took the oid's and the size's form.
func lfsObjectOf(rq *formats.Request) (lfsObjectRef, error) {
	o := lfsObjectRef{id: rq.Params.Get(paramModel), oid: rq.Params.Get(paramObject)}
	sum, err := hex.DecodeString(o.oid)
	if err != nil || len(sum) != 32 {
		return lfsObjectRef{}, errs.E(errs.Invalid, errs.CodeInvalid, "The oid of the path is no SHA-256.")
	}
	o.sum = [32]byte(sum)
	if o.size, err = strconv.ParseInt(rq.Params.Get(paramSize), 10, 64); err != nil || o.size < 0 || o.size > MaxSize {
		return lfsObjectRef{}, errs.E(errs.Invalid, errs.CodeInvalid, "The size of the path is out of bounds.")
	}
	return o, nil
}

// objectPath is the path below the repository's URL of an object of the model.
func objectPath(id, oid string, size int64) string {
	return id + gitSuffix + "/" + lfsObjects + "/" + oid + "/" + strconv.FormatInt(size, 10)
}

// partCount is the number of parts of chunk bytes an object of size bytes is cut into: one at least.
func partCount(size, chunk int64) int64 {
	if size <= chunk || chunk <= 0 {
		return 1
	}
	return (size + chunk - 1) / chunk
}

// partETag is the ETag of part n of an object (Q-HF-103): it names the part, not its bytes, so that a retry of a received part is
// answered without reading its body; the object's SHA-256, checked when the parts are assembled, decides the content.
func partETag(oid string, n int64) string { return `"` + oid + "-" + strconv.FormatInt(n, 10) + `"` }

// lfsBatchAsk is the question of a batch.
type lfsBatchAsk struct {
	Operation string     `json:"operation"`
	HashAlgo  string     `json:"hash_algo"`
	Objects   []lfsAsked `json:"objects"`
}

// lfsAsked is an object a batch asks for.
type lfsAsked struct {
	OID  string `json:"oid"`
	Size *int64 `json:"size"`
}

// lfsEntry is an object of a batch's answer.
type lfsEntry struct {
	OID     string      `json:"oid"`
	Size    int64       `json:"size"`
	Actions *lfsActions `json:"actions,omitempty"`
	Error   *lfsError   `json:"error,omitempty"`
}

type lfsActions struct {
	Upload *lfsAction `json:"upload,omitempty"`
	Verify *lfsAction `json:"verify,omitempty"`
}

type lfsAction struct {
	Href      string            `json:"href"`
	Header    map[string]string `json:"header,omitempty"`
	ExpiresIn int64             `json:"expires_in,omitempty"`
}

type lfsError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// readBatch reads a batch's question within R-HF-038's bounds: 1 MiB, 1,000 objects (400); an operation other than upload or a hash
// algorithm other than SHA-256 is 422.
func readBatch(r io.Reader) (lfsBatchAsk, error) {
	var ask lfsBatchAsk
	raw, err := io.ReadAll(io.LimitReader(r, maxBatchBody+1))
	if err != nil {
		return ask, err
	}
	bad := func(what string) error {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The LFS batch is refused: "+what+".", errs.WithBadRequest())
	}
	if len(raw) > maxBatchBody {
		return ask, bad("the body is larger than 1 MiB")
	}
	if err := json.Unmarshal(raw, &ask); err != nil {
		return ask, bad("the body is no batch of objects")
	}
	if len(ask.Objects) > maxBatchObjects {
		return ask, bad("it names more than 1,000 objects")
	}
	unprocessable := func(f errs.FieldError, detail string) error {
		return errs.E(errs.Invalid, errs.CodeValidation, detail, errs.WithFields(f.Saying(detail)))
	}
	if ask.Operation != "upload" {
		return ask, unprocessable(errs.NotOneOf("/operation", "upload"), "Quader takes LFS uploads only: the operation "+quote(ask.Operation)+" is refused.")
	}
	if ask.HashAlgo != hashSHA256 && ask.HashAlgo != hashSHA256JS {
		return ask, unprocessable(errs.NotOneOf("/hash_algo", "sha256"), "An LFS object is named by its SHA-256: the hash algorithm "+quote(ask.HashAlgo)+" is refused.")
	}
	return ask, nil
}

// lfsBatch is POST {org}/{name}.git/info/lfs/objects/batch (R-HF-027): per object, in its order, no action for what the model stores or
// the caller holds, the object's URL for one part, the parts' URLs and the completion's for more, or the error that refuses it. Every
// object is decided before the first byte; then each is signed and written in its turn, so the answer's memory is one object's (Q-HF-187).
func (f Format) lfsBatch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	id := rq.Params.Get(paramModel)
	if err := authorizeModel(ctx, rq, id, rq.Route.Action); err != nil {
		return err
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	exists, err := st.LocalPackageExists(ctx, rq.RepoRef().ID, id)
	if err != nil {
		return err
	}
	if !exists {
		return repoNotFound(id)
	}
	ask, err := readBatch(bodyOf(rq))
	if err != nil {
		return err
	}
	b := batch{rq: rq, st: st, id: id, base: rq.Host.Links(rq).Registry(rq.Addressed())}
	var sums [][32]byte
	for _, o := range ask.Objects {
		if sum, ok := objectSum(o.OID, o.Size); ok {
			sums = append(sums, sum)
		}
	}
	if b.held, err = b.lookup(ctx, sums); err != nil {
		return err
	}
	plan, err := b.plan(ctx, ask.Objects)
	if err != nil {
		return err
	}
	return b.write(ctx, w, plan)
}

// batch answers the objects of one batch.
type batch struct {
	rq   *formats.Request
	st   Store
	id   string
	base string
	held held
}

// objectSum is the SHA-256 of an object of the batch whose oid and size are well formed.
func objectSum(oid string, size *int64) ([32]byte, bool) {
	if !hexOf(oid, 64) || size == nil || *size < 0 {
		return [32]byte{}, false
	}
	sum, _ := hex.DecodeString(oid) // hexOf checked it
	return [32]byte(sum), true
}

// held is what a batch's objects need no upload for (Q-HF-65): the caller's sessions of the model by SHA-256, and the sizes of the files
// of the model's live commits the caller may read.
type held struct {
	sessions map[[32]byte]formats.UploadSession
	stored   map[[32]byte]int64
}

// known reports whether the object of the size needs no upload: an upload of it the caller holds for the model, assembled, or a file of
// a live commit of the model the caller may read. Nothing stored elsewhere counts.
func (h held) known(sum [32]byte, size int64) bool {
	if s, found := h.sessions[sum]; found && s.Assembled && s.Received == size {
		return true
	}
	stored, ok := h.stored[sum]
	return ok && stored == size
}

// lookup reads what the objects of the sums need no upload for in one lookup of each kind, whatever their number (R-HF-027): the
// caller's sessions, then the model's files of the sums no assembled session holds.
func (b batch) lookup(ctx context.Context, sums [][32]byte) (held, error) {
	if len(sums) == 0 {
		return held{}, nil
	}
	sessions, err := b.rq.Host.Uploads().FindMany(ctx, b.rq, b.id, sums)
	if err != nil {
		return held{}, err
	}
	rest := make([][32]byte, 0, len(sums))
	for _, sum := range sums {
		if s, found := sessions[sum]; !found || !s.Assembled {
			rest = append(rest, sum)
		}
	}
	files, err := modelFiles(ctx, b.rq, b.st, b.id, rest)
	if err != nil {
		return held{}, err
	}
	stored := make(map[[32]byte]int64, len(files))
	for sum, f := range files {
		stored[sum] = f.size
	}
	return held{sessions: sessions, stored: stored}, nil
}

// plannedEntry is an object of the batch as it was decided: its entry, still without the addresses of an upload, and the parts the
// upload is cut into, 0 for an object that gets none.
type plannedEntry struct {
	lfsEntry
	chunk, parts int64
}

// plan decides every object of the batch, in its order, and signs nothing. An object the batch named before with the same size is left
// to that mention, and one that does not fit into what the objects before it left of maxBatchParts is refused.
func (b batch) plan(ctx context.Context, objects []lfsAsked) ([]plannedEntry, error) {
	type object struct {
		sum  [32]byte
		size int64
	}
	out, uploaded, left := make([]plannedEntry, len(objects)), map[object]bool{}, int64(maxBatchParts)
	for i, o := range objects {
		e := &out[i]
		e.OID = o.OID
		if o.Size != nil {
			e.Size = *o.Size
		}
		sum, ok := objectSum(o.OID, o.Size)
		if !ok {
			e.Error = &lfsError{
				Code: http.StatusUnprocessableEntity, Message: "An LFS object needs an oid of 64 lower-case hexadecimal characters and a size of zero or more.",
			}
			continue
		}
		if b.held.known(sum, e.Size) || uploaded[object{sum, e.Size}] {
			continue
		}
		chunk, err := b.rq.Host.Uploads().PartSize(ctx, b.rq, b.rq.RepoRef(), e.Size)
		if errs.KindOf(err) == errs.TooLarge {
			e.Error = &lfsError{Code: http.StatusRequestEntityTooLarge, Message: detailOf(err)}
			continue
		}
		if err != nil {
			return nil, err
		}
		parts := partCount(e.Size, chunk)
		if parts > left {
			e.Error = &lfsError{Code: http.StatusRequestEntityTooLarge, Message: tooManyParts(chunk)}
			continue
		}
		left -= parts
		e.chunk, e.parts, uploaded[object{sum, e.Size}] = chunk, parts, true
	}
	return out, nil
}

// tooManyParts is the refusal of an object past maxBatchParts. It begins with the whole commit: huggingface_hub and huggingface.js end
// the commit at the first object's error and show its text alone.
func tooManyParts(chunk int64) string {
	return fmt.Sprintf("The whole commit fails with this file: its files need more than %d upload addresses in one request, one for each part of %d bytes. "+
		"Upload fewer files in one commit, or an operator raises storage.uploads.part_size.", maxBatchParts, chunk)
}

// write answers the planned objects one by one, each signed when its turn comes and charged to the replica's work memory by the largest
// of them. An error before the first object is written is the request's; a later one cuts the connection (formats.ServeRoute), so that
// no half answer is taken for a whole one.
func (b batch) write(ctx context.Context, w http.ResponseWriter, plan []plannedEntry) error {
	var most int64
	transfer := "basic"
	for _, e := range plan {
		most = max(most, e.parts*addressCopies*int64(len(b.base+objectPath(b.id, e.OID, e.Size))+grantRoom))
		if e.parts > 1 {
			transfer = "multipart"
		}
	}
	release, err := workmem.Charge(ctx, most)
	if err != nil {
		return err
	}
	defer release()
	h := w.Header()
	h.Set("Content-Type", mediaLFS)
	h.Set("Cache-Control", "no-store")
	before, enc := `{"hash_algo":"`+hashSHA256+`","objects":[`, json.NewEncoder(w)
	for i := range plan {
		if err := b.sign(&plan[i]); err != nil {
			return err
		}
		_, err := io.WriteString(w, before)
		if err == nil {
			err = enc.Encode(plan[i].lfsEntry)
		}
		if err != nil {
			panic(http.ErrAbortHandler) // the client is gone: no further object is signed for it
		}
		plan[i].Actions, before = nil, ","
	}
	if len(plan) > 0 {
		before = ""
	}
	_, _ = io.WriteString(w, before+`],"transfer":"`+transfer+`"}`)
	return nil
}

// sign gives an object that is uploaded its addresses.
func (b batch) sign(e *plannedEntry) error {
	if e.parts == 0 {
		return nil
	}
	object := b.base + objectPath(b.id, e.OID, e.Size)
	grants := b.rq.Host.UploadGrants()
	href, exp, err := grants.URL(b.rq, object)
	if err != nil {
		return err
	}
	var expiresIn int64
	if !exp.IsZero() {
		expiresIn = max(int64(time.Until(exp).Seconds()), 1)
	}
	upload := &lfsAction{Href: href, ExpiresIn: expiresIn}
	if e.parts > 1 {
		upload.Header = make(map[string]string, e.parts+1)
		upload.Header["chunk_size"] = strconv.FormatInt(e.chunk, 10)
		for i := int64(1); i <= e.parts; i++ {
			part, _, err := grants.URL(b.rq, object+"/"+strconv.FormatInt(i, 10))
			if err != nil {
				return err
			}
			upload.Header[fmt.Sprintf("%05d", i)] = part
		}
	}
	e.Actions = &lfsActions{Upload: upload, Verify: &lfsAction{Href: object + "/" + lfsVerify, ExpiresIn: expiresIn}}
	return nil
}

// detailOf is the text of an error the caller may read.
func detailOf(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return e.Detail
	}
	return err.Error()
}

// modelStores finds a file of a live commit of the model whose SHA-256 is sum and which the caller may read (Q-HF-75, Q-HF-65): its
// size and stored path, ok false when there is none.
func modelStores(ctx context.Context, rq *formats.Request, st Store, id string, sum [32]byte) (size int64, from string, ok bool, err error) {
	files, err := modelFiles(ctx, rq, st, id, [][32]byte{sum})
	f, ok := files[sum]
	return f.size, f.from, ok, err
}

// storedFile is a file of a live commit of a model: its size and stored path.
type storedFile struct {
	size int64
	from string
}

// modelFiles finds, for each of the sums, a file of a live commit of the model whose item is a live file and which the caller may read
// (Q-HF-75, Q-HF-65), by one lookup and one decision for all of them: its size and stored path; a sum without one is absent.
func modelFiles(ctx context.Context, rq *formats.Request, st Store, id string, sums [][32]byte) (map[[32]byte]storedFile, error) {
	out := map[[32]byte]storedFile{}
	if len(sums) == 0 {
		return out, nil
	}
	found, err := st.LocalFilesBySHA256(ctx, rq.RepoRef().ID, id, packageDir(id)+"/", sums)
	if err != nil || len(found) == 0 {
		return out, err
	}
	keys := make([][32]byte, 0, len(found))
	paths := make([]string, 0, len(found))
	for sum, f := range found {
		keys = append(keys, sum)
		paths = append(paths, FilePath(id, f.Commit, f.Path))
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	for i, sum := range keys {
		if allowed[i] {
			out[sum] = storedFile{size: found[sum].Size, from: paths[i]}
		}
	}
	return out, nil
}

// lfsObject is PUT {org}/{name}.git/info/lfs/objects/{oid}/{size}[/{n}] (R-HF-028), reached with the upload grant of the batch's token:
// the object whole (basic), or its part n.
func (f Format) lfsObject(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := lfsObjectOf(rq)
	if err != nil {
		return err
	}
	if err := authorizeModel(ctx, rq, o.id, rq.Route.Action); err != nil {
		return err
	}
	t := transfer{rq: rq, o: o}
	if p := rq.Params.Get(paramPart); p != "" {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 1 {
			return errs.E(errs.Invalid, errs.CodeInvalid, "A part's number starts at 1.")
		}
		if err := t.part(ctx, n); err != nil {
			return err
		}
		w.Header().Set("ETag", partETag(o.oid, n))
		w.WriteHeader(http.StatusOK)
		return nil
	}
	if err := t.basic(ctx); err != nil {
		return err
	}
	w.WriteHeader(http.StatusOK)
	return nil
}

// transfer is a request that carries bytes of an object.
type transfer struct {
	rq *formats.Request
	o  lfsObjectRef
}

// basic takes the object whole into its session and assembles it: an object already assembled is answered without reading the body.
func (t transfer) basic(ctx context.Context) error {
	if l := t.rq.ContentLength; l >= 0 && l != t.o.size {
		return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("The body of the object has %d bytes, its path names %d.", l, t.o.size))
	}
	return t.take(ctx, 1, 0, t.o.size, true)
}

// part takes part n into the object's session at (n − 1) · the session's part size, once the parts before it are there (Q-HF-71).
func (t transfer) part(ctx context.Context, n int64) error {
	chunk, err := t.rq.Host.Uploads().PartSize(ctx, t.rq, t.rq.RepoRef(), t.o.size)
	if err != nil {
		return err
	}
	if n > partCount(t.o.size, chunk) {
		return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("The object has %d parts of %d bytes, no part %d.", partCount(t.o.size, chunk), chunk, n))
	}
	off, length := (n-1)*chunk, min(chunk, t.o.size-(n-1)*chunk)
	if l := t.rq.ContentLength; l >= 0 && l != length {
		return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("Part %d of the object has %d bytes, the body %d.", n, length, l))
	}
	return t.take(ctx, n, off, length, false)
}

// take writes the body, the bytes [off, off+length) of the object, into the object's session once the session holds the bytes before
// it: part 1 opens the session, a later part waits for it and for its predecessors, at most partWait, then 409. Bytes the session holds
// already are not written again: a part received whole is answered without reading its body (the client's retry), and of a part the
// session received in part only the rest is written. last assembles the session with the body's last byte (basic).
func (t transfer) take(ctx context.Context, n, off, length int64, last bool) error {
	up := t.rq.Host.Uploads()
	deadline := time.Now().Add(partWait)
	for delay := partPollFirst; ; delay = min(2*delay, partPollMax) {
		s, found, err := up.Find(ctx, t.rq, t.o.id, t.o.sum)
		if err == nil && !found && n == 1 {
			s, err = up.Hold(ctx, t.rq, t.rq.RepoRef(), t.o.id, t.o.sum, t.o.size)
			found = err == nil
		}
		if err != nil {
			return err
		}
		switch {
		case found && (s.Assembled || s.Received >= off+length):
			return nil
		case found && s.Received >= off:
			err := t.write(ctx, s, off, length, last)
			if errs.KindOf(err) != errs.RangeNotSatisfiable { // another request of the object holds the session: look again
				return err
			}
		}
		if time.Now().After(deadline) {
			return errs.E(errs.Conflict, errs.CodeConflict, fmt.Sprintf("Part %d of the object waited for the parts before it; send the parts in order.", n))
		}
		if err := sleep(ctx, delay); err != nil {
			return err
		}
	}
}

// write writes what the session lacks of the body, which is the bytes [off, off+length) of the object, and with last assembles it. A
// body of another length or bytes that are not the object's (400) end the session.
func (t transfer) write(ctx context.Context, s formats.UploadSession, off, length int64, last bool) error {
	up := t.rq.Host.Uploads()
	ref := formats.SessionRef{ID: s.ID, Binding: t.o.id}
	body := &exactReader{r: bodyOf(t.rq), left: length}
	if skip := s.Received - off; skip > 0 {
		if _, err := io.CopyN(io.Discard, body, skip); err != nil {
			return t.refuse(ctx, ref, body, err)
		}
		// the session admits the bytes that follow, not the body's first ones it holds already (R-STOR-117)
		t.rq.ContentLength = length - skip
	}
	var err error
	if last {
		_, err = up.Assemble(ctx, t.rq, ref, s.Received, t.o.sum, body)
	} else {
		_, err = up.Append(ctx, t.rq, ref, s.Received, body)
	}
	if err == nil {
		if err = body.end(); errors.Is(err, io.EOF) {
			err = nil
		}
	}
	return t.refuse(ctx, ref, body, err)
}

// refuse ends the session of a body of another length than its part, or of bytes that are not the object's, with a 400; any other
// error is returned as it is.
func (t transfer) refuse(ctx context.Context, ref formats.SessionRef, body *exactReader, err error) error {
	var detail string
	switch e, _ := errs.As(err); {
	case body.wrong:
		detail = "The body has another length than the part of the object its path names; the upload is ended."
	case e != nil && e.Code == errs.CodeUploadDigestInvalid:
		detail = "The bytes are not the object " + t.o.oid + "; the upload is ended."
	default:
		return err
	}
	if aerr := t.rq.Host.Uploads().Abort(ctx, t.rq, ref); aerr != nil && errs.KindOf(aerr) != errs.NotFound {
		return aerr
	}
	return errs.E(errs.Invalid, errs.CodeInvalid, detail)
}

// exactReader reads exactly left bytes of r: fewer, or a byte more, sets wrong and fails the read.
type exactReader struct {
	r     io.Reader
	left  int64
	wrong bool
}

var errPartLength = errors.New("huggingface: the body has another length than its part")

func (e *exactReader) Read(p []byte) (int, error) {
	if e.left == 0 {
		return 0, e.end()
	}
	if int64(len(p)) > e.left {
		p = p[:e.left]
	}
	n, err := e.r.Read(p)
	e.left -= int64(n)
	if errors.Is(err, io.EOF) && e.left > 0 {
		e.wrong = true
		return n, errPartLength
	}
	return n, err
}

// end checks that the body ends after its bytes: io.EOF when it does, errPartLength (wrong) when bytes are left to read or the body
// holds more.
func (e *exactReader) end() error {
	if e.left > 0 {
		e.wrong = true
		return errPartLength
	}
	var one [1]byte
	for {
		n, err := e.r.Read(one[:])
		if n > 0 {
			e.wrong = true
			return errPartLength
		}
		if err != nil {
			return err
		}
	}
}

// sleep waits d or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-tm.C:
		return nil
	}
}

// lfsCompletion is the completion's body.
type lfsCompletion struct {
	OID   string `json:"oid"`
	Parts []struct {
		PartNumber int64  `json:"partNumber"`
		ETag       string `json:"etag"`
	} `json:"parts"`
}

// lfsComplete is POST {org}/{name}.git/info/lfs/objects/{oid}/{size} (R-HF-028), reached with the upload grant of the batch's token: the
// parts must be 1 to n with the ETags answered, and the session is assembled (finalize steps 1 and 2 of R-STOR-011); bytes that are not
// the object's end the session with a 400.
func (f Format) lfsComplete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := lfsObjectOf(rq)
	if err != nil {
		return err
	}
	if err := authorizeModel(ctx, rq, o.id, rq.Route.Action); err != nil {
		return err
	}
	var c lfsCompletion
	if err := readJSONWithin(bodyOf(rq), maxCompletionBody, &c); err != nil {
		return err
	}
	up := rq.Host.Uploads()
	s, found, err := up.Find(ctx, rq, o.id, o.sum)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("no upload of the object is in progress for this caller and model")
	}
	if err := checkParts(c, o, s.PartSize); err != nil {
		return err
	}
	if !s.Assembled {
		if s.Received < o.size {
			return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("The upload holds %d of the object's %d bytes: a part is missing.", s.Received, o.size))
		}
		t := transfer{rq: rq, o: o}
		ref := formats.SessionRef{ID: s.ID, Binding: o.id}
		empty := &exactReader{r: http.NoBody}
		if _, err := up.Assemble(ctx, rq, ref, o.size, o.sum, empty); err != nil {
			return t.refuse(ctx, ref, empty, err)
		}
	}
	return writeLFS(w, struct{}{})
}

// checkParts checks a completion against the object: its oid, and the parts 1 to n, each with the ETag its part was answered.
func checkParts(c lfsCompletion, o lfsObjectRef, chunk int64) error {
	if c.OID != o.oid {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The completion names another oid than its path.")
	}
	n := partCount(o.size, chunk)
	if int64(len(c.Parts)) != n {
		return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("The completion names %d parts, the object has %d.", len(c.Parts), n))
	}
	for i, p := range c.Parts {
		want := int64(i + 1)
		if p.PartNumber != want || strings.Trim(strings.TrimSpace(p.ETag), `"`) != strings.Trim(partETag(o.oid, want), `"`) {
			return errs.E(errs.Invalid, errs.CodeInvalid, fmt.Sprintf("Part %d of the completion is not the part the upload answered.", want))
		}
	}
	return nil
}

// lfsVerify is POST {org}/{name}.git/info/lfs/objects/{oid}/{size}/verify (R-HF-028), with the client's token: 200 when the caller's
// upload of the object is assembled or the model stores it, 404 otherwise.
func (f Format) lfsVerify(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	o, err := lfsObjectOf(rq)
	if err != nil {
		return err
	}
	if err := authorizeModel(ctx, rq, o.id, rq.Route.Action); err != nil {
		return err
	}
	var v struct {
		OID  string `json:"oid"`
		Size int64  `json:"size"`
	}
	if err := readJSONWithin(bodyOf(rq), maxRefBody, &v); err != nil {
		return err
	}
	if v.OID != o.oid || v.Size != o.size {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The verification names another object than its path.")
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	h, err := batch{rq: rq, st: st, id: o.id}.lookup(ctx, [][32]byte{o.sum})
	if err != nil {
		return err
	}
	if !h.known(o.sum, o.size) {
		return errs.NotFoundBecause("the object is neither uploaded by this caller for the package nor stored in it")
	}
	return writeLFS(w, struct{}{})
}

// readJSONWithin reads a JSON body of at most limit bytes into v: a larger one is 413, one that is no JSON of the request 400.
func readJSONWithin(r io.Reader, limit int64, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > limit {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("The body is larger than %d KiB.", limit>>10))
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The body is no JSON object of this request.")
	}
	return nil
}

// writeLFS writes an answer of an LFS route in the LFS media type.
func writeLFS(w http.ResponseWriter, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: an answer does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set("Content-Type", mediaLFS)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return nil
}
