package formathost

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/workmem"
)

// answeringFormat is a fetching format whose route answers a copy's read with read.
type answeringFormat struct {
	fetchingFormat
	read formats.HandlerFunc
}

func (answeringFormat) Remote() formats.RemoteAdapter { return typedRemote{} }

func (f answeringFormat) Match(string, string) (*formats.Route, formats.Params, error) {
	return &formats.Route{Handler: f.read}, nil, nil
}

// holdingEngine is a remote engine whose cache holds the file as an item or as a document, or does not, or cannot say.
type holdingEngine struct {
	RemoteEngine
	stored, document bool
	err              error
}

func (e holdingEngine) EntryState(context.Context, int64, string) (proxy.EntryState, error) {
	return proxy.EntryState{Stored: e.document}, nil
}

func (e holdingEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, e.stored, e.err
}

// answers is a route that ends with err.
func answers(err error) formats.HandlerFunc {
	return func(context.Context, *formats.Request, http.ResponseWriter) error { return err }
}

// copyFetch runs the seam's fetch of a file over read and eng.
func copyFetch(t *testing.T, ctx context.Context, read formats.HandlerFunc, eng holdingEngine) (bool, error) {
	t.Helper()
	matched := 0
	find := func(string) (formats.Format, bool) {
		return answeringFormat{fetchingFormat{matched: &matched}, read}, true
	}
	h, err := New(Options{Runner: nopRunner{}, Decider: &fakeDecider{}, Items: (*items.Store)(nil), Packages: mustPackages(t), Engine: eng, Formats: find})
	if err != nil {
		t.Fatal(err)
	}
	source := backgroundTestRepo(t, "4", "2")
	source.Format = "named"
	return NewFilesSeam(func() (formats.Host, error) { return h, nil }, Deps{Formats: find}).CopyFetch(ctx, source, nil, authz.Subject{}, files.CopyWant{Path: "a/1.0.0"})
}

