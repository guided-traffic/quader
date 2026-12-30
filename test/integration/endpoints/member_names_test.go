//go:build integration

package endpoints

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/pem"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/signing/signingtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The members of the two virtual repositories of the sweep that no rule exposes. Their keys, and the paths of the remotes' upstreams,
// hold hiddenWord, which stands in no other text of the installation.
const (
	hiddenWord     = "quokka"
	hiddenNpm      = hiddenWord + "-npm-own"
	hiddenNpmFar   = hiddenWord + "-npm-mirror"
	hiddenFiles    = hiddenWord + "-files-own"
	hiddenFilesFar = hiddenWord + "-files-mirror"
)

// configurationReads are the operations that show a virtual repository's members to who may read its configuration (R-REPO-010), on
// every endpoint.
var configurationReads = []string{"getRepository", "getRepositoryResolution"}

// contentReads are the other operations that name a member on an endpoint without exposure rules, and none on one with them (R-EP-018).
// An operation joins the list when the sweep finds a member's name in its answer.
var contentReads = []string{
	"downloadFile", "getAttestation", "getFileSignatures", "getItem", "getItemProperties", "getNpmVersion", "getPackageVersionSignatures",
	"getVulnerabilitySummary", "listChildren", "listPackageVersions", "listPackages", "previewRepositorySignatureGate", "searchItems",
}

// refusedReads are those of contentReads that answer nothing about the sweep's repositories on an endpoint with rules: the attestation
// names the member in what it signs (R-SIG-054), and a merged listing holds the files of the members a rule exposes.
var refusedReads = []string{"getAttestation", "listChildren"}

// sweepEndpoints is an endpoint with exposure rules, the default of a further endpoint, that serves the API to a person's token.
const sweepEndpoints = `{"partners":{"listen":"127.0.0.1:0","base_url":"https://` + partnersHost + `","surface":["packages","files","api"],` +
	`"auth":{"token_types":["pat"],"bound_tokens_only":false}}}`

// probe is one repository the sweep asks every operation about, with a file it serves.
type probe struct{ repo, path, client, name string }

// sweepParams are the values of the parameters of the operations the sweep asks, by the parameter's name or, where an operation means
// something else by it, by "<operationId>.<name>", which sends an optional parameter too and leaves it out where the value is empty. A
// required parameter that stands in no row fails the sweep.
func sweepParams(p probe, packageID string) map[string]string {
	const id = "00000000-0000-4000-8000-000000000001"
	return map[string]string{
		"projectKey": "it", "repoKey": p.repo, "repository": "it/" + p.repo, "repositories": "it/" + p.repo, "repo": "it/" + p.repo,
		"path": p.path, "listChildren.path": strings.TrimSuffix(p.path[:strings.LastIndex(p.path, "/")+1], "/"),
		"packageId": packageID, "packageName": "widgets", "version": "1.0.0", "badge": "malware.json", "client": p.client, "endpoint": "partners",
		"id": id, "linkId": id, "taskId": id, "downloadId": id, "bulkId": id, "digest": strings.Repeat("0", 64),
		"name": "widgets", "tokenName": "none", "type": "module", "file": "README.md", "kind": "resources", "slug": "none", "q": "widgets",
		"getTerraformModuleView.kind": "submodule", "owner": "user:ops", "module": "tools/own", "ruleKey": "none",
		"searchItems.name": p.name, "explainLimits.subject": "user/ops", "listProjectPermissionPolicies.repository": p.repo,
		"exportAuditEvents.from": "2026-01-01T00:00:00Z", "exportAuditEvents.to": "2026-01-02T00:00:00Z", "getClientSetup.path": map[string]string{"curl": p.path}[p.client],
	}
}

