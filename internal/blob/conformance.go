package blob

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // Content-MD5, a payload checksum of the probes
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
)

// This file is the object-store check of R-STOR-035, per connection. The startup check is what
// a replica runs on each connection before its first readiness (startcheck.go adds the marker and the capabilities); the
// conformance check is the operator's evidence that a store meets the assumptions A1 and A2 (and the
// behaviour Quader relies on besides): `quader admin storage check`, and the
// integration tier against every store of the CI matrix (R-STOR-030). It
// changes nothing outside <prefix>/_probe/ and the marker.

// ConformanceOptions configure a check run.
type ConformanceOptions struct {
	// Prefix is the connection's prefix.
	Prefix string
	// Replica names the probe objects: the replica ID, or any unique string.
	Replica string
	// HTTP fetches presigned URLs. It must come from internal/outbound.
	HTTP *http.Client
	// PayloadChecksum is the connection's payload_checksum, which the probes' writes carry: sha256, md5, or none (empty).
	PayloadChecksum string
	// Peers are the other connections of the configuration, for the server-side copy between two buckets of one endpoint
	// (R-STOR-035 capability); empty skips that check.
	Peers []ConformancePeer
}

// ConformancePeer is another connection whose bucket a server-side copy reads from.
type ConformancePeer struct {
	ID     string
	Prefix string
	Store  object.Store
}

// ConformanceEnv is what a check works with.
type ConformanceEnv struct {
	Store object.Store
	Opts  ConformanceOptions
	// created are the probe keys to delete when the check ends.
	mu      sync.Mutex
	created []string
	uploads []object.MultipartUpload
}

// Key returns a new probe key; the check's cleanup deletes it.
func (e *ConformanceEnv) Key(name string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	k := probePrefix(e.Opts.Prefix) + e.Opts.Replica + "." + name + "." + hex.EncodeToString(b[:])
	e.mu.Lock()
	e.created = append(e.created, k)
	e.mu.Unlock()
	return k
}

func probePrefix(prefix string) string {
	if prefix == "" {
		return "_probe/"
	}
	return prefix + "/_probe/"
}

func (e *ConformanceEnv) cleanup(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	e.mu.Lock()
	keys, ups := e.created, e.uploads
	e.mu.Unlock()
	for _, u := range ups {
		_ = e.Store.AbortMultipart(ctx, u.Key, u.UploadID)
	}
	for _, k := range keys {
		_ = e.Store.Delete(ctx, k)
	}
}

// ConformanceCheck is one named check.
type ConformanceCheck struct {
	// Name says what is checked.
	Name string
	// Assumption is the row of R-STOR-035's table the check backs, or "" for a
	// behaviour quader relies on besides.
	Assumption string
	// Optional marks a feature a store may lack, with a setting that works
	// around it (DeleteObjects: the connection's batch_delete: false) or a capability whose absence has a stated consequence.
	Optional bool
	// Capability marks a check whose result the start check records as a capability of the connection rather than refuses
	// (R-STOR-035, Q-STOR-248): its failure is a finding, never a reason to stop.
	Capability bool
	Run        func(ctx context.Context, e *ConformanceEnv) error
}

// CheckResult is the outcome of one check.
type CheckResult struct {
	Name       string `json:"name"`
	Assumption string `json:"assumption,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
	Capability bool   `json:"capability,omitempty"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	// Note is what a check that passed found besides: "strong" or "eventual (tolerated, A1)" for the visibility of an overwrite
	// and a delete, "skipped" with its reason.
	Note     string        `json:"note,omitempty"`
	Duration time.Duration `json:"-"`
}

// noted is a check's finding that is no failure.
type noted struct{ note string }

func (n *noted) Error() string { return n.note }

// note ends a check that passed with a finding.
func note(s string) error { return &noted{note: s} }

