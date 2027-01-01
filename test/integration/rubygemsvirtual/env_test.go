//go:build integration

// Package rubygemsvirtual tests what only the integration stack shows of the virtual class of the RubyGems format (formats/rubygems.md
// R-GEMS-019 to R-GEMS-021, R-GEMS-026): a virtual repository over two local members and a remote member of the counting test upstream
// test/rubygemsstub. The first request of the built index waiting and answering 503 while the job rubygems-index cannot store it, then
// the build; a new virtual repository, a push and a change of its members, claims and rules built without a request; a name both a local and the remote hold served from the local whole, a claim keeping the remote's versions of a name out, a
// name only the remote holds from the remote, its info and .gem from that member; a push through the virtual repository landing in its
// deploy target and appended to versions as one line, read by a Bundler-shaped Range whose digest checks; a yank through it; a reindex
// writing the build anew (R-REPO-016); a caller whose names are filtered; an endpoint that exposes rack ~> 3.0; a virtual repository
// without a deploy target. The run's append over fakes, the MD5 rule and the choice of a name's member are the unit tests'
// (internal/formats/rubygems). Gems of a few kilobytes built in the test, a versions file of a few hundred bytes.
//
// What these tests do not prove, and who does: that gem and Bundler install through a virtual repository, which is package GEMS-11's e2e
// set.
package rubygemsvirtual

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local is the deploy target, other the second local member, remote the member of the stub; all is the virtual repository over
	// the three in this order, bare one over local without a deploy target, fresh one over other and remote a test creates.
	local  = "gems-local"
	other  = "gems-other"
	remote = "gems-remote"
	all    = "gems-all"
	bare   = "gems-bare"
	fresh  = "gems-fresh"
	// claimed is the name the local member claims by hand and does not hold.
	claimed = "claimed"
	// beside is a prefix the local member claims by hand: the remote's gem acme-remote stands beside it and is served.
	beside = "acme-remote-*"
)

// customersHost is the host of the endpoint customers, which serves the packages surface on a listener of its own (R-EP-018).
const customersHost = "gems.acme.test"

const customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`

// tenv is one installation with one replica, the stub and the tokens of the administrator, of narrow, who reads the virtual repository
// and of its members the gems acme-* alone, and of the service account customer-acme, which reads the virtual repository through the
// endpoint customers.
type tenv struct {
	t      *testing.T
	st     *testenv.Stack
	stub   *rubygemsstub.Server
	r      *testenv.Replica
	admin  string
	narrow string
	acme   string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv makes the installation and starts its replica; the stub holds what publish gave it before.
func newEnv(t *testing.T, publish func(s *rubygemsstub.Server)) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("rubygemsvirtual", rubygemsstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: rubygemsstub.New()}
	publish(e.stub)
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "rubygemsvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		"QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	st := e.st
	st.Repository(local, "local", "rubygems", "")
	st.Repository(other, "local", "rubygems", "")
	st.Repository(remote, "remote", "rubygems", remoteConfig(t, run.URL()))
	st.Repository(all, "virtual", "rubygems", "")
	st.Repository(bare, "virtual", "rubygems", "")
	for i, m := range []string{local, other, remote} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, m, i)
	}
	st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, bare, local)
	st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	for _, pattern := range []string{claimed, beside} {
		st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`,
			local, pattern)
	}
	ops, narrow := st.User("ops"), st.User("narrow")
	st.Bind("admin", ops)
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	st.Policy("gems-virtual-readers", []string{"read"}, []string{all}, narrow)
	st.Policy("gems-narrow", []string{"read"}, []string{local, other, remote}, narrow)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme-*' FROM authz_policy WHERE name = 'gems-narrow'`)
	e.narrow = st.Token(narrow, scope.Default())
	acme := st.ServiceAccount("customer-acme")
	st.Policy("gems-customers", []string{"read"}, []string{all, local, other, remote}, acme)
	e.acme = st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", Endpoints: customersEndpoint, DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of the stub as the preset names rubygems.org: the source URL on the files host, the index host an extra host.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
		"extraHosts":   []any{map[string]any{"pattern": rubygemsstub.IndexHost, "sendCredentials": false}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

// send is a client's request below a repository's URL: a read with the token as Basic's password, as gem and Bundler send it; a push
// and a yank with the token alone, as gem sends it.
func (e *tenv) send(method, repo, p, token string, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+"/api/rubygems/"+project+"/"+repo+"/"+p, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	if method == http.MethodGet || method == http.MethodHead {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("bundler:"+token)))
	} else {
		req.Header.Set("Authorization", token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	hc := &http.Client{Timeout: 20 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		hc.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := hc.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// get is the administrator's GET of a path below a repository, with the headers of hdr in pairs.
func (e *tenv) get(repo, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, repo, p, e.admin, nil, hdr...)
}

// push is the administrator's gem push of a gem to a repository.
func (e *tenv) push(repo string, s gemtest.Spec) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPost, repo, "api/v1/gems", e.admin, gemtest.Gem(s), "Content-Type", "application/octet-stream")
}

