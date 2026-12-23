package huggingface

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// memUploads is the upload sessions of a unit test (R-STOR-011 as R-HF-028 uses them): one session per binding and SHA-256, its bytes in
// memory, assembled when its SHA-256 matches. Start, Get and Finalize are not used by the format.
type memUploads struct {
	formats.UploadSessions
	mu       sync.Mutex
	part     int64
	bound    int64
	sessions map[uuid.UUID]*memUpload
	// finds and manyCalls count the calls of Find and FindMany: a batch asks FindMany once (R-HF-027).
	finds, manyCalls int
}

type memUpload struct {
	id        uuid.UUID
	binding   string
	sum       [32]byte
	size      int64
	data      []byte
	assembled bool
}

func newMemUploads(part, bound int64) *memUploads {
	return &memUploads{part: part, bound: bound, sessions: map[uuid.UUID]*memUpload{}}
}

func (m *memUploads) view(s *memUpload) formats.UploadSession {
	return formats.UploadSession{ID: s.id, Binding: s.binding, Received: int64(len(s.data)), PartSize: m.part, Assembled: s.assembled}
}

func (m *memUploads) PartSize(_ context.Context, _ *formats.Request, _ formats.RepoRef, declared int64) (int64, error) {
	if declared > m.bound {
		return 0, errs.E(errs.TooLarge, errs.CodeTooLarge, "The upload is larger than storage.uploads.max_size allows.")
	}
	return m.part, nil
}

func (m *memUploads) find(binding string, sum [32]byte) *memUpload {
	for _, s := range m.sessions {
		if s.binding == binding && s.sum == sum {
			return s
		}
	}
	return nil
}

func (m *memUploads) Hold(ctx context.Context, rq *formats.Request, target formats.RepoRef, binding string, sum [32]byte, declared int64) (formats.UploadSession, error) {
	if _, err := m.PartSize(ctx, rq, target, declared); err != nil {
		return formats.UploadSession{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.find(binding, sum)
	if s == nil {
		s = &memUpload{id: uuid.New(), binding: binding, sum: sum, size: declared}
		m.sessions[s.id] = s
	}
	return m.view(s), nil
}

func (m *memUploads) Find(_ context.Context, _ *formats.Request, binding string, sum [32]byte) (formats.UploadSession, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.finds++
	if s := m.find(binding, sum); s != nil {
		return m.view(s), true, nil
	}
	return formats.UploadSession{}, false, nil
}

// FindMany is Find for each sum.
func (m *memUploads) FindMany(_ context.Context, _ *formats.Request, binding string, sums [][32]byte) (map[[32]byte]formats.UploadSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.manyCalls++
	out := map[[32]byte]formats.UploadSession{}
	for _, sum := range sums {
		if s := m.find(binding, sum); s != nil {
			out[sum] = m.view(s)
		}
	}
	return out, nil
}

// write appends the body at offset to an open session: another offset is 416, more than the declared size 413.
func (m *memUploads) write(ref formats.SessionRef, offset int64, body io.Reader) (*memUpload, error) {
	b, err := io.ReadAll(body)
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[ref.ID]
	switch {
	case s == nil || s.binding != ref.Binding || s.assembled:
		return nil, errs.E(errs.NotFound, errs.CodeUploadUnknown, "The upload does not exist.")
	case offset != int64(len(s.data)):
		return nil, errs.E(errs.RangeNotSatisfiable, errs.CodeUploadInvalid, "The chunk does not start at the received count.")
	case err != nil:
		return nil, err
	case int64(len(s.data)+len(b)) > s.size:
		return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "The upload is larger than it declared.")
	}
	s.data = append(s.data, b...)
	return s, nil
}

func (m *memUploads) Append(_ context.Context, _ *formats.Request, ref formats.SessionRef, offset int64, body io.Reader) (int64, error) {
	s, err := m.write(ref, offset, body)
	if err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return int64(len(s.data)), nil
}

func (m *memUploads) Assemble(_ context.Context, _ *formats.Request, ref formats.SessionRef, offset int64, sum [32]byte, last io.Reader) (formats.UploadSession, error) {
	s, err := m.write(ref, offset, last)
	if err != nil {
		return formats.UploadSession{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if sha256.Sum256(s.data) != sum || sum != s.sum {
		return formats.UploadSession{}, errs.E(errs.Invalid, errs.CodeUploadDigestInvalid, "The digest of the content differs.")
	}
	s.assembled = true
	return m.view(s), nil
}

// Held spools the assembled session's bytes and ends the session, as the commit that takes it would.
func (m *memUploads) Held(ctx context.Context, rq *formats.Request, ref formats.SessionRef) (formats.Spooled, error) {
	m.mu.Lock()
	s := m.sessions[ref.ID]
	if s == nil || !s.assembled {
		m.mu.Unlock()
		return nil, errs.E(errs.NotFound, errs.CodeUploadUnknown, "The upload does not exist.")
	}
	delete(m.sessions, ref.ID)
	m.mu.Unlock()
	return rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(s.data), formats.IngestOptions{Length: int64(len(s.data))})
}

func (m *memUploads) Abort(_ context.Context, _ *formats.Request, ref formats.SessionRef) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, ref.ID)
	return nil
}

