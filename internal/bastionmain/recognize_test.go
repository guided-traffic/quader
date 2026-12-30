package bastionmain

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/errs"
)

const (
	tokValid   = "qdr_bst_validvalidvalidvalidvalidvalid"
	tokRevoked = "qdr_bst_revokedrevokedrevokedrevokedrevoked"
	tokStore   = "qdr_bst_storefailurestorefailurestore"
	pat        = "qdr_pat_0123456789012345678901234567890123"
)

// fakeTokens is the TokenAuthenticator of the tests. Like the token service, it asks the throttle of the request
// only for a token it does not hold (tokValid is held) and then refuses without a lookup.
type fakeTokens struct {
	calls int
	reqs  []AuthRequest
}

func (f *fakeTokens) Authenticate(ctx context.Context, raw string, req AuthRequest) (BastionToken, error) {
	f.calls++
	f.reqs = append(f.reqs, req)
	if raw != tokValid && req.Throttle != nil && req.Throttle.Exceeded(ctx) {
		return BastionToken{}, ErrThrottled
	}
	switch raw {
	case tokValid:
		return BastionToken{
			TokenID: "0192f1c4-0000-7000-8000-000000000001", Hint: "vali", BastionID: "0192f1c4-0000-7000-8000-0000000000b1",
			Name: "partners", ExpiresAt: time.Date(2027, 11, 2, 0, 0, 0, 0, time.UTC),
		}, nil
	case tokStore:
		return BastionToken{}, errors.New("connection refused")
	}
	return BastionToken{}, ErrTokenInvalid
}

// run sends r through the stage and returns the answer and what the handler behind it saw.
func run(t *testing.T, o RecognizeOptions, r *http.Request) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	if o.Problem == nil {
		o.Problem = func(w http.ResponseWriter, r *http.Request, err error) { errs.Write(w, r, err, "req-1", nil) }
	}
	if o.Formats == nil {
		o.Formats = maintest.Formats
	}
	var seen *http.Request
	h := Recognize(o)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r
		w.WriteHeader(http.StatusOK)
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w, seen
}

func forwarded(path string, hdr ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	return r
}

// unescaped is the decoded form of an escaped path, as the server's request parser gives it.
func unescaped(path string) string {
	p, err := url.PathUnescape(path)
	if err != nil {
		return path
	}
	return p
}

func version() string { return strconv.Itoa(iface.InterfaceVersion) }

func problem(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := w.Header().Get("Content-Type"); ct != errs.ProblemContentType {
		t.Fatalf("Content-Type = %q, want %q", ct, errs.ProblemContentType)
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %s: %v", w.Body, err)
	}
	return m
}

// TestR_BAS_008_ARevokedBastionTokenAnswersAProblemOnAPackageRoute: the first acceptance criterion of R-BAS-008.
func TestR_BAS_008_ARevokedBastionTokenAnswersAProblemOnAPackageRoute(t *testing.T) {
	m, _ := NewMetrics(nil)
	w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Metrics: m},
		forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, "Bearer "+tokRevoked, iface.HeaderInterface, version()))
	if w.Code != http.StatusUnauthorized || seen != nil {
		t.Fatalf("status %d, handler reached: %v", w.Code, seen != nil)
	}
	if got := problem(t, w)["code"]; got != errs.CodeBastionTokenInvalid {
		t.Errorf("code = %v", got)
	}
	if !strings.Contains(w.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("WWW-Authenticate = %q", w.Header().Get("WWW-Authenticate"))
	}
}

