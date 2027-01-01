//go:build integration

// Package terraformvirtual tests the virtual class of the Terraform format against the integration stack (formats/terraform.md R-TF-020):
// the merge of two local members' module lists with the winner of each version, the winning member's key in a provider's download
// answer, the network mirror's dispatch by the provider's host (a remote member of the stub's registry, a local member's provider only
// on a host bound to the virtual repository) and a publish through the virtual repository with its gate and the claims of its members;
// and a virtual repository over a local member and a remote member that serves the stub's modules (R-TF-017): the merged list, the
// archive of a version only the remote has, a location the remote cannot fetch that still never reaches the client, and the shadowing
// check of a first publish and of a restore, whose trash entry is one file (storage.md R-STOR-023), with the claim a restore makes.
// The merge's source rule, the left-out members and the documents' shapes are the unit tests' and the kit's (check 5); the remote
// members read the counting stub of test/terraformstub in the test process, as in the area terraformremote.
//
// What these tests do not prove, and who does: that Terraform and OpenTofu install from a virtual repository, which reads the same
// protocols as a local one and a remote one (the e2e set terraform installs through both); nothing a client does differently on a
// virtual repository is known.
package terraformvirtual

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

const project = testenv.DefaultProject

// The repositories: two local members around a remote member of the stub's registry, and the virtual repository over them, whose
// deploy target is the first local member; and a local member and a remote member of the stub as registry.terraform.io, with the
// virtual repository over them, whose deploy target is that local member.
const (
	rA       = "tf-a"
	rB       = "tf-b"
	rRemote  = "tf-remote"
	rVirtual = "tf-all"

	rC       = "tf-c"
	rModules = "tf-modules"
	rMods    = "tf-mods"

	// rClaims is a local repository that claims its names by itself, beside tf-modules in the virtual repository rBeside.
	rClaims = "tf-claims"
	rBeside = "tf-beside"

	// rFirst is a second remote of the stub's modules, as registry.opentofu.org; rTwin the virtual repository over it and tf-modules, in
	// that order (Q-TF-87).
	rFirst = "tf-first"
	rTwin  = "tf-twin"

	// boundHost is the host of the endpoint "tf", whose host_roots binds it to the virtual repository (endpoints.md R-EP-006).
	boundHost = "tf.quader.test"

	// module is a name the stub's registry does not serve: a publish of a name the remote member's upstream serves is refused to a
	// caller without manage as shadowing it (authorization.md R-AUTHZ-018), which is not this area's case of the merge.
	module   = "acme/compute/aws"
	provider = "acme/inventory"

	// modUpstream is the stub's registry as tf-modules reaches it, on port 443: its download answers then carry the production form
	// git::https://github.com/<owner>/<repo>?ref=<commit>, which tf-modules keeps as an archive fetched from codeload.github.com. tf-remote
	// reaches the registry on the stub's own port, which its download answers carry into the GitHub address: a Git repository on a host
	// tf-remote may not reach (Q-TF-100). stubModule is the stub's module, with the versions 1.0.0 and 1.1.0.
	modUpstream = "registry.terraform.io"
	stubModule  = "acme/network/aws"

	// firstUpstream is the stub's registry as tf-first reaches it, on port 443 like modUpstream: the same modules and archives.
	firstUpstream = "registry.opentofu.org"
)

// venv is one installation with the repositories above, the stub, a replica of the role all with the endpoint "tf" and one of the
// role api, and four people: alice is a developer of the project, carol a reader, mia a maintainer (manage), ops the administrator.
type venv struct {
	t    *testing.T
	st   *testenv.Stack
	stub *terraformstub.Server
	run  *terraformstub.Running
	r    *testenv.Replica
	api  *testenv.Replica

	alice, carol, mia, admin string
}

