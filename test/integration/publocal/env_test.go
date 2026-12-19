//go:build integration

// Package publocal tests what only the integration stack shows of the local class of the pub format (formats/pub.md): the routes through
// the dispatcher and the paths that are none (R-PUB-002), the errors as dart pub prints them with the challenge and the 406 (R-PUB-005),
// the three credentials and an anonymous read (R-PUB-006), the listing rendered from PostgreSQL's rows byte for byte and revalidated with
// 304 (R-PUB-007), the archive with a range, its digest and a signed link, and a
// version's document (R-PUB-008), through the three requests of dart pub publish with every refusal and a repeat (R-PUB-009, R-PUB-010),
// the deploy by path (R-PUB-011), the retraction and the discontinuation through the platform's operations (R-PUB-012), and the delete,
// the restore, the tombstone, a copy and a move (R-PUB-013). The readers, the listing's renderer, the once rule's cases, the errors' bodies
// and a version left out of a listing are the unit tests' and the kit's: no rule hides one version of a local pub repository before the
// format's exposure (package PUB-8). Archives of about a kilobyte built in the test.
package publocal

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	repo    = "pub-local"
	public  = "pub-public"
	release = "pub-release"
	base    = "/api/pub/" + project + "/" + repo + "/"
	media   = "application/vnd.pub.v2+json"
)

// env is one installation with a private, a public and a release local pub repository and five subjects: alice may read, publish,
// overwrite and delete, carol may only read, eve holds no right on the private repository, ops administers the installation (the trash can's restore),
// the service account ci-bot reads and publishes. The private repository shows its existence to a caller who may not read it, so a token
// without read is told 403 (R-PUB-005).
type env struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokA, tokC, tokE, sat, admin string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "publocal", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off",
		// The stack runs no malware scanner: an archive without a verdict is never handed to a signed link (Q-STOR-284).
		"QUADER_MALWARE_ENABLED=false",
		// The issuer double of the CI token listens on the loopback address, which the egress policy denies by default.
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8"]`, "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=300ms",
	}})
	e := &env{t: t, st: st}
	alice, carol, eve, ops := st.User("alice"), st.User("carol"), st.User("eve"), st.User("ops")
	// The format's default of package ownership, which the creation of a repository through the API writes (R-PUB-018).
	st.Repository(repo, "local", "pub", `{"hideExistence":"false","local":{"packageOwnership":"enforce"}}`)
	st.Repository(public, "local", "pub", "")
	st.Repository(release, "local", "pub", "")
	st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", public)
	bot := st.ServiceAccount("ci-bot")
	st.Policy("pub-writers", []string{"read", "deploy"}, []string{repo, public}, bot)
	st.Policy("pub-maintainers", []string{"read", "deploy", "overwrite", "delete"}, []string{repo, public, release}, alice)
	st.Policy("pub-readers", []string{"read"}, []string{repo, release}, carol)
	st.Policy("pub-public-readers", []string{"read"}, []string{public}, eve)
	st.Bind("admin", ops)
	e.tokA, e.tokC, e.tokE = st.Token(alice, scope.Default()), st.Token(carol, scope.Default()), st.Token(eve, scope.Default())
	e.sat = st.Token(bot, scope.Scope{Inherit: true})
	e.admin = st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	return e
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// send sends a request to the replica as dart pub does: the token as Bearer ("" for none), Accept of version 2 unless hdr names another,
// and the headers of hdr in pairs.
func (e *env) send(method, path, token string, body []byte, hdr ...string) testenv.Answer {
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
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", media)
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

// get reads a path below the private repository.
func (e *env) get(token, p string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.send(http.MethodGet, base+p, token, nil, hdr...)
}

// publish runs dart pub publish's three requests against the repository key with the token: versions/new, the form to the address it
// names, the finalize the upload's Location names. It returns the upload's answer and, where it was 204, the finalize's.
func (e *env) publish(key, token string, s pubtest.Spec) (upload, finalize testenv.Answer) {
	e.t.Helper()
	repoBase := "/api/pub/" + project + "/" + key + "/"
	n := e.send(http.MethodGet, repoBase+"api/packages/versions/new", token, nil)
	if n.Status != http.StatusOK {
		return n, testenv.Answer{}
	}
	var doc struct {
		URL    string            `json:"url"`
		Fields map[string]string `json:"fields"`
	}
	if err := jsonUnmarshal(n.Body, &doc); err != nil || !strings.HasSuffix(doc.URL, repoBase+"api/packages/versions/upload") || len(doc.Fields) != 0 {
		e.t.Fatalf("versions/new: %v %s", err, n.Body)
	}
	body, ct := pubtest.Form(pubtest.Archive(s))
	upload = e.send(http.MethodPost, pathOf(e.t, doc.URL), token, body, "Content-Type", ct)
	if upload.Status != http.StatusNoContent {
		return upload, testenv.Answer{}
	}
	return upload, e.send(http.MethodGet, pathOf(e.t, upload.Header.Get("Location")), token, nil)
}

// mustPublish publishes and fails the test unless the version is published.
func (e *env) mustPublish(key, token string, s pubtest.Spec) {
	e.t.Helper()
	u, f := e.publish(key, token, s)
	if u.Status != http.StatusNoContent || f.Status != http.StatusOK {
		e.t.Fatalf("publish %s %s to %s: upload %d %s, finalize %d %s", s.Name, s.Version, key, u.Status, u.Body, f.Status, f.Body)
	}
}

// refused checks a refusal: the status, the JSON body {"error": {"code", "message"}} of version 2, or the upload's XML.
func refused(t *testing.T, a testenv.Answer, want int, code string) {
	t.Helper()
	if a.Status != want {
		t.Fatalf("got %d %s, want %d %s", a.Status, a.Body, want, code)
	}
	switch ct := a.Header.Get("Content-Type"); ct {
	case media:
		var b struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		if err := jsonUnmarshal(a.Body, &b); err != nil || b.Error.Code != code || len(b.Error.Message) < 10 {
			t.Fatalf("got %s, want the JSON error %s", a.Body, code)
		}
	case "application/xml":
		if !bytes.HasPrefix(a.Body, []byte(`<?xml`)) || !bytes.Contains(a.Body, []byte("<Code>"+code+"</Code><Message>")) {
			t.Fatalf("got %s, want the XML error %s", a.Body, code)
		}
	default:
		t.Fatalf("got %d %q %s, want pub's error %s", a.Status, ct, a.Body, code)
	}
}