// TestR_BAS_008_ATokenOfAnotherTypeLeavesTheRequestOrdinary: a valid token of another type in
// Quader-Bastion-Authorization is ignored; no Recognition, no interface header; so is every other Quader-Bastion-*
// header without a valid token.
func TestR_BAS_008_ATokenOfAnotherTypeLeavesTheRequestOrdinary(t *testing.T) {
	tokens := &fakeTokens{}
	for name, r := range map[string]*http.Request{
		"a personal access token":     forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, "Bearer "+pat, iface.HeaderInterface, version(), iface.HeaderReplica, "pod-1"),
		"no Bastion token":            forwarded("/api/npm/web/npm-all/lodash", iface.HeaderInterface, version(), iface.HeaderReplica, "pod-1"),
		"another scheme":              forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, "Basic "+tokValid),
		"a bare token":                forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, tokValid),
		"an empty value":              forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, ""),
		"a PAT on an interface route": forwarded(iface.PathHandshake, "Authorization", "Bearer "+pat, iface.HeaderInterface, version()),
	} {
		t.Run(name, func(t *testing.T) {
			w, seen := run(t, RecognizeOptions{Tokens: tokens}, r)
			if w.Code != http.StatusOK || seen == nil {
				t.Fatalf("status %d, handler reached: %v", w.Code, seen != nil)
			}
			if _, ok := RecognitionFrom(seen.Context()); ok {
				t.Error("the request carries a Recognition")
			}
			if got := w.Header().Get(iface.HeaderInterface); got != "" {
				t.Errorf("an ordinary request's answer carries %s: %q", iface.HeaderInterface, got)
			}
		})
	}
	if tokens.calls != 0 {
		t.Errorf("the authenticator was asked %d times for credentials that are no Bastion token", tokens.calls)
	}
}

func TestR_BAS_008_AValidTokenRecognizesTheRequest(t *testing.T) {
	t.Run("a forwarded request keeps the caller's credential and loses the Bastion token", func(t *testing.T) {
		r := forwarded("/api/npm/web/npm-all/lodash",
			iface.HeaderAuthorization, "bearer "+tokValid, iface.HeaderInterface, version(), iface.HeaderReplica, "quader-bastion-7d9c-x2k4q",
			"Authorization", "Bearer caller-credential")
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, r)
		if seen == nil {
			t.Fatalf("not served: %d %s", w.Code, w.Body)
		}
		rec, ok := RecognitionFrom(seen.Context())
		if !ok {
			t.Fatal("no Recognition")
		}
		want := Recognition{
			Bastion: "partners", BastionID: "0192f1c4-0000-7000-8000-0000000000b1", TokenID: "0192f1c4-0000-7000-8000-000000000001",
			TokenExpiresAt: time.Date(2027, 11, 2, 0, 0, 0, 0, time.UTC), Interface: iface.InterfaceVersion, Replica: "quader-bastion-7d9c-x2k4q",
		}
		if rec != want {
			t.Errorf("Recognition = %+v, want %+v", rec, want)
		}
		if got := seen.Header.Get("Authorization"); got != "Bearer caller-credential" {
			t.Errorf("the caller's Authorization = %q", got)
		}
		if got := seen.Header.Get(iface.HeaderAuthorization); got != "" {
			t.Errorf("the Bastion token reaches the stages behind: %q", got)
		}
		if got := r.Header.Get(iface.HeaderAuthorization); got == "" {
			t.Error("the stage changed the request it was given (the outer stages log it)")
		}
		if got := w.Header().Get(iface.HeaderInterface); got != version() {
			t.Errorf("%s = %q", iface.HeaderInterface, got)
		}
	})

	t.Run("an interface route takes the token out of Authorization", func(t *testing.T) {
		w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version()))
		if seen == nil {
			t.Fatalf("not served: %d %s", w.Code, w.Body)
		}
		rec, _ := RecognitionFrom(seen.Context())
		if !rec.Route || seen.Header.Get("Authorization") != "" {
			t.Errorf("route %v, Authorization %q", rec.Route, seen.Header.Get("Authorization"))
		}
	})

	t.Run("the replica name is clipped and holds no control characters", func(t *testing.T) {
		r := forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version())
		r.Header.Set(iface.HeaderReplica, "pod\x01"+strings.Repeat("é", 300))
		_, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, r)
		rec, _ := RecognitionFrom(seen.Context())
		if len(rec.Replica) > maxReplicaName || strings.ContainsRune(rec.Replica, 1) || !strings.HasPrefix(rec.Replica, "pod") {
			t.Errorf("replica = %q (%d bytes)", rec.Replica, len(rec.Replica))
		}
	})
}