func payload(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func putBytes(ctx context.Context, s object.Store, key string, data []byte) error {
	return s.Put(ctx, key, bytes.NewReader(data), int64(len(data)), object.Checksum{}, nil)
}

// probeChecksum is the payload checksum of data in the algorithm of a connection's payload_checksum.
func probeChecksum(algorithm string, data []byte) object.Checksum {
	switch algorithm {
	case "sha256":
		h := sha256.Sum256(data)
		return object.Checksum{Algorithm: "sha256", Value: h[:]}
	case "md5":
		h := md5.Sum(data) //nolint:gosec // Content-MD5, the payload checksum of a store without additional checksums
		return object.Checksum{Algorithm: "md5", Value: h[:]}
	}
	return object.Checksum{}
}

func readAll(ctx context.Context, s object.Store, key string, rng *object.ByteRange) ([]byte, error) {
	body, _, err := s.Get(ctx, key, rng)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(body)
}

func wantMissing(ctx context.Context, s object.Store, key string) error {
	if _, err := s.Head(ctx, key); !errors.Is(err, object.ErrNotFound) {
		return wrongAnswer("Head of a missing key", err)
	}
	body, _, err := s.Get(ctx, key, nil)
	if err == nil {
		_ = body.Close()
	}
	if !errors.Is(err, object.ErrNotFound) {
		return wrongAnswer("Get of a missing key", err)
	}
	return nil
}

// notMissing is a read that found an object where none should be: the call succeeded.
type notMissing struct{ what string }

func (e *notMissing) Error() string { return e.what + " succeeded, want ErrNotFound" }

// wrongAnswer reports a call that should have failed with ErrNotFound.
func wrongAnswer(what string, err error) error {
	if err == nil {
		return &notMissing{what: what}
	}
	return fmt.Errorf("%s returned %w, want ErrNotFound", what, err)
}

func listHas(ctx context.Context, s object.Store, prefix, key string) (bool, error) {
	token := ""
	for {
		page, err := s.List(ctx, prefix, object.ListOptions{Token: token})
		if err != nil {
			return false, err
		}
		for _, o := range page.Objects {
			if o.Key == key {
				return true, nil
			}
		}
		if page.Next == "" {
			return false, nil
		}
		token = page.Next
	}
}

// ConformanceChecks returns the checks in the order they run.
func ConformanceChecks() []ConformanceCheck {
	return []ConformanceCheck{
		{Name: "write, read back, compare and delete a probe object", Assumption: "A1", Run: checkProbe},
		{Name: "a listing after a key starts behind it", Assumption: "A1", Run: checkStartAfter},
		{Name: "list the blob prefix", Assumption: "A1", Run: checkListKeyPrefix},
		{Name: "a missing key reads as not found", Assumption: "A1", Run: checkMissing},
		{Name: "an overwrite is visible to the next read (strong or eventual)", Assumption: "A1", Run: checkOverwrite},
		{Name: "a new object is listed by the next list", Assumption: "A1", Run: checkListAfterWrite},
		{Name: "a deleted object is gone for the next read and list (strong or eventual)", Assumption: "A1", Run: checkReadAfterDelete},
		{Name: "deleting a missing key succeeds", Assumption: "A1", Run: checkDeleteMissing},
		{Name: "concurrent writes of identical bytes leave those bytes", Assumption: "A6", Run: checkConcurrentSameBytes},
		{Name: "a ranged read returns exactly the range", Run: checkRange},
		{Name: "a server-side copy yields the bytes of its source and a missing source is not found", Run: checkCopy},
		{Name: "a multipart object is invisible until completion and complete after", Assumption: "A2", Run: checkMultipart},
		{Name: "a multipart completion assembles the part it names and refuses an ETag it never issued", Assumption: "A2", Run: checkPartIdentity},
		{Name: "an aborted multipart upload leaves no object and no upload", Assumption: "A2", Run: checkAbort},
		{Name: "DeleteObjects removes several keys with one request", Optional: true, Run: checkDeleteMany},
		{Name: "a presigned URL serves the object with the three overridden headers", Optional: true, Run: checkPresign},
		{Name: "a write with a wrong payload checksum is refused", Optional: true, Capability: true, Run: checkChecksumEnforced},
		{Name: "an object's metadata survives its write", Optional: true, Capability: true, Run: checkMetadata},
		{Name: "a copy onto itself replaces the metadata and keeps the object's bytes", Optional: true, Capability: true, Run: checkCopyReplacesMetadata},
		{Name: "a server-side copy from each other connection on this endpoint", Optional: true, Capability: true, Run: checkPeerCopies},
		{Name: "an object of the stored format keeps its record through a write, a whole and a ranged read and a copy that replaces it", Run: checkSealedObject},
	}
}

// RunConformance runs every check and returns one result each. A failed check
// does not stop the others.
func RunConformance(ctx context.Context, store object.Store, opts ConformanceOptions) []CheckResult {
	var out []CheckResult
	for _, c := range ConformanceChecks() {
		out = append(out, RunCheck(ctx, store, opts, c))
	}
	return out
}

// RunCheck runs one check and removes what it created.
func RunCheck(ctx context.Context, store object.Store, opts ConformanceOptions, c ConformanceCheck) CheckResult {
	e := &ConformanceEnv{Store: store, Opts: opts}
	defer e.cleanup(ctx)
	start := time.Now()
	err := c.Run(ctx, e)
	var n *noted
	if errors.As(err, &n) {
		err = nil
	}
	r := CheckResult{Name: c.Name, Assumption: c.Assumption, Optional: c.Optional, Capability: c.Capability, OK: err == nil, Duration: time.Since(start)}
	if n != nil {
		r.Note = n.note
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

func checkProbe(ctx context.Context, e *ConformanceEnv) error {
	return probe(ctx, e.Store, e.Opts.Prefix, e.Opts.Replica, e.Opts.PayloadChecksum)
}

// probe is the startup check: write, read back, compare, delete the probe
// object (R-STOR-035). The key is <prefix>/_probe/<replica>. The write carries the connection's payload checksum, so a store
// that refuses it fails here (checksumRefusal).
func probe(ctx context.Context, s object.Store, prefix, replica, algorithm string) error {
	key := probePrefix(prefix) + replica
	data := payload(1024)
	if err := s.Put(ctx, key, bytes.NewReader(data), int64(len(data)), probeChecksum(algorithm, data), nil); err != nil {
		return fmt.Errorf("write %s: %w", key, err)
	}
	got, err := readAll(ctx, s, key, nil)
	if err != nil {
		return fmt.Errorf("read back %s: %w", key, err)
	}
	if !bytes.Equal(got, data) {
		return fmt.Errorf("read back %s: the bytes differ from the bytes written (assumption A1 or A2 does not hold)", key)
	}
	if err := s.Delete(ctx, key); err != nil {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

// checkStartAfter is what the sweep of the staging area pages on: a listing with StartAfter returns the keys behind it and not the ones before.
func checkStartAfter(ctx context.Context, e *ConformanceEnv) error {
	base := e.Key("startafter")
	for _, s := range []string{"-a", "-b", "-c"} {
		e.mu.Lock()
		e.created = append(e.created, base+s)
		e.mu.Unlock()
		if err := putBytes(ctx, e.Store, base+s, payload(10)); err != nil {
			return err
		}
	}
	page, err := e.Store.List(ctx, base, object.ListOptions{StartAfter: base + "-a"})
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	var got []string
	for _, o := range page.Objects {
		got = append(got, o.Key)
	}
	if len(got) != 2 || got[0] != base+"-b" || got[1] != base+"-c" {
		return fmt.Errorf("a listing after %s returned %v, want the two keys behind it", base+"-a", got)
	}
	return nil
}

func checkListKeyPrefix(ctx context.Context, e *ConformanceEnv) error {
	if _, err := e.Store.List(ctx, KeyPrefix(e.Opts.Prefix), object.ListOptions{Max: 1}); err != nil {
		return fmt.Errorf("list %s: %w", KeyPrefix(e.Opts.Prefix), err)
	}
	return nil
}

func checkMissing(ctx context.Context, e *ConformanceEnv) error {
	return wantMissing(ctx, e.Store, e.Key("missing"))
}

// The visibility of an overwrite and a delete (A1, Q-STOR-249): Quader requires read-after-write only for new objects and
// tolerates an eventual overwrite or delete, so the check reports which it found and fails only on what no store may do.
const (
	visibilityStrong   = "strong"
	visibilityEventual = "eventual (tolerated, A1)"
)

func checkOverwrite(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("overwrite")
	eventual := false
	var all [][]byte
	for i := 0; i < 5; i++ {
		data := payload(100 + i)
		all = append(all, data)
		if err := putBytes(ctx, e.Store, key, data); err != nil {
			return err
		}
		got, err := readAll(ctx, e.Store, key, nil)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, data) {
			known := false
			for _, earlier := range all {
				known = known || bytes.Equal(got, earlier)
			}
			if !known {
				return fmt.Errorf("round %d: the read after an overwrite returned bytes that were never written (assumption A2)", i)
			}
			eventual = true
			continue
		}
		info, err := e.Store.Head(ctx, key)
		if err != nil {
			return err
		}
		if info.Size != int64(len(data)) {
			eventual = true
		}
	}
	if eventual {
		return note(visibilityEventual + ": a read after an overwrite returned the earlier content")
	}
	return note(visibilityStrong)
}

func checkListAfterWrite(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("listed")
	if err := putBytes(ctx, e.Store, key, payload(10)); err != nil {
		return err
	}
	ok, err := listHas(ctx, e.Store, probePrefix(e.Opts.Prefix)+e.Opts.Replica+".listed.", key)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the object is missing from the listing right after its write")
	}
	return nil
}

func checkReadAfterDelete(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("deleted")
	if err := putBytes(ctx, e.Store, key, payload(10)); err != nil {
		return err
	}
	if err := e.Store.Delete(ctx, key); err != nil {
		return err
	}
	if err := wantMissing(ctx, e.Store, key); err != nil {
		var nm *notMissing
		if !errors.As(err, &nm) {
			return fmt.Errorf("after delete: %w", err)
		}
		return note(visibilityEventual + ": a read right after the delete still found the object")
	}
	ok, err := listHas(ctx, e.Store, key, key)
	if err != nil {
		return err
	}
	if ok {
		return note(visibilityEventual + ": the object was still listed right after its delete")
	}
	return note(visibilityStrong)
}

func checkDeleteMissing(ctx context.Context, e *ConformanceEnv) error {
	return e.Store.Delete(ctx, e.Key("never-written"))
}

func checkConcurrentSameBytes(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("same")
	data := payload(4096)
	var wg sync.WaitGroup
	errc := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errc <- putBytes(ctx, e.Store, key, data)
		}()
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			return err
		}
	}
	got, err := readAll(ctx, e.Store, key, nil)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, data) {
		return errors.New("the object differs from the bytes every writer sent")
	}
	return nil
}

