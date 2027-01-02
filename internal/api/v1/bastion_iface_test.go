package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The unit tests of the operations of the Bastion interface that need no database: the check (R-BAS-011) with a
// fake authentication stage and a fake shape resolver, and the validation of the downloads intake. The feed, the
// handshake and the contact are tested against PostgreSQL (test/integration/bastioniface).

// recorded is an audit.Recorder that counts the asynchronous events it is given.
type recorded struct {
	mu sync.Mutex
	n  int
}

func (r *recorded) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }
func (r *recorded) Record(context.Context, audit.Event)                  { r.mu.Lock(); r.n++; r.mu.Unlock() }

func (r *recorded) count() int { r.mu.Lock(); defer r.mu.Unlock(); return r.n }

type fakeShapes struct {
	shapes map[string]bastionmain.Shape
	asked  []string
	// subject is the subject the shapes were last asked for.
	subject authz.Subject
	err     error
}

// PackageShapes answers partial for every package: the check asks none (Q-BAS-545).
func (f *fakeShapes) PackageShapes(_ context.Context, _ *authz.Index, _ authz.Subject, _ qname.Repo, pkgs []string) (map[string]iface.Read, error) {
	out := map[string]iface.Read{}
	for _, p := range pkgs {
		out[p] = iface.ReadPartial
	}
	return out, nil
}

func (f *fakeShapes) Shapes(_ context.Context, _ *authz.Index, sub authz.Subject, keys []qname.Repo) (map[qname.Repo]bastionmain.Shape, error) {
	f.subject = sub
	out := map[qname.Repo]bastionmain.Shape{}
	for _, k := range keys {
		f.asked = append(f.asked, k.String())
		if sh, ok := f.shapes[k.String()]; ok {
			out[k] = sh
		}
	}
	return out, f.err
}

// beginAccess is an Access that can begin a request's index without a decision point.
type beginAccess struct{ allowAll }

func (beginAccess) Begin(ctx context.Context, _ string, _ ...qname.Repo) (*edge.Access, error) {
	return &edge.Access{Subject: edge.SubjectOf(ctx)}, nil
}

const (
	bastionTokenID     = "0192f1c4-0000-7000-8000-000000000001"
	callerTokenID      = "0192f1c4-0000-7000-8000-0000000000e1"
	checkedPrincipalID = "0192f1c4-0000-7000-8000-0000000000e2"
)