// TestR_BAS_059_OnlyARecognizedGetSaysItIsForAHead: the statement that a forwarded GET answers a HEAD (Q-BAS-479) is the
// Recognition's on a recognized GET with the one value the interface names, and nothing anywhere else: on a HEAD, with another
// value, on an interface route or on an ordinary request it is none; no stage behind the recognition sees the header. Headers only.
func TestR_BAS_059_OnlyARecognizedGetSaysItIsForAHead(t *testing.T) {
	bst := []string{iface.HeaderAuthorization, "Bearer " + tokValid, iface.HeaderInterface, version()}
	head := forwarded("/v2/web/docker-local/app/manifests/1", append(bst, iface.HeaderForHead, iface.ForHeadValue)...)
	head.Method = http.MethodHead
	for name, c := range map[string]struct {
		r    *http.Request
		want bool
	}{
		"a recognized GET":         {forwarded("/v2/web/docker-local/app/manifests/1", append(bst, iface.HeaderForHead, iface.ForHeadValue)...), true},
		"a recognized GET without": {forwarded("/v2/web/docker-local/app/manifests/1", bst...), false},
		"another value":            {forwarded("/v2/web/docker-local/app/manifests/1", append(bst, iface.HeaderForHead, "yes")...), false},
		"a recognized HEAD":        {head, false},
		"an interface route":       {forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version(), iface.HeaderForHead, iface.ForHeadValue), false},
		"an ordinary request":      {forwarded("/v2/web/docker-local/app/manifests/1", iface.HeaderForHead, iface.ForHeadValue), false},
		"a token of another type":  {forwarded("/v2/web/docker-local/app/manifests/1", iface.HeaderAuthorization, "Bearer "+pat, iface.HeaderForHead, iface.ForHeadValue), false},
	} {
		t.Run(name, func(t *testing.T) {
			w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, c.r)
			if seen == nil {
				t.Fatalf("not served: %d %s", w.Code, w.Body)
			}
			if got := StatesForHead(seen.Context()); got != c.want {
				t.Errorf("StatesForHead = %v, want %v", got, c.want)
			}
			// Before a route is known the statement holds for nothing (Q-BAS-482).
			if ForHead(seen.Context()) {
				t.Error("ForHead holds before the route is known")
			}
			if v := seen.Header.Values(iface.HeaderForHead); len(v) != 0 {
				t.Errorf("a stage behind the recognition sees %s: %q", iface.HeaderForHead, v)
			}
		})
	}
}

// TestR_BAS_059_TheStatementOfAHeadHoldsOnADocumentsRouteOnly: a recognized GET that says it answers a HEAD is no download on a
// metadata or a computed route, the routes of the documents a Bastion fills for a HEAD; on a download route, on a route of no
// content, before a route is known and once the host noted a download it counts as the download it is, so that a Bastion token takes no
// artifact out of the count (Q-BAS-482, Q-BAS-96610). Contexts only.
func TestR_BAS_059_TheStatementOfAHeadHoldsOnADocumentsRouteOnly(t *testing.T) {
	stated := WithRecognition(context.Background(), Recognition{Bastion: "partners", ForHead: true})
	plain := WithRecognition(context.Background(), Recognition{Bastion: "partners"})
	for _, c := range []struct {
		kind string
		want bool
	}{{"", false}, {KindDownload, false}, {KindVolatile, false}, {KindMetadata, true}, {KindComputed, true}} {
		ctx, a := WithAbsence(stated)
		if c.kind != "" {
			a.NoteRoute(c.kind)
		}
		if got := ForHead(ctx); got != c.want {
			t.Errorf("route %q: ForHead = %v, want %v", c.kind, got, c.want)
		}
		if NoteDownload(ctx); ForHead(ctx) {
			t.Errorf("route %q: ForHead holds for a download", c.kind)
		}
		other, b := WithAbsence(plain)
		b.NoteRoute(c.kind)
		if ForHead(other) {
			t.Errorf("route %q: ForHead holds without the statement", c.kind)
		}
	}
	if ForHead(context.Background()) {
		t.Error("ForHead holds on a request that is no Bastion's")
	}
}