func checkRange(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("range")
	data := payload(1000)
	if err := putBytes(ctx, e.Store, key, data); err != nil {
		return err
	}
	for _, r := range []object.ByteRange{{Offset: 0, Length: 1}, {Offset: 100, Length: 50}, {Offset: 900, Length: -1}, {Offset: 999, Length: 1}} {
		got, err := readAll(ctx, e.Store, key, &r)
		if err != nil {
			return fmt.Errorf("range %+v: %w", r, err)
		}
		end := int64(len(data))
		if r.Length >= 0 {
			end = r.Offset + r.Length
		}
		if !bytes.Equal(got, data[r.Offset:end]) {
			return fmt.Errorf("range %+v returned %d bytes that differ from the object's", r, len(got))
		}
	}
	return nil
}

// checkCopy is the object write of a finalized upload session (R-STOR-011 Finalize step 3): the staging object is copied to the
// content address inside the store. The copy replaces an object at the destination and leaves the source in place.
func checkCopy(ctx context.Context, e *ConformanceEnv) error {
	src, dst := e.Key("copy-src"), e.Key("copy-dst")
	data := payload(3000)
	if err := putBytes(ctx, e.Store, src, data); err != nil {
		return err
	}
	if err := putBytes(ctx, e.Store, dst, payload(10)); err != nil {
		return err
	}
	if err := e.Store.Copy(ctx, src, dst, int64(len(data)), nil); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	got, err := readAll(ctx, e.Store, dst, nil)
	if err != nil {
		return fmt.Errorf("read the copy: %w", err)
	}
	if !bytes.Equal(got, data) {
		return fmt.Errorf("the copy has %d bytes that differ from its source's %d", len(got), len(data))
	}
	if _, err := e.Store.Head(ctx, src); err != nil {
		return fmt.Errorf("the source after the copy: %w", err)
	}
	switch err := e.Store.Copy(ctx, e.Key("copy-missing"), dst, 1, nil); {
	case err == nil:
		return errors.New("copy of a missing source succeeded")
	case !errors.Is(err, object.ErrNotFound):
		return fmt.Errorf("copy of a missing source is not reported as not found: %w", err)
	}
	return nil
}

