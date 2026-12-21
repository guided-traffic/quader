//go:build integration

// Package vsxvirtual tests what only the integration stack shows of the virtual class of the VS Code extension format (formats/vsx.md
// R-VSX-031 to R-VSX-033): a virtual repository over a local member, its deploy target, and two remote members of the counting test
// upstream test/vsxstub. A name the local holds served from the local and never asked of the stub, an extension's versions of two remotes
// under one address, a search over all three, an upstream's UUID; a publish, an unpublish and their refusals through the virtual; each
// member's own rules, release age and wiki level in what an editor reads, and the control manifest the engine's plan decides. The merge,
// the window of a search and the manifest over fakes are the unit tests' and the kit's (internal/formats/vsx). The stub runs in the test
// process on TLS as open-vsx.localhost. .vsix files of under a kilobyte, built in the test.
package vsxvirtual

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const (
	project = testenv.DefaultProject
	// own is the local member and the deploy target; hub and second are the remotes of the stub's registries of the same names, hub with
	// the default release age and second with none; all is the virtual repository over the three in this order, bare one over own without
	// a deploy target.
	own    = "vsx-own"
	hub    = "vsx-hub"
	second = "vsx-second"
	all    = "vsx-all"
	bare   = "vsx-bare"
	// published is the timestamp of every version a release age lets through.
	published = "2026-01-01T10:00:00.250250Z"
)

// env is one installation with one replica and the stub. lead manages every repository, dev reads all and deploys to own, and dave reads
// what the level internal opens to a signed-in caller: every repository's artifacts, and the wiki of own alone.
type env struct {
	t               *testing.T
	st              *testenv.Stack
	stub            *vsxstub.Server
	r               *testenv.Replica
	lead, dev, dave string
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// newEnv starts the stub, the stack and its replica; seed writes to the database before the replica's first snapshot.
func newEnv(t *testing.T, seed func(e *env)) *env {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("vsxvirtual", vsxstub.LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, stub: vsxstub.New()}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "vsxvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_MALWARE_ENABLED=false",
	}})
	st := e.st
	st.Repository(own, "local", "vsx", "")
	st.Repository(hub, "remote", "vsx", remoteConfig(t, run.URL("hub"), nil))
	st.Repository(second, "remote", "vsx", remoteConfig(t, run.URL("second"), map[string]any{"minimumReleaseAge": 0}))
	st.Repository(all, "virtual", "vsx", "")
	st.Repository(bare, "virtual", "vsx", "")
	for _, m := range []struct {
		virtual, member string
		position        int
	}{{all, own, 0}, {all, hub, 1}, {all, second, 2}, {bare, own, 0}} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, m.virtual, m.member, m.position)
	}
	st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, all, own)
	st.Exec("UPDATE project SET visibility = 'internal' WHERE key = $1", project)
	st.Exec("UPDATE repositories SET visibility_artifacts = 'internal', visibility_wiki = 'private'")
	st.Exec("UPDATE repositories SET visibility_wiki = 'internal' WHERE key = $1", own)
	every := []string{own, hub, second, all, bare}
	lead, dev, dave := st.User("lead"), st.User("dev"), st.User("dave")
	st.Policy("vsx-leads", []string{"read", "deploy", "delete", "manage"}, every, lead)
	st.Policy("vsx-readers", []string{"read"}, every, dev)
	st.Policy("vsx-developers", []string{"deploy"}, []string{own}, dev)
	e.lead, e.dev, e.dave = st.Token(lead, scope.Scope{Inherit: true}), st.Token(dev, scope.Default()), st.Token(dave, scope.Default())
	if seed != nil {
		seed(e)
	}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: run.DialOverride()})
	return e
}

// remoteConfig is a remote of a registry of the stub; vsx is the format's settings member, nil for its defaults.
func remoteConfig(t *testing.T, url string, vsx map[string]any) string {
	t.Helper()
	settings := map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil,
		"clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"},
		"connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 600,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 100, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}}
	if vsx != nil {
		settings["vsx"] = vsx
	}
	doc, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	return string(doc)
}

func at(key, p string) string { return "/api/vsx/" + project + "/" + key + "/" + p }

// get is a GET below a repository's URL with a token.
func (e *env) get(key, p, token string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, at(key, p), token, nil)
}

// post is a POST below a repository's URL with a token, as ovsx sends one.
func (e *env) post(key, p, token string, body []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPost, at(key, p), token, body, "Content-Type", "application/octet-stream")
}

// installBody is the install query code-server 4.151.0 sent in the run of VSX-1 (flags 950), searchBody its extensions view's search.
const (
	installBody = `{"filters":[{"criteria":[{"filterType":7,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	searchBody = `{"filters":[{"criteria":[{"filterType":8,"value":"Microsoft.VisualStudio.Code"},{"filterType":10,"value":"%s"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":50,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	uuidBody = `{"filters":[{"criteria":[{"filterType":4,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"}],` +
		`"pageNumber":1,"pageSize":1}],"assetTypes":[],"flags":950}`
)

// query posts a body to the gallery's query of the virtual repository and answers the extensions as "<id> <version>", the total and the
// asset types of the first version.
func (e *env) query(token, format, value string) (named []string, total int, assets []string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, at(all, "vscode/gallery/extensionquery"), token, []byte(strings.Replace(format, "%s", value, 1)))
	var out struct {
		Results []struct {
			Extensions []struct {
				ExtensionName string
				Publisher     struct{ PublisherName string }
				Versions      []struct {
					Version string
					Files   []struct{ AssetType string }
				}
			}
			ResultMetadata []struct{ MetadataItems []struct{ Count int } }
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || len(out.Results) != 1 {
		e.t.Fatalf("the query answered %d %.400s", a.Status, a.Body)
	}
	if strings.Contains(string(a.Body), vsxstub.Host) || strings.Contains(string(a.Body), at(own, "")) {
		e.t.Errorf("the answer names another address than the virtual's: %.600s", a.Body)
	}
	for i, x := range out.Results[0].Extensions {
		var vs []string
		for _, v := range x.Versions {
			vs = append(vs, v.Version)
		}
		named = append(named, x.Publisher.PublisherName+"."+x.ExtensionName+" "+strings.Join(vs, ","))
		if i == 0 {
			for _, f := range x.Versions[0].Files {
				assets = append(assets, f.AssetType)
			}
		}
	}
	return named, out.Results[0].ResultMetadata[0].MetadataItems[0].Count, assets
}

// from is the key of the member that served an answer.
func from(a testenv.Answer) string {
	return strings.TrimPrefix(a.Header.Get("Quader-Resolved-From"), project+"/")
}

// asked is the number of requests the stub had whose path or query holds the text.
func (e *env) asked(text string) int {
	return e.stub.Counts().Sum(func(x stubkit.Entry) bool { return strings.Contains(x.Path, text) })
}

func spec(id, version string) vsxtest.Spec {
	ns, name, _ := strings.Cut(id, ".")
	return vsxtest.Spec{Namespace: ns, Name: name, Version: version}
}

func released(at string, specs ...vsxtest.Spec) []vsxstub.Version {
	out := make([]vsxstub.Version, 0, len(specs))
	for _, s := range specs {
		out = append(out, vsxstub.Version{Spec: s, Published: at})
	}
	return out
}