func (m *memUploads) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// grantQuery is the query the unit tests' upload grants append to a URL.
const grantQuery = "?qdr_sig=test"

// testUploadGrants puts grantQuery on every URL, alive until exp.
type testUploadGrants struct{ exp time.Time }

func (g testUploadGrants) URL(_ *formats.Request, raw string) (string, time.Time, error) {
	return raw + grantQuery, g.exp, nil
}

// lfsHost is the local fixture with upload sessions of 1 KiB parts and a bound of 64 KiB, and upload grants alive for an hour.
func lfsHost(t *testing.T) (*formattest.Host, *memUploads) {
	t.Helper()
	up := newMemUploads(1024, 64<<10)
	h := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Uploads: up, UploadGrants: testUploadGrants{exp: time.Now().Add(time.Hour)}, Resolver: proceedResolver{},
	})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	return h, up
}

// relative is the path below the repository of a URL an answer named, without its grant.
func relative(t *testing.T, href string) string {
	t.Helper()
	i := strings.Index(href, testModel+gitSuffix+"/")
	if i < 0 {
		t.Fatalf("the URL %q is no URL of the model's LFS objects", href)
	}
	return strings.TrimSuffix(href[i:], grantQuery)
}

// lfsObjectOfBytes is the oid and the path of an object of the bytes.
func lfsObjectOfBytes(b []byte) (oid, path string) {
	sum := sha256.Sum256(b)
	oid = hex.EncodeToString(sum[:])
	return oid, testModel + gitSuffix + "/" + lfsObjects + "/" + oid + "/" + strconv.Itoa(len(b))
}

type batchAnswer struct {
	Transfer string     `json:"transfer"`
	HashAlgo string     `json:"hash_algo"`
	Objects  []lfsEntry `json:"objects"`
}