// TestR_BAS_9350_ACheckOfAValueNoBastionSendsIsReported: a check whose credential is no Quader token by its form, a Bastion token or a link
// is reported for its registration, and answered as before; one of a value a Bastion lets leave is not. One without a credential is told as a
// check about the anonymous caller.
func TestR_BAS_9350_ACheckOfAValueNoBastionSendsIsReported(t *testing.T) {
	registry, err := registrySigner(t, 1).Issue(registrytoken.Claims{Anonymous: true, Endpoint: "default", IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	issue := func(typ token.Type) string {
		raw, err := token.Generate(typ)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	pat := issue(token.TypePAT)
	reported, anonymous := 0, 0
	authn := func(*http.Request) (httpcaller.Principal, error) {
		return httpcaller.Principal{}, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.")
	}
	told := newCheckSetupWith(t, authn, func(b *BastionServices) {
		b.CheckCredential = func(rec bastionmain.Recognition) {
			if rec.Bastion == "partners" {
				reported++
			}
		}
		b.AnonymousCheck = func(rec bastionmain.Recognition) {
			if rec.Bastion == "partners" {
				anonymous++
			}
		}
	})
	plain := newCheckSetup(t, authn)
	for name, c := range map[string]struct {
		credential string
		want       int
	}{
		"a personal token":              {pat, 0},
		"a service account's":           {issue(token.TypeSAT), 0},
		"a CI token":                    {issue(token.TypeCIT), 0},
		"a registry token":              {registry, 0},
		"no credential":                 {"", 0},
		"a Bastion token":               {issue(token.TypeBST), 1},
		"a link":                        {issue(token.TypeLNK), 1},
		"a token with a wrong checksum": {pat[:len(pat)-1] + "!", 1},
		"a registry token cut short":    {registry[:strings.LastIndex(registry, ".")], 1},
		"another word":                  {"password", 1},
	} {
		body := `{"clientAddress":"203.0.113.7","repository":"it/npm-all"}`
		wantAnonymous := 1
		if c.credential != "" {
			body = `{"credential":"` + c.credential + `","clientAddress":"203.0.113.7","repository":"it/npm-all"}`
			wantAnonymous = 0
		}
		reported, anonymous = 0, 0
		w, before := told.post(iface.PathCheck, body), plain.post(iface.PathCheck, body)
		if reported != c.want {
			t.Errorf("%s: reported %d times, want %d", name, reported, c.want)
		}
		if anonymous != wantAnonymous {
			t.Errorf("%s: %d anonymous checks, want %d", name, anonymous, wantAnonymous)
		}
		if w.Code != before.Code || w.Body.String() != before.Body.String() {
			t.Errorf("%s: answered %d %s, want %d %s", name, w.Code, w.Body, before.Code, before.Body)
		}
	}
}

// TestR_BAS_9350_ACheckTellsWhetherItsCredentialIsKnown: every check that is answered counts, one about a credential this installation does
// not know as such and one about a token that ended or whose account is disabled as any other. Both are answered alike. A caller that is held
// back, a body that is refused and a store that fails count nothing.
func TestR_BAS_9350_ACheckTellsWhetherItsCredentialIsKnown(t *testing.T) {
	refused := func(kind errs.Kind, code string) func(*http.Request) (httpcaller.Principal, error) {
		return func(*http.Request) (httpcaller.Principal, error) {
			return httpcaller.Principal{}, errs.E(kind, code, "x")
		}
	}
	unknown := func(*http.Request) (httpcaller.Principal, error) {
		return httpcaller.Principal{}, errors.Join(bastionmain.ErrCredentialUnknown, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "x"))
	}
	const named = `{"credential":"qdr_sat_3kQ9","clientAddress":"203.0.113.7","repository":"it/npm-all"}`
	for name, c := range map[string]struct {
		authn func(*http.Request) (httpcaller.Principal, error)
		body  string
		holds bool
		want  []bool // whether each check that counted was about a credential that is not known
	}{
		"a token that is valid":     {authn: checkedCaller(nil), body: named, want: []bool{false}},
		"a token nobody issued":     {authn: unknown, body: named, want: []bool{true}},
		"a token that ended":        {authn: refused(errs.Unauthenticated, errs.CodeInvalidToken), body: named, want: []bool{false}},
		"a disabled account":        {authn: refused(errs.Unauthenticated, errs.CodePrincipalDisabled), body: named, want: []bool{false}},
		"the anonymous caller":      {authn: refused(errs.Unauthenticated, errs.CodeCredentialsRequired), body: named, want: []bool{false}},
		"an address held back":      {authn: refused(errs.RateLimited, errs.CodeRateLimited), body: named},
		"a caller held back":        {authn: checkedCaller(nil), body: named, holds: true},
		"a body that is refused":    {authn: checkedCaller(nil), body: `{}`},
		"a store that does not run": {authn: refused(errs.Unavailable, errs.CodeUnavailable), body: named},
	} {
		var got []bool
		rp := newCheckSetupWith(t, c.authn, func(b *BastionServices) {
			b.Checked = func(rec bastionmain.Recognition, unknown bool) {
				if rec.Bastion == "partners" {
					got = append(got, unknown)
				}
			}
			b.Holds = func(context.Context, httpcaller.Principal, []qname.Repo) (time.Duration, bool) {
				return time.Second, c.holds
			}
		}).post(iface.PathCheck, c.body)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: told %v, want %v", name, got, c.want)
		}
		if b := rp.Body.String(); slices.Equal(c.want, []bool{true}) && strings.TrimSpace(b) != `{"subject":{"kind":"invalid"}}` {
			t.Errorf("%s: answered %s, which tells it from a token that ended", name, b)
		}
	}
}

// checkSetup serves the interface routes behind a stand-in for the recognition stage.
type checkSetup struct {
	setup
	shapes *fakeShapes
	asked  *http.Request
	// elsewhere makes the check come from an address its registration does not list (Recognition.FromEgress false, Q-BAS-432).
	elsewhere bool
}

func newCheckSetup(t *testing.T, authn func(*http.Request) (httpcaller.Principal, error)) *checkSetup {
	t.Helper()
	return newCheckSetupWith(t, authn, nil)
}

// newCheckSetupWith is newCheckSetup with the services edited first.
func newCheckSetupWith(t *testing.T, authn func(*http.Request) (httpcaller.Principal, error), edit func(*BastionServices)) *checkSetup {
	t.Helper()
	cs := &checkSetup{shapes: &fakeShapes{shapes: map[string]bastionmain.Shape{
		"it/npm-all":     {Read: iface.ReadFull},
		"it/npm-partner": {Read: iface.ReadNone, Status: http.StatusNotFound},
		"it/npm-local":   {Read: iface.ReadPartial},
	}}}
	svc := BastionServices{
		Config: config.Bastions{Downloads: config.BastionsDownloads{MaxBatch: 2, MaxAge: time.Hour}},
		Authenticate: func(r *http.Request) (httpcaller.Principal, error) {
			cs.asked = r
			return authn(r)
		},
		Shapes: cs.shapes,
	}
	if edit != nil {
		edit(&svc)
	}
	inner := newSetup(t, func(o *Options) {
		o.Access, o.Bastion, o.API.Config.MaxRequestBodyBytes = beginAccess{}, svc, config.MiB
	}, nil)
	cs.setup = inner
	h := cs.handler
	cs.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{
			Bastion: "partners", BastionID: "0192f1c4-0000-7000-8000-0000000000b1", TokenID: bastionTokenID, Route: true, Interface: iface.InterfaceVersion,
			FromEgress: !cs.elsewhere, From: httpserver.InfoFrom(r.Context()).Client, // as the recognition stage sets them
		}))
		h.ServeHTTP(w, r)
	})
	return cs
}

