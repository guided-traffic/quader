//go:build integration

// Package rubygemslocal tests what only the integration stack shows of the local class of the RubyGems format (formats/rubygems.md):
// the routes through the dispatcher and the paths that are none (R-GEMS-002), versions, info and names rendered from PostgreSQL's rows
// byte for byte, revalidated with 304 and read whole under a Range (R-GEMS-005), the three specs files and the .rz (R-GEMS-006), every
// error as one line (R-GEMS-007), the three credentials and a revoked token (R-GEMS-008), the push raw and as gem push --attestation's
// form with its refusals (R-GEMS-009), a file once and the version's spelling (R-GEMS-003, R-GEMS-010), the deploy through /files/
// (R-GEMS-011), yank and unyank (R-GEMS-012), delete, restore, the tombstone, copy and move (R-GEMS-013), signin and owners
// (R-GEMS-014), the version's facts and page (R-GEMS-024, R-GEMS-025), an endpoint with a range (R-GEMS-026), a signed gem judged
// under a public-key anchor (R-GEMS-027). The readers, the writers and the rules that need no
// database are the unit tests' and the kit's. Gems of 4 KB built in the test.
package rubygemslocal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "gems-local"
	public  = "gems-public"
	release = "gems-release"
	base    = "/api/rubygems/" + project + "/" + repo + "/"
	files   = "/files/" + project + "/" + repo + "/"
)

// cred is how a request carries a token: as gem push and gem yank send it (the token alone), as Bearer, or as Basic with any user
// name, which gem and Bundler send on a read.
type cred int

const (
	bare cred = iota
	bearer
	basic
)

// customersHost is the host of the second endpoint customers, which serves the packages surface on a listener of its own (R-EP-018).
const customersHost = "gems.acme.test"

const customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`

// env is one installation with a private, a public and a release local RubyGems repository, the last of which enforces package
// ownership, and seven subjects: alice may read, deploy and delete, bob may read and deploy, carol may only read and manages the gems
// Kit* of the release repository, kim reads and manages those alone, dave may read the gems acme-* alone, rita administers the installation (the trash can, the anchors, the endpoints), the service account customer-acme reads
// the private repository through the endpoint customers.
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokB, tokC, tokD, tokK, admin, acme string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "rubygemslocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	e := &env{t: t, st: st}
	alice, bob, carol, dave, kim, rita := st.User("alice"), st.User("bob"), st.User("carol"), st.User("dave"), st.User("kim"), st.User("rita")
	st.Repository(repo, "local", "rubygems", "")
	st.Repository(public, "local", "rubygems", "")
	st.Repository(release, "local", "rubygems", `{"local":{"packageOwnership":"enforce"}}`)
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	st.Policy("gems-writers", []string{"read", "deploy", "delete"}, []string{repo, public, release}, alice)
	st.Policy("gems-publishers", []string{"read", "deploy"}, []string{repo, release}, bob)
	st.Policy("gems-readers", []string{"read"}, []string{repo, public, release}, carol)
	st.Policy("gems-acme-readers", []string{"read"}, []string{repo}, dave)
	st.Policy("gems-kit-managers", []string{"read", "manage"}, []string{release}, carol, kim)
	acme := st.ServiceAccount("customer-acme")
	st.Policy("gems-customers", []string{"read"}, []string{repo}, acme)
	st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'acme-*' FROM authz_policy WHERE name = 'gems-acme-readers'
		UNION ALL SELECT id, 'package', 'include', 'Kit*' FROM authz_policy WHERE name = 'gems-kit-managers'`)
	e.tokA, e.tokB = st.Token(alice, scope.Default()), st.Token(bob, scope.Default())
	e.tokC, e.tokD, e.tokK = st.Token(carol, scope.Default()), st.Token(dave, scope.Default()), st.Token(kim, scope.Default())
	st.Bind("admin", rita)
	e.admin = st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.acme = st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all", Endpoints: customersEndpoint})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// send sends a request to the replica with the token in the form c ("" for none) and the headers of hdr in pairs.
func (e *env) send(method, path, token string, c cred, body []byte, hdr ...string) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	switch {
	case token == "":
	case c == bare:
		req.Header.Set("Authorization", token)
	case c == bearer:
		req.Header.Set("Authorization", "Bearer "+token)
	default:
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	hc := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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

// get reads a path below the private repository as gem and Bundler do, with the token as Basic's password.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, basic, nil, hdr...)
}

// getIn reads a path below another repository of the project as get does.
func (e *env) getIn(key, token, p string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, "/api/rubygems/"+project+"/"+key+"/"+p, token, basic, nil)
}

// push sends a .gem as gem push does: the token alone, the .gem as application/octet-stream.
func (e *env) push(token string, gem []byte) testenv.Answer {
	e.t.Helper()
	return e.pushTo(repo, token, gem)
}

// pushTo is push into another repository of the project.
func (e *env) pushTo(key, token string, gem []byte) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodPost, "/api/rubygems/"+project+"/"+key+"/api/v1/gems", token, bare, gem, "Content-Type", "application/octet-stream")
}

// yank sends gem yank's DELETE with its form.
func (e *env) yank(token, form string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodDelete, base+"api/v1/gems/yank", token, bare, []byte(form), "Content-Type", "application/x-www-form-urlencoded")
}

// status checks an answer's status and, for a refusal, the one line "<code>: <sentence>" of text/plain that gem prints (R-GEMS-007).
func status(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	if code == "" {
		return
	}
	body := string(a.Body)
	sentence, ok := strings.CutPrefix(body, code+": ")
	if !ok || strings.ContainsAny(body, "\r\n") || len(sentence) < 10 || !strings.HasSuffix(sentence, ".") ||
		a.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("got %d %q (%s), want one line %q and a sentence", a.Status, body, a.Header.Get("Content-Type"), code+": …")
	}
}

// effective is what the effective read shows token of a package: the state, the owners, and the publish verdicts of the users named.
func (e *env) effective(repo, pkg, token string, users ...string) string {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/authz/effective?repository="+project+"/"+repo+"&package="+pkg, token, nil)
	var got struct {
		Ownership struct {
			State  string
			Owners []struct{ Owner string }
		}
		Principals []struct {
			Principal string
			Publish   *string
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil {
		e.t.Fatalf("the effective read of %s: %d %s", pkg, a.Status, a.Body)
	}
	owners := []string{}
	for _, o := range got.Ownership.Owners {
		owners = append(owners, o.Owner)
	}
	out := got.Ownership.State + " [" + strings.Join(owners, " ") + "]"
	for _, u := range users {
		verdict := "missing"
		for _, p := range got.Principals {
			if p.Principal != "user:"+u {
				continue
			}
			if verdict = "null"; p.Publish != nil {
				verdict = *p.Publish
			}
		}
		out += " " + u + ":" + verdict
	}
	return out
}