// TestR_BAS_009_AMissingOrDifferentInterfaceVersionAnswersAMismatch: the version of a recognized request is
// checked before anything else; the problem names the main installation's version.
func TestR_BAS_009_AMissingOrDifferentInterfaceVersionAnswersAMismatch(t *testing.T) {
	m, _ := NewMetrics(nil)
	for name, r := range map[string]*http.Request{
		"missing on a package route": forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, "Bearer "+tokValid),
		"another version":            forwarded("/api/npm/web/npm-all/lodash", iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion+1)),
		"not a number":               forwarded(iface.PathFeed, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, "one"),
		"leading zero":               forwarded(iface.PathFeed, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, "01"),
		"missing on a route":         forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid),
	} {
		t.Run(name, func(t *testing.T) {
			w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}, Metrics: m}, r)
			if w.Code != http.StatusBadRequest || seen != nil {
				t.Fatalf("status %d, handler reached: %v", w.Code, seen != nil)
			}
			p := problem(t, w)
			if p["code"] != errs.CodeBastionInterfaceMismatch || p[iface.ProblemMemberInterfaceVersion] != float64(iface.InterfaceVersion) {
				t.Errorf("problem = %v", p)
			}
			if got := w.Header().Get(iface.HeaderInterface); got != version() {
				t.Errorf("%s = %q: the main installation names its own version", iface.HeaderInterface, got)
			}
		})
	}

	t.Run("two version headers are a mismatch, not a pick", func(t *testing.T) {
		r := forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokValid)
		r.Header.Add(iface.HeaderInterface, version())
		r.Header.Add(iface.HeaderInterface, version())
		if w, _ := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, r); w.Code != http.StatusBadRequest {
			t.Errorf("status %d", w.Code)
		}
	})

	t.Run("an invalid token is refused before the version is looked at", func(t *testing.T) {
		w, _ := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokRevoked, iface.HeaderInterface, "9"))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status %d", w.Code)
		}
	})
}

func TestR_BAS_008_ABastionTokenTheStoreCannotCheckIsAnOutageNotAVerdict(t *testing.T) {
	w, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokStore, iface.HeaderInterface, version()))
	if w.Code != http.StatusServiceUnavailable || seen != nil {
		t.Fatalf("status %d", w.Code)
	}
	if problem(t, w)["code"] != errs.CodeDatabaseUnavailable {
		t.Errorf("body %s", w.Body)
	}
}

func TestR_BAS_008_WithoutAnAuthenticatorEveryBastionTokenIsInvalid(t *testing.T) {
	w, _ := run(t, RecognizeOptions{}, forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version()))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status %d", w.Code)
	}
}

