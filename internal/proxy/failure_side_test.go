package proxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-CUR-034, Q-CUR-311: a failure says whose it is (the upstream, the connection or Quader itself) and whether another attempt can
// change it. Unit tier, about half a second: the answers come from httptest servers and one raw listener in the test process, each a
// few hundred bytes; the engine's recorder writes them into an attempt's log as it does for a fetch, and the format's refusal is the
// error a format raises after reading them.

// fetchRecorded asks srv for path through the attempt's recorder in ctx and reads the answer's body whole, as the engine's spool and
// a discovery request do; it returns the error of the read.
func fetchRecorded(ctx context.Context, t *testing.T, target string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body = recordAnswer(ctx, req.Method, req.URL, resp, start)
	defer func() { _ = resp.Body.Close() }()
	_, err = io.ReadAll(resp.Body)
	return err
}

// serve answers every request with status, the content type and body.
func serve(t *testing.T, status int, contentType, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// manifest is a model's manifest of a few hundred bytes, as an Ollama registry serves one.
const manifest = `{"schemaVersion":2,"mediaType":"application/vnd.docker.distribution.manifest.v2+json",` +
	`"config":{"mediaType":"application/vnd.docker.container.image.v1+json","digest":"sha256:` + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + `","size":485},` +
	`"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:` + "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210" + `","size":2147483648}]}`

func TestR_CUR_034_AFailureSaysWhoseItIs(t *testing.T) {
	path := "/v2/library/muse-glimmer/manifests/30b?X-Amz-Signature=secret"

	// The owner's case (2026-12-20): the upstream answered the manifest 200, and Quader refused it at its own bound of a model's
	// layers. The format's reader marks the bound, its wrapper keeps the cause and gives the client's code (MANIFEST_INVALID, 502).
	t.Run("a manifest over Quader's bound is Quader's refusal, not retried", func(t *testing.T) {
		srv := serve(t, http.StatusOK, "application/vnd.docker.distribution.manifest.v2+json", manifest)
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+path); err != nil {
			t.Fatal(err)
		}
		reader := errs.E(errs.Invalid, errs.CodeOllamaManifestInvalid, "a model names more than 10000 layers",
			errs.WithBound(errs.BoundModelLayers, 10000, 12000))
		wrapped := errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream served a manifest the registry does not accept (MANIFEST_INVALID): a model names more than 10000 layers.",
			errs.WithCause(fmt.Errorf("ollama: the upstream's manifest is refused: %w", reader)))
		got := Describe(ctx, fmt.Errorf("plan: %w", wrapped))
		if got.Class != remotecuration.ClassBound || got.Side != remotecuration.SideQuader || got.Step != remotecuration.StepParse {
			t.Fatalf("class %s side %s step %s, want bound, quader, parse", got.Class, got.Side, got.Step)
		}
		if b := got.Bound; b == nil || b.Key != "model_layers" || b.Limit != 10000 || b.Value != 12000 {
			t.Errorf("bound %+v", got.Bound)
		}
		if got.Recourse(false) != remotecuration.RetryRepeats {
			t.Errorf("recourse %s, want repeats", got.Recourse(false))
		}
		if !strings.HasPrefix(got.Detail, "Quader does not take this: 12,000 layers of a model's manifest, more than the 10,000 it reads.") ||
			!strings.Contains(got.Detail, "Another attempt ends the same.") || strings.Contains(got.Detail, "upstream served") ||
			strings.Contains(got.Detail, "answered with an error") {
			t.Errorf("detail %q", got.Detail)
		}
		if got.Status != http.StatusOK || got.Received != int64(len(manifest)) || got.Expected != int64(len(manifest)) {
			t.Errorf("status %d, bytes %d of %d", got.Status, got.Received, got.Expected)
		}
		if strings.Contains(got.Address, "?") || strings.Contains(got.Detail, "secret") || !strings.HasSuffix(got.Address, "/manifests/30b") {
			t.Errorf("address %q, detail %q: the query reached the failure", got.Address, got.Detail)
		}
	})

	t.Run("a success the format refuses is the upstream's invalid answer at parse, with the exchange", func(t *testing.T) {
		const page = "<html><body>Sign in to the network</body></html>"
		srv := serve(t, http.StatusOK, "text/html", page)
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+path); err != nil {
			t.Fatal(err)
		}
		for name, err := range map[string]error{
			// PrepareFill's error of no shape of Quader's, as the engine gives it (asUpstreamError).
			"the engine's upstream_error": asUpstreamError(errors.New("invalid character '<' looking for beginning of value")),
			// The Ollama reader's refusal without a bound (until its wrapper keeps the bound, DL-WHY-4).
			"a format's upstream_failed":   errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream served a manifest the registry does not accept."),
			"a reader's malformed_request": errs.E(errs.Invalid, errs.CodeOllamaManifestInvalid, "not strict JSON"),
			"an error of no shape":         errors.New("json: cannot unmarshal"),
		} {
			got := Describe(ctx, err)
			if got.Class != remotecuration.ClassUpstreamInvalid || got.Side != remotecuration.SideUpstream || got.Step != remotecuration.StepParse {
				t.Errorf("%s: class %s side %s step %s, want upstream_invalid, upstream, parse", name, got.Class, got.Side, got.Step)
			}
			if got.Status != http.StatusOK || got.Received != int64(len(page)) || !strings.HasPrefix(got.Address, srv.URL) || got.Recourse(false) != remotecuration.RetryRepeats {
				t.Errorf("%s: status %d, %d bytes, address %q, recourse %s", name, got.Status, got.Received, got.Address, got.Recourse(false))
			}
		}
		if got := Describe(ctx, errors.New("json: cannot unmarshal")); got.Code != errs.CodeUpstreamError {
			t.Errorf("an error of no shape after an answer has the code %s, want the engine's upstream_error", got.Code)
		}
	})

	// R-REPO-078 rule 3: a format answers a gated model as its own 403, read from the status or from a success whose document says it.
	t.Run("a refusal of access the format reads is the upstream's, not retried", func(t *testing.T) {
		for status, step := range map[int]remotecuration.FailureStep{
			http.StatusForbidden: remotecuration.StepStatus, http.StatusOK: remotecuration.StepParse,
		} {
			srv := serve(t, status, "application/json", "[]")
			ctx := WithAttemptLog(context.Background())
			if err := fetchRecorded(ctx, t, srv.URL+"/tree"); err != nil {
				t.Fatal(err)
			}
			got := Describe(ctx, errs.E(errs.Forbidden, errs.CodeForbidden, "The model is gated."))
			if got.Class != remotecuration.ClassUpstreamAuth || got.Side != remotecuration.SideUpstream || got.Step != step || got.Status != status ||
				got.Recourse(false) != remotecuration.RetryRepeats || !strings.Contains(got.Detail, "The model is gated.") {
				t.Errorf("status %d: %+v", status, got)
			}
		}
		if got := Describe(WithAttemptLog(context.Background()), errs.E(errs.Forbidden, errs.CodeForbidden, "x")); got.Class == remotecuration.ClassUpstreamAuth {
			t.Errorf("a refusal without an answer of the upstream is the upstream's: %+v", got)
		}
	})

	// architecture.md Q-ARCH-1597: the reader refuses an archive with an entry below a link, and the format's answer gives it a code
	// that names the upstream.
	t.Run("an archive a client would write through its own link is Quader's refusal", func(t *testing.T) {
		srv := serve(t, http.StatusOK, "application/octet-stream", "an archive")
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+"/packages/a/versions/1.0.0.tar.gz"); err != nil {
			t.Fatal(err)
		}
		const says = `entry "a/x" lies below the link "a"`
		got := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, "Quader refused the archive: "+says+".",
			errs.WithCause(untrusted.Refused(says, errs.WithCause(untrusted.ErrThroughLink)))))
		if got.Class != remotecuration.ClassContentRefused || got.Side != remotecuration.SideQuader || got.Step != remotecuration.StepParse ||
			got.Code != errs.CodeContentRefused || got.Status != http.StatusOK || got.Recourse(false) != remotecuration.RetryRepeats {
			t.Errorf("class %s side %s step %s code %s status %d recourse %s, want content_refused, quader, parse, content_refused, 200, repeats",
				got.Class, got.Side, got.Step, got.Code, got.Status, got.Recourse(false))
		}
		if !strings.HasPrefix(got.Detail, "Quader does not accept what ") || !strings.Contains(got.Detail, says) {
			t.Errorf("detail %q", got.Detail)
		}
	})

	// Q-CUR-46470: a verdict of one of Quader's readers is read under every code a format's answer gives it; a code that says more than
	// that something failed keeps its class.
	t.Run("what a reader refuses is Quader's refusal under every wrapper", func(t *testing.T) {
		srv := serve(t, http.StatusOK, "application/octet-stream", "an archive")
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+"/a.tar.gz"); err != nil {
			t.Fatal(err)
		}
		reader := errs.E(errs.Unprocessable, "no_row", "a name stands twice")
		wrap := func(code string, cause error) error {
			return errs.E(errs.UpstreamFailed, code, "The wrapper's words.", errs.WithCause(cause))
		}
		const says = "The reason: a name stands twice."
		for _, c := range []struct {
			name   string
			err    error
			class  remotecuration.FailureClass
			step   remotecuration.FailureStep
			detail string
		}{
			{"under another package", wrap(errs.CodeUpstreamPackageMismatch, reader), remotecuration.ClassContentRefused, remotecuration.StepParse, says},
			{"under an unspecific code", wrap(errs.CodeUpstreamError, reader), remotecuration.ClassContentRefused, remotecuration.StepParse, says},
			{"under two wrappers", wrap(errs.CodeUpstreamFailed, fmt.Errorf("b: %w", wrap(errs.CodeUpstreamError, reader))), remotecuration.ClassContentRefused, remotecuration.StepParse, says},
			{"beside another error", wrap(errs.CodeUpstreamError, errors.Join(errors.New("x"), reader)), remotecuration.ClassContentRefused, remotecuration.StepParse, says},
			{"under the reader's code", wrap(errs.CodeContentRefused, reader), remotecuration.ClassContentRefused, remotecuration.StepParse, "The wrapper's words."},
			{
				"a format's own rule", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "Quader does not read this.", errs.WithOwnRule()),
				remotecuration.ClassContentRefused, remotecuration.StepParse, "Quader does not read this.",
			},
			{"another package with a raw cause", wrap(errs.CodeUpstreamPackageMismatch, errors.New("x")), remotecuration.ClassUpstreamUnexpected, remotecuration.StepStatus, "The wrapper's words."},
			{"an unspecific code with a raw cause", wrap(errs.CodeUpstreamError, errors.New("x")), remotecuration.ClassUpstreamInvalid, remotecuration.StepParse, "The wrapper's words."},
			{"an integrity check", wrap(errs.CodeUpstreamIntegrityMismatch, reader), remotecuration.ClassIntegrity, remotecuration.StepVerify, "The wrapper's words."},
			{"a format's invalid document", wrap(errs.CodeNPMInvalidUpstreamDocument, reader), remotecuration.ClassUpstreamInvalid, remotecuration.StepParse, "The wrapper's words."},
			{"a path that moved", wrap(errs.CodeUpstreamMoved, errors.Join(errs.ErrUpstreamMoved, reader)), remotecuration.ClassUpstreamUnexpected, remotecuration.StepStatus, "The wrapper's words."},
			{"a package of another name now", wrap(errs.CodeUpstreamPackageRenamed, errors.Join(errs.ErrUpstreamMoved, reader)), remotecuration.ClassUpstreamUnexpected, remotecuration.StepStatus, "The wrapper's words."},
		} {
			got := Describe(ctx, c.err)
			if got.Class != c.class || got.Step != c.step || got.Side != c.class.Side() || !strings.Contains(got.Detail, c.detail) {
				t.Errorf("%s: class %s step %s side %s detail %q, want %s at %s with %q", c.name, got.Class, got.Step, got.Side, got.Detail,
					c.class, c.step, c.detail)
			}
			if got.Status != http.StatusOK || !strings.HasPrefix(got.Address, srv.URL) {
				t.Errorf("%s: status %d, address %q: the failure does not name the answer", c.name, got.Status, got.Address)
			}
		}
	})

	t.Run("a 503 a format reports under its own code takes its status's class", func(t *testing.T) {
		srv := serve(t, http.StatusServiceUnavailable, "text/plain", "maintenance")
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+path); err != nil {
			t.Fatal(err)
		}
		got := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The release could not be read."))
		if got.Class != remotecuration.ClassUpstreamError || got.Step != remotecuration.StepStatus || got.Status != 503 ||
			!strings.HasPrefix(got.Address, srv.URL) || got.Recourse(false) != remotecuration.RetryMayPass {
			t.Errorf("class %s step %s status %d address %q recourse %s", got.Class, got.Step, got.Status, got.Address, got.Recourse(false))
		}
		if !strings.Contains(got.Detail, "answered with an error of its own (status 503)") || !strings.Contains(got.Detail, "A later attempt may succeed.") {
			t.Errorf("detail %q", got.Detail)
		}
		// A new step of the attempt (the next file) is not classified by the earlier answer: no answer leaves the code's own row.
		AttemptLogOf(ctx).Begin()
		if got := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "x")); got.Class != remotecuration.ClassUpstreamError ||
			got.Step != remotecuration.StepRequest || got.Status != 0 {
			t.Errorf("after Begin: class %s step %s status %d", got.Class, got.Step, got.Status)
		}
	})

	t.Run("a body cut at 100 of 300 bytes is the connection's, with both counts", func(t *testing.T) {
		target := cutServer(t, 300, 100)
		ctx := WithAttemptLog(context.Background())
		readErr := fetchRecorded(ctx, t, target+"/left-pad/-/left-pad-1.0.0.tgz?token=secret")
		if !errors.Is(readErr, io.ErrUnexpectedEOF) {
			t.Fatalf("the read ended with %v, want unexpected EOF", readErr)
		}
		u, _ := url.Parse(target + "/left-pad/-/left-pad-1.0.0.tgz?token=secret")
		fail := (&Engine{}).classifyError(context.Background(), testRemote(), u, readErr, false)
		got := Describe(ctx, withExchange(fail.err, fail.x))
		if got.Class != remotecuration.ClassNetwork || got.Side != remotecuration.SideConnection || got.Step != remotecuration.StepBody ||
			got.Code != errs.CodeUpstreamBodyShort || got.Received != 100 || got.Expected != 300 || !fail.count {
			t.Errorf("class %s side %s step %s code %s, %d of %d bytes, counted %v", got.Class, got.Side, got.Step, got.Code, got.Received,
				got.Expected, fail.count)
		}
		if got.Recourse(false) != remotecuration.RetryMayPass || !strings.Contains(got.Detail, "(100 of 300 bytes)") {
			t.Errorf("recourse %s, detail %q", got.Recourse(false), got.Detail)
		}
	})

	t.Run("the class of a code", func(t *testing.T) {
		for _, c := range []struct {
			code  string
			kind  errs.Kind
			class remotecuration.FailureClass
			again remotecuration.RetryReason
		}{
			{errs.CodeOllamaSizeInvalid, errs.TooLarge, remotecuration.ClassBound, remotecuration.RetryRepeats},
			{errs.CodeUpstreamTLSFailed, errs.UpstreamFailed, remotecuration.ClassTLS, remotecuration.RetryRepeats},
			{errs.CodeOutboundProxyTLSFailed, errs.UpstreamFailed, remotecuration.ClassTLS, remotecuration.RetryRepeats},
			{errs.CodeUpstreamSSHHostKeyRefused, errs.UpstreamFailed, remotecuration.ClassTLS, remotecuration.RetryRepeats},
			{errs.CodeUpstreamLoop, errs.UpstreamFailed, remotecuration.ClassConfiguration, remotecuration.RetryRepeats},
			{errs.CodeUpstreamSecretUnavailable, errs.UpstreamFailed, remotecuration.ClassConfiguration, remotecuration.RetryRepeats},
			{errs.CodeCertificateHostRefused, errs.Invalid, remotecuration.ClassConfiguration, remotecuration.RetryRepeats},
			{errs.CodeCatalogueAnswerTooLarge, errs.UpstreamFailed, remotecuration.ClassBound, remotecuration.RetryRepeats},
			{errs.CodeDebReleaseInvalid, errs.UpstreamFailed, remotecuration.ClassUpstreamInvalid, remotecuration.RetryRepeats},
			{errs.CodeDebIndexMismatch, errs.UpstreamFailed, remotecuration.ClassIntegrity, remotecuration.RetryRepeats},
			{errs.CodeTerraformUpstreamUnverified, errs.UpstreamFailed, remotecuration.ClassIntegrity, remotecuration.RetryRepeats},
			{errs.CodeTerraformModuleSourceRefused, errs.UpstreamFailed, remotecuration.ClassContentRefused, remotecuration.RetryRepeats},
			{errs.CodeQuotaExceeded, errs.InsufficientStorage, remotecuration.ClassStorage, remotecuration.RetryRepeats},
			{errs.CodeObjectStoreUnavail, errs.Unavailable, remotecuration.ClassStorage, remotecuration.RetryMayPass},
			{errs.CodeNotCachedOnlyIfCached, errs.UpstreamFailed, remotecuration.ClassCircuitOpen, remotecuration.RetryMayPass},
			// An archive a format's reader refuses, by a rule and at a bound, as a pub remote answers it (formats/pub.md R-PUB-016).
			{errs.CodeContentRefused, errs.UpstreamFailed, remotecuration.ClassContentRefused, remotecuration.RetryRepeats},
			{errs.CodeUpstreamItemTooLarge, errs.UpstreamFailed, remotecuration.ClassBound, remotecuration.RetryRepeats},
			// A failure without an answer keeps the code's class (R-CUR-034).
			{errs.CodeUpstreamError, errs.UpstreamFailed, remotecuration.ClassUpstreamError, remotecuration.RetryMayPass},
		} {
			got := Describe(context.Background(), errs.E(c.kind, c.code, "x"))
			if got.Class != c.class || got.Side != c.class.Side() || got.Recourse(false) != c.again {
				t.Errorf("%s: class %s side %s recourse %s, want %s, %s", c.code, got.Class, got.Side, got.Recourse(false), c.class, c.again)
			}
		}
	})

	t.Run("each class says whose it is; a refusal of Quader's is never the upstream's", func(t *testing.T) {
		want := map[remotecuration.FailureSide][]remotecuration.FailureClass{
			remotecuration.SideUpstream: {
				remotecuration.ClassUpstreamNotFound, remotecuration.ClassUpstreamAuth, remotecuration.ClassUpstreamRateLimited,
				remotecuration.ClassUpstreamError, remotecuration.ClassUpstreamUnexpected, remotecuration.ClassUpstreamInvalid, remotecuration.ClassIntegrity,
			},
			remotecuration.SideConnection: {remotecuration.ClassNetwork, remotecuration.ClassTLS},
			remotecuration.SideQuader: {
				remotecuration.ClassEgressDenied, remotecuration.ClassContentRefused, remotecuration.ClassGateRefused,
				remotecuration.ClassCircuitOpen, remotecuration.ClassBound, remotecuration.ClassStorage, remotecuration.ClassInternal,
				remotecuration.ClassConfiguration,
			},
		}
		n := 0
		for side, classes := range want {
			for _, c := range classes {
				n++
				if c.Side() != side {
					t.Errorf("%s: side %s, want %s", c, c.Side(), side)
				}
				f := remotecuration.Failure{Class: c, Side: side, Status: 500}
				if side != remotecuration.SideUpstream && strings.Contains(f.Sentence("registry.example.com", ""), "registry.example.com answered") {
					t.Errorf("%s: Quader's sentence calls it the upstream's answer", c)
				}
			}
		}
		if n != len(remotecuration.FailureClasses()) {
			t.Errorf("%d classes have a side, R-CUR-011 lists %d", n, len(remotecuration.FailureClasses()))
		}
	})
}

// cutServer is a raw HTTP server whose answer announces announced bytes and ends the connection after sent of them.
func cutServer(t *testing.T, announced, sent int) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = http.ReadRequest(bufio.NewReader(c))
			_, _ = fmt.Fprintf(c, "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: %d\r\n\r\n%s", announced,
				strings.Repeat("x", sent))
			_ = c.Close()
		}
	}()
	return "http://" + l.Addr().String()
}