func (cs *checkSetup) post(path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	cs.handler.ServeHTTP(w, r)
	return w
}

func checkedCaller(exp *time.Time) func(*http.Request) (httpcaller.Principal, error) {
	return func(*http.Request) (httpcaller.Principal, error) {
		return httpcaller.Principal{
			Kind: httpcaller.KindServiceAccount, ID: checkedPrincipalID, Name: "acme-full",
			Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: callerTokenID, ExpiresAt: exp},
		}, nil
	}
}

func decodeCheck(t *testing.T, w *httptest.ResponseRecorder) iface.CheckAnswer {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if got := w.Header().Get(iface.HeaderInterface); got != strconv.Itoa(iface.InterfaceVersion) {
		t.Errorf("%s = %q", iface.HeaderInterface, got)
	}
	var ans iface.CheckAnswer
	if err := iface.DecodeStrict(w.Body, &ans); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return ans
}

// TestR_BAS_017_ACheckFromAnUnlistedAddressIsDecidedForTheBastionsOwnAddress (Q-BAS-432): the caller's address a Bastion names in
// its check counts only from one of its registration's networks; from any other address the authentication stage, its throttle
// and token.rejected see the address the Bastion came from.
func TestR_BAS_017_ACheckFromAnUnlistedAddressIsDecidedForTheBastionsOwnAddress(t *testing.T) {
	cs := newCheckSetup(t, checkedCaller(nil))
	cs.elsewhere = true
	r := httptest.NewRequest(http.MethodPost, iface.PathCheck, strings.NewReader(`{"credential":"qdr_sat_3kQ9","clientAddress":"203.0.113.7","repository":"it/npm-all"}`))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = "198.51.100.21:40000"
	r = r.WithContext(httpserver.WithClient(r.Context(), netip.MustParseAddr("198.51.100.21")))
	w := httptest.NewRecorder()
	cs.handler.ServeHTTP(w, r)
	decodeCheck(t, w)
	if cs.asked == nil {
		t.Fatal("the authentication stage was not asked")
	}
	if got := httpserver.InfoFrom(cs.asked.Context()).Client; got != netip.MustParseAddr("198.51.100.21") {
		t.Errorf("the stage sees %v, want the Bastion's own address 198.51.100.21", got)
	}
}

