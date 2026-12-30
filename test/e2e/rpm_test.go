//go:build e2e

package e2e

// The RPM acceptance tests (formats/rpm.md R-RPM-023, R-RPM-024, R-RPM-032, Q-RPM-28, Q-RPM-35): dnf 4 of AlmaLinux 10, dnf5 of Fedora
// and zypper of openSUSE Leap 16, each in a pod of the official image (test/e2e/rpmclients, deploy/dev/rpm-clients.yaml), against a
// virtual repository over a local repository of folder depth 2 and a remote repository of the counting RPM tree test upstream
// (test/rpmstub, deploy/dev/rpmstub.yaml). Both members hold the root el10/noarch: the local one the package the set publishes with the
// publish snippet, the remote one the stub's package, signed upstream with the stub's key a, which the remote holds as its upstream key.
// Every client is configured by the configure snippet the setup API renders for the virtual repository, unchanged, with the token in
// $QUADER_TOKEN: the key file, repo_gpgcheck=1 and the credential in a file only root reads (Q-RPM-29, Q-RPM-30). Each case is one thing a
// client does that no cheaper tier shows:
//
//  1. dnf 4.20 (AlmaLinux 10) installs both packages: its rpm-sequoia reads Quader's one signature with the key file, and it sends the
//     credential of the .repo file preemptively.
//  2. dnf 4.20 without the credential fails and prints the status 401 with the URL of repomd.xml.
//  3. dnf5 (Fedora) installs both packages: its own transport and configuration (the credential, skip_if_unavailable=0).
//  4. zypper (Leap 16) installs both packages: the credential after the challenge, from credentials.d, and the key in rpm's database.
//
// The classes, the merge, the depth, the rotation, the bounds and the digests are the integration areas' (test/integration/rpmlocal,
// rpmremote, rpmvirtual). The set stays in the default profile; its data are two packages of about 7 KB built by rpmbuild
// (test/rpmstub/e2e). docs/developer/e2e.md#the-rpm-tests describes the whole.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/test/rpmstub"
)

const (
	// The set's repositories: the virtual one's members are the local and the remote one, in that order, and its deploy target the
	// local one.
	rpmLocal, rpmRemote, rpmVirtual = "rpm-local", "rpm-remote", "rpm-all"
	// rpmSA reads and deploys on the set's repositories; its token is every client's credential.
	rpmSA = "e2e-rpm"
	// rpmRoot is the one root of the set: the stub's, and the folder the local repository holds the published package in.
	rpmRoot = rpmstub.E2ERoot
)

// rpmImage is one of the three clients: the pin in tools/versions.env that names it and what the image must be.
type rpmImage struct {
	name    string // the suffix of the pod and the image: almalinux10, fedora, leap16
	pin     string // the key in tools/versions.env
	osID    string // ID of /etc/os-release
	version string // the tag of the pin, VERSION_ID of /etc/os-release or its major
	client  string // the client's version command
	series  string // the release series its first line names (R-RPM-023)
}

// The three images of R-RPM-023 and Q-RPM-28.
var (
	rpmAlma   = rpmImage{"almalinux10", "E2E_RPMCLIENTS_ALMALINUX10_IMAGE", "almalinux", "10", "dnf --version", "4.20"}
	rpmFedora = rpmImage{"fedora", "E2E_RPMCLIENTS_FEDORA_IMAGE", "fedora", "45", "dnf5 --version", "5.4"}
	rpmLeap   = rpmImage{"leap16", "E2E_RPMCLIENTS_LEAP16_IMAGE", "opensuse-leap", "16.0", "zypper --version", "1.14"}

	rpmImages = []rpmImage{rpmAlma, rpmFedora, rpmLeap}
)