// sweepRequest is the request of a read operation for a probe: every parameter the document requires, and the repository and the path
// where the operation takes them.
func sweepRequest(t *testing.T, path string, item *openapi3.PathItem, op *openapi3.Operation, values map[string]string) string {
	t.Helper()
	query := url.Values{}
	for _, ref := range slices.Concat(item.Parameters, op.Parameters) {
		p := ref.Value
		v, own := values[op.OperationID+"."+p.Name]
		ok := own
		if !own {
			v, ok = values[p.Name]
		}
		asked := p.Required || own && v != "" || !own && slices.Contains([]string{"repository", "repositories", "repo", "path"}, p.Name)
		switch {
		case !asked:
		case !ok:
			t.Errorf("%s requires the parameter %s, for which the sweep has no value: add one to sweepParams", op.OperationID, p.Name)
		case p.In == "path" && p.Name == "path":
			path = strings.Replace(path, "{path}", v, 1) // a file's address holds its slashes
		case p.In == "path":
			path = strings.Replace(path, "{"+p.Name+"}", url.PathEscape(v), 1)
		case p.In == "query":
			query.Set(p.Name, v)
		}
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return path
}

// takesRepository reports whether the operation is asked about a repository: in its path or as a parameter.
func takesRepository(path string, item *openapi3.PathItem, op *openapi3.Operation) bool {
	return strings.Contains(path, "{repoKey}") || slices.ContainsFunc(slices.Concat(item.Parameters, op.Parameters), func(ref *openapi3.ParameterRef) bool {
		return ref.Value.Name == "repository" || ref.Value.Name == "repositories" || ref.Value.Name == "repo"
	})
}

var base64Run = regexp.MustCompile(`[A-Za-z0-9+/_-]{24,}`)

// namesMember reports whether text holds the word of the hidden members, also in what base64 in it decodes to.
func namesMember(text []byte) bool {
	if bytes.Contains(text, []byte(hiddenWord)) {
		return true
	}
	for _, run := range base64Run.FindAll(text, -1) {
		for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			if raw, err := enc.DecodeString(string(run)); err == nil && namesMember(raw) {
				return true
			}
		}
	}
	return false
}