// TestR_BAS_011_ACheckRunsTheCallersCredentialThroughTheAuthenticationStage: the subject of a valid token, the
// shapes with the status for none, an unknown key, and the request the stage got: the caller's credential as a
// bearer, the caller's address, a package path and a safe method.
func TestR_BAS_011_ACheckRunsTheCallersCredentialThroughTheAuthenticationStage(t *testing.T) {
	exp := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	cs := newCheckSetup(t, checkedCaller(&exp))
	cs.shapes.shapes["it/npm-missing"] = bastionmain.Shape{Read: iface.ReadNone, Status: http.StatusNotFound}
	for name, want := range map[string]iface.RepositoryRead{
		"it/npm-all":     {Read: iface.ReadFull},
		"it/npm-partner": {Read: iface.ReadNone, Status: 404},
		"it/npm-local":   {Read: iface.ReadPartial},
		"it/npm-missing": {Read: iface.ReadNone, Status: 404},
	} {
		ans := decodeCheck(t, cs.post(iface.PathCheck, `{"credential":"qdr_sat_3kQ9","clientAddress":"203.0.113.7","repository":"`+name+`"}`))
		if ans.Subject.Kind != iface.SubjectToken || ans.Subject.TokenID != callerTokenID || ans.Subject.PrincipalID != checkedPrincipalID || ans.Subject.ExpiresAt == nil || !ans.Subject.ExpiresAt.Equal(exp) {
			t.Errorf("subject = %+v", ans.Subject)
		}
		if ans.Repository == nil || *ans.Repository != want {
			t.Errorf("%s = %+v, want %+v", name, ans.Repository, want)
		}
	}
	r := cs.asked
	if r == nil {
		t.Fatal("the authentication stage was not asked")
	}
	if got := r.Header.Get("Authorization"); got != "Bearer qdr_sat_3kQ9" {
		t.Errorf("Authorization = %q", got)
	}
	if got := httpserver.InfoFrom(r.Context()).Client; got != netip.MustParseAddr("203.0.113.7") {
		t.Errorf("the stage sees the client address %v: the throttle would count the Bastion's address", got)
	}
	if r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/api/v1") || !strings.HasPrefix(r.URL.Path, "/api/") {
		t.Errorf("the stage got %s %s", r.Method, r.URL.Path)
	}
	if len(r.Header) != 1 {
		t.Errorf("the stage got headers %v: the Bastion's own must not reach it", r.Header)
	}
}

// TestR_BAS_011_ACheckNamesOneRepository: the body names one repository and the answer holds one shape; a list of names, a second
// name and a check without a name are refused before the caller's credential is looked at.
func TestR_BAS_011_ACheckNamesOneRepository(t *testing.T) {
	const caller = `"credential":"qdr_sat_3kQ9","clientAddress":"203.0.113.7"`
	cs := newCheckSetup(t, checkedCaller(nil))
	w := cs.post(iface.PathCheck, `{`+caller+`,"repository":"it/npm-local"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"repository":{"read":"partial"}`) {
		t.Errorf("one repository: %d %s", w.Code, w.Body)
	}
	for name, c := range map[string]struct {
		names string
		want  int
		at    string
	}{
		"a list":                 {`,"repositories":["it/npm-all"]`, http.StatusBadRequest, ""},
		"a list beside the name": {`,"repository":"it/npm-all","repositories":["it/npm-local"]`, http.StatusBadRequest, ""},
		"a list as the name":     {`,"repository":["it/npm-all"]`, http.StatusBadRequest, ""},
		"no name":                {``, http.StatusUnprocessableEntity, "/repository"},
		"a name without project": {`,"repository":"npm-all"`, http.StatusUnprocessableEntity, "/repository"},
	} {
		t.Run(name, func(t *testing.T) {
			cs := newCheckSetup(t, checkedCaller(nil))
			w := cs.post(iface.PathCheck, `{`+caller+c.names+`}`)
			if w.Code != c.want || c.at != "" && !strings.Contains(w.Body.String(), `"`+c.at+`"`) {
				t.Errorf("%d %s, want %d at %q", w.Code, w.Body, c.want, c.at)
			}
			if cs.asked != nil || len(cs.shapes.asked) != 0 {
				t.Error("the credential was looked at")
			}
		})
	}
}

// TestR_AUTHZ_043_ACheckIsDecidedWithinTheBastionsDistribution: the shapes of a check are asked for the caller's subject carrying
// the registration that asked, so the decision point bounds them by what it distributes; the caller is otherwise the one the
// authentication stage returned.
func TestR_AUTHZ_043_ACheckIsDecidedWithinTheBastionsDistribution(t *testing.T) {
	cs := newCheckSetup(t, checkedCaller(nil))
	decodeCheck(t, cs.post(iface.PathCheck, `{"credential":"qdr_sat_3kQ9","clientAddress":"203.0.113.7","repository":"it/npm-all"}`))
	if got := cs.shapes.subject; got.Bastion != "0192f1c4-0000-7000-8000-0000000000b1" || got.ID != checkedPrincipalID {
		t.Errorf("the check decided on %+v", got)
	}
}

