package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
)

// lockedBuffer is a log sink the request goroutines and the test share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// levels returns the level of every upstream record written since the last call, and forgets them.
func (b *lockedBuffer) levels(t *testing.T) []string {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(b.buf.String()), "\n") {
		var rec struct{ Level, Log, Method, URL string }
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		if rec.Log == observability.StreamUpstream {
			out = append(out, rec.Level)
		}
	}
	b.buf.Reset()
	return out
}

// The readiness check's own HEAD on a connection's sentinel key is an upstream record at DEBUG while it passes (the store's 404),
// so the upstream log at its default level holds the requests made for a client; a probe that fails logs at INFO, as every other
// upstream request (Q-OPS-492).
func TestR_OPS_011_TheReadinessCheckLogsItsOwnRequestAtDebugWhileItPasses(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusNotFound)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || !strings.HasSuffix(r.URL.Path, "/_probe/health") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()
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
	cfg.Retry = config.StorageS3Retry{MaxAttempts: 1}
	cfg.Credentials = config.StorageS3Credentials{Source: "static", AccessKeyIDFile: write("id", "probe-id"), SecretAccessKeyFile: write("secret", "probe-secret")}
	logs := &lockedBuffer{}
	f := outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}},
		outbound.WithUpstreamLog(observability.NewLogger(config.Log{Level: "debug", Format: "json"}, logs)))
	client, err := s3.NewFromFactory(context.Background(), cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	conns, err := blob.NewConnections(blob.NewConnection(config.StorageConnection{ID: "primary", Bucket: "b"}, client))
	if err != nil {
		t.Fatal(err)
	}
	check := objectStoreCheck(conns, false)

	if err := check(context.Background()); err != nil {
		t.Fatalf("the check failed on the store's 404: %v", err)
	}
	if got := logs.levels(t); len(got) != 1 || got[0] != "DEBUG" {
		t.Errorf("a passing probe logged %v, want one DEBUG record", got)
	}

	status.Store(http.StatusForbidden)
	if err := check(context.Background()); err == nil {
		t.Fatal("the check passed on the store's 403")
	}
	if got := logs.levels(t); len(got) != 1 || got[0] != "INFO" {
		t.Errorf("a failing probe logged %v, want one INFO record", got)
	}
}

func TestR_OPS_011_AProbePassesOnTheStoresAnswerOfReachable(t *testing.T) {
	for _, tc := range []struct {
		status int
		err    error
		want   bool
	}{
		{http.StatusOK, nil, true},
		{http.StatusNotFound, nil, true},
		{http.StatusForbidden, nil, false},
		{http.StatusServiceUnavailable, nil, false},
		{0, context.DeadlineExceeded, false},
		{http.StatusNotFound, context.Canceled, false},
	} {
		if got := probePassed(tc.status, tc.err); got != tc.want {
			t.Errorf("probePassed(%d, %v) = %v, want %v", tc.status, tc.err, got, tc.want)
		}
	}
}