// TestR_HF_027_TheBatchAnswersEachObject: each row of R-HF-027's table, in the order of the objects: a file the model stores and an
// upload the caller holds need no action, an object of at most one part gets its URL and verify, a larger one chunk_size and one URL per
// part with the completion's URL, one above the session's bound a 413 entry, a malformed oid or a negative size a 422 entry; transfer is
// multipart when an entry is; both spellings of hash_algo are taken, another algorithm or operation is 422, a body over its bounds 400
// and an unknown model 404. A batch asks the sessions and the stored files once each, whatever its number of objects. Unit tier,
// milliseconds; JSON of a few KiB, no object bytes but one held upload of 5 bytes.
func TestR_HF_027_TheBatchAnswersEachObject(t *testing.T) {
	h, up := lfsHost(t)
	batchPath := testModel + gitSuffix + "/" + lfsObjects + "/" + lfsBatch
	held := []byte("held!")
	heldOID, heldPath := lfsObjectOfBytes(held)
	if resp := send(t, h, http.MethodPut, heldPath, string(held)); resp.Code != http.StatusOK {
		t.Fatalf("the held upload: %d %s", resp.Code, resp.Body.String())
	}
	small, large := strings.Repeat("a", 64), strings.Repeat("b", 64)
	body := `{"operation":"upload","transfers":["basic","multipart"],"hash_algo":"%s","objects":[
		{"oid":"` + lfsSHA256Kept + `","size":26},
		{"oid":"` + heldOID + `","size":5},
		{"oid":"` + small + `","size":1024},
		{"oid":"` + large + `","size":2500},
		{"oid":"` + small + `","size":70000},
		{"oid":"NOTHEX","size":3},
		{"oid":"` + small + `","size":-1}]}`
	st := h.FormatData(ID).(*memStore)
	finds, stored := up.finds, st.bySHA256
	for _, algo := range []string{hashSHA256, hashSHA256JS} {
		resp := send(t, h, http.MethodPost, batchPath, strings.Replace(body, "%s", algo, 1))
		var got batchAnswer
		if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil || len(got.Objects) != 7 {
			t.Fatalf("%s: %d %s", algo, resp.Code, resp.Body.String())
		}
		if ct := resp.Header().Get("Content-Type"); ct != mediaLFS || got.Transfer != "multipart" || got.HashAlgo != hashSHA256 {
			t.Errorf("%s: %s, transfer %q, hash_algo %q", algo, ct, got.Transfer, got.HashAlgo)
		}
		o := got.Objects
		for i, e := range o[:2] {
			if e.Actions != nil || e.Error != nil {
				t.Errorf("%s: object %d, stored or held, has %+v", algo, i, e)
			}
		}
		if a := o[2].Actions; a == nil || a.Upload == nil || a.Upload.Header != nil || relative(t, a.Upload.Href) != testModel+".git/info/lfs/objects/"+small+"/1024" ||
			!strings.HasSuffix(a.Upload.Href, grantQuery) || a.Upload.ExpiresIn < 3500 || a.Verify == nil || !strings.HasSuffix(a.Verify.Href, "/"+small+"/1024/verify") {
			t.Errorf("%s: the basic object: %+v", algo, o[2])
		}
		a := o[3].Actions
		if a == nil || a.Upload == nil || a.Upload.Header["chunk_size"] != "1024" || len(a.Upload.Header) != 4 ||
			relative(t, a.Upload.Header["00003"]) != testModel+".git/info/lfs/objects/"+large+"/2500/3" || relative(t, a.Upload.Href) != testModel+".git/info/lfs/objects/"+large+"/2500" {
			t.Fatalf("%s: the multipart object: %+v", algo, o[3])
		}
		for i, want := range []int{http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity, http.StatusUnprocessableEntity} {
			if e := o[4+i]; e.Error == nil || e.Error.Code != want || e.Actions != nil || e.Error.Message == "" {
				t.Errorf("%s: object %d: %+v, want error %d", algo, 4+i, e, want)
			}
		}
	}
	if up.count() != 1 {
		t.Errorf("the batch opened sessions: %d, want only the held one", up.count())
	}
	if up.finds != finds || up.manyCalls != 2 || st.bySHA256 != stored+2 {
		t.Errorf("two batches of 7 objects asked Find %d times, FindMany %d, the stored files %d: want 0, 2, 2",
			up.finds-finds, up.manyCalls, st.bySHA256-stored)
	}
	many := `{"operation":"upload","hash_algo":"sha256","objects":[` + strings.Repeat(`{"oid":"`+small+`","size":1},`, 1000) + `{"oid":"` + small + `","size":1}]}`
	for name, c := range map[string]struct {
		path, body string
		want       int
	}{
		"a download":           {batchPath, `{"operation":"download","hash_algo":"sha256","objects":[]}`, http.StatusUnprocessableEntity},
		"another algorithm":    {batchPath, `{"operation":"upload","hash_algo":"md5","objects":[]}`, http.StatusUnprocessableEntity},
		"no JSON":              {batchPath, `[`, http.StatusBadRequest},
		"1,001 objects":        {batchPath, many, http.StatusBadRequest},
		"a body over 1 MiB":    {batchPath, `{"objects":[` + strings.Repeat(" ", maxBatchBody) + `]}`, http.StatusBadRequest},
		"an unknown model":     {"acme/nope.git/info/lfs/objects/batch", `{"operation":"upload","hash_algo":"sha256","objects":[]}`, http.StatusNotFound},
		"a pull request":       {batchPath + "?create_pr=1", `{"operation":"upload","hash_algo":"sha256","objects":[]}`, http.StatusBadRequest},
		"no objects, answered": {batchPath, `{"operation":"upload","hash_algo":"sha256","objects":[]}`, http.StatusOK},
	} {
		if resp := send(t, h, http.MethodPost, c.path, c.body); resp.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, resp.Code, resp.Body.String(), c.want)
		}
	}
}

