//go:build integration

package terraformremote

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/sourcestub"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// srcEnv is one installation whose remotes' module locations point at the source stub: S3, GCS, Mercurial over HTTP, Basic credentials in
// the address and Git over SSH (R-TF-017, Q-TF-104 to Q-TF-110). The registry stub answers as registry.terraform.io; the module version
// acme/vault/aws 3.0.0 is given each step's location (SetModuleLocation), and each step fetches it through a repository of its own.
type srcEnv struct {
	t        *testing.T
	st       *testenv.Stack
	reg      *terraformstub.Server
	src      *sourcestub.Server
	tls      *sourcestub.Running
	plain    *sourcestub.Running
	ssh      *sourcestub.Running
	r        *testenv.Replica
	admin    string
	sshKey   string // the client's private key, PEM
	saKey    string // the service account's JSON key
	awsKey   [2]string
	basicPwd string
}

// at is the srcEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *srcEnv) at(t *testing.T) *srcEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

func newSrcEnv(t *testing.T) *srcEnv {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("sourcestub", append([]string{modUpstream, "127.0.0.1"}, sourcestub.Hosts...)...)
	if err != nil {
		t.Fatal(err)
	}
	e := &srcEnv{t: t}
	// The client's SSH key and the service account's key are made for the run; the AWS key is the documentation's example, assembled.
	_, edKey, _ := ed25519.GenerateKey(rand.Reader)
	block, err := ssh.MarshalPrivateKey(edKey, "")
	if err != nil {
		t.Fatal(err)
	}
	e.sshKey = string(pem.EncodeToMemory(block))
	sshPub, _ := ssh.NewPublicKey(edKey.Public())
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(rk)
	sa, _ := json.Marshal(map[string]string{
		"type": "service_account", "client_email": "reader@quader-test.iam.gserviceaccount.com", "private_key_id": "k1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "https://oauth2.googleapis.com/token",
	})
	e.saKey = string(sa)
	e.awsKey = [2]string{"AKID" + "EXAMPLE", "wJalrXUtnFEMI/K7MDENG" + "/bPxRfiCYEXAMPLEKEY"}
	e.basicPwd = "s3cret-" + strconv.Itoa(len(e.sshKey))

	cfg := sourcestub.Config{BasicUser: "rita", BasicPassword: e.basicPwd, SSHClient: sshPub}
	cfg.AWS.ID, cfg.AWS.Secret = e.awsKey[0], e.awsKey[1]
	cfg.ServiceAccount.Email, cfg.ServiceAccount.Key = "reader@quader-test.iam.gserviceaccount.com", &rk.PublicKey
	if e.src, err = sourcestub.New(cfg); err != nil {
		t.Fatal(err)
	}
	if e.reg, err = terraformstub.New(terraformstub.Config{}); err != nil {
		t.Fatal(err)
	}
	reg, err := e.reg.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	dial := map[string]string{modUpstream + ":443": reg.Addr}
	for _, start := range []func() (*sourcestub.Running, error){
		func() (*sourcestub.Running, error) { return e.src.Start("127.0.0.1:0", ss.ServerConfig()) },
		func() (*sourcestub.Running, error) { return e.src.StartPlain("127.0.0.1:0") },
		func() (*sourcestub.Running, error) { return e.src.StartSSH("127.0.0.1:0") },
	} {
		run, err := start()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = run.Close() })
		for k, v := range run.DialOverride() {
			dial[k] = v
		}
		switch {
		case e.tls == nil:
			e.tls = run
		case e.plain == nil:
			e.plain = run
		default:
			e.ssh = run
		}
	}
	t.Cleanup(func() { _ = reg.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "terraformremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	rita := e.st.User("rita")
	e.st.Bind("admin", rita)
	e.admin = e.st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: dial})
	return e
}