func TestR_BAS_011_AnExpiryIsAbsentForATokenThatDoesNotExpire(t *testing.T) {
	cs := newCheckSetup(t, checkedCaller(nil))
	w := cs.post(iface.PathCheck, `{"credential":"qdr_sat_x","clientAddress":"2001:db8::7","repository":"it/npm-all"}`)
	if ans := decodeCheck(t, w); ans.Subject.ExpiresAt != nil || strings.Contains(w.Body.String(), "expiresAt") {
		t.Errorf("subject = %+v body %s", ans.Subject, w.Body)
	}
}

// TestR_BAS_011_ASubjectIsInvalidAnonymousRefusedOrThrottled: the verdicts of the stage that are not a valid
// credential become the subject kinds; a subject that cannot be used carries no shapes.
func TestR_BAS_011_ASubjectIsInvalidAnonymousRefusedOrThrottled(t *testing.T) {
	invalid := errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.")
	for name, c := range map[string]struct {
		err    error
		body   string
		kind   iface.SubjectKind
		retry  int
		shapes bool
	}{
		"revoked":           {invalid, `{"credential":"qdr_pat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`, iface.SubjectInvalid, 0, false},
		"owner disabled":    {errs.E(errs.Unauthenticated, errs.CodePrincipalDisabled, "x"), `{"credential":"qdr_pat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`, iface.SubjectInvalid, 0, false},
		"refused anonymous": {errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "x"), `{"credential":null,"clientAddress":"203.0.113.7","repository":"it/npm-all"}`, iface.SubjectAnonymousRefused, 0, false},
		"throttled": {
			errs.E(errs.RateLimited, errs.CodeRateLimited, "x", errs.WithRetryAfter(59500*time.Millisecond)),
			`{"credential":"qdr_pat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`, iface.SubjectThrottled, 60, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			cs := newCheckSetup(t, func(*http.Request) (httpcaller.Principal, error) { return httpcaller.Principal{}, c.err })
			ans := decodeCheck(t, cs.post(iface.PathCheck, c.body))
			if ans.Subject.Kind != c.kind || ans.Repository != nil || len(cs.shapes.asked) != 0 {
				t.Errorf("subject %+v, shape %+v, resolver asked %v", ans.Subject, ans.Repository, cs.shapes.asked)
			}
			if c.kind == iface.SubjectThrottled && (ans.Subject.RetryAfterSeconds == nil || *ans.Subject.RetryAfterSeconds != c.retry) {
				t.Errorf("retryAfterSeconds = %v, want %d", ans.Subject.RetryAfterSeconds, c.retry)
			}
		})
	}

	t.Run("an anonymous caller is checked like any other and a none names 401", func(t *testing.T) {
		cs := newCheckSetup(t, func(*http.Request) (httpcaller.Principal, error) { return httpcaller.AnonymousPrincipal(), nil })
		cs.shapes.shapes["it/npm-secret"] = bastionmain.Shape{Read: iface.ReadNone}
		ans := decodeCheck(t, cs.post(iface.PathCheck, `{"credential":null,"clientAddress":"203.0.113.7","repository":"it/npm-secret"}`))
		if ans.Subject.Kind != iface.SubjectAnonymous || ans.Repository == nil || *ans.Repository != (iface.RepositoryRead{Read: iface.ReadNone, Status: 401}) {
			t.Errorf("answer = %+v", ans)
		}
		if cs.asked.Header.Get("Authorization") != "" {
			t.Errorf("an anonymous check sent a credential: %q", cs.asked.Header.Get("Authorization"))
		}
	})

	t.Run("a failure of the stage's own stores is an error of the operation, not a verdict", func(t *testing.T) {
		cs := newCheckSetup(t, func(*http.Request) (httpcaller.Principal, error) {
			return httpcaller.Principal{}, errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "x")
		})
		if w := cs.post(iface.PathCheck, `{"credential":"qdr_pat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`); w.Code != http.StatusServiceUnavailable {
			t.Errorf("status %d", w.Code)
		}
	})
}

