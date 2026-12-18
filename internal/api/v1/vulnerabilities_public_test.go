package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// vulnServer serves the vulnerability operations to the caller authn produces (nil is anonymous), with public content or without, on a
// replica that has not wired the scanning.
func vulnServer(t *testing.T, authn func(*http.Request) (httpcaller.Principal, error), anonymous bool) http.Handler {
	t.Helper()
	router := httpserver.NewClientRouter()
	New(Options{
		Document: testDocument(t), Identity: Identity{Replica: "r", Role: "api"}, Ready: func() bool { return true },
		Access: allowAll{}, Replicas: fakeReplicas{}, Facts: fakeFacts{},
		Repositories: RepositoryServices{PublicContent: func(context.Context) bool { return anonymous }},
	}).Register(router)
	res, err := httpserver.NewResolver(nil, "https://quader.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	return httpserver.Chain{Router: router, Resolver: res, Authenticate: httpcaller.Stage(authn), Replica: "r", ReplicaHeader: httpserver.ReplicaAuthenticated}.Handler()
}

// TestR_VULN_019_TheThreePublicReadsPassTheAnonymousGateFirst: the vulnerabilities of a version and of a package and the advisory page
// are public operations decided by the levels (the owner's decision of 2026-11-26, Q-VULN-280): an anonymous caller is answered 401
// while no repository is public or the endpoint admits no anonymous caller, before anything else, as the package reads beside them;
// with public content it reaches the report (here 503: the replica has not wired it). Every other vulnerability operation stays
// authenticated. Unit, milliseconds.
func TestR_VULN_019_TheThreePublicReadsPassTheAnonymousGateFirst(t *testing.T) {
	public := []string{
		"/api/v1/packages/" + "npm%3Aleft-pad" + "/versions/1.0.0/vulnerabilities",
		"/api/v1/packages/" + "npm%3Aleft-pad" + "/vulnerabilities",
		"/api/v1/vulnerabilities/advisories/npm/GHSA-aaaa-bbbb-cccc",
	}
	for _, path := range public {
		if w := get(vulnServer(t, nil, false), path); w.Code != http.StatusUnauthorized {
			t.Errorf("%s without public content: %d, want 401", path, w.Code)
		}
		if w := get(vulnServer(t, nil, true), path); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s with public content: %d, want the 503 of a report that is not wired", path, w.Code)
		}
		if w := get(vulnServer(t, authed, false), path); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s signed in: %d, want 503", path, w.Code)
		}
	}
	for _, path := range []string{"/api/v1/vulnerabilities/findings", "/api/v1/vulnerabilities/summary", "/api/v1/vulnerabilities/trend"} {
		if w := get(vulnServer(t, nil, true), path); w.Code != http.StatusUnauthorized {
			t.Errorf("%s anonymous with public content: %d, want 401", path, w.Code)
		}
	}
	doc := testDocument(t)
	for _, op := range doc.Operations() {
		switch op.ID {
		case "getPackageVersionVulnerabilities", "getPackageVulnerabilities", "getVulnerabilityAdvisory":
			if !op.Requirement.Public {
				t.Errorf("%s is %s, want public", op.ID, op.Requirement)
			}
		case "getVulnerabilityFinding", "listVulnerabilityFindings", "exportVulnerabilityFindings", "getVulnerabilitySummary", "getVulnerabilityTrend":
			if !op.Requirement.Authenticated {
				t.Errorf("%s is %s: the finding's detail and the report stay with who signs in", op.ID, op.Requirement)
			}
		}
	}
}

// TestR_VULN_019_AnAnonymousFindingCarriesNoReason: the finding an anonymous caller is told carries no dismissal or resolution reason
// and no time of a resolution, whatever the row holds; a signed-in caller's carries them. Unit, microseconds.
func TestR_VULN_019_AnAnonymousFindingCarriesNoReason(t *testing.T) {
	row := report.Finding{Row: store.Row{
		ID: "01933b2a-7c1e-7d10-9a4b-3f0e2c1d0a11", Repository: "platform/npm", Package: "left-pad", Version: "1.0.0", Advisory: "GHSA-x",
		Severity: "high", Kind: "vulnerability", Status: "confirmed", DismissalReason: "risk_accepted", ResolvedReason: "no_longer_affected",
	}}
	anon := findingFor(report.Caller{Anonymous: true}, row)
	if anon.DismissalReason != nil || anon.ResolvedReason != nil || anon.ResolvedAt != nil || anon.Status != gen.VulnerabilityStatus("confirmed") {
		t.Errorf("anonymous: %+v", anon)
	}
	signed := findingFor(report.Caller{}, row)
	if signed.DismissalReason == nil || signed.ResolvedReason == nil {
		t.Errorf("signed in: %+v", signed)
	}
}

// advisoryDB answers the statements of the advisory read by their name and writes down each it is asked: the advisory resolves where
// known is true, and the list of findings holds one finding of the repository finding when the caller reads that repository whole.
// The SQL itself is the integration test's (test/integration/vulnapi).
type advisoryDB struct {
	known   bool
	finding int64
	mu      sync.Mutex
	asked   []string
}

func (d *advisoryDB) InTx(context.Context, func(meta.Tx) error) error {
	return errors.New("the advisory read writes nothing")
}

func (d *advisoryDB) Read(_ context.Context, fn func(q.DBTX) error) error { return fn(d) }

func (d *advisoryDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("the advisory read writes nothing")
}

func (d *advisoryDB) name(sql string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(sql, "-- name: "), " ")
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, name)
	return name
}

func (d *advisoryDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if d.name(sql) == "VulnAdvisoryResolve" && d.known {
		return zeroRow{}
	}
	return fakeRow{err: pgx.ErrNoRows}
}

