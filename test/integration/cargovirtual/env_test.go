//go:build integration

// Package cargovirtual tests what only the integration stack shows of the virtual class of the Cargo format (formats/cargo.md
// R-CARGO-019, R-CARGO-020, the search of R-CARGO-014): a virtual repository over two local members and a remote member of the counting
// test upstream test/cargostub. A crate of the three members listed with each version from the first member that has it and its .crate
// from that member, a caller who may not fill the remote member seeing what it stored, a crate the first local member claims served from
// it alone and the stub never asked, the spelling of the first member that holds the crate, a publish, a yank and an unyank through the
// virtual repository landing in its deploy target and refused without one, a first publish through it refused by the shadowing check
// over the other spelling, the search over the members, and auth-required of a public virtual repository over members that are not
// public. The merge's rule, the restricted member, the line left out and the spelling's
// decision over fakes are the unit tests' and the kit's (internal/formats/cargo). The stub runs in the test process on TLS; the replica
// reaches it through app.Options.DialOverride. Crates of two files and about 300 bytes, built in the test.
//
// What these tests do not prove, and who does: that cargo builds through a virtual repository, which is the e2e set cargo's.
package cargovirtual

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// first and second are the local members, remote the stub's registry after them; all is the virtual repository over the three
	// with first as its deploy target, readOnly the same members without one, and public.
	first    = "cargo-first"
	second   = "cargo-second"
	remote   = "cargo-remote"
	all      = "cargo-all"
	readOnly = "cargo-ro"
)

// tenv is one installation with one replica, the stub, an administrator's token, carol's, who reads every repository and may not fill
// the remote member (its cacheFillAction is deploy), dave's, who reads and deploys to the first member and reads the virtual
// repositories, and manages none, and narrow's, who reads the virtual repository and of its members only the crate hello (R-AUTHZ-005).
type tenv struct {
	t      *testing.T
	st     *testenv.Stack
	stub   *cargostub.Server
	r      *testenv.Replica
	admin  string
	carol  string
	dave   string
	narrow string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// crate is a version of the stub's registry.
func crate(name, v string) cargostub.Version {
	return cargostub.Version{Name: name, Version: v, Body: cargotest.Crate(cargotest.Spec{Name: name, Version: v})}
}

// newEnv makes the installation. The first member claims acme_* by hand and nothing by itself, so that a crate of every member is
// merged; the stub serves the crates of the cases.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("cargovirtual", cargostub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: cargostub.New()}
	e.stub.SetCrate("crates", "hello", crate("hello", "1.0.0"), crate("hello", "2.0.0"), crate("hello", "3.0.0"))
	e.stub.SetCrate("crates", "acme_tools", crate("acme_tools", "9.9.9"))
	e.stub.SetCrate("crates", "acme_extra", crate("acme_extra", "1.0.0"))
	e.stub.SetCrate("crates", "core-kit", crate("core-kit", "1.0.0"))
	e.stub.SetCrate("crates", "dual_name", crate("dual_name", "5.0.0"))
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "cargovirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
	}})
	e.st.Repository(first, "local", "cargo", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme_*', 'manual', 'members'
		FROM repositories WHERE key = $1`, first)
	e.st.Repository(second, "local", "cargo", `{"local":{"autoClaim":false}}`)
	e.st.Repository(remote, "remote", "cargo", remoteConfig(t, run.URL("crates")))
	for _, v := range []string{all, readOnly} {
		e.st.Repository(v, "virtual", "cargo", "")
		for i, m := range []string{first, second, remote} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, first)
	// The read-only virtual repository is public over members that are not: an anonymous caller is refused through it (R-AUTHZ-009
	// rule 6), so its config.json says auth-required.
	e.st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", readOnly)
	ops, carol, dave := e.st.User("ops"), e.st.User("carol"), e.st.User("dave")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.st.Policy("cargo-readers", []string{"read"}, []string{first, second, remote, all, readOnly}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	e.st.Policy("cargo-deployers", []string{"read", "deploy"}, []string{first}, dave)
	e.st.Policy("cargo-virtual-readers", []string{"read"}, []string{all, readOnly}, dave)
	e.dave = e.st.Token(dave, scope.Default())
	narrow := e.st.User("narrow")
	e.st.Policy("cargo-narrow-virtual", []string{"read"}, []string{all}, narrow)
	e.st.Policy("cargo-narrow", []string{"read"}, []string{first, second, remote}, narrow)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'hello' FROM authz_policy WHERE name = 'cargo-narrow'`)
	e.narrow = e.st.Token(narrow, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of the stub's registry whose files' and search's hosts are extra hosts, filled only by a caller who may
// deploy.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "authMode": "none", "username": "", "password": nil,
		"extraHosts": []any{
			map[string]any{"pattern": cargostub.DLHost, "sendCredentials": false},
			map[string]any{"pattern": cargostub.APIHost, "sendCredentials": false},
		},
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// do is a client's request below a repository's URL with a token.
func (e *tenv) do(method, repo, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	var b any
	if body != nil {
		b = body
	}
	return e.st.Do(e.r, method, "/api/cargo/"+project+"/"+repo+"/"+p, token, b)
}

// publish sends `cargo publish`'s body of spec to a repository.
func (e *tenv) publish(repo, token string, spec cargotest.Spec) testenv.Answer {
	e.t.Helper()
	return e.do(http.MethodPut, repo, "api/v1/crates/new", token, cargotest.Publish(spec))
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// line is one line of an index file as the tests read it.
type line struct {
	Name   string `json:"name"`
	Vers   string `json:"vers"`
	Cksum  string `json:"cksum"`
	Yanked bool   `json:"yanked"`
	Deps   []struct {
		Name     string `json:"name"`
		Registry string `json:"registry"`
	} `json:"deps"`
}

// index reads an answer as an index file: each version's line.
func index(t *testing.T, a testenv.Answer) map[string]line {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the index file: %d %.300s", a.Status, a.Body)
	}
	out := map[string]line{}
	for l := range strings.Lines(string(a.Body)) {
		var x line
		if err := json.Unmarshal([]byte(l), &x); err != nil {
			t.Fatalf("a line of the index file: %v: %q", err, l)
		}
		out[x.Vers] = x
	}
	return out
}

// versions are an index file's versions, sorted, space-separated.
func versions(idx map[string]line) string {
	var vs []string
	for v := range idx {
		vs = append(vs, v)
	}
	slices.Sort(vs)
	return strings.Join(vs, " ")
}

// code is the code of the first entry of Cargo's error list in an answer, "" for none.
func code(a testenv.Answer) string {
	var p struct{ Errors []struct{ Code string } }
	if json.Unmarshal(a.Body, &p) != nil || len(p.Errors) == 0 {
		return ""
	}
	return p.Errors[0].Code
}