func TestR_BAS_011_ANoneWithoutAStatusNamesWhatTheCallerWouldGet(t *testing.T) {
	if got := repositoryRead(bastionmain.Shape{Read: iface.ReadNone}, false); got != (iface.RepositoryRead{Read: iface.ReadNone, Status: 404}) {
		t.Errorf("named caller: %+v", got)
	}
	if got := repositoryRead(bastionmain.Shape{Read: iface.ReadNone, Status: 403}, false); got.Status != 403 {
		t.Errorf("403 kept: %+v", got)
	}
	if got := repositoryRead(bastionmain.Shape{Read: iface.ReadNone, Status: 500}, true); got.Status != 401 {
		t.Errorf("a status the wire does not carry: %+v", got)
	}
	if got := repositoryRead(bastionmain.Shape{Read: iface.ReadFull, Status: 404}, false); got != (iface.RepositoryRead{Read: iface.ReadFull}) {
		t.Errorf("a status with full: %+v", got)
	}
	if got := repositoryRead(bastionmain.Shape{}, false); got.Read != iface.ReadNone {
		t.Errorf("no shape is none: %+v", got)
	}
}

func TestR_BAS_011_ACheckBodyIsValidated(t *testing.T) {
	cs := newCheckSetup(t, checkedCaller(nil))
	for name, c := range map[string]struct {
		body   string
		status int
	}{
		"an address that is none":        {`{"credential":null,"clientAddress":"not-an-address","repository":"it/npm-a"}`, http.StatusUnprocessableEntity},
		"a name without a project":       {`{"credential":null,"clientAddress":"203.0.113.7","repository":"npm-all"}`, http.StatusUnprocessableEntity},
		"an empty key":                   {`{"credential":null,"clientAddress":"203.0.113.7","repository":""}`, http.StatusUnprocessableEntity},
		"an unknown member":              {`{"credential":null,"clientAddress":"203.0.113.7","repository":"it/npm-a","extra":1}`, http.StatusBadRequest},
		"trailing data":                  {`{"credential":null,"clientAddress":"203.0.113.7","repository":"it/npm-a"} {}`, http.StatusBadRequest},
		"a credential of the wrong type": {`{"credential":5,"clientAddress":"203.0.113.7","repository":"it/npm-a"}`, http.StatusBadRequest},
		"a credential longer than any":   {`{"credential":"` + strings.Repeat("x", 9000) + `","clientAddress":"203.0.113.7","repository":"it/npm-a"}`, http.StatusUnprocessableEntity},
	} {
		t.Run(name, func(t *testing.T) {
			if w := cs.post(iface.PathCheck, c.body); w.Code != c.status {
				t.Errorf("status %d, want %d: %s", w.Code, c.status, w.Body)
			}
		})
	}
	t.Run("a body that is not JSON is refused", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, iface.PathCheck, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "text/plain")
		w := httptest.NewRecorder()
		cs.handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Errorf("status %d", w.Code)
		}
	})
	t.Run("without a resolver or a decision point the check is unavailable", func(t *testing.T) {
		s := newSetup(t, func(o *Options) {
			o.Access, o.Bastion, o.API.Config.MaxRequestBodyBytes = beginAccess{}, BastionServices{}, config.MiB
		}, nil)
		h := s.handler
		r := httptest.NewRequest(http.MethodPost, iface.PathCheck, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{Bastion: "p", Route: true, Interface: iface.InterfaceVersion}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("status %d", w.Code)
		}
	})
}