// create makes a remote Terraform repository of the registry stub through the management API, with the extra hosts and remote.sources.
func (e *srcEnv) create(key string, hosts []any, sources map[string]any) {
	e.t.Helper()
	remote := map[string]any{"url": "https://" + modUpstream + "/", "extraHosts": hosts, "outboundProxy": map[string]any{"mode": "direct"}}
	if sources != nil {
		remote["sources"] = sources
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+modProject+"/repositories", e.admin,
		map[string]any{"key": key, "class": "remote", "format": "terraform", "remote": remote})
	if a.Status != http.StatusCreated {
		e.t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
}

// fetch points the module version acme/vault/aws 3.0.0 at loc and asks the repository for its download answer and the archive it names.
func (e *srcEnv) fetch(repo, loc, archive string) testenv.Answer {
	e.t.Helper()
	return e.fetchModule(repo, terraformstub.ArchiveModule, "3.0.0", loc, archive)
}

// fetchModule is fetch for another module version of the stub.
func (e *srcEnv) fetchModule(repo, module, ver, loc, archive string) testenv.Answer {
	e.t.Helper()
	e.reg.SetModuleLocation(module, ver, loc)
	base := "/api/terraform/" + modProject + "/" + repo + "/v1/modules/" + module + "/" + ver + "/"
	d := e.st.Do(e.r, http.MethodGet, base+"download", e.admin, nil)
	if got := d.Header.Get("X-Terraform-Get"); d.Status != http.StatusNoContent || !strings.Contains(got, "/"+ver+"/"+archive+"?") {
		e.t.Fatalf("%s: download answer %d %q %s, want Quader's %s", repo, d.Status, got, d.Body, archive)
	}
	return e.st.Do(e.r, http.MethodGet, base+archive, e.admin, nil)
}

// marks are the marks of each repository's copy of a module version in its details (Q-TF-109), by the repository's key; the version's
// metadata names no unencryptedSource of its own, since the mark is a copy's.
func (e *srcEnv) marks(module, ver string) map[string][]string {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", module))+"/versions/"+ver, e.admin, nil)
	var d struct {
		Metadata     map[string]any `json:"metadata"`
		Repositories []struct {
			Key   string   `json:"key"`
			Marks []string `json:"marks"`
		} `json:"repositories"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil {
		e.t.Fatalf("details of %s %s: %d %.300s", module, ver, a.Status, a.Body)
	}
	if _, ok := d.Metadata["unencryptedSource"]; ok {
		e.t.Errorf("the metadata of %s %s names unencryptedSource: the mark is a copy's", module, ver)
	}
	out := map[string][]string{}
	for _, r := range d.Repositories {
		out[strings.TrimPrefix(r.Key, modProject+"/")] = r.Marks
	}
	return out
}

func (e *srcEnv) knownHosts(key ssh.PublicKey) string {
	return "[" + sourcestub.SSHHost + "]:" + e.ssh.Port + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

// TestR_TF_017_ARemoteFetchesModulesFromEverySource: one module version through each source a remote fetches itself (R-TF-017): Git over
// SSH with the remote's key and the pinned host key (Q-TF-105), and a host whose key is not the pinned one refused before anything is
// sent; an object of a private S3 bucket signed with the remote's key, as tar.xz, stored as tar.gz (Q-TF-106, Q-TF-110); an object of a
// private GCS bucket with a token of the remote's service account (Q-TF-107); a Mercurial server's archive over HTTP without TLS, whose
// repository's entry in the version's details says so while another remote's copy fetched over TLS does not, though the details describe
// that remote's row (Q-TF-109, Q-TF-110); and an archive whose address carries Basic credentials, sent to that host alone and over
// TLS, whose details do not (Q-TF-108); and an address that answers 401, asked of the upstream again
// (Q-TF-15410); and a key whose allow-list names something else, which is not used (Q-TF-22290). Each archive is a few hundred bytes; the cases run on one installation.
func TestR_TF_017_ARemoteFetchesModulesFromEverySource(t *testing.T) {
	e := newSrcEnv(t)
	tlsHost := sourcestub.Host + ":" + e.tls.Port

	t.Run("Git over SSH with a pinned host key", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-ssh", []any{}, map[string]any{"ssh": map[string]any{
			"privateKey": map[string]any{"value": e.sshKey}, "knownHosts": e.knownHosts(e.src.HostKey()),
		}})
		loc := "git::ssh://git@" + sourcestub.SSHHost + ":" + e.ssh.Port + sourcestub.SSHRepo + "?ref=" + sourcestub.SSHTag
		a := e.fetch("tf-ssh", loc, "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s", a.Status, names, a.Body)
		}
		if n := e.src.SSHSessions(); n != 2 {
			t.Errorf("%d SSH sessions, want 2 (ls-refs and the fetch)", n)
		}
	})

	t.Run("an SSH host whose key is not pinned is refused", func(t *testing.T) {
		e := e.at(t)
		other, _, _ := ed25519.GenerateKey(rand.Reader)
		otherPub, _ := ssh.NewPublicKey(other)
		e.create("tf-ssh-wrong", []any{}, map[string]any{"ssh": map[string]any{
			"privateKey": map[string]any{"value": e.sshKey}, "knownHosts": e.knownHosts(otherPub),
		}})
		before := e.src.SSHSessions()
		loc := "git::ssh://git@" + sourcestub.SSHHost + ":" + e.ssh.Port + sourcestub.SSHRepo + "?ref=" + sourcestub.SSHTag
		a := e.fetch("tf-ssh-wrong", loc, "archive.tar.gz")
		if a.Status != http.StatusBadGateway || a.Code(t) != "upstream_ssh_host_key_refused" || e.src.SSHSessions() != before {
			t.Fatalf("archive %d %s, %d sessions after %d: want 502 upstream_ssh_host_key_refused and no session", a.Status, a.Body, e.src.SSHSessions(), before)
		}
	})

	t.Run("a private S3 object as tar.xz", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-s3", []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": true}}, map[string]any{"s3": map[string]any{
			"accessKeyId": e.awsKey[0], "secretAccessKey": map[string]any{"value": e.awsKey[1]},
		}})
		a := e.fetch("tf-s3", "s3::https://"+tlsHost+"/private/net/v3.tar.xz?region=eu-test-1", "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s", a.Status, names, a.Body)
		}
	})

	t.Run("a private GCS object", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-gcs", []any{map[string]any{"pattern": sourcestub.GoogleStorageHost, "sendCredentials": false}},
			map[string]any{"gcs": map[string]any{"serviceAccountKey": map[string]any{"value": e.saKey}}})
		a := e.fetch("tf-gcs", "gcs::https://"+sourcestub.GoogleStorageHost+"/storage/v1/private/mods/net.zip", "archive.zip")
		if a.Status != http.StatusOK || !strings.HasPrefix(string(a.Body), "PK") {
			t.Fatalf("archive %d %.300s", a.Status, a.Body)
		}
	})

	t.Run("a Mercurial archive over HTTP without TLS", func(t *testing.T) {
		e := e.at(t)
		hosts := []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": false}}
		e.create("tf-hg-tls", hosts, nil)
		e.create("tf-hg", hosts, nil)
		// A module of its own, held by two remotes: first fetched over TLS, so that the details describe that remote's row, then over
		// HTTP. The mark follows each copy, not the row the details describe (Q-TF-109).
		a := e.fetchModule("tf-hg-tls", terraformstub.GitModule, "4.0.0", "hg::https://"+tlsHost+"/hg/net?rev=v3", "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Equal(names, []string{"main.tf"}) {
			t.Fatalf("archive over TLS %d %v %.300s, want main.tf alone at its root", a.Status, names, a.Body)
		}
		a = e.fetchModule("tf-hg", terraformstub.GitModule, "4.0.0", "hg::http://"+sourcestub.Host+":"+e.plain.Port+"/hg/net?rev=v3", "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Equal(names, []string{"main.tf"}) {
			t.Fatalf("archive %d %v %.300s, want main.tf alone at its root", a.Status, names, a.Body)
		}
		got := e.marks(terraformstub.GitModule, "4.0.0")
		if !slices.Equal(got["tf-hg"], []string{"unencryptedSource"}) || got["tf-hg-tls"] != nil {
			t.Errorf("marks %v, want unencryptedSource on tf-hg alone", got)
		}
	})

	t.Run("Basic credentials in the location go to its host alone", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-basic", []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": false}}, nil)
		a := e.fetch("tf-basic", "https://rita:"+e.basicPwd+"@"+tlsHost+"/basic/net.tar.gz", "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s", a.Status, names, a.Body)
		}
		if n := e.src.Counts().WithAuth(sourcestub.Host, "Basic"); n != 1 {
			t.Errorf("%d requests with Basic credentials, want 1", n)
		}
		for repo, m := range e.marks(terraformstub.ArchiveModule, "3.0.0") {
			if m != nil {
				t.Errorf("%s's copy of a module fetched over TLS is marked %v", repo, m)
			}
		}
		stored := e.st.Number(`SELECT count(*) FROM remote_url_map WHERE upstream_url LIKE '%' || $1 || '%'`, e.basicPwd)
		if stored != 0 {
			t.Errorf("the credential of the location is in %d rows of the URL map", stored)
		}
	})

	t.Run("a location that answers 401 is asked for again", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-moved", []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": false}}, nil)
		a := e.fetch("tf-moved", "https://"+tlsHost+"/basic/net.tar.gz", "archive.tar.gz")
		if a.Status != http.StatusBadGateway || a.Code(t) != "terraform_module_source_refused" {
			t.Fatalf("archive %d %.300s, want 502 terraform_module_source_refused", a.Status, a.Body)
		}
		// The upstream names another address, and the stored download answer is inside its metadata period.
		e.reg.SetModuleLocation(terraformstub.ArchiveModule, "3.0.0", "hg::https://"+tlsHost+"/hg/net?rev=v3")
		a = e.st.Do(e.r, http.MethodGet, "/api/terraform/"+modProject+"/tf-moved/v1/modules/"+terraformstub.ArchiveModule+"/3.0.0/archive.tar.gz", e.admin, nil)
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s, want it from the new location", a.Status, names, a.Body)
		}
	})
	t.Run("a location that carries a credential now is fetched from its own address", func(t *testing.T) {
		e := e.at(t)
		e.create("tf-signed", []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": false}}, nil)
		module := "/api/terraform/" + modProject + "/tf-signed/v1/modules/" + terraformstub.ArchiveModule + "/3.0.0/"
		get := func(path string) testenv.Answer { return e.st.Do(e.r, http.MethodGet, module+path, e.admin, nil) }
		// The download answer keeps the address of before, which refuses the fetch without a credential.
		e.reg.SetModuleLocation(terraformstub.ArchiveModule, "3.0.0", "https://"+tlsHost+"/basic/before.tar.gz")
		if a := get("download"); a.Status != http.StatusNoContent {
			t.Fatalf("download answer %d %.300s", a.Status, a.Body)
		}
		addresses := func() int64 {
			return e.st.Number(`SELECT count(*) FROM remote_url_map m JOIN repositories r ON r.id = m.repo_id WHERE r.key = 'tf-signed' AND m.path LIKE '%/archive.%'`)
		}
		if n := addresses(); n != 1 {
			t.Fatalf("%d addresses of the archive are kept, want the first one's", n)
		}
		e.reg.SetModuleLocation(terraformstub.ArchiveModule, "3.0.0", "https://rita:"+e.basicPwd+"@"+tlsHost+"/basic/net.tar.gz")
		a := get("archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s, want it from the address that carries the credential", a.Status, names, a.Body)
		}
		if n := addresses(); n != 0 {
			t.Errorf("%d addresses of the archive are kept beside a location with a credential, want none", n)
		}
	})
	t.Run("a key reads only what its allow-list names", func(t *testing.T) {
		e := e.at(t)
		sources := func(repository, bucket string, s3Key map[string]any) map[string]any {
			return map[string]any{
				"ssh": map[string]any{
					"privateKey": map[string]any{"value": e.sshKey}, "knownHosts": e.knownHosts(e.src.HostKey()),
					"allowedRepositories": []string{sourcestub.SSHHost + ":" + e.ssh.Port + repository},
				},
				"s3": map[string]any{"accessKeyId": e.awsKey[0], "secretAccessKey": s3Key, "allowedBuckets": []string{bucket}},
			}
		}
		key := map[string]any{"value": e.awsKey[1]}
		e.create("tf-limited", []any{map[string]any{"pattern": sourcestub.Host, "sendCredentials": true}}, sources("/other", "private/other", key))
		sessions := e.src.SSHSessions()
		gitLoc := "git::ssh://git@" + sourcestub.SSHHost + ":" + e.ssh.Port + sourcestub.SSHRepo + "?ref=" + sourcestub.SSHTag
		s3Loc := "s3::https://" + tlsHost + "/private/net/v3.tar.xz?region=eu-test-1"
		for loc, list := range map[string]string{gitLoc: "remote.sources.ssh.allowedRepositories", s3Loc: "remote.sources.s3.allowedBuckets"} {
			module := map[string]string{gitLoc: terraformstub.GitModule, s3Loc: terraformstub.ArchiveModule}[loc]
			ver := map[string]string{gitLoc: "4.0.0", s3Loc: "3.0.0"}[loc]
			a := e.fetchModule("tf-limited", module, ver, loc, "archive.tar.gz")
			if a.Status != http.StatusBadGateway || a.Code(t) != "terraform_module_source_refused" || !strings.Contains(string(a.Body), list) {
				t.Errorf("%s: %d %.400s, want 502 terraform_module_source_refused that names %s", loc, a.Status, a.Body, list)
			}
		}
		if n := e.src.SSHSessions(); n != sessions {
			t.Errorf("%d SSH sessions after the refusal, want the %d before it", n, sessions)
		}
		patch := func(bucket string, s3Key map[string]any) testenv.Answer {
			return e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+modProject+"/repositories/tf-limited", e.admin,
				map[string]any{"remote": map[string]any{"sources": map[string]any{"s3": map[string]any{"secretAccessKey": s3Key, "allowedBuckets": []string{bucket}}}}},
				"Content-Type", "application/merge-patch+json", "If-Match", "*")
		}
		if a := patch("private/net", map[string]any{"set": true}); a.Status != http.StatusUnprocessableEntity || a.Code(t) != "secret_value_required" {
			t.Errorf("a wider list with the kept key: %d %.300s, want 422 secret_value_required", a.Status, a.Body)
		}
		if a := patch("private/net", key); a.Status != http.StatusOK {
			t.Fatalf("a wider list with the key: %d %.300s", a.Status, a.Body)
		}
		a := e.fetch("tf-limited", s3Loc, "archive.tar.gz")
		if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "main.tf") {
			t.Fatalf("archive %d %v %.300s, want it once the list names its folder", a.Status, names, a.Body)
		}
	})
}
