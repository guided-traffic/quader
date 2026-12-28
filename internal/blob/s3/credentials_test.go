package s3

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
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

// signedWith reports whether a request without a body carries a Signature Version 4 made with creds, in its headers or, for a
// link, in its address: the request is signed again from what it names as signed.
func signedWith(r *http.Request, creds aws.Credentials) bool {
	signer := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
	u := *r.URL
	u.Scheme, u.Host = "http", r.Host
	req := &http.Request{Method: r.Method, URL: &u, Host: r.Host, Header: http.Header{}} // signed only, never sent
	if q := u.Query(); q.Has("X-Amz-Signature") {
		got := q.Get("X-Amz-Signature")
		at, err := time.Parse("20060102T150405Z", q.Get("X-Amz-Date"))
		for _, k := range []string{"Algorithm", "Credential", "Date", "SignedHeaders", "Signature"} {
			q.Del("X-Amz-" + k)
		}
		u.RawQuery = q.Encode()
		link, _, serr := signer.PresignHTTP(context.Background(), creds, req, "UNSIGNED-PAYLOAD", "s3", "us-east-1", at)
		return errors.Join(err, serr) == nil && strings.Contains(link, "X-Amz-Signature="+got)
	}
	auth := r.Header.Get("Authorization")
	at, err := time.Parse("20060102T150405Z", r.Header.Get("X-Amz-Date"))
	_, names, _ := strings.Cut(auth, "SignedHeaders=")
	names, _, _ = strings.Cut(names, ",")
	for _, n := range strings.Split(names, ";") {
		if v := r.Header.Values(n); n != "host" && len(v) > 0 {
			req.Header[http.CanonicalHeaderKey(n)] = v
		}
	}
	serr := signer.SignHTTP(context.Background(), creds, req, r.Header.Get("X-Amz-Content-Sha256"), "s3", "us-east-1", at)
	return errors.Join(err, serr) == nil && req.Header.Get("Authorization") == auth
}

// TestR_STOR_031_ARotatedSecretSignsTheNextRequests: a Secret whose secret key alone was replaced, as the kubelet replaces it in a
// mounted volume (the files are links through ..data, which moves to a new directory), signs the requests of both API clients and the
// links once fileReread has passed, without a new client. The store checks the signature, not the key's name, which stays.
func TestR_STOR_031_ARotatedSecretSignsTheNextRequests(t *testing.T) {
	var accepted atomic.Pointer[aws.Credentials]
	accept := func(secret string) {
		accepted.Store(&aws.Credentials{AccessKeyID: "AKIDSTAYS", SecretAccessKey: secret})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !signedWith(r, *accepted.Load()) {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	t.Cleanup(srv.Close)

	mount := t.TempDir()
	project := func(version, secret string) {
		t.Helper()
		dir := filepath.Join(mount, version)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for name, v := range map[string]string{"access-key-id": "AKIDSTAYS", "secret-access-key": secret} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		next := filepath.Join(mount, "..data_tmp")
		if err := errors.Join(os.Symlink(version, next), os.Rename(next, filepath.Join(mount, "..data"))); err != nil {
			t.Fatal(err)
		}
	}
	project("..1", "secret-one")
	for _, name := range []string{"access-key-id", "secret-access-key"} {
		if err := os.Symlink(filepath.Join("..data", name), filepath.Join(mount, name)); err != nil {
			t.Fatal(err)
		}
	}
	c, err := NewFromFactory(t.Context(), config.StorageS3{
		Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", ForcePathStyle: true, AllowInsecureEndpoint: true,
		Retry: config.StorageS3Retry{MaxAttempts: 1},
		Credentials: config.StorageS3Credentials{
			Source: "static", AccessKeyIDFile: filepath.Join(mount, "access-key-id"), SecretAccessKeyFile: filepath.Join(mount, "secret-access-key"),
		},
	}, outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}}))
	if err != nil {
		t.Fatal(err)
	}
	files, ok := c.API.Options().Credentials.(*fileCredentials)
	if !ok {
		t.Fatalf("the client signs with a %T: a cache in front of the files would keep a rotated secret out", c.API.Options().Credentials)
	}
	now := time.Unix(1_000_000, 0)
	files.now = func() time.Time { return now } // no request runs beside the test

	check := func(when string, want bool) {
		t.Helper()
		for name, api := range map[string]*awss3.Client{"main": c.API, "copy": c.LongAPI()} {
			_, err := api.HeadObject(t.Context(), &awss3.HeadObjectInput{Bucket: aws.String("b"), Key: aws.String("sha256/ab/cd/x")})
			if (err == nil) != want {
				t.Errorf("%s, the %s client: the store accepted the request = %v, want %v (%v)", when, name, err == nil, want, err)
			}
		}
		link, err := c.Presign(t.Context(), "sha256/ab/cd/x", object.PresignOptions{Life: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		res, err := srv.Client().Get(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if (res.StatusCode == http.StatusOK) != want {
			t.Errorf("%s: the store answered a link with %d, accepted want %v", when, res.StatusCode, want)
		}
	}
	accept("secret-one")
	check("before the rotation", true)
	project("..2", "secret-two")
	accept("secret-two")
	check("before the files are read again", false)
	now = now.Add(fileReread)
	check("once the files are read again", true)
}

// TestR_STOR_031_TheSignerFollowsTheSecretKey: the signers of the S3 and the STS client sign as the SDK's own do, before and after
// the secret key was replaced under the same access key ID on the same day.
func TestR_STOR_031_TheSignerFollowsTheSecretKey(t *testing.T) {
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	for service, s := range map[string]*rotatingSigner{"s3": newS3Signer(), "sts": newSTSSigner()} {
		for _, secret := range []string{"secret-one", "secret-two", "secret-one"} {
			creds := aws.Credentials{AccessKeyID: "AKIDSTAYS", SecretAccessKey: secret}
			sign := func(by interface {
				SignHTTP(context.Context, aws.Credentials, *http.Request, string, string, string, time.Time, ...func(*v4.SignerOptions)) error
			},
			) string {
				r := httptest.NewRequest(http.MethodGet, "http://store.example/a%20b", nil)
				if err := by.SignHTTP(t.Context(), creds, r, "UNSIGNED-PAYLOAD", service, "us-east-1", at); err != nil {
					t.Fatal(err)
				}
				return r.Header.Get("Authorization")
			}
			fresh := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = service == "s3" })
			if got, want := sign(s), sign(fresh); got != want {
				t.Errorf("%s with %s: %s, want %s", service, secret, got, want)
			}
		}
	}
}
