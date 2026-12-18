//go:build integration

// Package helmvirtual tests what only the integration stack shows of the virtual class of the Helm format (formats/helm.md R-HELM-017,
// R-HELM-018): a virtual repository over a local member and a remote member of the counting test upstream test/helmstub. The merged index
// with the virtual repository's contextPath, a chart in both members taken per version from the local one first, a chart the local member
// claims served from it alone, a caller who may not fill the remote seeing what it stored, an archive from each member, an upload through
// the virtual repository landing in its deploy target, and the refusals without a target and of a removal. The merge's order, the kept
// rendition and the claims it is validated against are the unit tests' and the kit's (internal/formats/helm). The stub runs in the test
// process on TLS; the replica reaches it through app.Options.DialOverride. Archives of about 300 bytes.
//
// What these tests do not prove, and who does: that helm reads a virtual repository (helm dependency update of a chart that names it) and
// that helm cm-push finds api/charts by the index's contextPath, which is the e2e set helm's (R-HELM-024).
package helmvirtual

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/helmstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// local and remote are the members; all is the virtual repository over both with local as its deploy target, readOnly the same
	// members without one.
	local    = "helm-local"
	remote   = "helm-remote"
	all      = "helm-all"
	readOnly = "helm-ro"
	dir      = "charts"
)

// tenv is one installation with one replica, the stub, an administrator's token, carol's, who reads every repository and may not
// fill the remote (its cacheFillAction is deploy), dave's, who may read and deploy to the local member and the virtual repository and
// holds no manage, and nina's, who reads the virtual repository and the chart tiny alone in its members (a package include).
type tenv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *helmstub.Server
	r     *testenv.Replica
	admin string
	carol string
	dave  string
	nina  string
}

// at is the tenv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *tenv) at(t *testing.T) *tenv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newEnv makes the installation. Its one replica starts after the members joined and reads them in its first snapshot; the local member
// holds nothing yet: the test publishes its first versions through the virtual repository.
func newEnv(t *testing.T) *tenv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("helmvirtual", helmstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &tenv{t: t, stub: helmstub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "helmvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	// The local member claims no name by itself, so that tiny is merged from both members; it claims acme-app by hand (R-REPO-023).
	e.st.Repository(local, "local", "helm", `{"local":{"autoClaim":false}}`)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme-app', 'manual', 'members' FROM repositories WHERE key = $1`, local)
	e.st.Repository(remote, "remote", "helm", remoteConfig(t, run.URL(dir)))
	ops, carol, dave := e.st.User("ops"), e.st.User("carol"), e.st.User("dave")
	e.st.Bind("admin", ops)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	for _, v := range []string{all, readOnly} {
		e.st.Repository(v, "virtual", "helm", "")
		for i, m := range []string{local, remote} {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, local)
	e.st.Policy("helm-readers", []string{"read"}, []string{local, remote, all, readOnly}, carol)
	e.carol = e.st.Token(carol, scope.Default())
	e.st.Policy("helm-deployers", []string{"read", "deploy"}, []string{local, all}, dave)
	e.dave = e.st.Token(dave, scope.Default())
	nina := e.st.User("nina")
	e.st.Policy("helm-tiny-virtual", []string{"read"}, []string{all}, nina)
	e.st.Policy("helm-tiny", []string{"read"}, []string{local, remote}, nina)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', 'tiny' FROM authz_policy WHERE name = 'helm-tiny'`)
	e.nina = e.st.Token(nina, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of a directory of the stub whose CDN host is an extra host, filled only by a caller who may deploy.
func remoteConfig(t *testing.T, url string) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{map[string]any{"pattern": helmstub.CDNHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "deploy",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800,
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

// send is a client's request below a repository's URL with the token as Basic credentials, as helm and the push plugin send it; a body
// goes chunked, as the plugin streams it.
func (e *tenv) send(method, repo, p, token, contentType string, body []byte) testenv.Answer {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = io.MultiReader(bytes.NewReader(body))
	}
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), method, origin+"/api/helm/"+project+"/"+repo+"/"+p, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host = testenv.DefaultHost
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("ci:"+token)))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	c := &http.Client{Timeout: 10 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		c.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(e.t)}
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

// push is the push plugin's request (helm cm-push): the archive in the form's field chart, under its file name
// <name>-<version>.tgz, to <repo>api/charts, as the administrator.
func (e *tenv) push(repo, file string, archive []byte) testenv.Answer {
	e.t.Helper()
	return e.pushAs(e.admin, repo, file, archive)
}

// pushAs is push with the token of another caller.
func (e *tenv) pushAs(token, repo, file string, archive []byte) testenv.Answer {
	e.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, err := w.CreateFormFile("chart", file)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = p.Write(archive)
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	return e.send(http.MethodPost, repo, "api/charts", token, w.FormDataContentType(), b.Bytes())
}

// requests counts the stub's requests of a kind for paths that end in suffix.
func (e *tenv) requests(kind, suffix string) int {
	return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.HasSuffix(en.Path, suffix) })
}

// items counts the live items of a repository at a path.
func (e *tenv) items(repo, p string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2 AND i.trashed_at IS NULL`, repo, p)
}

// merged is an index answer: the versions of each chart with the first twelve characters of their digests, "<version>@<digest>", and the
// context path.
type merged struct {
	versions    map[string][]string
	contextPath string
}

func readIndex(t *testing.T, a testenv.Answer) merged {
	t.Helper()
	var doc struct {
		Entries map[string][]struct {
			Version string   `yaml:"version"`
			Digest  string   `yaml:"digest"`
			URLs    []string `yaml:"urls"`
		} `yaml:"entries"`
		ServerInfo struct {
			ContextPath string `yaml:"contextPath"`
		} `yaml:"serverInfo"`
	}
	if a.Status != http.StatusOK || yaml.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the index: %d %.300s", a.Status, a.Body)
	}
	out := merged{versions: map[string][]string{}, contextPath: doc.ServerInfo.ContextPath}
	for name, vs := range doc.Entries {
		for _, v := range vs {
			if len(v.URLs) != 1 || v.URLs[0] != "charts/"+name+"/"+name+"-"+v.Version+".tgz" {
				t.Errorf("%s %s names %v, want its relative URL in the virtual repository", name, v.Version, v.URLs)
			}
			out.versions[name] = append(out.versions[name], v.Version+"@"+v.Digest[:12])
		}
	}
	return out
}

// chart is a chart archive as helm package writes it, of about 300 bytes: its Chart.yaml and a values.yaml whose comment is seed.
func chart(t *testing.T, name, version, seed string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{
		{name + "/Chart.yaml", "apiVersion: v2\nname: " + name + "\ndescription: A chart of the test\ntype: application\nversion: " + version + "\n"},
		{name + "/values.yaml", "# " + seed + "\nreplicaCount: 1\n"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f[1]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