// TestR_STOR_019_ACopysFailedFetchSaysWhoseItWasAndWhetherACopyCanHelp: a copy's fetch that failed refuses the unit with the format's
// code, the format's sentence of what the copy lacks, the cause's words and whether another copy can help, and with the failure a
// download of the file would have (class, side, step, code, status, wait, bound): the upstream's, the connection's and Quader's own, for
// a code of a client's own read by its kind (a rule repeats, a limit passes with its time), an offline remote as repeating, an internal
// error without its text. Neither the text nor the member names an address or a host, and "upstream" stands in no refusal of Quader's.
// Unit tier, a route that returns each error, no upstream, milliseconds.
func TestR_STOR_019_ACopysFailedFetchSaysWhoseItWasAndWhetherACopyCanHelp(t *testing.T) {
	const again, repeats = "Copy it again later.", "Copying it again ends the same until that is changed."
	exchange := func(step remotecuration.FailureStep, status int) errs.Option {
		return errs.WithCause(&proxy.Exchange{Step: step, Address: "https://registry.example.org/a/1.0.0", Status: status, Excerpt: "from-the-body"})
	}
	target, err := url.Parse("https://elsewhere.example.net/a")
	if err != nil {
		t.Fatal(err)
	}
	may, never := remotecuration.RetryMayPass, remotecuration.RetryRepeats
	for _, tc := range []struct {
		name   string
		err    error
		class  remotecuration.FailureClass
		side   remotecuration.FailureSide
		step   remotecuration.FailureStep
		code   string
		status int
		wait   int
		retry  remotecuration.RetryReason
		words  string
	}{
		{
			"the upstream's error", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of main/npm-remote answered 502.", exchange(remotecuration.StepStatus, 502)),
			remotecuration.ClassUpstreamError, remotecuration.SideUpstream, remotecuration.StepStatus, errs.CodeUpstreamError, 502, 0, may, "The upstream of main/npm-remote answered 502. " + again,
		},
		{
			"the upstream's rate limit with its time", errs.E(errs.Unavailable, errs.CodeUpstreamRateLimited, "The upstream of main/npm-remote limits the rate of requests.",
				exchange(remotecuration.StepStatus, 429), errs.WithRetryAfter(30*time.Second)),
			remotecuration.ClassUpstreamRateLimited, remotecuration.SideUpstream, remotecuration.StepStatus, errs.CodeUpstreamRateLimited, 429, 30, may, "limits the rate of requests. Copy it again in 30 s.",
		},
		{
			"refused credentials", errs.E(errs.UpstreamFailed, errs.CodeUpstreamAuthFailed, "x", exchange(remotecuration.StepStatus, 401)),
			remotecuration.ClassUpstreamAuth, remotecuration.SideUpstream, remotecuration.StepStatus, errs.CodeUpstreamAuthFailed, 401, 0, never, "check the remote's credentials. " + repeats,
		},
		{
			"a host the upstream named", errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "The upstream redirected to the host elsewhere.example.net.",
				errs.WithCause(&upstream.RefusedTarget{Address: target.String()})),
			remotecuration.ClassUpstreamUnexpected, remotecuration.SideUpstream, remotecuration.StepStatus, errs.CodeForeignHostDenied, 0, 0, never, "so no request went there. " + repeats,
		},
		{
			"no connection", errs.E(errs.UpstreamFailed, errs.CodeUpstreamUnreachable, "The upstream of main/npm-remote could not be reached.", exchange(remotecuration.StepConnect, 0)),
			remotecuration.ClassNetwork, remotecuration.SideConnection, remotecuration.StepConnect, errs.CodeUpstreamUnreachable, 0, 0, may, "could not be reached. " + again,
		},
		{
			"a certificate, in words without its host", errs.E(errs.UpstreamFailed, errs.CodeTLSUntrusted, "The certificate of registry.example.org is not trusted.", exchange(remotecuration.StepTLS, 0)),
			remotecuration.ClassTLS, remotecuration.SideConnection, remotecuration.StepTLS, errs.CodeTLSUntrusted, 0, 0, never, "The TLS certificate of the upstream is not trusted by this installation",
		},
		{
			"words that name the upstream's host", errs.E(errs.UpstreamTimeout, errs.CodeUpstreamTimeout, "registry.example.org did not answer in time.", exchange(remotecuration.StepRequest, 0)),
			remotecuration.ClassNetwork, remotecuration.SideConnection, remotecuration.StepRequest, errs.CodeUpstreamTimeout, 0, 0, may, "The connection to the upstream failed at the step request",
		},
		{
			"an offline remote", errs.E(errs.NotFound, errs.CodeNotCachedOffline, "main/npm-remote is offline and the item is not in its cache."),
			remotecuration.ClassCircuitOpen, remotecuration.SideQuader, remotecuration.StepRequest, errs.CodeNotCachedOffline, 0, 0, never,
			"main/npm-remote is offline and the item is not in its cache. No request was sent. " + repeats,
		},
		{
			"a caller who may not fetch", errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "The caller may read main/npm-remote but not bring new content into its cache."),
			remotecuration.ClassGateRefused, remotecuration.SideQuader, remotecuration.StepGate, errs.CodePopulateNotPermitted, 0, 0, never, "not bring new content into its cache. " + repeats,
		},
		{
			"a delivery rule", errs.E(errs.Forbidden, errs.CodeNotAllowedInRepository, "main/npm-remote does not deliver a."),
			remotecuration.ClassGateRefused, remotecuration.SideQuader, remotecuration.StepGate, errs.CodeNotAllowedInRepository, 0, 0, never, "does not deliver a. " + repeats,
		},
		{
			"the caller's own limit with its time", errs.E(errs.RateLimited, errs.CodeDownloadLimitReached, "The download limit is reached.", errs.WithRetryAfter(time.Minute)),
			remotecuration.ClassBound, remotecuration.SideQuader, remotecuration.StepRequest, errs.CodeDownloadLimitReached, 0, 60, may, "The download limit is reached. Copy it again in 60 s.",
		},
		{
			"no room for the transfer", errs.E(errs.Unavailable, errs.CodeUnavailable, "The replica has no room for the file now.", errs.WithRetryAfter(4500*time.Millisecond)),
			remotecuration.ClassInternal, remotecuration.SideQuader, remotecuration.StepRequest, errs.CodeUnavailable, 0, 5, may, "Copy it again in 5 s.",
		},
		{
			"no memory free to read it", &proxy.BackgroundWait{Reason: proxy.WaitServerBusy, After: 5 * time.Second},
			remotecuration.ClassInternal, remotecuration.SideQuader, remotecuration.StepParse, errs.CodeServerBusy, 0, 5, may, "This server had no memory free to read the file.",
		},
		{
			"a client's download took the turn", proxy.ErrPreempted,
			remotecuration.ClassInternal, remotecuration.SideQuader, remotecuration.StepRequest, remotecuration.CodePreempted, 0, 0, may, "Clients' downloads took the turn of the copy's request. " + again,
		},
		{
			"an internal error", errs.E(errs.Internal, errs.CodeInternal, "relation held does not exist"),
			remotecuration.ClassInternal, remotecuration.SideQuader, remotecuration.StepRequest, errs.CodeInternal, 0, 0, may, "The fetch failed inside Quader; an administrator finds why in the server's log by the trace ID. " + again,
		},
		{
			"an error of no shape", errors.New("dial postgres.example.org: broken pipe"),
			remotecuration.ClassInternal, remotecuration.SideQuader, remotecuration.StepRequest, errs.CodeInternal, 0, 0, may, "The fetch failed inside Quader",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}}))
			found, err := copyFetch(t, ctx, answers(tc.err), holdingEngine{})
			refused := (*files.CopyFetchRefused)(nil)
			if found || !errors.As(err, &refused) {
				t.Fatalf("found %v, %v", found, err)
			}
			want := items.CopyFetchFailure{
				Class: tc.class, Side: tc.side, Step: tc.step, Code: tc.code, Status: tc.status, RetryAfter: tc.wait,
				Retry: items.CopyFetchRetry{Decision: remotecuration.RetryNone, Reason: tc.retry}, Trace: observability.RequestID(ctx),
			}
			if refused.Fetch != want {
				t.Errorf("the failure\n%+v, want\n%+v", refused.Fetch, want)
			}
			if refused.Code != errs.CodeConflict || !strings.HasPrefix(refused.Text, "The copy lacks a/1.0.0. ") || !strings.Contains(refused.Text, tc.words) {
				t.Errorf("%s: %s, want it to say %q", refused.Code, refused.Text, tc.words)
			}
			b, err := json.Marshal(items.CopyMessage{Text: refused.Text, Fetch: &refused.Fetch})
			if err != nil {
				t.Fatal(err)
			}
			for _, no := range []string{"example.", "://", "from-the-body", "postgres", "relation"} {
				if strings.Contains(string(b), no) {
					t.Errorf("the message holds %q: %s", no, b)
				}
			}
			if tc.side == remotecuration.SideQuader && strings.Contains(refused.Text, "upstream") {
				t.Errorf("a refusal of Quader's names the upstream: %s", refused.Text)
			}
		})
	}
	t.Run("a refusal of access the format read keeps the format's words", func(t *testing.T) {
		d := remotecuration.Failure{Class: remotecuration.ClassUpstreamAuth, Code: errs.CodeForbidden, Status: 403}
		if got := copyFetchWords(d, errs.E(errs.Forbidden, errs.CodeForbidden, "The account must accept the conditions."), ""); got != "The account must accept the conditions." {
			t.Errorf("the words are %q", got)
		}
	})
	t.Run("a bound of Quader's own", func(t *testing.T) {
		_, err := copyFetch(t, t.Context(), answers(errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "x", errs.WithBound(errs.BoundInstallationDocumentBytes, 10, 20))), holdingEngine{})
		refused := (*files.CopyFetchRefused)(nil)
		if !errors.As(err, &refused) || refused.Fetch.Bound == nil || refused.Fetch.Bound.Limit != 10 || refused.Fetch.Bound.Value != 20 ||
			refused.Fetch.Side != remotecuration.SideQuader ||
			!strings.Contains(refused.Text, "Quader does not take this: a document this installation limits is 20 bytes, more than the 10 bytes it reads.") {
			t.Errorf("%v", err)
		}
	})
}