// countedGrants signs every URL as "u" and counts them; the call after refuseAfter of them fails, when it is set.
type countedGrants struct{ signed, refuseAfter int }

func (g *countedGrants) URL(*formats.Request, string) (string, time.Time, error) {
	if g.refuseAfter > 0 && g.signed == g.refuseAfter {
		return "", time.Time{}, errs.E(errs.Internal, errs.CodeInternal, "The key ring is gone.")
	}
	g.signed++
	return "u", time.Time{}, nil
}

// batchWriter keeps an answer and, over its writes, the most URLs signed since the write before and whether each was charged.
type batchWriter struct {
	*httptest.ResponseRecorder
	grants    *countedGrants
	work      *formattest.WorkLedger
	seen      int
	most      int
	uncharged bool
	// gone makes every write after an object's first URLs were signed fail, as a client's that closed its connection does.
	gone bool
}

func (w *batchWriter) Write(p []byte) (int, error) {
	w.most, w.seen = max(w.most, w.grants.signed-w.seen), w.grants.signed
	w.uncharged = w.uncharged || w.work.Held <= 0
	if w.gone {
		return 0, errors.New("the connection is closed")
	}
	return w.ResponseRecorder.Write(p)
}

// TestR_HF_027_ABatchIsBoundedInItsPartsAndWrittenByObject: a batch gets the addresses of 100,000 parts and no more, an object past
// them its own 413 that names both ways out while a smaller one after it still fits; an object named twice with one size has actions
// once, a refused one is refused again; the answer is written object by object, never more than one object's URLs signed ahead of a
// write, under a charge of the replica's work memory that is given back; without room for it the batch is 503 and signs nothing; a
// signer that fails before the first byte is 500, after it the connection is cut, and nothing is signed for a client that is gone. Unit tier, about 0.1 s; sizes are declared, no object
// byte is sent, an answer of about 2 MiB.
func TestR_HF_027_ABatchIsBoundedInItsPartsAndWrittenByObject(t *testing.T) {
	const part, most = int64(5 << 20), 10_000 // the smallest part size, the most parts of a session
	oid := func(i int) string { return fmt.Sprintf("%064x", i+1) }
	object := func(i int, parts int64) string { return fmt.Sprintf(`{"oid":"%s","size":%d}`, oid(i), parts*part) }
	serve := func(w *batchWriter, objects ...string) (cut bool) {
		t.Helper()
		h := formattest.NewHost(Format{}, formattest.HostOptions{
			Class: formats.Local, Data: &memStore{}, Uploads: newMemUploads(part, most*part), UploadGrants: w.grants, Resolver: proceedResolver{},
		})
		if err := seedLocal(testModel, keptCommit)(h); err != nil {
			t.Fatal(err)
		}
		body := `{"operation":"upload","hash_algo":"sha256","objects":[` + strings.Join(objects, ",") + `]}`
		rq, err := h.NewRequest(w.work.In(t.Context()), http.MethodPost, testModel+gitSuffix+"/"+lfsObjects+"/"+lfsBatch, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if r := recover(); r != nil {
				if err, ok := r.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
					panic(r)
				}
				cut = true
			}
		}()
		formats.ServeRoute(Format{}, w, rq, false)
		return false
	}
	writer := func(g *countedGrants, l *formattest.WorkLedger) *batchWriter {
		return &batchWriter{ResponseRecorder: httptest.NewRecorder(), grants: g, work: l}
	}

	var ask []string
	for i := range 9 {
		ask = append(ask, object(i, most))
	}
	ask = append(ask,
		object(9, most-1), // 99,999 parts
		object(10, most),  // past the sum
		object(0, most),   // named before
		object(10, most),  // refused before
		object(11, 1),     // the 100,000th part
		object(12, 1),     // past the sum
		object(11, 1),     // named before
	)
	g, l := &countedGrants{}, &formattest.WorkLedger{}
	w := writer(g, l)
	cut := serve(w, ask...)
	var got batchAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &got); cut || w.Code != http.StatusOK || err != nil || len(got.Objects) != len(ask) || got.Transfer != "multipart" {
		t.Fatalf("the batch: %d, cut %v, %v, %d objects, transfer %q", w.Code, cut, err, len(got.Objects), got.Transfer)
	}
	for i, e := range got.Objects {
		want := map[int]string{10: "error", 11: "none", 12: "error", 14: "error", 15: "none"}[i]
		switch {
		case want == "error":
			if e.Actions != nil || e.Error == nil || e.Error.Code != http.StatusRequestEntityTooLarge ||
				!strings.Contains(e.Error.Message, "fewer files in one commit") || !strings.Contains(e.Error.Message, "storage.uploads.part_size") {
				t.Errorf("object %d, past the batch's parts: %+v", i, e.Error)
			}
		case want == "none":
			if e.Actions != nil || e.Error != nil {
				t.Errorf("object %d, named before, has actions or an error: %+v", i, e.Error)
			}
		case e.Error != nil || e.Actions == nil || e.Actions.Upload == nil:
			t.Errorf("object %d within the batch's parts: %+v", i, e.Error)
		}
	}
	if want := 9*most + most - 1 + 11; g.signed != want { // each part of a multipart object, and each object's own URL
		t.Errorf("the batch signed %d URLs, want %d", g.signed, want)
	}
	if w.most > most+1 {
		t.Errorf("%d URLs were signed ahead of a write, want one object's at most, %d", w.most, most+1)
	}
	if w.uncharged || l.Charged <= 0 || l.Held != 0 {
		t.Errorf("work memory: charged %d, %d not given back, a write without a charge: %v", l.Charged, l.Held, w.uncharged)
	}

	w = writer(&countedGrants{}, &formattest.WorkLedger{Refuse: true})
	if serve(w, object(0, 2)); w.Code != http.StatusServiceUnavailable || w.grants.signed != 0 {
		t.Errorf("without room for the work: %d, %d URLs signed, want 503 and none", w.Code, w.grants.signed)
	}
	w = writer(&countedGrants{refuseAfter: 1}, &formattest.WorkLedger{})
	if cut := serve(w, object(0, 2)); cut || w.Code != http.StatusInternalServerError {
		t.Errorf("a signer that fails before the first byte: %d, cut %v, want 500", w.Code, cut)
	}
	w = writer(&countedGrants{refuseAfter: 4}, &formattest.WorkLedger{})
	if cut := serve(w, object(0, 2), object(1, 2)); !cut || json.Valid(w.Body.Bytes()) || w.work.Held != 0 {
		t.Errorf("a signer that fails after the first object: cut %v, body %s, want a cut answer that does not parse", cut, w.Body.String())
	}
	w = writer(&countedGrants{}, &formattest.WorkLedger{})
	w.gone = true
	if cut := serve(w, object(0, 2), object(1, 2)); !cut || w.grants.signed != 3 || w.work.Held != 0 {
		t.Errorf("a client that is gone: cut %v, %d URLs signed, want the first object's 3 alone", cut, w.grants.signed)
	}
}