// multipartPart is the smallest part S3 accepts but the last.
const multipartPart = 5 << 20

func checkMultipart(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("multipart")
	id, err := e.Store.CreateMultipart(ctx, key, "", nil)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	e.mu.Lock()
	e.uploads = append(e.uploads, object.MultipartUpload{Key: key, UploadID: id})
	e.mu.Unlock()
	p1, p2 := payload(multipartPart), payload(1234)
	var parts []object.Part
	for i, d := range [][]byte{p1, p2} {
		p, err := e.Store.UploadPart(ctx, key, id, i+1, bytes.NewReader(d), int64(len(d)), object.Checksum{})
		if err != nil {
			return fmt.Errorf("part %d: %w", i+1, err)
		}
		p.Number = i + 1
		parts = append(parts, p)
	}
	if _, err := e.Store.Head(ctx, key); !errors.Is(err, object.ErrNotFound) {
		return wrongAnswer("Head of the object before CompleteMultipartUpload", err)
	}
	ups, err := e.Store.ListMultipart(ctx, key)
	if err != nil {
		return fmt.Errorf("list uploads: %w", err)
	}
	found := false
	for _, u := range ups {
		found = found || u.UploadID == id
	}
	if !found {
		return errors.New("the open upload is not listed by ListMultipartUploads")
	}
	if err := e.Store.CompleteMultipart(ctx, key, id, parts); err != nil {
		return fmt.Errorf("complete: %w", err)
	}
	want := append(append([]byte{}, p1...), p2...)
	info, err := e.Store.Head(ctx, key)
	if err != nil {
		return fmt.Errorf("head after completion: %w", err)
	}
	if info.Size != int64(len(want)) {
		return fmt.Errorf("the completed object has %d bytes, want %d", info.Size, len(want))
	}
	got, err := readAll(ctx, e.Store, key, nil)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return errors.New("the completed object differs from the parts that were sent")
	}
	return nil
}

