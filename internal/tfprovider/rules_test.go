package tfprovider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// seen is one request the test server received.
type seen struct {
	method, path, auth, idem, minEpoch, managedBy, body string
}

// server is an httptest server whose answers a test scripts, one function per request in order; the last one answers every
// later request. It records what it received.
type server struct {
	t       *testing.T
	mu      sync.Mutex
	answers []func(w http.ResponseWriter, r *http.Request)
	got     []seen
	srv     *httptest.Server
}

func newServer(t *testing.T, answers ...func(w http.ResponseWriter, r *http.Request)) *server {
	t.Helper()
	s := &server{t: t, answers: answers}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		i := len(s.got)
		s.got = append(s.got, seen{
			method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), idem: r.Header.Get(headerIdempotencyKey),
			minEpoch: r.Header.Get(headerMinEpoch), managedBy: r.Header.Get(headerManagedBy), body: string(body),
		})
		answer := s.answers[min(i, len(s.answers)-1)]
		s.mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *server) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seen(nil), s.got...)
}

// newTestAPI is the client wrapper against the server with the retries, recording its waits instead of spending them.
func newTestAPI(t *testing.T, s *server, retries int) (*api, *[]time.Duration) {
	t.Helper()
	u, err := url.Parse(s.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newAPI(apiConfig{Endpoint: u, Token: "qdr_pat_test", RequestTimeout: 5 * time.Second, Retries: retries, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	a.sleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	return a, &waits
}

// dropConnection ends the connection without an answer: a network error before an answer.
func dropConnection(w http.ResponseWriter, _ *http.Request) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

func status(code int, hdr ...string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(hdr); i += 2 {
			w.Header().Set(hdr[i], hdr[i+1])
		}
		w.WriteHeader(code)
	}
}

func problem(code int, codeName string, extra string, hdr ...string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(hdr); i += 2 {
			w.Header().Set(hdr[i], hdr[i+1])
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, `{"type":"/api/v1/problems/%[1]s","title":"Refused","status":%[2]d,"code":"%[1]s"%[3]s}`, codeName, code, extra)
	}
}

const projectJSON = `{"key":"web","displayName":"Web","description":"","owners":[],"visibility":"private","repositories":0,
"logicalBytes":0,"version":1,"createdAt":"2026-12-10T10:00:00Z","createdBy":"user:root","updatedAt":"2026-12-10T10:00:00Z","updatedBy":"user:root"}`

func created(hdr ...string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(hdr); i += 2 {
			w.Header().Set(hdr[i], hdr[i+1])
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"1"`)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, projectJSON)
	}
}

func createProject(t *testing.T, a *api) (*gen.CreateProjectResponse, error) {
	t.Helper()
	key := newIdempotencyKey()
	return a.ops.CreateProjectWithResponse(context.Background(), &gen.CreateProjectParams{IdempotencyKey: &key},
		gen.ProjectInput{Key: ptr("web"), DisplayName: ptr("Web")})
}

func TestR_TFP_004_ACreateKeepsItsIdempotencyKeyAcrossRetries(t *testing.T) {
	// The first answer is lost, the second is a 503 naming two seconds, the third the created project.
	s := newServer(t, dropConnection, problem(http.StatusServiceUnavailable, "unavailable", "", "Retry-After", "2"), created())
	a, waits := newTestAPI(t, s, 4)
	res, err := createProject(t, a)
	if err != nil {
		t.Fatal(err)
	}
	if res.JSON201 == nil || res.JSON201.Key != "web" {
		t.Fatalf("answered %d %s, want the created project", res.StatusCode(), res.Body)
	}
	got := s.requests()
	if len(got) != 3 {
		t.Fatalf("%d requests, want 3: %+v", len(got), got)
	}
	if _, err := uuid.Parse(got[0].idem); err != nil {
		t.Fatalf("Idempotency-Key %q is no UUID", got[0].idem)
	}
	for i, r := range got {
		if r.idem != got[0].idem || r.body != got[0].body || r.auth != "Bearer qdr_pat_test" || r.method != http.MethodPost {
			t.Errorf("request %d is not the first one again: %+v, first %+v", i, r, got[0])
		}
	}
	if want := []time.Duration{backoffBase, 2 * time.Second}; fmt.Sprint(*waits) != fmt.Sprint(want) {
		t.Errorf("waits %v, want %v: the backoff after the lost answer, then Retry-After", *waits, want)
	}
	// A second create is another create: another key.
	if _, err := createProject(t, a); err != nil {
		t.Fatal(err)
	}
	if last := s.requests()[3]; last.idem == got[0].idem {
		t.Errorf("a second create reused the key %s", last.idem)
	}
}

// TestR_TFP_013_EveryRequestCarriesTheMarker: the provider sends Quader-Managed-By: terraform on every request, a sending again
// included; whether it marks anything is the server's decision by the token (area projects).
func TestR_TFP_013_EveryRequestCarriesTheMarker(t *testing.T) {
	s := newServer(t, problem(http.StatusServiceUnavailable, "unavailable", ""), created())
	a, _ := newTestAPI(t, s, 2)
	if _, err := createProject(t, a); err != nil {
		t.Fatal(err)
	}
	got := s.requests()
	if len(got) != 2 {
		t.Fatalf("%d requests, want 2: %+v", len(got), got)
	}
	for i, r := range got {
		if r.managedBy != "terraform" {
			t.Errorf("request %d carries %s %q, want terraform", i, headerManagedBy, r.managedBy)
		}
	}
}

func TestR_TFP_004_RetriesStopAtTheirLimitAndNeverOnAnotherStatus(t *testing.T) {
	cases := []struct {
		name     string
		answer   func(w http.ResponseWriter, r *http.Request)
		retries  int
		requests int
		waits    []time.Duration
		netErr   bool
	}{
		{
			"a 429 without Retry-After backs off and doubles", problem(http.StatusTooManyRequests, "rate_limited", ""), 3, 4,
			[]time.Duration{backoffBase, 2 * backoffBase, 4 * backoffBase},
			false,
		},
		{
			"a 503 Retry-After above the bound waits the bound", problem(http.StatusServiceUnavailable, "authz_stale", "", "Retry-After", "3600"), 1, 2,
			[]time.Duration{maxWait},
			false,
		},
		{"network errors stop at the limit", dropConnection, 2, 3, []time.Duration{backoffBase, 2 * backoffBase}, true},
		{"retries 0 sends once", problem(http.StatusServiceUnavailable, "unavailable", ""), 0, 1, nil, false},
		{"a 500 is not repeated", problem(http.StatusInternalServerError, "internal", ""), 4, 1, nil, false},
		{"a 502 is not repeated", status(http.StatusBadGateway), 4, 1, nil, false},
		{"a 401 is not repeated", problem(http.StatusUnauthorized, "unauthenticated", ""), 4, 1, nil, false},
		{"a 409 is not repeated", problem(http.StatusConflict, "already_exists", ""), 4, 1, nil, false},
		{"a 412 of a stale ETag is not repeated", problem(http.StatusPreconditionFailed, "precondition_failed", `,"currentEtag":"\"7\""`), 4, 1, nil, false},
		{"a 422 is not repeated", problem(http.StatusUnprocessableEntity, "validation_failed", ""), 4, 1, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t, c.answer)
			a, waits := newTestAPI(t, s, c.retries)
			_, err := createProject(t, a)
			if (err != nil) != c.netErr {
				t.Fatalf("error %v, want one: %v", err, c.netErr)
			}
			if n := len(s.requests()); n != c.requests {
				t.Errorf("%d requests, want %d", n, c.requests)
			}
			if fmt.Sprint(*waits) != fmt.Sprint(c.waits) {
				t.Errorf("waits %v, want %v", *waits, c.waits)
			}
		})
	}
}

func TestR_TFP_004_TheEpochIsTheHighestSeen(t *testing.T) {
	ok := func(epoch string) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			if epoch != "" {
				w.Header().Set(headerEpoch, epoch)
			}
			created()(w, r)
		}
	}
	t.Run("the highest Quader-Authz-Epoch goes on every later request", func(t *testing.T) {
		s := newServer(t, ok("5"), ok("3"), ok(""), ok("9"), ok(""))
		a, _ := newTestAPI(t, s, 0)
		for range 5 {
			if _, err := createProject(t, a); err != nil {
				t.Fatal(err)
			}
		}
		var sent []string
		for _, r := range s.requests() {
			sent = append(sent, r.minEpoch)
		}
		if want := []string{"", "5", "5", "5", "9"}; fmt.Sprint(sent) != fmt.Sprint(want) {
			t.Errorf("Quader-Authz-Min-Epoch %q, want %q", sent, want)
		}
	})
	t.Run("a 412 authz_epoch_unknown drops the epoch and sends the request once more", func(t *testing.T) {
		s := newServer(t, ok("8"), problem(http.StatusPreconditionFailed, "authz_epoch_unknown", ""), ok(""), ok(""))
		a, waits := newTestAPI(t, s, 0)
		for range 3 {
			res, err := createProject(t, a)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode() != http.StatusCreated {
				t.Fatalf("answered %d %s", res.StatusCode(), res.Body)
			}
		}
		got := s.requests()
		var sent []string
		for _, r := range got {
			sent = append(sent, r.minEpoch)
		}
		if want := []string{"", "8", "", ""}; fmt.Sprint(sent) != fmt.Sprint(want) {
			t.Errorf("Quader-Authz-Min-Epoch %q, want %q", sent, want)
		}
		if got[1].idem != got[2].idem || got[1].body != got[2].body {
			t.Errorf("the request sent again is not the refused one: %+v and %+v", got[1], got[2])
		}
		if len(*waits) != 0 {
			t.Errorf("waited %v; the refused request was not processed and is sent at once", *waits)
		}
	})
	t.Run("a second 412 authz_epoch_unknown is the answer", func(t *testing.T) {
		s := newServer(t, ok("8"), problem(http.StatusPreconditionFailed, "authz_epoch_unknown", "", headerEpoch, "9"))
		a, _ := newTestAPI(t, s, 4)
		if _, err := createProject(t, a); err != nil {
			t.Fatal(err)
		}
		res, err := createProject(t, a)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode() != http.StatusPreconditionFailed || len(s.requests()) != 3 {
			t.Errorf("answered %d after %d requests, want the second 412 after 3", res.StatusCode(), len(s.requests()))
		}
	})
}

func TestR_TFP_004_TheRetryAfterValue(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	for v, want := range map[string]time.Duration{
		"":                              -1,
		"0":                             0,
		"7":                             7 * time.Second,
		"-3":                            -1,
		"soon":                          -1,
		"99999999999999":                maxWait,
		"Thu, 10 Dec 2026 12:00:30 GMT": 30 * time.Second,
		"Thu, 10 Dec 2026 11:00:00 GMT": 0,
	} {
		if got := retryAfter(v, now); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", v, got, want)
		}
	}
}

// fakePrivate is a resource's private state.
type fakePrivate map[string][]byte

func (p fakePrivate) GetKey(_ context.Context, key string) ([]byte, diag.Diagnostics) {
	return p[key], nil
}

func (p fakePrivate) SetKey(_ context.Context, key string, value []byte) diag.Diagnostics {
	p[key] = value
	return nil
}

func TestR_TFP_004_TheETagIsKeptInPrivateState(t *testing.T) {
	ctx := context.Background()
	p := fakePrivate{}
	var diags diag.Diagnostics
	if _, ok := etagOf(ctx, p, &diags); ok || !diags.HasError() {
		t.Fatalf("an empty private state gave an ETag, diagnostics %v", diags)
	}
	diags = nil
	setETag(ctx, p, `"5-config"`, &diags)
	etag, ok := etagOf(ctx, p, &diags)
	if !ok || diags.HasError() || etag != `"5-config"` {
		t.Fatalf("etagOf = %q, %v, %v; want the ETag set", etag, ok, diags)
	}
}

func TestR_TFP_004_AJobIsWaitedFor(t *testing.T) {
	job := func(state string, hdr ...string) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			for i := 0; i+1 < len(hdr); i += 2 {
				w.Header().Set(hdr[i], hdr[i+1])
			}
			w.Header().Set("Content-Type", "application/json")
			errorMember := "null"
			if state == "failed" {
				errorMember = `{"code":"internal","detail":"the store failed"}`
			}
			_, _ = fmt.Fprintf(w, `{"id":"0b9f8a52-6f0e-4c5e-9d0a-3c2b1a0f9e8d","kind":"repository-delete","state":%q,"attempt":1,"maxAttempts":3,
"enqueuedAt":"2026-12-10T10:00:00Z","href":"/api/v1/system/jobs/0b9f8a52-6f0e-4c5e-9d0a-3c2b1a0f9e8d","error":%s,"finishedAt":null,
"progress":null,"replica":null,"result":null,"startedAt":null,"target":null,"triggeredBy":null}`, state, errorMember)
		}
	}
	id := uuid.MustParse("0b9f8a52-6f0e-4c5e-9d0a-3c2b1a0f9e8d")
	t.Run("polled after each Retry-After until it succeeds", func(t *testing.T) {
		s := newServer(t, job("queued", "Retry-After", "1"), job("running", "Retry-After", "3"), job("running"), job("succeeded"))
		a, waits := newTestAPI(t, s, 0)
		var diags diag.Diagnostics
		a.waitJob(context.Background(), "delete the repository web/npm", id, &diags)
		if diags.HasError() {
			t.Fatal(diags)
		}
		if want := []time.Duration{time.Second, 3 * time.Second, time.Second}; fmt.Sprint(*waits) != fmt.Sprint(want) {
			t.Errorf("waits %v, want %v", *waits, want)
		}
		if got := s.requests(); len(got) != 4 || got[0].path != "/api/v1/system/jobs/"+id.String() {
			t.Errorf("requests %+v", got)
		}
	})
	t.Run("a failed job names its code", func(t *testing.T) {
		s := newServer(t, job("failed"))
		a, _ := newTestAPI(t, s, 0)
		var diags diag.Diagnostics
		a.waitJob(context.Background(), "delete the repository web/npm", id, &diags)
		if !diags.HasError() || !strings.Contains(diags[0].Detail(), "internal: the store failed") {
			t.Fatalf("diagnostics %v, want the job's error", diags)
		}
	})
	t.Run("the wait ends with the context", func(t *testing.T) {
		s := newServer(t, job("running", "Retry-After", "1"))
		a, _ := newTestAPI(t, s, 0)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var diags diag.Diagnostics
		a.waitJob(ctx, "delete the repository web/npm", id, &diags)
		if !diags.HasError() {
			t.Fatal("a cancelled wait reported success")
		}
	})
}

func TestR_TFP_004_AProblemBecomesTheDiagnostic(t *testing.T) {
	body := func(code, extra string) []byte {
		return []byte(`{"type":"/api/v1/problems/` + code + `","title":"Refused","status":400,"code":"` + code + `","detail":"Because."` + extra + `}`)
	}
	cases := []struct {
		name, summary, detail string
		status                int
		body                  []byte
		attr                  string // the attribute an error names, "" for none
	}{
		{
			"a 401", "The Quader token is not valid or has expired", "The server refused the token (unauthenticated). Because.",
			401, body("unauthenticated", ""), "",
		},
		{
			"a 401 naming the token", "The Quader token is not valid or has expired", "the token 4f1c2a9e (token_expired)",
			401, body("token_expired", `,"tokenId":"4f1c2a9e"`), "",
		},
		{
			"a 403 ci_token_restricted names the operation", "The provisioning token may not call this operation",
			"POST /api/v1/projects (to create the project web) is not open to a CI token: Because.", 403, body("ci_token_restricted", ""), "",
		},
		{
			"a 412 names the current ETag", "Changed outside Terraform since the last refresh; run plan again", `current ETag "7"`,
			412, body("precondition_failed", `,"currentEtag":"\"7\""`), "",
		},
		{
			"a 409 of the Helm values names the values", "Declared in the installation's Helm values", "(issuer_managed_by_configuration): the Helm values declare it",
			409, body("issuer_managed_by_configuration", ""), "",
		},
		{
			"a 409 of names that shadow gives the confirmation", "Local packages would shadow names; confirm them with confirm_shadowing",
			"Shadowed: acme-app\nNot checked: acme-db\nTo confirm these names, beside those confirmed before, set confirm_shadowing = \"0a1b.Zm9v\" and apply again.",
			409, body("shadowing_unconfirmed", `,"shadowed":["acme-app"],"unchecked":["acme-db"],"uncheckedLate":0,"uncheckedUnsaved":0,"confirmation":"0a1b.Zm9v"`), "",
		},
		{
			"a 409 of names that shadow says why names were not checked", "Local packages would shadow names; confirm them with confirm_shadowing",
			"Quader refused to create the project web. Local packages would answer for those names. Nothing was changed.\nNot checked: a, b, c\n" +
				"2 of them were not checked because a remote did not answer in time; applying again in a moment may check them.\n" +
				"1 of them belongs to a remote whose upstream settings this change also changes. Apply those settings alone first, then the rest.\n" +
				"To confirm these names",
			409, []byte(`{"title":"Refused","status":409,"code":"shadowing_unconfirmed","detail":"Local packages would answer for those names. Nothing was ` +
				`stored; send the request again with confirmShadowing set to the confirmation of this answer to make it. A remote member did not answer.",` +
				`"shadowed":[],"unchecked":["a","b","c"],"uncheckedLate":2,"uncheckedUnsaved":1,"confirmation":"0a1b.Zm9v"}`), "",
		},
		{
			"a 409 of another upstream address keeps the server's way to have the names asked", "Local packages would shadow names; confirm them with confirm_shadowing",
			"disable the repository, store the address, then enable it. Nothing was changed.\nNot checked: a\nTo confirm these names",
			409, []byte(`{"title":"Refused","status":409,"code":"shadowing_unconfirmed","detail":"The change gives web/npm another upstream address. To have the ` +
				`names asked about first, disable the repository, store the address, then enable it. Nothing was stored; send the request again.",` +
				`"shadowed":[],"unchecked":["a"],"uncheckedLate":0,"uncheckedUnsaved":1,"confirmation":"0a1b.Zm9v"}`), "",
		},
		{
			"a 403 of names the token is not shown names those it is, and no confirmation", "The change moves names of repositories the token is not shown",
			"Quader refused to create the project web. Ask an Owner. Nothing was stored.\nShadowed: acme-app\nNot checked: acme-db",
			403, []byte(`{"title":"Refused","status":403,"code":"shadowing_withheld","detail":"Ask an Owner. Nothing was stored.","shadowed":["acme-app"],"unchecked":["acme-db"]}`), "",
		},
		{
			"another problem keeps its title and code", "Refused (project_not_empty)", "Quader answered 409 to create the project web. Because.",
			409, body("project_not_empty", ""), "",
		},
		{
			"errors[].pointer is the attribute", "Refused (validation_failed)", "The display name has 1 to 128 characters. (invalid_display_name)",
			422, body("validation_failed", `,"errors":[{"pointer":"/displayName","code":"invalid_display_name","detail":"The display name has 1 to 128 characters."}]`), "display_name",
		},
		{
			"a pointer no attribute holds stays in the text", "Refused (validation_failed)", "/owners/0: Unknown. (principal_not_found)",
			422, body("validation_failed", `,"errors":[{"pointer":"/owners/0","code":"principal_not_found","detail":"Unknown."}]`), "",
		},
		{"a body that is no problem", "Quader answered 502 to create the project web", "<html>bad gateway</html>", 502, []byte("<html>bad gateway</html>"), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var diags diag.Diagnostics
			diagnose(&diags, answer{op: "create the project web", method: "POST", path: "/api/v1/projects", status: c.status, body: c.body}, projectFields())
			if len(diags) != 1 || diags[0].Severity() != diag.SeverityError {
				t.Fatalf("diagnostics %v, want one error", diags)
			}
			d := diags[0]
			if d.Summary() != c.summary || !strings.Contains(d.Detail(), c.detail) {
				t.Errorf("summary %q detail %q, want %q containing %q", d.Summary(), d.Detail(), c.summary, c.detail)
			}
			if c.status == 403 && strings.Contains(d.Detail(), "confirm_shadowing") {
				t.Errorf("detail %q offers a confirmation for a refusal that takes none", d.Detail())
			}
			at, isAttr := d.(diag.DiagnosticWithPath)
			if (c.attr != "") != isAttr || (isAttr && at.Path().String() != c.attr) {
				t.Errorf("attribute path %v, want %q", d, c.attr)
			}
		})
	}
}