// rpmPod returns the namespace of the client pods and the pod of an image; a missing setting is a failure, never a skip.
func rpmPod(t testing.TB, img rpmImage) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_RPM_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_RPM_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_RPM_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh rpm-clients`")
	}
	return ns, prefix + img.name
}

// rpmTry runs a shell script in the pod of an image with the environment given (NAME=value) and stdin (nil for none), and returns its
// output (both streams) and the error of a non-zero exit.
func rpmTry(t testing.TB, img rpmImage, env []string, stdin io.Reader, script string) (string, error) {
	t.Helper()
	ns, pod := rpmPod(t, img)
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(append(append(args, pod, "--", "env"), env...), "sh", "-c", script)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	return out.String(), err
}

func TestR_RPM_032_RPMClients(t *testing.T) {
	for _, img := range rpmImages {
		t.Run("R-RPM-023 "+img.name+" is the pinned release with its client", func(t *testing.T) {
			pin := nugetPinned(t, img.pin)
			m := regexp.MustCompile(`^docker\.io/(?:library|opensuse)/(almalinux|fedora|leap):([0-9.]+)@sha256:[0-9a-f]{64}$`).FindStringSubmatch(pin)
			if m == nil || m[2] != img.version {
				t.Fatalf("%s %q is not the release %s of its image", img.pin, pin, img.version)
			}
			out, err := rpmTry(t, img, nil, nil, `. /etc/os-release && echo "$ID $VERSION_ID" && `+img.client+` | head -1`)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			lines := strings.Split(out, "\n")
			if id, v, _ := strings.Cut(lines[0], " "); id != img.osID || (v != img.version && !strings.HasPrefix(v, img.version+".")) {
				t.Errorf("/etc/os-release of %s says %q, want %s %s", img.name, lines[0], img.osID, img.version)
			}
			if len(lines) < 2 || !regexp.MustCompile(`(^|\s)`+regexp.QuoteMeta(img.series)+`\.\d+`).MatchString(lines[1]) {
				t.Errorf("%s of %s: %q, want the series %s", img.client, img.name, out, img.series)
			}
		})

		// The base URL of the setup snippets is https://localhost:<port>/api/rpm/... The forwarder in the pod carries it to the cluster;
		// curl verifies the edge's certificate for `localhost` with the system's trust, which the entrypoint gave the dev CA. A status
		// line proves the handshake passed; a failed verification ends in curl's exit code 60 and never reaches quader.
		t.Run("R-RPM-023 "+img.name+" trusts the dev CA and reaches the edge", func(t *testing.T) {
			out, err := rpmTry(t, img, nil, nil, fmt.Sprintf(`curl -sS -o /dev/null -w '%%{http_code}' https://localhost:%s/api/v1/formats`, edgePort(t)))
			if err != nil {
				t.Fatalf("curl the edge: %v\n%s", err, out)
			}
			if code := strings.TrimSpace(out); code == "000" || len(code) != 3 {
				t.Fatalf("the edge answered %q", out)
			}
		})
	}
}

// rpmEnv is the set's installation: the token, the repositories and the test upstream's control.
type rpmEnv struct {
	adm   *api
	token string
	stub  *stubControl
	edge  string // localhost:<edge port>
}

func newRPMEnv(t *testing.T) *rpmEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_RPMSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_RPMSTUB_HOST is not set; run `deploy/dev/e2e.sh rpm`")
	}
	e := &rpmEnv{adm: adminAPI(t), edge: "localhost:" + edgePort(t)}
	e.stub = newStubControl(t, "svc/rpmstub", host, "quader-rpmstub", 30*time.Second)
	keyA := string(e.stub.send(t, http.MethodGet, "/-/stub/key?name=a", nil))
	ensureSA(t, e.adm, rpmSA)
	ensurePolicy(t, e.adm, rpmSA, []string{"rpm-*"}, [2]any{"sa:" + rpmSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, rpmSA, 3600, map[string]any{"inherit": true}).Token

	for _, key := range []string{rpmVirtual, rpmLocal, rpmRemote} {
		deleteRepository(t, e.adm, key)
	}
	e.create(t, map[string]any{
		"key": rpmRemote, "class": "remote", "format": "rpm",
		"remote": map[string]any{"url": "https://" + host + "/", "cacheFillAction": "read"},
		"rpm":    map[string]any{"upstreamKeys": keyA},
	})
	e.create(t, map[string]any{"key": rpmLocal, "class": "local", "format": "rpm", "rpm": map[string]any{"depth": 2}})
	e.create(t, map[string]any{
		"key": rpmVirtual, "class": "virtual", "format": "rpm",
		"virtual": map[string]any{"members": []string{rpmLocal, rpmRemote}, "deployTarget": rpmLocal},
		"rpm":     map[string]any{"paths": []string{rpmRoot}},
	})
	rpmReadableOnEveryReplica(t, e.token, rpmVirtual)
	e.stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *rpmEnv) create(t *testing.T, body map[string]any) {
	t.Helper()
	key, _ := body["key"].(string)
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = e.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, e.adm, key) })
}