// builtUntil waits until the stored build of a virtual repository lists exactly the names of want, each as "<name> <its member's key>",
// for at most 15 s. It reads the database and sends no request, since a request asks for a build itself.
func (e *tenv) builtUntil(repo, what string, want ...string) {
	e.t.Helper()
	got := ""
	names := strings.Join(want, "\n")
	testenv.WaitFor(e.t, what, 15*time.Second, func() bool {
		got = e.st.Text(`SELECT coalesce(string_agg(n.name || ' ' || m.key, E'\n' ORDER BY n.name), '') FROM rubygems_build_names n
			JOIN repositories r ON r.id = n.repo_id JOIN repositories m ON m.id = n.member_id WHERE r.key = $1`, repo)
		return got == names
	})
}

// unserved are the names of the virtual repository's build that no member serves any more.
func unserved(e *tenv) string {
	return e.st.Text(`SELECT coalesce(string_agg(n.name, ' ' ORDER BY n.name), '') FROM rubygems_build_names n
		JOIN repositories r ON r.id = n.repo_id WHERE r.key = $1 AND n.member_id = 0`, all)
}

// idle waits until no build of an index runs or is due, for at most 15 s; one that a read asked for may wait for the interval.
func (e *tenv) idle() {
	e.t.Helper()
	testenv.WaitFor(e.t, "the builds of the changes before", 15*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'rubygems-index' AND (state = 'running' OR state = 'queued' AND run_at <= now())`) == 0
	})
}

// manage is a management request of the administrator below a repository's document, which must be answered with status.
func (e *tenv) manage(method, repo, sub string, wantStatus int, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	a := e.st.Do(e.r, method, "/api/v1/projects/"+project+"/repositories"+repo+sub, e.admin, body, hdr...)
	status(e.t, a, wantStatus, method+" "+repo+sub)
	return a
}

// versionsUntil reads the virtual repository's versions until it holds want, for at most 15 s: the build after a change runs as a job.
func (e *tenv) versionsUntil(want string) testenv.Answer {
	e.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		a := e.get(all, "versions")
		if a.Status == http.StatusOK && strings.Contains(string(a.Body), want) {
			return a
		}
		if time.Now().After(deadline) {
			jobs := e.st.Text(`SELECT coalesce(string_agg(state::text || ' ' || coalesce(error::text, ''), E'\n'), '') FROM job WHERE kind = 'rubygems-index'`)
			e.t.Fatalf("versions does not hold %q: %d %s\nthe index jobs:\n%s", want, a.Status, a.Body, jobs)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// status checks an answer's status.
func status(t *testing.T, a testenv.Answer, want int, what string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("%s: %d %.300s, want %d", what, a.Status, a.Body, want)
	}
}

// version is a version of the stub with its .gem, a gem of one file of a few kilobytes.
func version(name, v string) rubygemsstub.Version {
	return rubygemsstub.Version{Version: v, Body: gemtest.Gem(gemtest.Spec{Name: name, Version: v})}
}