// TestR_REPO_048_TheServersSentencesAreTheOnesTheProviderReads: the two wordings of the server's refusal the provider cuts and tells apart by
// stand in the code that writes it.
func TestR_REPO_048_TheServersSentencesAreTheOnesTheProviderReads(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "repository", "shadowing.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{shadowingResend, shadowingAddress} {
		if !strings.Contains(string(src), s) {
			t.Errorf("internal/repository/shadowing.go does not write %q", s)
		}
	}
}

func TestR_TFP_002_ADifferentServerVersionWarns(t *testing.T) {
	version := func(v string) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"version":%q,"revision":"4f1c2a9e","buildTime":"2026-12-10T09:00:00Z","goVersion":"go1.27.4","formats":[]}`, v)
		}
	}
	cases := []struct {
		name   string
		answer func(w http.ResponseWriter, r *http.Request)
		warns  bool
	}{
		{"another version warns naming both", version("0.251.0"), true},
		{"the same version is quiet", version("0.250.0"), false},
		{"a refused read is quiet", problem(http.StatusUnauthorized, "unauthenticated", ""), false},
		{"a forbidden read is quiet", problem(http.StatusForbidden, "forbidden", ""), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t, c.answer)
			a, _ := newTestAPI(t, s, 0)
			w := a.versionWarning(context.Background(), "0.250.0")
			if (w != "") != c.warns {
				t.Fatalf("warning %q, want one: %v", w, c.warns)
			}
			if c.warns && (!strings.Contains(w, "0.250.0") || !strings.Contains(w, "0.251.0")) {
				t.Errorf("the warning %q does not name both versions", w)
			}
			if got := s.requests(); len(got) != 1 || got[0].path != "/api/v1/system/version" {
				t.Errorf("requests %+v, want one read of the version", got)
			}
		})
	}
}

func TestR_TFP_003_TheTokenGoesToTheEndpointOnly(t *testing.T) {
	for endpoint, ok := range map[string]bool{
		"https://quader.example.com":      true,
		"http://quader.example.com":       false,
		"http://10.0.0.7:8080":            false,
		"http://127.0.0.1:8080":           true,
		"http://[::1]:8080":               true,
		"http://localhost:4200":           true,
		"ftp://quader.example.com":        false,
		"https://quader.example.com/?x=1": false,
	} {
		env := map[string]string{"QUADER_ENDPOINT": endpoint, "QUADER_TOKEN": "t"}
		p := &quaderProvider{getenv: func(k string) string { return env[k] }}
		var diags diag.Diagnostics
		if _, got := p.config(providerModel{}, &diags); got != ok {
			t.Errorf("%s: accepted %v, want %v (%v)", endpoint, got, ok, diags)
		}
	}
	t.Run("a redirect is the answer, not followed", func(t *testing.T) {
		elsewhere := newServer(t, created())
		s := newServer(t, status(http.StatusTemporaryRedirect, "Location", elsewhere.srv.URL+"/api/v1/projects"))
		a, _ := newTestAPI(t, s, 0)
		res, err := createProject(t, a)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode() != http.StatusTemporaryRedirect || len(elsewhere.requests()) != 0 {
			t.Errorf("answered %d and the other host got %d requests, want the 307 and none", res.StatusCode(), len(elsewhere.requests()))
		}
	})
}

func TestR_TFP_003_TheTokenAndWhereItComesFrom(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name, argument, host string
		getenv               func(string) string
		token, source        string
	}{
		{"the argument first", "arg", "quader.example.com", env("QUADER_TOKEN", "q", "TF_TOKEN_quader_example_com", "tf"), "arg", sourceArgument},
		{"then QUADER_TOKEN", "", "quader.example.com", env("QUADER_TOKEN", "q", "TF_TOKEN_quader_example_com", "tf"), "q", sourceQuader},
		{"then TF_TOKEN_<host>", "", "quader.example.com", env("TF_TOKEN_quader_example_com", "tf"), "tf", "TF_TOKEN_quader_example_com"},
		{
			"a dash is a double underscore", "", "my-quader.example-corp.com", env("TF_TOKEN_my__quader_example__corp_com", "tf"),
			"tf", "TF_TOKEN_my__quader_example__corp_com",
		},
		{"another host's variable is no token", "", "quader.example.com", env("TF_TOKEN_other_example_com", "tf"), "", ""},
		{"nothing", "", "quader.example.com", env(), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			token, source := resolveToken(c.argument, c.host, c.getenv)
			if token != c.token || source != c.source {
				t.Errorf("resolveToken = %q from %q, want %q from %q", token, source, c.token, c.source)
			}
		})
	}
	t.Run("the provider block takes TF_TOKEN_<host> of its endpoint", func(t *testing.T) {
		p := &quaderProvider{version: "0.250.0", getenv: env("QUADER_ENDPOINT", "https://Quader.Example.com:8443/", "TF_TOKEN_quader_example_com", "tf")}
		var diags diag.Diagnostics
		cfg, ok := p.config(providerModel{}, &diags)
		if !ok || diags.HasError() {
			t.Fatal(diags)
		}
		if cfg.Token != "tf" || cfg.Endpoint.Host != "Quader.Example.com:8443" || cfg.Retries != defaultRetries || cfg.RequestTimeout != defaultRequestTimeout {
			t.Errorf("config %+v", cfg)
		}
	})
	t.Run("no token names the variable", func(t *testing.T) {
		p := &quaderProvider{getenv: env("QUADER_ENDPOINT", "https://quader.example.com")}
		var diags diag.Diagnostics
		if _, ok := p.config(providerModel{}, &diags); ok || !strings.Contains(diags[0].Detail(), "TF_TOKEN_quader_example_com") {
			t.Errorf("diagnostics %v, want the refusal naming TF_TOKEN_quader_example_com", diags)
		}
	})
	t.Run("the token is the bearer of every request", func(t *testing.T) {
		s := newServer(t, created())
		a, _ := newTestAPI(t, s, 0)
		if _, err := createProject(t, a); err != nil {
			t.Fatal(err)
		}
		if got := s.requests()[0].auth; got != "Bearer qdr_pat_test" {
			t.Errorf("Authorization %q", got)
		}
	})
}