func (d *advisoryDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	// The first list of IDs among the list's parameters is the repositories the caller reads whole; the flags before it come and go.
	if d.name(sql) == "VulnFindingsList" && d.finding != 0 {
		i := slices.IndexFunc(args, func(a any) bool { _, ok := a.([]int64); return ok })
		if whole, _ := args[max(i, 0)].([]int64); slices.Contains(whole, d.finding) {
			return &findingRows{repo: d.finding}, nil
		}
	}
	return &fakeRows{at: -1}, nil
}

// zeroRow is a row of zero values.
type zeroRow struct{}

func (zeroRow) Scan(...any) error { return nil }

// findingRows is one row of the list of findings: its id and repository, the rest zero.
type findingRows struct {
	fakeRows
	repo int64
	done bool
}

func (r *findingRows) Next() bool {
	more := !r.done
	r.done = true
	return more
}

func (r *findingRows) Scan(dest ...any) error {
	*dest[0].(*string) = "01933b2a-7c1e-7d10-9a4b-3f0e2c1d0a11"
	*dest[1].(*int64) = r.repo
	return nil
}

// advisoryScope reads the repositories it names whole and no other.
type advisoryScope struct{ reads []string }

func (s advisoryScope) Shape(key qname.Repo) authz.ReadShape {
	if slices.Contains(s.reads, key.Key) {
		return authz.ReadAll
	}
	return authz.ReadNone
}

func (s advisoryScope) MayRead(key qname.Repo, _, _ string) bool {
	return s.Shape(key) == authz.ReadAll
}

func (s advisoryScope) MayReadWiki(key qname.Repo, _, _ string) bool {
	return s.Shape(key) == authz.ReadAll
}

func (s advisoryScope) ReadScopeOn(context.Context, *authz.Index, authz.Subject, qname.Repo, []qname.Repo) (authz.ReadScope, error) {
	return s, nil
}

// advisoryServer serves the advisory read to a signed-in caller who reads the repositories named, over two image repositories.
func advisoryServer(t *testing.T, db *advisoryDB, reads ...string) http.Handler {
	t.Helper()
	repos := packagesReader{repos: map[string]repository.Repository{
		"oci-a": {ID: "1", Name: qr("oci-a"), Class: repository.Local, Format: "oci"},
		"oci-b": {ID: "2", Name: qr("oci-b"), Class: repository.Local, Format: "oci"},
	}}
	rep, err := report.New(report.Options{Store: store.NewAPI(db), Repositories: repos})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	New(Options{
		Document: testDocument(t), Identity: Identity{Replica: "r", Role: "api"}, Ready: func() bool { return true },
		Access: allowAll{}, Replicas: fakeReplicas{}, Facts: fakeFacts{},
		Vuln: VulnServices{Report: rep, Decider: packagesDecider{}, Scoper: advisoryScope{reads: reads}},
	}).Register(router)
	res, err := httpserver.NewResolver(nil, "https://quader.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	return httpserver.Chain{Router: router, Resolver: res, Authenticate: httpcaller.Stage(authed), Replica: "r", ReplicaHeader: httpserver.ReplicaAuthenticated}.Handler()
}

// TestR_VULN_019_AnAdvisoryExistsForASignedInCallerOnlyWhereItNamesAFindingTheCallerReads: an advisory of images is stored as a scan
// detects it, so its existence tells that some image of the installation has it. A signed-in caller who reads no finding of an OCI
// advisory gets the 404 of a missing advisory, with the same body and the same statements; one who reads a finding of it gets 200 with
// that finding; one who reads every repository is told every advisory, a found one without a finding with an empty list. Unit,
// milliseconds; no payload.
func TestR_VULN_019_AnAdvisoryExistsForASignedInCallerOnlyWhereItNamesAFindingTheCallerReads(t *testing.T) {
	const path = "/api/v1/vulnerabilities/advisories/OCI/CVE-2026-0001"
	ask := func(db *advisoryDB, reads ...string) (int, string, []string) {
		w := get(advisoryServer(t, db, reads...), path)
		var p map[string]any
		if w.Code != http.StatusOK && json.Unmarshal(w.Body.Bytes(), &p) == nil {
			// The request's id is the one member of a problem that differs from request to request.
			delete(p, "requestId")
			b, _ := json.Marshal(p)
			return w.Code, string(b), db.asked
		}
		return w.Code, w.Body.String(), db.asked
	}
	missingCode, missingBody, missingAsked := ask(&advisoryDB{}, "oci-a")
	if missingCode != http.StatusNotFound || !strings.Contains(missingBody, "The advisory does not exist.") {
		t.Fatalf("a missing advisory: %d %s", missingCode, missingBody)
	}
	code, body, asked := ask(&advisoryDB{known: true, finding: 2}, "oci-a")
	if code != missingCode || body != missingBody || !slices.Equal(asked, missingAsked) {
		t.Errorf("a stored advisory of an image the caller does not read: %d %s %v, want the missing one's %d %s %v",
			code, body, asked, missingCode, missingBody, missingAsked)
	}
	if code, body, _ := ask(&advisoryDB{known: true, finding: 2}, "oci-b"); code != http.StatusOK || !strings.Contains(body, `"findings":[{`) {
		t.Errorf("a reader of the finding: %d %s", code, body)
	}
	if code, body, _ := ask(&advisoryDB{known: true}, "oci-a", "oci-b"); code != http.StatusOK || !strings.Contains(body, `"findings":[]`) {
		t.Errorf("a reader of every repository: %d %s", code, body)
	}
	if code, _, _ := ask(&advisoryDB{}, "oci-a", "oci-b"); code != http.StatusNotFound {
		t.Errorf("a missing advisory for a reader of every repository: %d", code)
	}
}