// TestR_BAS_083_TheCheckAsksAndAnswersNoPackage: since interface version 17 the check has no member packages (Q-BAS-545): a body
// that carries one is refused as a malformed body is, before the credential is looked at, and the answer names one repository only.
func TestR_BAS_083_TheCheckAsksAndAnswersNoPackage(t *testing.T) {
	asked := 0
	cs := newCheckSetup(t, func(r *http.Request) (httpcaller.Principal, error) {
		asked++
		return checkedCaller(nil)(r)
	})
	const plain = `{"credential":"qdr_sat_x","clientAddress":"203.0.113.7","repository":"it/npm-local"`
	if w := cs.post(iface.PathCheck, plain+`,"packages":[]}`); w.Code != http.StatusBadRequest || asked != 0 {
		t.Errorf("a check with packages: %d %s, the credential asked %d times", w.Code, w.Body, asked)
	}
	w := cs.post(iface.PathCheck, plain+`}`)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "packages") {
		t.Errorf("a check without packages: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_016_TheIntakeAnswers204AndRefusesAMalformedBody: the HTTP side of the intake; its rules are tested
// in internal/bastionmain.
func TestR_BAS_016_TheIntakeAnswers204AndRefusesAMalformedBody(t *testing.T) {
	cs := newCheckSetup(t, checkedCaller(nil))
	// The intake is not wired in this setup: the operation answers 503, never a panic.
	if w := cs.post(iface.PathDownloads, `{"events":[],"dropped":0}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("unwired intake: %d", w.Code)
	}
	rec := &recorded{}
	svc := BastionServices{
		Config:    config.Bastions{Downloads: config.BastionsDownloads{MaxBatch: 2, MaxAge: time.Hour}},
		Downloads: bastionmain.NewIntake(bastionmain.IntakeOptions{Audit: rec, MaxBatch: 2, MaxAge: time.Hour, Record: true}),
	}
	s := newSetup(t, func(o *Options) {
		o.Access, o.Bastion, o.API.Config.MaxRequestBodyBytes = beginAccess{}, svc, config.MiB
	}, nil)
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, iface.PathDownloads, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{Bastion: "partners", BastionID: "0192f1c4-0000-7000-8000-0000000000b1", Route: true, Interface: iface.InterfaceVersion}))
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		return w
	}
	ev := `{"at":"` + time.Now().UTC().Format(time.RFC3339) + `","clientAddress":"203.0.113.7","repository":"npm-all","path":"/api/npm/npm-all/x/-/x-1.0.0.tgz","sha256":"` + strings.Repeat("ab", 32) + `","replica":"bastion-0"}`
	w := post(`{"stream":"0b0e5a5e-6c1f-4f0e-9d55-0d7b1c2a3e4f","sequence":1,"events":[` + ev + `],"dropped":0}`)
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 || w.Header().Get(iface.HeaderInterface) != strconv.Itoa(iface.InterfaceVersion) || rec.count() != 1 {
		t.Errorf("status %d body %q events %d", w.Code, w.Body, rec.count())
	}
	for name, body := range map[string]string{
		"an unknown member": `{"events":[],"dropped":0,"x":1}`,
		"a bad time":        `{"events":[{"at":"yesterday"}],"dropped":0}`,
	} {
		if w := post(body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := post(`{"events":[` + ev + `,` + ev + `,` + ev + `],"dropped":0}`); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("a batch above max_batch: %d", w.Code)
	}
	var p map[string]any
	_ = json.Unmarshal(post(`{"events":[],"dropped":-1}`).Body.Bytes(), &p)
	if p["code"] != errs.CodeValidation {
		t.Errorf("a negative count: %v", p)
	}
}

// TestR_BAS_016_ABodyAboveTheBoundIsRefused413 (Q-BAS-552, Q-BAS-555, R-BAS-140): the intake bounds a batch's body at max_batch × 10
// KiB, 10,000 usage rows of 1,024 bytes, 10,000 rows of served downloads of 256 bytes and 256 KiB for the rest; a body of that size is
// taken, one byte more is refused 413 payload_too_large before it is decoded. With max_batch 2 the bound is 13,082,624 bytes, about 12.5
// MiB of spaces; under a second.
func TestR_BAS_016_ABodyAboveTheBoundIsRefused413(t *testing.T) {
	const maxBatch = 2
	const bound = maxBatch*10<<10 + 10_000*1024 + 10_000*256 + 256<<10
	svc := BastionServices{
		Config:    config.Bastions{Downloads: config.BastionsDownloads{MaxBatch: maxBatch, MaxAge: time.Hour}},
		Downloads: bastionmain.NewIntake(bastionmain.IntakeOptions{MaxBatch: maxBatch, MaxAge: time.Hour}),
	}
	s := newSetup(t, func(o *Options) {
		o.Access, o.Bastion, o.API.Config.MaxRequestBodyBytes = beginAccess{}, svc, config.MiB
	}, nil)
	post := func(size int) *httptest.ResponseRecorder {
		doc := `{"events":[],"dropped":0}`
		r := httptest.NewRequest(http.MethodPost, iface.PathDownloads, strings.NewReader(doc+strings.Repeat(" ", size-len(doc))))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{Bastion: "partners", BastionID: "0192f1c4-0000-7000-8000-0000000000b1", Route: true, Interface: iface.InterfaceVersion}))
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		return w
	}
	if w := post(bound); w.Code != http.StatusNoContent {
		t.Errorf("a body of %d bytes, the bound: %d %s", bound, w.Code, w.Body)
	}
	w := post(bound + 1)
	var p map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	if w.Code != http.StatusRequestEntityTooLarge || p["code"] != errs.CodeTooLarge {
		t.Errorf("a body of %d bytes, one above the bound: %d %v", bound+1, w.Code, p)
	}
}