// checkPartIdentity is the guard of R-STOR-011 against a stale writer: a part number sent twice with different bytes (a request that
// lost its claim and sends its part after the recorded one) must never end up in an object that names the other upload's ETag. The
// completion must refuse an ETag the store never issued, and a completion that names the first upload's ETag must either be refused or
// assemble exactly the first upload's bytes. A store that assembles the last upload of the number whatever ETag is named fails the
// check, because a finalize would then store the stale writer's bytes under the digest of the recorded ones.
func checkPartIdentity(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("partidentity")
	id, err := e.Store.CreateMultipart(ctx, key, "", nil)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	e.mu.Lock()
	e.uploads = append(e.uploads, object.MultipartUpload{Key: key, UploadID: id})
	e.mu.Unlock()
	first, second := payload(1000), append(payload(999), 0xff)
	pa, err := e.Store.UploadPart(ctx, key, id, 1, bytes.NewReader(first), int64(len(first)), object.Checksum{})
	if err != nil {
		return fmt.Errorf("first upload of part 1: %w", err)
	}
	pb, err := e.Store.UploadPart(ctx, key, id, 1, bytes.NewReader(second), int64(len(second)), object.Checksum{})
	if err != nil {
		return fmt.Errorf("second upload of part 1: %w", err)
	}
	if pa.ETag == pb.ETag {
		return errors.New("two uploads of different bytes to one part number got the same ETag")
	}
	if err := e.Store.CompleteMultipart(ctx, key, id, []object.Part{{Number: 1, ETag: `"00000000000000000000000000000000"`, Size: 1000}}); err == nil {
		return errors.New("the store completed an upload that names an ETag it never issued (assumption A2: a part is the one that was named)")
	}
	if cerr := e.Store.CompleteMultipart(ctx, key, id, []object.Part{{Number: 1, ETag: pa.ETag, Size: pa.Size}}); cerr != nil {
		var se *object.StoreError
		if errors.As(cerr, &se) && (se.Code == "InvalidPart" || se.Code == "InvalidPartOrder") {
			return nil // refused: the first upload was replaced, which is as safe as assembling it
		}
		return fmt.Errorf("the completion that names the first upload's ETag failed without refusing the part: %w", cerr)
	}
	got, err := readAll(ctx, e.Store, key, nil)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, first) {
		return errors.New("the completion that names the first upload's ETag assembled other bytes (assumption A2: a part is the one that was named)")
	}
	return nil
}

