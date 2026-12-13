package s3target_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/s3/s3target"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
)

type targetEnv struct {
	fake *fakeS3
	t    *s3target.Target
}

func newTargetEnv(t *testing.T, sse string, opts ...s3target.TargetOption) *targetEnv {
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
	var b config.Backup
	b.Target = config.BackupTarget{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", Prefix: "quader", ForcePathStyle: true, AllowInsecureEndpoint: true,
		Credentials: config.StorageS3Credentials{Source: "static", AccessKeyIDFile: write("id", "AKIDBACKUP"), SecretAccessKeyFile: write("secret", "backup-secret")},
		SSE:         config.BackupSSE{Mode: sse},
	}
	b.Database.PartSize = 5 << 20
	b.Copy.PartSize = 5 << 20
	tg, err := s3target.NewTarget(context.Background(), b, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}), opts...)
	if err != nil {
		t.Fatal(err)
	}
	return &targetEnv{fake: fake, t: tg}
}

func TestR_BAK_015_TargetSignsWithItsOwnCredential(t *testing.T) {
	e := newTargetEnv(t, "none")
	if _, err := e.t.Put(context.Background(), "k", []byte("x"), target.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	e.fake.mu.Lock()
	defer e.fake.mu.Unlock()
	if len(e.fake.keys) == 0 {
		t.Fatal("no signed request")
	}
	for _, k := range e.fake.keys {
		if k != "AKIDBACKUP" {
			t.Fatalf("request signed with %q", k)
		}
	}
}

func TestR_BAK_002_ConditionalCreate(t *testing.T) {
	t.Run("R-BAK-002 a precondition failure is ErrExists", func(t *testing.T) {
		e := newTargetEnv(t, "none")
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method == http.MethodPut && r.Header.Get("If-None-Match") == "*" {
				s3Error(w, r, http.StatusPreconditionFailed, "PreconditionFailed")
				return true
			}
			return false
		}
		if _, err := e.t.Put(context.Background(), "marker", []byte("x"), target.PutOptions{IfAbsent: true}); !errors.Is(err, target.ErrExists) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-BAK-002 a store without conditional writes gets a HEAD check and is remembered", func(t *testing.T) {
		e := newTargetEnv(t, "none")
		var conditional atomic.Int32
		e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method == http.MethodPut && r.Header.Get("If-None-Match") != "" {
				conditional.Add(1)
				s3Error(w, r, http.StatusNotImplemented, "NotImplemented")
				return true
			}
			return false
		}
		ctx := context.Background()
		if _, err := e.t.Put(ctx, "marker", []byte("a"), target.PutOptions{IfAbsent: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.t.Put(ctx, "marker", []byte("b"), target.PutOptions{IfAbsent: true}); !errors.Is(err, target.ErrExists) {
			t.Fatalf("second create err = %v", err)
		}
		if got := string(e.fake.objects["marker"]); got != "a" {
			t.Fatalf("object = %q", got)
		}
		if n := conditional.Load(); n != 1 {
			t.Fatalf("%d conditional requests, want 1 (the answer is remembered)", n)
		}
	})
}

func TestR_BAK_026_CheckSSE(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		obj        target.Object
		wantErr    bool
	}{
		{"s3 reported", "s3", target.Object{Key: "k", SSE: "AES256"}, false},
		{"s3 not reported", "s3", target.Object{Key: "k"}, true},
		{"kms reported", "kms", target.Object{Key: "k", SSE: "aws:kms", KMSKeyID: "arn:aws:kms:eu:1:key/abc"}, false},
		{"kms but the store names no key", "kms", target.Object{Key: "k", SSE: "aws:kms"}, true},
		{"kms other mode", "kms", target.Object{Key: "k", SSE: "AES256"}, true},
		{"kms other key", "kms", target.Object{Key: "k", SSE: "aws:kms", KMSKeyID: "arn:aws:kms:eu:1:key/zzz"}, true},
		{"none accepts anything", "none", target.Object{Key: "k"}, false},
	} {
		t.Run("R-BAK-026 "+tc.name, func(t *testing.T) {
			e := newTargetEnv(t, tc.mode)
			if tc.mode == "kms" {
				e = newTargetEnvKMS(t)
			}
			err := e.t.CheckSSE(tc.obj)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err != nil && !strings.Contains(err.Error(), "backup.target.sse") {
				t.Fatalf("the error does not name the setting: %v", err)
			}
		})
	}
}