// TestR_STOR_019_ACopyTheChecksumPolicyStopsNamesThePolicy: a file the remote's checksum policy refuses to ask for, because the upstream
// announces no digest to hold it to, is refused by Quader and not by the upstream, whose every next copy ends the same; the sentence names
// the policy. Unit tier, no upstream, microseconds.
func TestR_STOR_019_ACopyTheChecksumPolicyStopsNamesThePolicy(t *testing.T) {
	const why = "The checksum policy of the remote requires a SHA-256 the upstream announces, and its index names none for the chart, so Quader did not ask for the file."
	_, err := copyFetch(t, t.Context(), answers(errs.E(errs.UpstreamFailed, errs.CodeUpstreamDigestMissing, why)), holdingEngine{})
	refused := (*files.CopyFetchRefused)(nil)
	if !errors.As(err, &refused) {
		t.Fatal(err)
	}
	if f := refused.Fetch; f.Class != remotecuration.ClassGateRefused || f.Side != remotecuration.SideQuader || f.Step != remotecuration.StepGate ||
		f.Retry.Reason != remotecuration.RetryRepeats {
		t.Errorf("the failure %+v, want a gate of Quader's that repeats", f)
	}
	if !strings.Contains(refused.Text, why+" Copying it again ends the same until that is changed.") {
		t.Errorf("the text %q does not name the policy", refused.Text)
	}
}