func checkAbort(ctx context.Context, e *ConformanceEnv) error {
	key := e.Key("aborted")
	id, err := e.Store.CreateMultipart(ctx, key, "", nil)
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	d := payload(multipartPart)
	if _, err := e.Store.UploadPart(ctx, key, id, 1, bytes.NewReader(d), int64(len(d)), object.Checksum{}); err != nil {
		_ = e.Store.AbortMultipart(ctx, key, id)
		return fmt.Errorf("part: %w", err)
	}
	if err := e.Store.AbortMultipart(ctx, key, id); err != nil {
		return fmt.Errorf("abort: %w", err)
	}
	if _, err := e.Store.Head(ctx, key); !errors.Is(err, object.ErrNotFound) {
		return wrongAnswer("Head of the object after the upload was aborted", err)
	}
	ups, err := e.Store.ListMultipart(ctx, key)
	if err != nil {
		return fmt.Errorf("list uploads: %w", err)
	}
	for _, u := range ups {
		if u.UploadID == id {
			return errors.New("the aborted upload is still listed")
		}
	}
	return nil
}

func checkDeleteMany(ctx context.Context, e *ConformanceEnv) error {
	keys := []string{e.Key("many"), e.Key("many"), e.Key("many")}
	for _, k := range keys {
		if err := putBytes(ctx, e.Store, k, payload(10)); err != nil {
			return err
		}
	}
	failed, err := e.Store.DeleteMany(ctx, append(keys, e.Key("many-missing")))
	if err != nil {
		return fmt.Errorf("%w (a store without DeleteObjects needs batch_delete: false on its connection)", err)
	}
	if len(failed) > 0 {
		return fmt.Errorf("DeleteObjects did not delete %v", failed)
	}
	for _, k := range keys {
		if _, err := e.Store.Head(ctx, k); !errors.Is(err, object.ErrNotFound) {
			return wrongAnswer("Head of "+k+" after DeleteObjects", err)
		}
	}
	return nil
}

// checkPresign is the link check of R-STOR-074 as a conformance check: a link signed with the three overrides of R-STOR-072 is
// answered 200 with the object's bytes and the three overridden headers. It is optional: a store that fails it serves no link,
// and nothing else of Quader depends on it (Q-STOR-294).
func checkPresign(ctx context.Context, e *ConformanceEnv) error {
	var f Fetcher
	if e.Opts.HTTP != nil {
		f = e.Opts.HTTP
	}
	_, err := linkCheck(ctx, e, f)
	return err
}

