package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-CUR-035, Q-CUR-313: an attempt's failure keeps what the attempt saw (the plan's last answer and the failing file's, the trace of
// the run) and nothing of what Quader sent, within 8 KiB. Unit tier, milliseconds: httptest answers of a few hundred bytes, recorded
// as the engine records them.

// exchangeRecorded sends req through the attempt's recorder of its context and reads the answer whole, as the engine's spool does.
func exchangeRecorded(t *testing.T, req *http.Request) {
	t.Helper()
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body = recordAnswer(req.Context(), req.Method, req.URL, resp, start)
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.ReadAll(resp.Body); err != nil {
		t.Fatal(err)
	}
}

// failureJSON is the failure as the row's column keeps it.
func failureJSON(t *testing.T, f remotecuration.Failure) string {
	t.Helper()
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestR_CUR_035_AnAttemptRecordsItsExchanges(t *testing.T) {
	t.Run("the plan's document and the file's request; a redirect to a signed address keeps the address without its query and the host", func(t *testing.T) {
		cdn := serve(t, http.StatusServiceUnavailable, "text/plain", "the edge is down")
		cdnURL, _ := url.Parse(cdn.URL)
		origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, ".tgz") {
				http.Redirect(w, r, cdn.URL+"/blobs/abc?X-Amz-Signature=sig0123&X-Amz-Credential=cred0123", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"left-pad","versions":{"1.0.0":{}}}`))
		}))
		t.Cleanup(origin.Close)

		traceID := trace.TraceID{0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6, 0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36}
		ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: traceID, SpanID: trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		}))
		ctx = WithAttemptLog(ctx)
		plan, _ := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL+"/left-pad?write=tok0123", nil)
		exchangeRecorded(t, plan)
		AttemptLogOf(ctx).Begin()
		file, _ := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL+"/left-pad/-/left-pad-1.0.0.tgz", nil)
		exchangeRecorded(t, file)

		got := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The tarball could not be read."))
		if got.Class != remotecuration.ClassUpstreamError || got.Status != http.StatusServiceUnavailable {
			t.Fatalf("class %s status %d, want upstream_error 503", got.Class, got.Status)
		}
		if len(got.Exchanges) != 2 {
			t.Fatalf("exchanges %+v, want the plan's and the file's", got.Exchanges)
		}
		p, f := got.Exchanges[0], got.Exchanges[1]
		if p.Role != remotecuration.ExchangePlan || p.Method != http.MethodGet || p.Address != origin.URL+"/left-pad" || p.Status != http.StatusOK ||
			p.ContentType != "application/json" || p.Received == 0 || p.AnsweredHost != "" {
			t.Errorf("the plan's exchange %+v", p)
		}
		if f.Role != remotecuration.ExchangeFile || f.Address != origin.URL+"/left-pad/-/left-pad-1.0.0.tgz" ||
			f.Status != http.StatusServiceUnavailable || f.AnsweredHost != cdnURL.Host || f.Received != int64(len("the edge is down")) {
			t.Errorf("the file's exchange %+v", f)
		}
		if got.Trace != traceID.String() {
			t.Errorf("trace %q, want the run's %s", got.Trace, traceID)
		}
		doc := failureJSON(t, got)
		for _, secret := range []string{"sig0123", "cred0123", "tok0123", "?"} {
			if strings.Contains(doc, secret) {
				t.Errorf("the failure keeps %q: %s", secret, doc)
			}
		}
	})

	t.Run("a refused document's excerpt cuts the query of every address in it before the scrub", func(t *testing.T) {
		page := `<html><a href="https://cdn.example/blobs/abc?X-Amz-Signature=sig4567&X-Amz-Date=20261221">mirror</a>` +
			` {"tarball":"https:\/\/cdn.example\/t.tgz?sv=2026&sig=az4567"} <a href='https://cdn.example/plain'>plain</a></html>`
		srv := serve(t, http.StatusOK, "text/html", page)
		ctx := WithAttemptLog(context.Background())
		if err := fetchRecorded(ctx, t, srv.URL+"/left-pad"); err != nil {
			t.Fatal(err)
		}
		got := Describe(ctx, asUpstreamError(errors.New("invalid character '<' looking for beginning of value")))
		if got.Class != remotecuration.ClassUpstreamInvalid {
			t.Fatalf("class %s, want upstream_invalid", got.Class)
		}
		// A format's own code of a refused document keeps the same answer and excerpt.
		own := Describe(ctx, errs.E(errs.UpstreamFailed, errs.CodeNPMInvalidUpstreamDocument, "The upstream package document is not valid."))
		if own.Class != remotecuration.ClassUpstreamInvalid || own.Status != http.StatusOK || own.Excerpt != got.Excerpt || own.Received != int64(len(page)) {
			t.Errorf("npm_invalid_upstream_document: class %s, status %d, %d bytes, excerpt %q", own.Class, own.Status, own.Received, own.Excerpt)
		}
		for _, want := range []string{"https://cdn.example/blobs/abc?…", `https:\/\/cdn.example\/t.tgz?…`, "https://cdn.example/plain'"} {
			if !strings.Contains(got.Excerpt, want) {
				t.Errorf("the excerpt lacks %q: %q", want, got.Excerpt)
			}
		}
		for _, secret := range []string{"sig4567", "20261221", "az4567", "sv=2026"} {
			if strings.Contains(got.Excerpt, secret) {
				t.Errorf("the excerpt keeps %q: %q", secret, got.Excerpt)
			}
		}
	})

	t.Run("no header, cookie, token, body or query of the request reaches what the row keeps", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Set-Cookie", "upstream-session=cookie9876")
			w.Header().Set("X-Upstream-Token", "answer9876")
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusBadGateway)
			// An error page that echoes the address it was asked, query and all.
			_, _ = w.Write([]byte("bad gateway for http://" + r.Host + r.URL.RequestURI()))
		}))
		t.Cleanup(srv.Close)
		ctx := WithAttemptLog(context.Background())
		AttemptLogOf(ctx).Begin()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/left-pad?access_token=query9876",
			strings.NewReader(`{"password":"body9876"}`))
		req.Header.Set("Authorization", "Bearer header9876")
		req.Header.Set("Cookie", "session=cookie1234")
		req.Header.Set("X-Api-Key", "key9876")
		exchangeRecorded(t, req)
		// The engine's failed exchange carries the excerpt of the answer, as fetch.go reads it.
		x := Exchange{
			Step: remotecuration.StepStatus, Address: addressOf(req.URL), Status: http.StatusBadGateway,
			Excerpt: cleanExcerpt([]byte("bad gateway for " + req.URL.String())),
		}
		got := Describe(ctx, withExchange(errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream failed."), x))
		if len(got.Exchanges) != 1 || got.Exchanges[0].Method != http.MethodPost || got.Exchanges[0].Status != http.StatusBadGateway {
			t.Fatalf("exchanges %+v", got.Exchanges)
		}
		doc := failureJSON(t, got)
		for _, secret := range []string{"header9876", "cookie1234", "cookie9876", "answer9876", "key9876", "body9876", "password", "query9876", "access_token"} {
			if strings.Contains(doc, secret) {
				t.Errorf("the failure keeps %q: %s", secret, doc)
			}
		}
		if got.Headers != nil {
			t.Errorf("headers %v: only a rate limit's are kept", got.Headers)
		}
	})

	t.Run("the failure stays within 8 KiB with an excerpt and ten earlier attempts; the excerpt goes first, then the oldest", func(t *testing.T) {
		at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
		earlier := make([]remotecuration.EarlierAttempt, remotecuration.FailureMaxEarlier)
		for i := range earlier {
			earlier[i] = remotecuration.EarlierAttempt{
				Attempt: 10 - i, At: at, Class: remotecuration.ClassUpstreamError,
				Step: remotecuration.StepStatus, Code: "upstream_error", Status: 503, Side: remotecuration.SideUpstream,
			}
		}
		for _, pathBytes := range []int{40, 1500, 2600, 9000} {
			addr := "https://registry.example/" + strings.Repeat("p", pathBytes)
			f := remotecuration.Failure{
				Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus,
				Code: "upstream_error", Address: addr, File: strings.Repeat("f", pathBytes), Status: 503,
				Excerpt: strings.Repeat("e", 512), Detail: "registry.example answered with an error of its own (status 503).",
				Exchanges: []remotecuration.FailureExchange{
					{Role: remotecuration.ExchangePlan, Method: "GET", Address: addr, Status: 200},
					{Role: remotecuration.ExchangeFile, Method: "GET", Address: addr, Status: 503},
				},
				Trace: strings.Repeat("a", 32), Job: "0193f3c4-7e00-7000-8000-000000000001", Earlier: append([]remotecuration.EarlierAttempt(nil), earlier...),
				Attempt: 11, At: at,
			}
			f.Fit()
			doc := failureJSON(t, f)
			if len(doc) > remotecuration.FailureMaxBytes {
				t.Errorf("a path of %d bytes: %d bytes, more than 8 KiB", pathBytes, len(doc))
			}
			if f.Excerpt != "" && len(f.Earlier) != remotecuration.FailureMaxEarlier {
				t.Errorf("a path of %d bytes: the excerpt stayed while %d earlier attempts went", pathBytes, remotecuration.FailureMaxEarlier-len(f.Earlier))
			}
			for i, e := range f.Earlier {
				if e.Attempt != 10-i {
					t.Errorf("a path of %d bytes: earlier[%d] is attempt %d, the newest are kept", pathBytes, i, e.Attempt)
				}
			}
			if pathBytes == 40 && (f.Excerpt == "" || len(f.Earlier) != remotecuration.FailureMaxEarlier) {
				t.Errorf("a small failure lost its excerpt or earlier attempts: %s", doc)
			}
		}
	})
}