// TestR_STOR_019_ACopysFetchIsDoneWhenTheRemoteHoldsTheFile: whatever the read answered, the fetch is done exactly when the remote holds
// the file afterwards: a stored file that is held back is the source gates' to refuse, and a read that ended well and left nothing is a
// refusal, as is a transfer the engine cut, which must not end the copy's request; the upstream's 404 alone says that there is no such
// file; a caller who went away gets no refusal. Unit tier, no upstream, milliseconds.
func TestR_STOR_019_ACopysFetchIsDoneWhenTheRemoteHoldsTheFile(t *testing.T) {
	held := errs.E(errs.Unavailable, errs.CodeMalwareCheckPending, "The file is still being checked.")
	missing, lost := errs.UpstreamMissing(), errs.E(errs.Unavailable, errs.CodeContentUnavailable, "The stored copy cannot be read.")
	writes := func(status int) formats.HandlerFunc {
		return func(_ context.Context, _ *formats.Request, w http.ResponseWriter) error {
			w.WriteHeader(status)
			return nil
		}
	}
	for _, tc := range []struct {
		name  string
		read  formats.HandlerFunc
		eng   holdingEngine
		found bool
		code  string // the cause's, "" for no refusal
	}{
		{"fetched and stored", answers(nil), holdingEngine{stored: true}, true, ""},
		{"fetched and stored as a document", answers(nil), holdingEngine{document: true}, true, ""},
		{"stored and held back", answers(held), holdingEngine{stored: true}, true, ""},
		{"stored and hidden", answers(errs.NotFoundBecause("a rule")), holdingEngine{stored: true}, true, ""},
		{"answered and not stored", answers(nil), holdingEngine{}, false, errs.CodeObjectStoreUnavail},
		{"stored and lost", answers(nil), holdingEngine{err: lost}, false, errs.CodeContentUnavailable},
		{"the upstream's 404", answers(missing), holdingEngine{}, false, ""},
		{"a 404 the route wrote", writes(http.StatusNotFound), holdingEngine{}, false, ""},
		{"a 404 of a file nobody can look up", writes(http.StatusNotFound), holdingEngine{err: lost}, false, errs.CodeContentUnavailable},
		{"an error the route wrote", writes(http.StatusTeapot), holdingEngine{}, false, errs.CodeInternal},
		{"a cut transfer", func(context.Context, *formats.Request, http.ResponseWriter) error { panic(http.ErrAbortHandler) }, holdingEngine{}, false, errs.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, err := copyFetch(t, t.Context(), tc.read, tc.eng)
			refused, code := (*files.CopyFetchRefused)(nil), ""
			if errors.As(err, &refused) {
				code = refused.Fetch.Code
			}
			if found != tc.found || code != tc.code || (tc.code == "") != (err == nil) {
				t.Errorf("found %v, %v; want %v and the cause %q", found, err, tc.found, tc.code)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := copyFetch(t, ctx, answers(held), holdingEngine{stored: true}); !errors.Is(err, context.Canceled) {
		t.Errorf("a caller who went away: %v", err)
	}
}

// TestR_STOR_036_ACopyOfAFileAFullStoreRefusedRepeats: a file the source remote fetched and a full object store refused is the store's 507,
// which the next copy meets as well; one the store could not be asked about may be copied later. Unit tier, no store, microseconds.
func TestR_STOR_036_ACopyOfAFileAFullStoreRefusedRepeats(t *testing.T) {
	source := backgroundTestRepo(t, "4", "2")
	for _, tc := range []struct {
		name  string
		cause error
		code  string
		retry remotecuration.RetryReason
	}{
		{"full", blob.MapStoreError(&object.StoreError{Kind: object.KindFull}), errs.CodeQuotaExceeded, remotecuration.RetryRepeats},
		{"unavailable", errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "x"), errs.CodeObjectStoreUnavail, remotecuration.RetryMayPass},
		{"unknown", nil, errs.CodeObjectStoreUnavail, remotecuration.RetryMayPass},
	} {
		_, f := copyFetchFailure(t.Context(), notKept(source, tc.cause))
		if f.Code != tc.code || f.Class != remotecuration.ClassStorage || f.Side != remotecuration.SideQuader || f.Retry.Reason != tc.retry {
			t.Errorf("%s: %+v, want %s and %s", tc.name, f, tc.code, tc.retry)
		}
	}
}

// TestR_ARCH_005_ACopysReadGivesBackWhatItCharged: what the format reads for one file a copy fetches is charged while it is fetched, and is
// given back before the next, in a request and in a job's run. Unit tier, microseconds, a charge is a number.
func TestR_ARCH_005_ACopysReadGivesBackWhatItCharged(t *testing.T) {
	var l formattest.WorkLedger
	read := func(ctx context.Context, _ *formats.Request, _ http.ResponseWriter) error {
		return workmem.Hold(ctx, 10)
	}
	if found, err := copyFetch(t, l.In(t.Context()), read, holdingEngine{stored: true}); err != nil || !found {
		t.Fatal(found, err)
	}
	if l.Charged != 10 || l.Held != 0 {
		t.Errorf("charged %d, %d of it held after the file; want 10 and 0", l.Charged, l.Held)
	}
}