// StartupCheck is the check a replica passes before its first readiness
// (R-STOR-035): write, read back, compare and delete <prefix>/_probe/<replica>,
// then list <prefix>/sha256/ with one key, and the part-identity check of a multipart upload (a part number sent twice). It makes one attempt; the error is a
// *StoreError for the store's answers.
func StartupCheck(ctx context.Context, s object.Store, prefix, replica string) error {
	return startupCheck(ctx, s, prefix, replica, "")
}

// startupCheck is StartupCheck whose probe write carries the payload checksum of algorithm.
func startupCheck(ctx context.Context, s object.Store, prefix, replica, algorithm string) error {
	if err := probe(ctx, s, prefix, replica, algorithm); err != nil {
		return atStep(StepProbe, err)
	}
	if _, err := s.List(ctx, KeyPrefix(prefix), object.ListOptions{Max: 1}); err != nil {
		return atStep(StepList, fmt.Errorf("list %s: %w", KeyPrefix(prefix), err))
	}
	// A store that assembles another upload's bytes for a part it was not asked for would store a stale writer's part under the digest of the
	// recorded ones (R-STOR-011): a replica does not serve on it.
	e := &ConformanceEnv{Store: s, Opts: ConformanceOptions{Prefix: prefix, Replica: replica}}
	defer e.cleanup(ctx)
	if err := checkPartIdentity(ctx, e); err != nil {
		return atStep(StepPartIdentity, fmt.Errorf("multipart part identity: %w", err))
	}
	return nil
}

type awaitOptions struct{ initial, max time.Duration }

// AwaitOption tunes AwaitStartupCheck.
type AwaitOption func(*awaitOptions)

// WithAwaitBackoff sets the first wait and the cap of the exponential backoff
// (500 ms and 30 s by default); tests use short values.
func WithAwaitBackoff(initial, max time.Duration) AwaitOption {
	return func(o *awaitOptions) { o.initial, o.max = initial, max }
}

// AwaitStartupCheck repeats StartupCheck until it passes. A configuration or
// permission error (AccessDenied, NoSuchBucket, an invalid region) ends it with
// that error, so the process stops with a clear message. A transient error
// (timeout, connection error, 5xx, throttling, an open circuit) and the refusal of a full store (R-STOR-036) are retried with
// exponential backoff capped at 30 s for as long as it lasts, logged once per
// minute; the replica stays not ready and does not exit, so a store outage does
// not turn into a crash loop.
func AwaitStartupCheck(ctx context.Context, s object.Store, prefix, replica string, log *slog.Logger, opts ...AwaitOption) error {
	return await(ctx, func(ctx context.Context) error { return StartupCheck(ctx, s, prefix, replica) }, log, opts...)
}

// passes reports a failure of the start check that ends without a change of the configuration: a transient one, an open circuit, or a
// store that is full, which refuses the probe's write until an administrator has freed space.
func passes(err error) bool {
	return object.IsTransient(err) || object.IsFull(err) || errors.Is(err, object.ErrCircuitOpen)
}

// await repeats check until it passes, returns a configuration error at once and retries one that passes by itself with backoff, as
// AwaitStartupCheck says.
func await(ctx context.Context, check func(context.Context) error, log *slog.Logger, opts ...AwaitOption) error {
	o := awaitOptions{initial: 500 * time.Millisecond, max: 30 * time.Second}
	for _, f := range opts {
		f(&o)
	}
	backoff := o.initial
	var lastLog time.Time
	for {
		err := check(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !passes(err) {
			return err
		}
		if time.Since(lastLog) >= time.Minute {
			lastLog = time.Now()
			log.Warn("object-store startup check failed; retrying", "error", err, "retry_in", backoff.String())
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
		backoff = min(backoff*2, o.max)
	}
}