// TestR_HF_028_ObjectsTravelIntoUploadSessions: a basic object is staged whole, verified and named by a commit, which takes it from the
// session; an object of three parts takes them in order, a part that arrives early waits for its predecessor and then is written, the
// retry of a received part answers its ETag without reading its body, a completion that lacks a part or names another ETag is 400, and
// the completion assembles it; bytes that are not the object, a body of another length and a part that waits too long are refused, the
// first two ending the session; verify is 404 for an object neither uploaded nor stored; the retry of a part the session received in part
// writes only its rest. Unit tier, about 0.2 s (the early part's
// waits); objects of a few bytes to 2,500 bytes.
func TestR_HF_028_ObjectsTravelIntoUploadSessions(t *testing.T) {
	h, up := lfsHost(t)
	api := "api/models/" + testModel

	basic := []byte("a basic LFS object")
	basicOID, basicPath := lfsObjectOfBytes(basic)
	verify := func(oid, path string, size int) int {
		return send(t, h, http.MethodPost, path+"/verify", `{"oid":"`+oid+`","size":`+strconv.Itoa(size)+`}`).Code
	}
	if code := verify(basicOID, basicPath, len(basic)); code != http.StatusNotFound {
		t.Errorf("verify before the upload: %d, want 404", code)
	}
	if resp := send(t, h, http.MethodPut, basicPath, string(basic)); resp.Code != http.StatusOK {
		t.Fatalf("the basic object: %d %s", resp.Code, resp.Body.String())
	}
	unread := func(n int) func(r *http.Request) {
		return func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(failingReader{}), int64(n) }
	}
	if resp, err := h.Serve(context.Background(), http.MethodPut, basicPath, nil, false, unread(len(basic))); err != nil || resp.Code != http.StatusOK {
		t.Errorf("the basic object's retry: %v %d %s", err, resp.Code, resp.Body.String())
	}
	if code := verify(basicOID, basicPath, len(basic)); code != http.StatusOK {
		t.Errorf("verify after the upload: %d, want 200", code)
	}

	large := bytes.Repeat([]byte("0123456789"), 250)
	largeOID, largePath := lfsObjectOfBytes(large)
	part := func(n int) string { return string(large[(n-1)*1024 : min(n*1024, len(large))]) }
	partWait = 2 * time.Second
	t.Cleanup(func() { partWait = 5 * time.Minute })
	if resp := send(t, h, http.MethodPut, largePath+"/1", part(1)); resp.Code != http.StatusOK || resp.Header().Get("ETag") != partETag(largeOID, 1) {
		t.Fatalf("part 1: %d %v %s", resp.Code, resp.Header(), resp.Body.String())
	}
	// part 3 arrives before part 2: it waits until part 2 is in the session, written here beside the host.
	early := make(chan *formattest.Response, 1)
	go func() { early <- send(t, h, http.MethodPut, largePath+"/3", part(3)) }()
	time.Sleep(100 * time.Millisecond)
	s, _, _ := up.Find(context.Background(), nil, testModel, sha256.Sum256(large))
	if _, err := up.Append(context.Background(), nil, formats.SessionRef{ID: s.ID, Binding: testModel}, 1024, strings.NewReader(part(2))); err != nil {
		t.Fatal(err)
	}
	if resp := <-early; resp.Code != http.StatusOK || resp.Header().Get("ETag") != partETag(largeOID, 3) {
		t.Fatalf("the early part 3: %d %s", resp.Code, resp.Body.String())
	}
	if resp, err := h.Serve(context.Background(), http.MethodPut, largePath+"/2", nil, false, unread(1024)); err != nil || resp.Code != http.StatusOK || resp.Header().Get("ETag") != partETag(largeOID, 2) {
		t.Fatalf("the retry of part 2: %v %d %s", err, resp.Code, resp.Body.String())
	}
	completion := func(parts ...string) string {
		var b strings.Builder
		b.WriteString(`{"oid":"` + largeOID + `","parts":[`)
		for i, e := range parts {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"partNumber":` + strconv.Itoa(i+1) + `,"etag":` + strconv.Quote(e) + `}`)
		}
		return b.String() + "]}"
	}
	e1, e2, e3 := partETag(largeOID, 1), partETag(largeOID, 2), partETag(largeOID, 3)
	for name, body := range map[string]string{
		"a missing part":   completion(e1, e2),
		"another ETag":     completion(e1, e3, e3),
		"another oid":      strings.Replace(completion(e1, e2, e3), largeOID, basicOID, 1),
		"no JSON":          "{",
		"a missing number": `{"oid":"` + largeOID + `","parts":[{"etag":"x"},{"etag":"y"},{"etag":"z"}]}`,
	} {
		if resp := send(t, h, http.MethodPost, largePath, body); resp.Code != http.StatusBadRequest {
			t.Errorf("a completion with %s: %d %s, want 400", name, resp.Code, resp.Body.String())
		}
	}
	if resp := send(t, h, http.MethodPost, largePath, completion(e1, e2, strings.Trim(e3, `"`))); resp.Code != http.StatusOK || resp.Header().Get("Content-Type") != mediaLFS {
		t.Fatalf("the completion: %d %s", resp.Code, resp.Body.String())
	}
	if code := verify(largeOID, largePath, len(large)); code != http.StatusOK {
		t.Errorf("verify of the parts: %d, want 200", code)
	}

	lfsLine := func(path, oid string, size int) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + oid + `","size":` + strconv.Itoa(size) + `}}`
	}
	resp := send(t, h, http.MethodPost, api+"/commit/main", ndjson(headerLine(""), lfsLine("basic.bin", basicOID, len(basic)), lfsLine("large.bin", largeOID, len(large))))
	if resp.Code != http.StatusOK {
		t.Fatalf("the commit of both objects: %d %s", resp.Code, resp.Body.String())
	}
	for path, want := range map[string][]byte{"basic.bin": basic, "large.bin": large} {
		if r := get(t, h, http.MethodGet, testModel+"/resolve/main/"+path); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), want) {
			t.Errorf("%s read back: %d, %d bytes", path, r.Code, r.Body.Len())
		}
	}
	if up.count() != 0 {
		t.Errorf("the commit left %d sessions", up.count())
	}
	if code := verify(basicOID, basicPath, len(basic)); code != http.StatusOK {
		t.Errorf("verify of a stored object: %d, want 200", code)
	}

	_, otherPath := lfsObjectOfBytes([]byte("other"))
	for name, c := range map[string]struct {
		path, body string
		want       int
	}{
		"bytes that are not the object": {otherPath, "OTHER", http.StatusBadRequest},
		"a body of another length":      {otherPath, "other!", http.StatusBadRequest},
		"a part past the last":          {largePath + "/4", "x", http.StatusBadRequest},
		"a part 0":                      {largePath + "/0", "x", http.StatusBadRequest},
	} {
		if resp := send(t, h, http.MethodPut, c.path, c.body); resp.Code != c.want {
			t.Errorf("%s: %d %s, want %d", name, resp.Code, resp.Body.String(), c.want)
		}
	}
	if up.count() != 0 {
		t.Errorf("a refused object left %d sessions", up.count())
	}
	partWait = 150 * time.Millisecond
	if resp := send(t, h, http.MethodPut, largePath+"/2", part(2)); resp.Code != http.StatusConflict {
		t.Errorf("a part without its predecessor: %d %s, want 409", resp.Code, resp.Body.String())
	}

	// A part the session received in part, its request cut: the retry writes only the rest.
	cut := bytes.Repeat([]byte("c"), 1500)
	cutSum := sha256.Sum256(cut)
	_, cutPath := lfsObjectOfBytes(cut)
	s, err := up.Hold(context.Background(), nil, h.Ref(), testModel, cutSum, int64(len(cut)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := up.Append(context.Background(), nil, formats.SessionRef{ID: s.ID, Binding: testModel}, 0, bytes.NewReader(cut[:500])); err != nil {
		t.Fatal(err)
	}
	if resp := send(t, h, http.MethodPut, cutPath+"/1", string(cut[:1024])); resp.Code != http.StatusOK {
		t.Fatalf("the retry of a part received in part: %d %s", resp.Code, resp.Body.String())
	}
	if got, _, _ := up.Find(context.Background(), nil, testModel, cutSum); got.Received != 1024 {
		t.Errorf("after the retry the session holds %d bytes, want 1024", got.Received)
	}
}

// failingReader fails every read: a body the handler must not read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("the body was read") }

// TestR_HF_028_ExactReaderHoldsABodyToItsPart: the reader of a part's body yields its bytes and refuses a body shorter or longer than the
// part. Unit tier, microseconds; bodies of a few bytes.
func TestR_HF_028_ExactReaderHoldsABodyToItsPart(t *testing.T) {
	for _, c := range []struct {
		body  string
		left  int64
		wrong bool
	}{{"abc", 3, false}, {"ab", 3, true}, {"abcd", 3, true}, {"", 0, false}} {
		r := &exactReader{r: strings.NewReader(c.body), left: c.left}
		got, err := io.ReadAll(r)
		if r.wrong != c.wrong || (err != nil) != c.wrong || (!c.wrong && string(got) != c.body) {
			t.Errorf("%q of %d: %q, %v, wrong %v", c.body, c.left, got, err, r.wrong)
		}
	}
}