// rpmReadableOnEveryReplica waits until each packages replica lets the token read the new repository (the bound of R-AUTHZ-028 plus one
// second for the poll and the request): its signing-key.asc answers 200.
func rpmReadableOnEveryReplica(t testing.TB, token, key string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		start := time.Now()
		for {
			r := a.getOverForward("/api/rpm/" + repoRef(key) + "/signing-key.asc")
			if r.Status == 200 {
				break
			}
			if time.Since(start) > within {
				t.Fatalf("replica %d: repository %s answered %s after its creation, want 200 within %s (R-AUTHZ-028)", i, key, r, within)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// snippets are the setup snippets of the virtual repository for a client, by id, for the set's root (credentials=env: the token is the
// reference $QUADER_TOKEN).
func (e *rpmEnv) snippets(t testing.TB, client string) map[string]string {
	t.Helper()
	q := url.Values{"client": {client}, "credentials": {"env"}, "root": {rpmRoot}, "package": {rpmstub.E2ELocal}}
	r := e.adm.get(repoAPI(rpmVirtual)+"/client-setup?"+q.Encode()).want(t, "client setup of "+rpmVirtual+" for "+client, 200)
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	r.JSON(t, &setup)
	out := map[string]string{}
	for _, s := range setup.Snippets {
		out[s.ID] = s.Content
	}
	return out
}

// snippet is one snippet of the client, run so that its first failing line fails it: a line that fails unseen (a key file written
// into a folder the distribution lacks) would otherwise surface only as the client's verdict on a key it never got. The test fails
// without the snippet.
func (e *rpmEnv) snippet(t testing.TB, client, id string) string {
	t.Helper()
	s := e.snippets(t, client)[id]
	if s == "" {
		t.Fatalf("the setup of %s for %s has no snippet %s: %v", rpmVirtual, client, id, sortedKeys(e.snippets(t, client)))
	}
	return "set -e\n" + s
}

// publish uploads the local package from the AlmaLinux pod with the publish snippet of the virtual repository, its example file name
// replaced by the package's: the write goes to the deploy target (Q-RPM-69). The example is named for the set's root el10/noarch, as
// rpm names a package built for that folder (Q-RPM-80).
func (e *rpmEnv) publish(t *testing.T) {
	t.Helper()
	script := e.snippet(t, "dnf", "dnf.publish.curl")
	const example = "./hello-1.0-1.el10.noarch.rpm"
	if !strings.Contains(script, example) {
		t.Fatalf("the publish snippet names no %s:\n%s", example, script)
	}
	file := rpmstub.E2EFile(rpmstub.E2ELocal)
	script = strings.Replace(script, example, "./"+file, 1)
	c := e.client(t, rpmAlma)
	c.must(fmt.Sprintf("mkdir -p /tmp/quader-publish && base64 -d >/tmp/quader-publish/%s", file),
		strings.NewReader(base64Std(rpmstub.E2EPackage(rpmstub.E2ELocal))))
	c.must("cd /tmp/quader-publish && "+script, nil)
}

// awaitMerged waits until the virtual repository's root lists both packages, each below its member's path (R-RPM-019): the local
// member's new metadata starts the virtual's build at once (R-RPM-021), the remote member's root is read at its first.
func (e *rpmEnv) awaitMerged(t *testing.T) {
	t.Helper()
	want := []string{"/" + rpmstub.E2EFile(rpmstub.E2ELocal), "/Packages/" + rpmstub.E2EFile(rpmstub.E2ERemote)}
	slices.Sort(want)
	waitFor(t, rpmRoot+" of "+rpmVirtual+" to list both packages", 2*time.Minute, time.Second, func() bool {
		var got []string
		for _, href := range e.listed(t) {
			got = append(got, rpmMemberRE.ReplaceAllString(href, ""))
		}
		slices.Sort(got)
		return slices.Equal(got, want)
	})
}

var (
	rpmPrimaryRE  = regexp.MustCompile(`<location href="(repodata/[^"]*-primary\.xml\.zst)"/>`)
	rpmLocationRE = regexp.MustCompile(`<location href="([^"]+)"/>`)
	rpmMemberRE   = regexp.MustCompile(`^members/[0-9a-f]{16}`) // the folder of a member, by its tag (Q-RPM-66)
)

// listed are the hrefs the virtual's merged primary of the root lists, sorted; nil before its first generation.
func (e *rpmEnv) listed(t testing.TB) []string {
	t.Helper()
	base := "/api/rpm/" + repoRef(rpmVirtual) + "/" + rpmRoot + "/"
	a := newAPI(t).withToken(e.token)
	r := a.get(base + "repodata/repomd.xml")
	m := rpmPrimaryRE.FindSubmatch(r.Body)
	if r.Status != 200 || m == nil {
		return nil
	}
	p := a.get(base + string(m[1]))
	if p.Status != 200 {
		return nil
	}
	dec, err := zstd.NewReader(bytes.NewReader(p.Body))
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	xml, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("primary of %s: %v", rpmVirtual, err)
	}
	var out []string
	for _, s := range rpmLocationRE.FindAllSubmatch(xml, -1) {
		out = append(out, string(s[1]))
	}
	slices.Sort(out)
	return out
}

// rpmClient is one case in the pod of one image. It starts from a pod without the files of an earlier case and leaves none.
type rpmClient struct {
	t   testing.TB
	img rpmImage
	e   *rpmEnv
}

func (e *rpmEnv) client(t testing.TB, img rpmImage) *rpmClient {
	t.Helper()
	c := &rpmClient{t: t, img: img, e: e}
	c.reset()
	t.Cleanup(c.reset)
	return c
}

// sh runs a script in the pod with the token as $QUADER_TOKEN.
func (c *rpmClient) sh(script string, stdin io.Reader) (string, error) {
	c.t.Helper()
	return rpmTry(c.t, c.img, []string{"QUADER_TOKEN=" + c.e.token}, stdin, script)
}

func (c *rpmClient) must(script string, stdin io.Reader) string {
	c.t.Helper()
	out, err := c.sh(script, stdin)
	if err != nil {
		c.t.Fatalf("%s: %v\n%s\n%s", c.img.name, err, script, tailLines(out, 40))
	}
	return out
}

// reset removes what a case of this set leaves in the pod: the snippets' files, the packages, the clients' caches and the publish
// directory. A key rpm --import took stays: it is the key of a repository the run deletes.
func (c *rpmClient) reset() {
	c.t.Helper()
	const script = `rm -f /etc/yum.repos.d/quader-* /etc/pki/rpm-gpg/RPM-GPG-KEY-quader-* /etc/zypp/repos.d/quader-* /etc/zypp/credentials.d/quader-*
rm -rf /var/cache/dnf /var/cache/libdnf5 /var/cache/zypp /tmp/quader-publish
rpm -e --nodeps ` + rpmstub.E2ELocal + ` ` + rpmstub.E2ERemote + ` >/dev/null 2>&1 || true`
	if out, err := c.sh(script, nil); err != nil {
		c.t.Errorf("reset %s: %v\n%s", c.img.name, err, tailLines(out, 20))
	}
}

// installAndRun installs both packages with the command and runs the program each installs: the line it prints is the package's own.
func (c *rpmClient) installAndRun(install string) {
	c.t.Helper()
	c.must(install+" "+rpmstub.E2ELocal+" "+rpmstub.E2ERemote, nil)
	for _, name := range []string{rpmstub.E2ELocal, rpmstub.E2ERemote} {
		if out := strings.TrimSpace(c.must("/usr/bin/"+name, nil)); out != rpmstub.Line(name) {
			c.t.Fatalf("%s on %s printed %q, want %q", name, c.img.name, out, rpmstub.Line(name))
		}
	}
}

func TestR_RPM_032_R_RPM_023_R_RPM_024_TheClients(t *testing.T) {
	e := newRPMEnv(t)
	e.publish(t)
	e.awaitMerged(t)
	repomd := "https://" + e.edge + "/api/rpm/" + repoRef(rpmVirtual) + "/" + rpmRoot + "/repodata/repomd.xml"

	t.Run("R-RPM-023 R-RPM-025 dnf 4.20 installs a local and a remote member's package through the virtual repository", func(t *testing.T) {
		c := e.client(t, rpmAlma)
		c.must(e.snippet(t, "dnf", "dnf.configure.shell"), nil)
		c.installAndRun("dnf -y install")
		// the remote member fetched the stub's package for the client: the remote path, not a copy in the local member
		if n := e.stubPackageGets(t); n < 1 {
			t.Errorf("the stub was asked for its package %d times, want at least once", n)
		}
	})

	t.Run("R-RPM-024 dnf 4.20 without the credential fails and prints the 401 with the URL", func(t *testing.T) {
		c := e.client(t, rpmAlma)
		c.must(e.snippet(t, "dnf", "dnf.configure.shell"), nil)
		c.must(`sed -i '/^username=/d; /^password=/d' /etc/yum.repos.d/`+rpmName()+`.repo`, nil)
		out, err := c.sh("dnf -y makecache --repo "+rpmName(), nil)
		if err == nil {
			t.Fatalf("dnf makecache without the credential succeeded:\n%s", tailLines(out, 20))
		}
		if want := "Status code: 401 for " + repomd; !strings.Contains(out, want) {
			t.Fatalf("dnf printed no %q:\n%s", want, tailLines(out, 30))
		}
	})

	t.Run("R-RPM-023 R-RPM-025 dnf5 installs both packages through the virtual repository", func(t *testing.T) {
		c := e.client(t, rpmFedora)
		c.must(e.snippet(t, "dnf", "dnf.configure.shell"), nil)
		c.installAndRun("dnf -y install")
	})

	t.Run("R-RPM-023 R-RPM-025 zypper installs both packages with credentials.d", func(t *testing.T) {
		c := e.client(t, rpmLeap)
		c.must(e.snippet(t, "zypper", "zypper.configure.shell"), nil)
		c.installAndRun("zypper --non-interactive install")
	})
}

// rpmName is the name the snippets derive from the virtual repository: the section, the .repo file, the key file and zypper's credential
// file (R-RPM-025).
func rpmName() string { return "quader-" + e2eProject + "-" + rpmVirtual }

// stubPackageGets is the number of the stub's GETs of its package.
func (e *rpmEnv) stubPackageGets(t testing.TB) int {
	t.Helper()
	var c struct {
		Entries []struct {
			Method string `json:"method"`
			Path   string `json:"path"`
			Count  int    `json:"count"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(e.stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range c.Entries {
		if x.Method == http.MethodGet && x.Path == "/"+rpmRoot+"/Packages/"+rpmstub.E2EFile(rpmstub.E2ERemote) {
			n += x.Count
		}
	}
	return n
}

// base64Std is the standard Base64 of b.
func base64Std(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