func newEnv(t *testing.T) *venv {
	t.Helper()
	githubHosts := []string{modUpstream, firstUpstream, "github.com", "codeload.github.com"}
	ss, err := stubkit.NewSelfSigned("terraformvirtual", append(slices.Clone(terraformstub.LoopbackHosts), githubHosts...)...)
	if err != nil {
		t.Fatal(err)
	}
	e := &venv{t: t}
	if e.stub, err = terraformstub.New(terraformstub.Config{GitHubHost: "github.com", CodeloadHost: "codeload.github.com"}); err != nil {
		t.Fatal(err)
	}
	if e.run, err = e.stub.Start("127.0.0.1:0", ss.ServerConfig()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.run.Close() })
	dial := e.run.DialOverride()
	for _, h := range githubHosts {
		dial[h+":443"] = e.run.Addr
	}
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "terraformvirtual", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_PROXY_LOCK_POLL_INTERVAL_MS=50",
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	e.remote(rRemote, e.run.URL+"/", terraformstub.DefaultReleaseHost)
	e.remote(rModules, "https://"+modUpstream+"/", "codeload.github.com")
	e.remote(rFirst, "https://"+firstUpstream+"/", "codeload.github.com")
	// tf-c holds modules only, so it needs no signing key and is written as a row; like tf-a and tf-b it claims no name by itself, so
	// that it may hold a module its remote member serves too.
	e.st.Repository(rC, "local", "terraform", `{"local":{"autoClaim":false}}`)
	e.st.Repository(rClaims, "local", "terraform", `{"local":{"autoClaim":true}}`)
	alice, carol, mia, ops := e.st.User("alice"), e.st.User("carol"), e.st.User("mia"), e.st.User("ops")
	e.st.Bind("admin", ops)
	// The roles of the project reach the repositories the test creates after the start: alice is a developer (read and deploy), carol
	// a reader, mia a maintainer, who holds manage.
	e.st.Member(project, alice, "developer")
	e.st.Member(project, carol, "reader")
	e.st.Member(project, mia, "maintainer")
	// A restore asks deploy and delete: with both alice may restore into tf-c, and holds no manage there.
	e.st.Policy("tf-restore", []string{"delete"}, []string{rC}, alice)
	e.admin = e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	e.alice, e.carol, e.mia = e.st.Token(alice, scope.Default()), e.st.Token(carol, scope.Default()), e.st.Token(mia, scope.Default())
	e.r = e.st.Start(t, testenv.ReplicaOptions{
		Name: "web-1", Role: "all", DialOverride: dial,
		Endpoints: `{"tf":{"listen":"127.0.0.1:0","base_url":"http://` + boundHost + `","surface":["packages"],"exposure":"all",` +
			`"auth":{"token_types":["pat","sat","cit"],"bound_tokens_only":false},"host_roots":{"` + boundHost + `":"` + project + `/` + rVirtual + `"}}}`,
	})
	e.api = e.st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})

	// The local members and the virtual repository are created through the management API on the replica of the role api: a local
	// member gets its signing key in the creation (R-TF-008). The members claim no namespace by themselves, so that both may hold the
	// same module; the claims are the case of their own.
	for _, key := range []string{rA, rB} {
		e.create(map[string]any{"key": key, "class": "local", "format": "terraform", "local": map[string]any{"autoClaim": false}})
	}
	e.create(map[string]any{
		"key": rMods, "class": "virtual", "format": "terraform",
		"virtual": map[string]any{"members": []string{rC, rModules}, "deployTarget": rC},
	})
	e.create(map[string]any{
		"key": rBeside, "class": "virtual", "format": "terraform", "virtual": map[string]any{"members": []string{rClaims, rModules}},
	})
	e.create(map[string]any{
		"key": rTwin, "class": "virtual", "format": "terraform", "virtual": map[string]any{"members": []string{rFirst, rModules}},
	})
	e.create(map[string]any{
		"key": rVirtual, "class": "virtual", "format": "terraform",
		"virtual": map[string]any{"members": []string{rA, rRemote, rB}, "deployTarget": rA},
	})
	// The replica of the role all learns of the repositories through the change feed; a publish that ran while it did would be told that
	// the configuration changed under it.
	deadline := time.Now().Add(10 * time.Second)
	for _, v := range []string{rMods, rBeside, rTwin, rVirtual} {
		for e.get(e.carol, v, ".well-known/terraform.json").Status != http.StatusOK {
			if time.Now().After(deadline) {
				t.Fatalf("the replica did not learn of the virtual repository %s within 10 s", v)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	return e
}

// create creates a repository through the management API on the replica of the role api.
func (e *venv) create(doc map[string]any) {
	e.t.Helper()
	if a := e.st.Do(e.api, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin, doc); a.Status != http.StatusCreated {
		e.t.Fatalf("the creation of %v: %d %s", doc["key"], a.Status, a.Body)
	}
}

// remote creates a remote member whose upstream is the stub's registry at url, with one extra host: the stub's release host for tf-remote,
// whose providers the mirror serves, and codeload.github.com for tf-modules, whose modules' archives are GitHub's.
func (e *venv) remote(key, url, extraHost string) {
	e.t.Helper()
	doc, err := json.Marshal(map[string]any{"remote": map[string]any{
		"url": url, "extraHosts": []any{map[string]any{"pattern": extraHost, "sendCredentials": false}},
		"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read", "downloadOnProbe": false,
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "terraform", string(doc))
}

// base is the path of the protocol of a repository.
func base(repo string) string { return "/api/terraform/" + project + "/" + repo + "/" }

func (e *venv) get(token, repo, p string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, base(repo)+p, token, nil)
}

// bound is a request through the endpoint "tf", with its host.
func (e *venv) bound(token, path string) testenv.Answer {
	e.t.Helper()
	return e.st.DoAt(e.r.Addr("tf"), boundHost, http.MethodGet, path, token, nil)
}

// fixture reads a file of the format's unit tests: the module archives hold main.tf and README.md, the provider zips an executable;
// a few hundred bytes each.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "terraform", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// publish uploads a module archive to a repository as a person.
func (e *venv) publish(token, repo, mod, ver string, archive []byte) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodPut, base(repo)+"upload/modules/"+mod+"/"+ver, token, archive)
}

// mustPublish publishes a module archive as alice and fails t on any answer but 201.
func (e *venv) mustPublish(t *testing.T, repo, mod, ver string, archive []byte) {
	t.Helper()
	if a := e.publish(e.alice, repo, mod, ver, archive); a.Status != http.StatusCreated {
		t.Fatalf("publish %s %s to %s: %d %s", mod, ver, repo, a.Status, a.Body)
	}
}

// publishProvider uploads acme/inventory 0.3.0 to a repository: the two fixture zips and the manifest, without the publisher's
// SHA256SUMS.
func (e *venv) publishProvider(t *testing.T, repo string) {
	t.Helper()
	const rel = "terraform-provider-inventory_0.3.0_"
	parts := map[string][]byte{rel + "manifest.json": []byte(`{"version":1,"metadata":{"protocol_versions":["6.0"]}}`)}
	for _, p := range []string{"darwin_arm64", "linux_amd64"} {
		parts[rel+p+".zip"] = fixture(t, filepath.Join("provider", rel+p+".zip"))
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	i := 0
	for name, body := range parts {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="f%d"; filename=%q`, i, name))
		pw, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pw.Write(body); err != nil {
			t.Fatal(err)
		}
		i++
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	a := e.st.Do(e.r, http.MethodPut, base(repo)+"upload/providers/"+provider+"/0.3.0", e.alice, buf.Bytes(), "Content-Type", w.FormDataContentType())
	if a.Status != http.StatusCreated {
		t.Fatalf("publish %s 0.3.0 to %s: %d %s", provider, repo, a.Status, a.Body)
	}
}

// keyID is the key ID of a local repository's primary signing key: the last 16 digits of its fingerprint.
func (e *venv) keyID(t *testing.T, repo string) string {
	t.Helper()
	fp := e.st.Text(`SELECT k.fingerprint FROM tf_signing_keys k JOIN repositories r ON r.id = k.repo_id WHERE r.key = $1 AND k.state = 'primary'`, repo)
	if len(fp) != 40 {
		t.Fatalf("the key of %s: %q", repo, fp)
	}
	return fp[24:]
}

func sum(b []byte) [32]byte { return sha256.Sum256(b) }