// TestR_EP_018_NoReadOfTheAPINamesAVirtualRepositorysMember asks every GET of the API document that takes a repository about virtual
// repositories whose members no rule exposes. Through the default endpoint the operations that name a member are exactly those listed
// here; through an endpoint with exposure rules only the configuration does, for who may read it, and nothing does for a reader of the
// content. A new operation that can name a member fails the first pass until it is listed, and the second pass says whether it does so
// where it must not. One replica of the role all, five files of 11 to 140 bytes; one request per operation, repository and pass.
func TestR_EP_018_NoReadOfTheAPINamesAVirtualRepositorysMember(t *testing.T) {
	e := newEnv(t, false)
	up := proxytest.NewUpstream(t)
	up.Bytes("/"+hiddenFilesFar+"/tools/far.bin", []byte("a file from afar"), "application/octet-stream")
	local := `{"local":{"autoClaim":false}}`
	e.stack.Repository("npm-open", "local", "npm", local) // a member a rule exposes itself, which holds the version too
	e.stack.Repository(hiddenNpm, "local", "npm", local)
	e.stack.Repository(hiddenNpmFar, "remote", "npm", remoteSettings(t, up.URL+"/"+hiddenNpmFar+"/"))
	e.stack.Repository(hiddenFiles, "local", "generic", "{}")
	e.stack.Repository(hiddenFilesFar, "remote", "generic", remoteSettings(t, up.URL+"/"+hiddenFilesFar+"/"))
	reader := e.stack.User("rhea")
	e.stack.Member("it", reader, "reader")
	readerPAT := e.stack.Token(reader, scope.Default())

	ca := filepath.Join(e.stack.Dir(), "sweep-upstream-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: up.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "sweep", Role: "all", Endpoints: sweepEndpoints, Env: []string{
		`QUADER_PROXY_OUTBOUND_TLS_CA_FILES=["` + ca + `"]`, `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8","::1/128"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false", `QUADER_SERVER_ENDPOINT_RATE_LIMITS={"external":{"requests_per_second":10000,"burst":10000,"key":"principal"}}`,
		"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_SIGNING_IDENTITY_ANNOUNCE_PERIOD=1s", "QUADER_SIGNING_IDENTITY_RELOAD_INTERVAL=1s",
		"QUADER_SIGNING_ATTESTATIONS_WAIT_FOR_CHECKS=1s",
	}})
	must := func(method, path string, body any, want int) testenv.Answer {
		t.Helper()
		a := e.stack.Do(r, method, path, e.opsPAT, body)
		if a.Status != want {
			t.Fatalf("%s %s: %d %s, want %d", method, path, a.Status, a.Body, want)
		}
		return a
	}
	const repos = "/api/v1/projects/it/repositories/"
	for _, v := range []struct {
		key, format string
		members     []string
	}{{"npm-front", "npm", []string{hiddenNpm, "npm-open", hiddenNpmFar}}, {"files-front", "generic", []string{hiddenFiles, hiddenFilesFar}}} {
		must("POST", strings.TrimSuffix(repos, "/"), map[string]any{
			"key": v.key, "class": "virtual", "format": v.format, "virtual": map[string]any{"members": v.members},
		}, http.StatusCreated)
	}

	// The installation's signing identity, so that the version carries npm's registry signature and the files a receipt attestation.
	issuer := signingtest.NewCA(t, "Example Corp")
	leaf, key := issuer.Issue(t, signingtest.Leaf{URIs: []string{"https://quader.example.com/import"}})
	must("POST", "/api/v1/signing/identity/import", map[string]any{
		"key": string(signingtest.KeyPEM(t, key)), "chain": string(issuer.ChainPEM(leaf)), "ca": string(issuer.RootPEM()),
	}, http.StatusCreated)

	tgz := npmTarball(t, "widgets", "1.0.0")
	sum := sha512.Sum512(tgz)
	for _, repo := range []string{hiddenNpm, "npm-open"} {
		must("PUT", "/api/npm/it/"+repo+"/widgets", map[string]any{
			"_id": "widgets", "name": "widgets", "dist-tags": map[string]string{"latest": "1.0.0"},
			"versions": map[string]any{"1.0.0": map[string]any{
				"name": "widgets", "version": "1.0.0", "_id": "widgets@1.0.0",
				"dist": map[string]any{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(sum[:]), "tarball": "http://x/widgets/-/widgets-1.0.0.tgz"},
			}},
			"_attachments": map[string]any{"widgets-1.0.0.tgz": map[string]any{
				"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz),
			}},
		}, http.StatusCreated)
	}
	must("PUT", "/files/it/"+hiddenFiles+"/tools/own.bin", []byte("an own file"), http.StatusCreated)
	must("GET", "/files/it/files-front/tools/far.bin", nil, http.StatusOK) // the remote member's cache holds it from now on
	// A cleanup rule's mark on the own file and on the version.
	for _, repo := range []string{hiddenNpm, hiddenFiles} {
		must("POST", repos+repo+"/cleanup-rules", map[string]any{
			"key": "later", "enabled": false, "lifetime": "permanent", "schedule": "0 3 * * *", "action": "schedule", "execute": map[string]any{"mode": "button"},
			"spec": map[string]any{"conditions": map[string]any{"olderThanDays": 365}},
		}, http.StatusCreated)
	}
	e.exec(`INSERT INTO cleanup_marks (id, rule_id, repo_id, item_id, version_id, marked_at)
		SELECT gen_random_uuid(), c.id, c.repo_id, CASE WHEN i.version_id IS NULL THEN i.id END, i.version_id, now()
		  FROM cleanup_rules c JOIN items i ON i.repo_id = c.repo_id WHERE i.path IN ('tools/own.bin', 'widgets/-/widgets-1.0.0.tgz')`)
	for _, repo := range []string{"npm-front", "npm-open", "files-front"} {
		must("POST", "/api/v1/endpoints/partners/exposure-rules", map[string]any{"name": repo, "repository": "it/" + repo}, http.StatusCreated)
	}

	probes := []probe{
		{"npm-front", "widgets/-/widgets-1.0.0.tgz", "npm", "widgets"},
		{"files-front", "tools/own.bin", "curl", "own"},
		{"files-front", "tools/far.bin", "curl", "far"},
	}
	for _, p := range probes {
		waitFor(t, "the attestation of "+p.path, 30*time.Second, func() bool {
			return e.stack.Do(r, "GET", repos+p.repo+"/attestation?path="+url.QueryEscape(p.path), e.opsPAT, nil).Status == http.StatusOK
		})
	}
	widgets, _ := must("GET", "/api/v1/packages?repository=it/npm-front", nil, http.StatusOK).JSON(t)["items"].([]any)
	if len(widgets) != 1 {
		t.Fatalf("npm-front lists %d packages, want widgets alone", len(widgets))
	}
	packageID, _ := widgets[0].(map[string]any)["id"].(string)

	// pass asks every operation about every probe on an endpoint and returns the operations whose answer names a hidden member, and those
	// that gave no answer of the 2xx range.
	doc := e.val.Document()
	pass := func(t *testing.T, addr, host, tok string) (naming, silent []string) {
		t.Helper()
		began, asked, found, answered := time.Now(), 0, map[string]bool{}, map[string]bool{}
		for path, item := range doc.Paths.Map() {
			op := item.Get
			if op == nil || !takesRepository(path, item, op) {
				continue
			}
			for _, p := range probes {
				target := sweepRequest(t, path, item, op, sweepParams(p, packageID))
				a := e.send(addr, host, "GET", target, tok, nil)
				asked++
				if a.Status == http.StatusTooManyRequests || a.Status >= 500 && a.Status != http.StatusServiceUnavailable && a.Status != http.StatusNotImplemented {
					t.Errorf("%s: %d %s", target, a.Status, a.Body)
				}
				var header bytes.Buffer
				_ = a.Header.Write(&header)
				answered[op.OperationID] = answered[op.OperationID] || a.Status < 300
				if namesMember(header.Bytes()) || namesMember(a.Body) {
					found[op.OperationID] = true
					t.Logf("%s names a member: %d %s", target, a.Status, a.Body)
				}
			}
		}
		for id, ok := range answered {
			if !ok {
				silent = append(silent, id)
			}
		}
		slices.Sort(silent)
		t.Logf("%d requests in %s; no 2xx from %v", asked, time.Since(began), silent)
		return slices.Sorted(maps.Keys(found)), silent
	}
	same := func(t *testing.T, what string, got []string, want ...string) {
		t.Helper()
		if slices.Sort(want); !slices.Equal(got, want) {
			t.Errorf("%s\n%v, want\n%v", what, got, want)
		}
	}
	const naming = "a member's name stands in the answers of"
	t.Run("the default endpoint: the listed operations name a member", func(t *testing.T) {
		got, _ := pass(t, r.Addr("default"), testenv.DefaultHost, e.opsPAT)
		same(t, naming, got, slices.Concat(configurationReads, contentReads)...)
	})
	t.Run("an endpoint with rules, an administrator: the configuration alone", func(t *testing.T) {
		got, silent := pass(t, r.Addr("partners"), partnersHost, e.opsPAT)
		same(t, naming, got, configurationReads...)
		// The others answer, so that the pass asks an answer and no refusal.
		same(t, "of the operations on content no 2xx came from", slices.DeleteFunc(silent, func(id string) bool { return !slices.Contains(contentReads, id) }), refusedReads...)
	})
	t.Run("an endpoint with rules, a reader: nothing", func(t *testing.T) {
		got, _ := pass(t, r.Addr("partners"), partnersHost, readerPAT)
		same(t, naming, got)
	})
}
