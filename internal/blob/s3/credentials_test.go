package s3

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/guided-traffic/quader/internal/config"
)

// stubProvider answers with fixed credentials, or fails while fail is set.
type stubProvider struct {
	mu   sync.Mutex
	fail bool
}

func (s *stubProvider) Retrieve(context.Context) (aws.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return aws.Credentials{}, errors.New("no provider in the chain answered")
	}
	return aws.Credentials{AccessKeyID: "AKIDNODE", SecretAccessKey: "node-secret", Source: "EC2RoleProvider"}, nil
}

func TestR_STOR_031_TheDefaultChainNamesItsProviderOnce(t *testing.T) {
	t.Run("the first resolved credential logs its provider once, a failure before it logs nothing", func(t *testing.T) {
		var buf bytes.Buffer
		stub := &stubProvider{fail: true}
		c := &chainSource{inner: stub, log: slog.New(slog.NewJSONHandler(&buf, nil)), client: "storage.connections[0] (default)"}
		if _, err := c.Retrieve(t.Context()); err == nil {
			t.Fatal("the failing provider resolved")
		}
		if buf.Len() != 0 {
			t.Fatalf("a failure logged: %s", buf.String())
		}
		stub.mu.Lock()
		stub.fail = false
		stub.mu.Unlock()
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if _, err := c.Retrieve(t.Context()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		out := buf.String()
		if n := strings.Count(out, "\n"); n != 1 {
			t.Fatalf("%d lines, want 1: %s", n, out)
		}
		for _, want := range []string{`"provider":"EC2RoleProvider"`, `"client":"storage.connections[0] (default)"`} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s missing from %s", want, out)
			}
		}
		if strings.Contains(out, "AKIDNODE") || strings.Contains(out, "node-secret") {
			t.Fatalf("the line carries a key: %s", out)
		}
	})
	t.Run("a client with the source default logs the provider the SDK's chain resolved", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("AWS_ACCESS_KEY_ID", "AKIDENV")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "env-secret")
		t.Setenv("AWS_CONFIG_FILE", filepath.Join(dir, "config"))
		t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "credentials"))
		var buf bytes.Buffer
		cfg := config.StorageS3{Region: "eu-central-1", Names: config.StorageS3Names{Settings: "storage.connections[0] (default)"}}
		ac, err := awsConfig(t.Context(), cfg, http.DefaultClient, slog.New(slog.NewJSONHandler(&buf, nil)))
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if _, err := ac.Credentials.Retrieve(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if out := buf.String(); strings.Count(out, "\n") != 1 || !strings.Contains(out, `"provider":"EnvConfigCredentials"`) {
			t.Fatalf("got %q", out)
		}
	})
}