// The preflight of mode s3 (R-BAK-026) against a store that encrypts, one that ignores the headers and one that refuses them.
// The refusal here is 501, which the client does not retry; the local SeaweedFS answers 500, which the target tries five
// times, and Probe treats every status from 400 alike (that a retried-out answer keeps its status is TestRetriesAndBreaker's).
func TestR_BAK_026_ThePreflightReportsTheEncryptionOrNamesTheMode(t *testing.T) {
	for _, tc := range []struct {
		name, store string
		reported    string // what the probe reports; "" when it fails
		checkFails  bool
	}{
		{"a store that encrypts is reported and passes", "encrypts", "AES256", false},
		{"a store that ignores the headers fails the check", "ignores", "", true},
		{"a store that refuses the headers fails the probe", "refuses", "", false},
	} {
		t.Run("R-BAK-026 "+tc.name, func(t *testing.T) {
			e := newTargetEnv(t, "s3")
			var asked atomic.Bool
			e.fake.fail = func(w http.ResponseWriter, r *http.Request) bool {
				switch {
				case r.Method == http.MethodPut && r.Header.Get("X-Amz-Server-Side-Encryption") == "AES256":
					asked.Store(true)
					if tc.store == "refuses" {
						s3Error(w, r, http.StatusNotImplemented, "NotImplemented")
						return true
					}
				case r.Method == http.MethodHead && tc.store == "encrypts" && asked.Load():
					w.Header().Set("X-Amz-Server-Side-Encryption", "AES256")
				}
				return false
			}
			o, err := e.t.Probe(context.Background(), "probe")
			if !asked.Load() {
				t.Fatal("the probe's write carried no SSE-S3 header")
			}
			if tc.store == "refuses" {
				if err == nil || !strings.Contains(err.Error(), "backup.target.sse.mode") {
					t.Fatalf("a refused write must fail the probe naming backup.target.sse.mode, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if o.SSE != tc.reported {
				t.Fatalf("the probe reports SSE %q, want %q", o.SSE, tc.reported)
			}
			cerr := e.t.CheckSSE(o)
			if (cerr != nil) != tc.checkFails || (cerr != nil && !strings.Contains(cerr.Error(), "backup.target.sse.mode")) {
				t.Fatalf("CheckSSE = %v", cerr)
			}
		})
	}
}

func newTargetEnvKMS(t *testing.T) *targetEnv {
	t.Helper()
	e := newTargetEnv(t, "none")
	var b config.Backup
	b.Target = config.BackupTarget{
		Endpoint: "https://s3.example.test", Region: "eu-central-1", Bucket: "b",
		Credentials: config.StorageS3Credentials{Source: "static", AccessKeyIDFile: "/dev/null", SecretAccessKeyFile: "/dev/null"},
		SSE:         config.BackupSSE{Mode: "kms", KMSKeyID: "abc", BucketKey: true},
	}
	b.Database.PartSize, b.Copy.PartSize = 5<<20, 5<<20
	tg, err := s3target.NewTarget(context.Background(), b, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}))
	if err != nil {
		t.Fatal(err)
	}
	e.t = tg
	return e
}

func TestR_BAK_026_TargetRefusesPlainHTTP(t *testing.T) {
	var b config.Backup
	b.Target = config.BackupTarget{Endpoint: "http://127.0.0.1:9", Region: "us-east-1", Bucket: "b"}
	if _, err := s3target.NewTarget(context.Background(), b, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}})); err == nil {
		t.Fatal("an http endpoint was accepted without allow_insecure_endpoint")
	}
}

func TestR_BAK_002_TargetNamesItsOwnRegionKey(t *testing.T) {
	// A static credential takes the region from the configuration only, so the host's AWS configuration cannot supply one.
	var b config.Backup
	b.Target = config.BackupTarget{
		Endpoint: "https://s3.example", Bucket: "b",
		Credentials: config.StorageS3Credentials{Source: "static", AccessKeyIDFile: "/nonexistent/id", SecretAccessKeyFile: "/nonexistent/secret"},
	}
	_, err := s3target.NewTarget(context.Background(), b, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}))
	if err == nil || !strings.Contains(err.Error(), "backup.target.region is required") || strings.Contains(err.Error(), "storage.s3") {
		t.Fatalf("err = %v, want it to name backup.target.region and not storage.s3", err)
	}
}