// TestR_BAS_008_InterfaceRequestsAreCountedByRegistrationOperationAndOutcome: quader_bastion_interface_requests_total.
func TestR_BAS_008_InterfaceRequestsAreCountedByRegistrationOperationAndOutcome(t *testing.T) {
	reg := prometheus.NewRegistry()
	m, err := NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	status := http.StatusOK
	serve := func(r *http.Request) {
		h := Recognize(RecognizeOptions{Tokens: &fakeTokens{}, Metrics: m, Problem: func(w http.ResponseWriter, r *http.Request, err error) { errs.Write(w, r, err, "", nil) }})(
			http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	good := func(path string) *http.Request {
		r := forwarded(path, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version())
		if at, ok := iface.RouteAt(path); ok {
			r.Method = at.Method
		}
		return r
	}
	serve(good(iface.PathHandshake))
	serve(good(iface.PathHandshake))
	status = http.StatusUnprocessableEntity
	serve(good(iface.PathCheck))
	status = http.StatusServiceUnavailable
	serve(good(iface.PathFeed))
	status = http.StatusNotImplemented
	serve(good(iface.PathDownloads))
	serve(forwarded(iface.PathFeed, "Authorization", "Bearer "+tokRevoked, iface.HeaderInterface, version()))
	serve(forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid))
	serve(good("/api/v1/bastion/unknown"))
	status = http.StatusOK
	serve(good(iface.PathCatalogue))
	serve(good(iface.PathCataloguePublic))
	serve(good(iface.PathCatalogueDocuments))
	wrong := good(iface.PathCatalogue)
	wrong.Method = http.MethodHead
	serve(wrong)
	serve(forwarded("/api/npm/web/npm-all/x", iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version()))

	for _, c := range []struct {
		bastion, op, outcome string
		want                 float64
	}{
		{"partners", iface.OperationHandshake, OutcomeOK, 2},
		{"partners", iface.OperationCheck, OutcomeRefused, 1},
		{"partners", iface.OperationFeed, OutcomeError, 1},
		{"partners", iface.OperationDownloads, OutcomeNotServed, 1},
		{"partners", iface.OperationCatalogue, OutcomeOK, 3},
		{"partners", iface.OperationCatalogue, OutcomeRefused, 1},
		{UnknownBastion, iface.OperationFeed, OutcomeInvalid, 1},
		{"partners", iface.OperationHandshake, OutcomeMismatch, 1},
	} {
		var d dto.Metric
		if err := m.Interface.WithLabelValues(c.bastion, c.op, c.outcome).Write(&d); err != nil {
			t.Fatal(err)
		}
		if got := d.GetCounter().GetValue(); got != c.want {
			t.Errorf("%s/%s/%s = %v, want %v", c.bastion, c.op, c.outcome, got, c.want)
		}
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == MetricInterfaceRequests && len(f.GetMetric()) != 8 {
			t.Errorf("%d series: a forwarded request or an unknown path was counted as an interface request", len(f.GetMetric()))
		}
	}
}

// TestR_BAS_099_AForwardIsMarkedSoThatItsProblemsNameNothing: the stage marks the context of every forward it recognized, so that
// every problem the main installation renders for it has the type about:blank and no requestId (bastion.md R-BAS-099 rows 3 and
// 7), its own refusal of a path no Bastion forwards included. An interface route concerns the Bastion and keeps the management
// API's problems.
func TestR_BAS_099_AForwardIsMarkedSoThatItsProblemsNameNothing(t *testing.T) {
	_, seen := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded("/api/npm/web/npm-all/lodash",
		iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version()))
	if seen == nil || !errs.BastionForward(seen.Context()) {
		t.Fatal("a recognized forward is not marked")
	}
	_, seen = run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded(iface.PathHandshake, "Authorization", "Bearer "+tokValid, iface.HeaderInterface, version()))
	if seen == nil || errs.BastionForward(seen.Context()) {
		t.Fatal("an interface route is marked as a forward")
	}
	_, seen = run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded("/api/npm/web/npm-all/lodash"))
	if seen == nil || errs.BastionForward(seen.Context()) {
		t.Fatal("an ordinary request is marked as a forward")
	}
	w, _ := run(t, RecognizeOptions{Tokens: &fakeTokens{}}, forwarded("/api/v1/tokens",
		iface.HeaderAuthorization, "Bearer "+tokValid, iface.HeaderInterface, version()))
	if p := problem(t, w); w.Code != http.StatusNotFound || p["type"] != errs.AboutBlank || p["requestId"] != nil {
		t.Fatalf("the backstop of a forward: %d %v", w.Code, p)
	}
}
