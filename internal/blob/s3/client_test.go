package s3_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

// fakeS3 is a minimal path-style S3 endpoint: PUT, GET, HEAD and DELETE of
// objects, with hooks to answer errors.
type fakeS3 struct {
	t       *testing.T
	mu      sync.Mutex
	objects map[string][]byte
	meta    map[string]map[string]string // the x-amz-meta-* headers of an object, lower case, without the prefix
	// fail, when set, may answer a request itself; it returns true if it did.
	fail     func(w http.ResponseWriter, r *http.Request) bool
	requests []*http.Request
	keys     []string // access key of every request
	puts     atomic.Int32
}

var credential = regexp.MustCompile(`Credential=([^/]+)/`)

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	if m := credential.FindStringSubmatch(r.Header.Get("Authorization")); m != nil {
		f.keys = append(f.keys, m[1])
	}
	fail := f.fail
	f.mu.Unlock()
	if r.Method == http.MethodPut {
		f.puts.Add(1)
	}
	if fail != nil && fail(w, r) {
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/b/")
	switch r.Method {
	case http.MethodPut:
		if src := r.Header.Get("x-amz-copy-source"); src != "" {
			f.copyObject(w, r, key, src)
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.objects[key] = body
		f.setMeta(key, metaOf(r.Header))
		f.mu.Unlock()
		w.Header().Set("ETag", `"x"`)
	case http.MethodGet, http.MethodHead:
		f.mu.Lock()
		b, ok := f.objects[key]
		f.mu.Unlock()
		if !ok {
			s3Error(w, r, 404, "NoSuchKey")
			return
		}
		w.Header().Set("Content-Length", itoa(len(b)))
		f.mu.Lock()
		for k, v := range f.meta[key] {
			w.Header().Set("x-amz-meta-"+k, v)
		}
		f.mu.Unlock()
		w.Header().Set("ETag", `"x"`)
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
	case http.MethodDelete:
		f.mu.Lock()
		delete(f.objects, key)
		f.mu.Unlock()
		w.WriteHeader(204)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func s3Error(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>` + code + `</Code><Message>test</Message><RequestId>1</RequestId></Error>`))
	}
}

type env struct {
	srv    *httptest.Server
	fake   *fakeS3
	cfg    config.StorageS3
	client *s3.Client
}

func newEnv(t *testing.T, mutate func(*config.StorageS3)) *env {
	t.Helper()
	fake := &fakeS3{t: t, objects: map[string][]byte{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	write := func(name, v string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cfg := blobtest.S3(t)
	cfg.Endpoint, cfg.Region, cfg.Bucket = srv.URL, "us-east-1", "b"
	cfg.AllowInsecureEndpoint, cfg.ForcePathStyle = true, true
	cfg.Retry = config.StorageS3Retry{MaxAttempts: 5, MaxBackoff: 20 * time.Millisecond}
	cfg.Credentials = config.StorageS3Credentials{
		Source: "static", AccessKeyIDFile: write("id", "AKIDONE"), SecretAccessKeyFile: write("secret", "secret-one"),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	e := &env{srv: srv, fake: fake, cfg: cfg}
	c, err := s3.NewFromFactory(context.Background(), cfg, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}))
	if err != nil {
		t.Fatal(err)
	}
	e.client = c
	return e
}

func put(c *s3.Client, key string, data []byte, sum object.Checksum) error {
	return c.Put(context.Background(), key, bytes.NewReader(data), int64(len(data)), sum, nil)
}

func slowDown(n int32) func(http.ResponseWriter, *http.Request) bool {
	var seen atomic.Int32
	return func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodPut && seen.Add(1) <= n {
			s3Error(w, r, 503, "SlowDown")
			return true
		}
		return false
	}
}

func TestRetriesAndBreaker(t *testing.T) {
	t.Run("R-STOR-033 two 503 SlowDown answers before a PutObject succeeds make the upload succeed", func(t *testing.T) {
		e := newEnv(t, nil)
		e.fake.fail = slowDown(2)
		if err := put(e.client, "k", []byte("data"), object.Checksum{}); err != nil {
			t.Fatal(err)
		}
		if e.fake.puts.Load() != 3 {
			t.Fatalf("%d PUT requests, want 3", e.fake.puts.Load())
		}
		if string(e.fake.objects["k"]) != "data" {
			t.Fatal("object not stored")
		}
	})
	t.Run("R-STOR-033 retries stop at max_attempts and the error is transient with the store's code", func(t *testing.T) {
		e := newEnv(t, func(c *config.StorageS3) { c.Retry.MaxAttempts = 3 })
		e.fake.fail = slowDown(100)
		err := put(e.client, "k", []byte("data"), object.Checksum{})
		var se *object.StoreError
		if !errors.As(err, &se) || se.Code != "SlowDown" || se.Status != 503 || !object.IsTransient(err) {
			t.Fatalf("got %#v", err)
		}
		if e.fake.puts.Load() != 3 {
			t.Fatalf("%d attempts, want 3", e.fake.puts.Load())
		}
	})
	t.Run("R-STOR-033 consecutive failures open the circuit and the next download fails without a request", func(t *testing.T) {
		e := newEnv(t, func(c *config.StorageS3) { c.Retry.MaxAttempts = 1 })
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool { s3Error(w, r, 500, "InternalError"); return true }
		g := blob.NewGuard(e.client, config.StorageS3Breaker{FailureThreshold: 5, OpenDuration: time.Minute})
		for i := 0; i < 5; i++ {
			if _, _, err := g.Get(context.Background(), "k", nil); !object.IsTransient(err) {
				t.Fatalf("call %d: %v", i, err)
			}
		}
		e.fake.mu.Lock()
		n := len(e.fake.requests)
		e.fake.mu.Unlock()
		// The request count is what "without a request" means. The guard of 10 s only tells an answer at once from a wait for the
		// circuit's open duration of a minute; a bound of 50 ms measured the host's load, not the circuit.
		start := time.Now()
		if _, _, err := g.Get(context.Background(), "k", nil); !errors.Is(err, object.ErrCircuitOpen) {
			t.Fatalf("got %v", err)
		}
		took := time.Since(start)
		e.fake.mu.Lock()
		after := len(e.fake.requests)
		e.fake.mu.Unlock()
		if after != n {
			t.Fatalf("requests %d -> %d with the circuit open", n, after)
		}
		if took > 10*time.Second {
			t.Fatalf("the refused download took %v, as if it waited for the circuit to close", took)
		}
	})
}

func TestErrorMapping(t *testing.T) {
	t.Run("R-STOR-033 a missing key is ErrNotFound for HEAD and GET and a delete of it succeeds", func(t *testing.T) {
		e := newEnv(t, nil)
		if _, err := e.client.Head(context.Background(), "nope"); !errors.Is(err, object.ErrNotFound) {
			t.Fatalf("head: %v", err)
		}
		if _, _, err := e.client.Get(context.Background(), "nope", nil); !errors.Is(err, object.ErrNotFound) {
			t.Fatalf("get: %v", err)
		}
		if err := e.client.Delete(context.Background(), "nope"); err != nil {
			t.Fatalf("delete: %v", err)
		}
	})
	t.Run("R-STOR-013 a response without Content-Length has an unknown size, not size 0", func(t *testing.T) {
		e := newEnv(t, nil)
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method != http.MethodGet {
				return false
			}
			_, _ = w.Write([]byte("hello"))
			w.(http.Flusher).Flush() // chunked: the response carries no Content-Length
			return true
		}
		body, info, err := e.client.Get(context.Background(), "k", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		if info.Size != -1 {
			t.Fatalf("Size = %d, want -1 (unknown)", info.Size)
		}
		if got, _ := io.ReadAll(body); string(got) != "hello" {
			t.Fatalf("body %q", got)
		}
	})
	t.Run("R-STOR-035 AccessDenied and NoSuchBucket are configuration errors, not transient", func(t *testing.T) {
		for _, c := range []struct {
			status int
			code   string
		}{{403, "AccessDenied"}, {404, "NoSuchBucket"}, {403, "InvalidAccessKeyId"}} {
			e := newEnv(t, nil)
			e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool { s3Error(w, r, c.status, c.code); return true }
			err := put(e.client, "k", []byte("x"), object.Checksum{})
			if !object.IsConfig(err) || object.IsTransient(err) || !strings.Contains(err.Error(), c.code) {
				t.Errorf("%s: %v", c.code, err)
			}
		}
	})
	t.Run("R-STOR-036 a store that is full or over its quota is KindFull, neither transient nor a configuration error, and not retried", func(t *testing.T) {
		for _, c := range []struct {
			status int
			code   string
		}{{507, "XMinioStorageFull"}, {400, "XMinioAdminBucketQuotaExceeded"}, {403, "QuotaExceeded"}, {507, "InsufficientStorage"}} {
			e := newEnv(t, nil)
			calls := 0
			e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
				calls++
				s3Error(w, r, c.status, c.code)
				return true
			}
			err := put(e.client, "k", []byte("x"), object.Checksum{})
			if !object.IsFull(err) || object.IsTransient(err) || object.IsConfig(err) || calls != 1 {
				t.Errorf("%d %s: full %v, %d calls: %v", c.status, c.code, object.IsFull(err), calls, err)
			}
		}
	})
	t.Run("R-STOR-036 a store whose disk is full under a write answers 500 InternalError with the disk's words: KindFull, not retried; another InternalError stays transient and is retried", func(t *testing.T) {
		const noRoom = "We encountered an internal error, please try again.: cause(no space left on device)"
		for _, c := range []struct {
			message string
			full    bool
			calls   int
		}{{noRoom, true, 1}, {"We encountered an internal error, please try again.", false, 5}} {
			for _, multipart := range []bool{false, true} {
				e := newEnv(t, nil)
				calls := 0
				e.fake.fail = func(w http.ResponseWriter, _ *http.Request) bool {
					calls++
					w.Header().Set("Content-Type", "application/xml")
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>InternalError</Code><Message>` + c.message + `</Message><RequestId>1</RequestId></Error>`))
					return true
				}
				var err error
				if multipart {
					_, err = e.client.CreateMultipart(context.Background(), "k", "", nil)
				} else {
					err = put(e.client, "k", []byte("x"), object.Checksum{})
				}
				if object.IsFull(err) != c.full || object.IsTransient(err) == c.full || calls != c.calls {
					t.Errorf("%q, multipart %v: full %v, %d calls: %v", c.message, multipart, object.IsFull(err), calls, err)
				}
			}
		}
	})
	t.Run("R-HA-007 R-STOR-031 the store's refusals of the credential are told from AccessDenied: a revoked key, a wrong secret and an expired token are credential rejections", func(t *testing.T) {
		for _, c := range []struct {
			status    int
			code      string
			rejection bool
		}{{403, "InvalidAccessKeyId", true}, {403, "SignatureDoesNotMatch", true}, {400, "ExpiredToken", true}, {403, "AccessDenied", false}, {404, "NoSuchBucket", false}} {
			e := newEnv(t, nil)
			e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool { s3Error(w, r, c.status, c.code); return true }
			if err := put(e.client, "k", []byte("x"), object.Checksum{}); object.IsCredentialRejection(err) != c.rejection {
				t.Errorf("%s: IsCredentialRejection = %v, want %v (%v)", c.code, !c.rejection, c.rejection, err)
			}
		}
	})
	t.Run("R-STOR-057 a key DeleteObjects did not delete carries its code's kind: a refusal is not transient, a throttle and no code are", func(t *testing.T) {
		e := newEnv(t, nil)
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method != http.MethodPost || !r.URL.Query().Has("delete") {
				return false
			}
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><DeleteResult>` +
				`<Error><Key>locked</Key><Code>AccessDenied</Code><Message>retention</Message></Error>` +
				`<Error><Key>busy</Key><Code>SlowDown</Code><Message>later</Message></Error>` +
				`<Error><Key>odd</Key><Code>InvalidArgument</Code><Message>no</Message></Error>` +
				`<Error><Key>silent</Key><Message>no code</Message></Error>` +
				`<Error><Key>gone</Key><Code>NoSuchKey</Code><Message>gone</Message></Error></DeleteResult>`))
			return true
		}
		failed, err := e.client.DeleteMany(context.Background(), []string{"locked", "busy", "odd", "silent", "gone", "fine"})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]object.ErrorKind{"locked": object.KindConfig, "busy": object.KindTransient, "odd": object.KindOther, "silent": object.KindTransient}
		if len(failed) != len(want) {
			t.Fatalf("failed %+v", failed)
		}
		for _, f := range failed {
			if k, ok := want[f.Key]; !ok || f.Kind != k {
				t.Errorf("%s (%s): kind %d, want %d", f.Key, f.Code, f.Kind, k)
			}
		}
	})
	t.Run("R-STOR-033 an unreachable store is transient", func(t *testing.T) {
		e := newEnv(t, func(c *config.StorageS3) { c.Retry.MaxAttempts = 1 })
		e.srv.Close()
		if err := put(e.client, "k", []byte("x"), object.Checksum{}); !object.IsTransient(err) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-STOR-033 the caller's cancellation is not a store error", func(t *testing.T) {
		e := newEnv(t, nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := e.client.Put(ctx, "k", bytes.NewReader([]byte("x")), 1, object.Checksum{}, nil)
		if !errors.Is(err, context.Canceled) || object.IsTransient(err) {
			t.Fatalf("got %v", err)
		}
	})
}

// R-STOR-036: the caller's own deadline that expires while the store never answers is the caller's deadline, not a store
// failure: it is no StoreError, so the circuit does not count it and mapStoreErr does not turn it into a 503.
func TestCallerDeadlineWhileTheStoreNeverAnswers(t *testing.T) {
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		t.Fatal(lerr)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var held []net.Conn
	var mu sync.Mutex
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, c) // accepted, never read, never answered
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			_ = c.Close()
		}
	})
	e := newEnv(t, func(c *config.StorageS3) {
		c.Endpoint = "http://" + ln.Addr().String()
		c.Retry.MaxAttempts = 1
	})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	body, _, err := e.client.Get(ctx, "k", nil)
	if body != nil {
		_ = body.Close()
	}
	if !errors.Is(err, context.DeadlineExceeded) || object.IsTransient(err) || object.IsConfig(err) {
		t.Fatalf("got %v, want the caller's deadline and no store failure", err)
	}
	var se *object.StoreError
	if errors.As(err, &se) {
		t.Fatalf("the caller's deadline arrived as a StoreError: %v", err)
	}
}

// TestR_STOR_033_AStoreThatNeverAnswersFailsWithoutACallersDeadline: a connection the store accepts and never answers (a
// black-holed route) ends after response_header_timeout as a transient store failure, so a backup or restore run whose context has
// no deadline does not hang on it (R-HA-007).
func TestR_STOR_033_AStoreThatNeverAnswersFailsWithoutACallersDeadline(t *testing.T) {
	ln, lerr := net.Listen("tcp", "127.0.0.1:0")
	if lerr != nil {
		t.Fatal(lerr)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var held []net.Conn
	var mu sync.Mutex
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, c) // accepted, never read, never answered
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			_ = c.Close()
		}
	})
	e := newEnv(t, func(c *config.StorageS3) {
		c.Endpoint = "http://" + ln.Addr().String()
		c.Retry.MaxAttempts = 1
		c.HTTP.ResponseHeaderTimeout = 300 * time.Millisecond
	})
	start := time.Now()
	body, _, err := e.client.Get(context.Background(), "k", nil)
	if body != nil {
		_ = body.Close()
	}
	if err == nil || !object.IsTransient(err) {
		t.Fatalf("got %v, want a transient store failure", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("the call took %s; response_header_timeout is 300ms", took)
	}
}

func TestStalledTransfer(t *testing.T) {
	t.Run("R-STOR-033 a download in which no byte moves fails after idle_transfer_timeout", func(t *testing.T) {
		e := newEnv(t, func(c *config.StorageS3) { c.HTTP.IdleTransferTimeout = 150 * time.Millisecond })
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		e.fake.objects["k"] = bytes.Repeat([]byte("a"), 100)
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method != http.MethodGet {
				return false
			}
			w.Header().Set("Content-Length", "1000")
			w.WriteHeader(200)
			_, _ = w.Write(bytes.Repeat([]byte("a"), 100))
			w.(http.Flusher).Flush()
			<-release
			return true
		}
		body, _, err := e.client.Get(context.Background(), "k", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		start := time.Now()
		_, err = io.ReadAll(body)
		var se *object.StoreError
		if !errors.As(err, &se) || !strings.Contains(err.Error(), "no byte moved") || time.Since(start) > 3*time.Second {
			t.Fatalf("after %v: %v", time.Since(start), err)
		}
	})
}

func TestPayloadChecksum(t *testing.T) {
	data := []byte("content addressed")
	sha := sha256.Sum256(data)
	sum5 := md5.Sum(data)
	t.Run("R-STOR-006 a PutObject carries the SHA-256 or the Content-MD5 the store verifies", func(t *testing.T) {
		e := newEnv(t, nil)
		var gotSHA, gotMD5 string
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method == http.MethodPut {
				gotSHA, gotMD5 = r.Header.Get("X-Amz-Checksum-Sha256"), r.Header.Get("Content-Md5")
			}
			return false
		}
		if err := put(e.client, "a", data, object.Checksum{Algorithm: "sha256", Value: sha[:]}); err != nil {
			t.Fatal(err)
		}
		if gotSHA != base64.StdEncoding.EncodeToString(sha[:]) {
			t.Fatalf("x-amz-checksum-sha256 = %q", gotSHA)
		}
		if err := put(e.client, "b", data, object.Checksum{Algorithm: "md5", Value: sum5[:]}); err != nil {
			t.Fatal(err)
		}
		if gotMD5 != base64.StdEncoding.EncodeToString(sum5[:]) {
			t.Fatalf("content-md5 = %q", gotMD5)
		}
	})
}

func TestOutboundClient(t *testing.T) {
	t.Run("R-ARCH-022 requests leave through the outbound factory and count as purpose objectstore", func(t *testing.T) {
		e := newEnv(t, nil)
		m := observability.NewMetrics("web")
		c, err := s3.NewFromFactory(context.Background(), e.cfg, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}, outbound.WithMetrics(outbound.NewMetrics(m))))
		if err != nil {
			t.Fatal(err)
		}
		if err := put(c, "k", []byte("x"), object.Checksum{}); err != nil {
			t.Fatal(err)
		}
		fams, err := m.Registry().Gather()
		if err != nil {
			t.Fatal(err)
		}
		var n float64
		for _, f := range fams {
			if f.GetName() != "quader_outbound_requests_total" {
				continue
			}
			for _, mm := range f.GetMetric() {
				for _, l := range mm.GetLabel() {
					if l.GetName() == "kind" && l.GetValue() == outbound.PurposeObjectStore {
						n += mm.GetCounter().GetValue()
					}
				}
			}
		}
		if n < 1 {
			t.Fatalf("no outbound request counted for the object store")
		}
	})
}

func TestStaticCredentials(t *testing.T) {
	t.Run("R-STOR-031 replacing the credential files makes later requests use the new key without a restart", func(t *testing.T) {
		e := newEnv(t, nil)
		if err := put(e.client, "k1", []byte("x"), object.Checksum{}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(e.cfg.Credentials.AccessKeyIDFile, []byte("AKIDTWO\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(e.cfg.Credentials.SecretAccessKeyFile, []byte("secret-two\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			if err := put(e.client, "k2", []byte("x"), object.Checksum{}); err != nil {
				t.Fatal(err)
			}
			e.fake.mu.Lock()
			last := e.fake.keys[len(e.fake.keys)-1]
			e.fake.mu.Unlock()
			if last == "AKIDTWO" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("still signing with %s", last)
			}
			time.Sleep(200 * time.Millisecond)
		}
		e.fake.mu.Lock()
		defer e.fake.mu.Unlock()
		if e.fake.keys[0] != "AKIDONE" {
			t.Fatalf("first key %s", e.fake.keys[0])
		}
	})
	t.Run("R-STOR-031 a missing credential file is a transient failure of the request, not a panic", func(t *testing.T) {
		e := newEnv(t, nil)
		if err := os.Remove(e.cfg.Credentials.SecretAccessKeyFile); err != nil {
			t.Fatal(err)
		}
		if err := put(e.client, "k", []byte("x"), object.Checksum{}); !object.IsTransient(err) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestConfiguration(t *testing.T) {
	base := func(t *testing.T) config.StorageS3 { return newEnv(t, nil).cfg }
	hc := func() *outbound.Factory {
		return outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}})
	}
	t.Run("R-STOR-030 an http endpoint needs allow_insecure_endpoint", func(t *testing.T) {
		cfg := base(t)
		cfg.AllowInsecureEndpoint = false
		if _, err := s3.NewFromFactory(context.Background(), cfg, hc()); err == nil || !strings.Contains(err.Error(), "allow_insecure_endpoint") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-STOR-030 the bucket is required", func(t *testing.T) {
		cfg := base(t)
		cfg.Bucket = ""
		if _, err := s3.NewFromFactory(context.Background(), cfg, hc()); err == nil || !strings.Contains(err.Error(), "storage.connections[0] (default): bucket is required") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-STOR-030 a region is required", func(t *testing.T) {
		cfg := base(t)
		cfg.Region = ""
		if _, err := s3.NewFromFactory(context.Background(), cfg, hc()); err == nil || !strings.Contains(err.Error(), "storage.connections[0] (default): region is required") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-STOR-050 a CA file that does not load is a configuration error naming the connection and its key ca_file", func(t *testing.T) {
		el := config.StorageConnection{ID: "secondary", Bucket: "b", Region: "us-east-1", CAFile: filepath.Join(t.TempDir(), "missing-ca.pem")}
		cfg := config.ClientConfig(1, el, blobtest.Storage(t, t.TempDir()).ObjectStore)
		_, err := s3.NewFromFactory(context.Background(), cfg, hc())
		if err == nil || !strings.HasPrefix(err.Error(), "storage.connections[1] (secondary): ca_file: ") || strings.Contains(err.Error(), "storage.s3") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-STOR-034 a proxy credentials file without a proxy_url is refused, not sent to the environment's proxy", func(t *testing.T) {
		cfg := base(t)
		cfg.HTTP.ProxyCredentialsFile = "/etc/quader/proxy-credentials"
		if _, err := s3.NewFromFactory(context.Background(), cfg, hc()); err == nil || !strings.Contains(err.Error(), "storage.object_store.http.proxy_credentials_file") {
			t.Fatalf("got %v", err)
		}
	})
}

// TestR_STOR_034_TheProxyCredentialFileReachesTheProxy: with proxy_url and proxy_credentials_file, every S3 request goes through the
// proxy with the file's user:password as Proxy-Authorization: Basic, and the store never sees it.
func TestR_STOR_034_TheProxyCredentialFileReachesTheProxy(t *testing.T) {
	var mu sync.Mutex
	var auths, leaked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Proxy-Authorization"))
		mu.Unlock()
		out := r.Clone(r.Context())
		out.RequestURI = ""
		out.Header.Del("Proxy-Authorization")
		resp, err := http.DefaultTransport.RoundTrip(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		for k, vs := range resp.Header {
			w.Header()[k] = vs
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(proxy.Close)
	file := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(file, []byte("quader:pa:ss\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, func(c *config.StorageS3) { c.HTTP.ProxyURL, c.HTTP.ProxyCredentialsFile = proxy.URL, file })
	if err := put(e.client, "quader/sha256/aa/bb/x", []byte("abc"), object.Checksum{}); err != nil {
		t.Fatal(err)
	}
	e.fake.mu.Lock()
	for _, r := range e.fake.requests {
		if v := r.Header.Get("Proxy-Authorization"); v != "" {
			leaked = append(leaked, v)
		}
	}
	e.fake.mu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("quader:pa:ss"))
	if len(auths) == 0 || auths[0] != want || len(leaked) != 0 {
		t.Fatalf("the proxy saw %q, the store %q; want %q at the proxy alone", auths, leaked, want)
	}
}

// TestR_STOR_072_TheLink: a link is signed for GET with the query parameters of Signature Version 4, carries its life, the three
// overrides in the signed query and the public address's host, and a temporary credential bounds its life (Q-STOR-290,
// Q-STOR-293).
func TestR_STOR_072_TheLink(t *testing.T) {
	opts := object.PresignOptions{
		Life: 60 * time.Second, ContentType: "application/gzip", ContentDisposition: "attachment; filename*=UTF-8''a.tgz",
		CacheControl: "private, no-store", Address: "https://objects.example.com",
	}
	t.Run("R-STOR-072 a link of 60 s carries X-Amz-Expires=60, the three overrides in its signed query and the public address's host", func(t *testing.T) {
		e := newEnv(t, nil)
		link, err := e.client.Presign(context.Background(), "quader/sha256/aa/bb/x", opts)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Scheme != "https" || u.Host != "objects.example.com" || u.Path != "/b/quader/sha256/aa/bb/x" {
			t.Errorf("the link names %s://%s%s", u.Scheme, u.Host, u.Path)
		}
		if q.Get("X-Amz-Expires") != "60" || q.Get("X-Amz-Signature") == "" {
			t.Errorf("expires %q, signature %q", q.Get("X-Amz-Expires"), q.Get("X-Amz-Signature"))
		}
		for param, want := range map[string]string{
			"response-content-type": opts.ContentType, "response-content-disposition": opts.ContentDisposition, "response-cache-control": opts.CacheControl,
		} {
			if q.Get(param) != want {
				t.Errorf("%s = %q, want %q", param, q.Get(param), want)
			}
		}
		if d := time.Until(link.ExpiresAt); d < 55*time.Second || d > 61*time.Second {
			t.Errorf("the link expires in %s", d)
		}
	})
	t.Run("R-STOR-072 with a credential that expires in 30 s the link expires at most 30 s away, and one that ends within 5 s signs none", func(t *testing.T) {
		var expires atomic.Value
		expires.Store(time.Now().Add(30 * time.Second))
		sts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/xml")
			_, _ = w.Write([]byte(`<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleWithWebIdentityResult><Credentials>` +
				`<AccessKeyId>AKIDSTS</AccessKeyId><SecretAccessKey>sts-secret</SecretAccessKey><SessionToken>sts-token</SessionToken>` +
				`<Expiration>` + expires.Load().(time.Time).UTC().Format(time.RFC3339) + `</Expiration></Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`))
		}))
		t.Cleanup(sts.Close)
		token := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(token, []byte("projected-jwt"), 0o600); err != nil {
			t.Fatal(err)
		}
		mk := func() *s3.Client {
			return newEnv(t, func(c *config.StorageS3) {
				c.Credentials = config.StorageS3Credentials{
					Source: "webIdentity", RoleARN: "arn:aws:iam::123456789012:role/quader", WebIdentityTokenFile: token, STSEndpoint: sts.URL,
				}
			}).client
		}
		link, err := mk().Presign(context.Background(), "k", opts)
		if err != nil {
			t.Fatal(err)
		}
		if d := time.Until(link.ExpiresAt); d > 30*time.Second || d < 20*time.Second {
			t.Errorf("the link expires in %s, want at most 30 s", d)
		}
		if q, _ := url.ParseQuery(link.URL[strings.IndexByte(link.URL, '?')+1:]); q.Get("X-Amz-Security-Token") != "sts-token" {
			t.Errorf("the session token is not in the link's query")
		}
		expires.Store(time.Now().Add(3 * time.Second))
		if _, err := mk().Presign(context.Background(), "k", opts); !errors.Is(err, object.ErrCredentialExpiring) {
			t.Fatalf("a credential that ends in 3 s signed: %v", err)
		}
	})
}

func TestWebIdentity(t *testing.T) {
	t.Run("R-STOR-031 the projected token is exchanged at sts_endpoint and the temporary key signs the requests", func(t *testing.T) {
		var gotToken, gotRole atomic.Value
		sts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			gotToken.Store(r.Form.Get("WebIdentityToken"))
			gotRole.Store(r.Form.Get("RoleArn"))
			w.Header().Set("Content-Type", "text/xml")
			_, _ = w.Write([]byte(`<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleWithWebIdentityResult><Credentials>` +
				`<AccessKeyId>AKIDSTS</AccessKeyId><SecretAccessKey>sts-secret</SecretAccessKey><SessionToken>sts-token</SessionToken>` +
				`<Expiration>2099-01-01T00:00:00Z</Expiration></Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`))
		}))
		t.Cleanup(sts.Close)
		token := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(token, []byte("projected-jwt"), 0o600); err != nil {
			t.Fatal(err)
		}
		e := newEnv(t, func(c *config.StorageS3) {
			c.Credentials = config.StorageS3Credentials{
				Source: "webIdentity", RoleARN: "arn:aws:iam::123456789012:role/quader",
				WebIdentityTokenFile: token, STSEndpoint: sts.URL,
			}
		})
		if err := put(e.client, "k", []byte("x"), object.Checksum{}); err != nil {
			t.Fatal(err)
		}
		e.fake.mu.Lock()
		defer e.fake.mu.Unlock()
		if e.fake.keys[0] != "AKIDSTS" {
			t.Fatalf("signed with %v", e.fake.keys)
		}
		if gotToken.Load() != "projected-jwt" || gotRole.Load() != "arn:aws:iam::123456789012:role/quader" {
			t.Fatalf("token %v role %v", gotToken.Load(), gotRole.Load())
		}
	})
}
