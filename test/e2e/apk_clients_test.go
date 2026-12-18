//go:build e2e

package e2e

// The apk acceptance tests (formats/alpine.md R-APK-020, R-APK-026, Q-APK-15): the apk of Alpine 3.25 (apk-tools 3.0.12), Alpine 3.22
// (apk-tools 2.14.13) and OpenWrt 25.12 (apk-tools 3.0.5 with mbedtls and uclient-fetch), one client pod each (test/e2e/apkclients,
// deploy/dev/apk-clients.yaml), against a private virtual repository over a local one and a remote of the counting apk tree
// (test/apkstub, deploy/dev/apkstub.yaml) whose deploy target is the local one. Every case configures its client with the virtual
// repository's setup snippet as client-setup renders it (R-APK-021) and is one thing a client does that no cheaper tier shows:
//
//  1. Alpine 3.25, a plain line: apk 3.0.12 reads the virtual repository's APKINDEX.tar.gz, signed with its own key, sends the credential
//     of .netrc after Quader's 401, and installs the local's and the remote's package from the URL it derives from the index.
//  2. Alpine 3.25, a v3 line: the same from Packages.adb, whose pkgname-spec names the package's URL.
//  3. Alpine 3.22, a plain line: apk 2.14.13 reads the v2 index and installs the local's package.
//  4. Alpine 3.25 without the .netrc: apk update fails, printing the status of Quader's 401.
//  5. OpenWrt 25.12, its v3 line with the token in the URL: apk-mbedtls verifies the index's RSA signature, uclient-fetch sends the URL's
//     credential, and apk installs an unsigned v3 package that `apk mkpkg` made.
//
// The classes, the merge, the identities, the upstream keys and every refusal are the integration tier's (test/integration/apklocal,
// apkremote, apkvirtual), with the requests as apk sends them. The set stays in the default profile; its data are packages of 300 to 600
// bytes built in the test, by `apk mkpkg` and by the stub. docs/developer/e2e.md#the-apk-tests describes the whole.

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
)

const (
	// The set's repositories: the virtual one's deploy target is the local one.
	apkLocal, apkRemote, apkVirtual = "apk-local", "apk-remote", "apk-all"
	// apkSA reads and deploys on the set's repositories; its token is every client's credential.
	apkSA = "e2e-apk"
	// The packages the set publishes: a v2 package for Alpine, a v3 package for OpenWrt; the remote's is the stub's libfoo.
	apkHello, apkHelloV3, apkVersion = "quader-hello", "quader-hello-openwrt", "1.0-r0"
)

// apkImage is one client pod: its pod name's suffix, its pin, the release file and line its image names, and the apk-tools it runs.
type apkImage struct {
	name, pin, releaseCmd, apkTools string
}

var (
	apkAlpine325 = apkImage{"alpine325", "E2E_APKCLIENTS_ALPINE325_IMAGE", "cat /etc/alpine-release", "3.0.12"}
	apkAlpine322 = apkImage{"alpine322", "E2E_APKCLIENTS_ALPINE322_IMAGE", "cat /etc/alpine-release", "2.14.13"}
	// OpenWrt's rootfs is one image per target: the kind nodes run the host's architecture, and build.sh takes the pin of it.
	apkOpenWrt = apkImage{"openwrt2512", "E2E_APKCLIENTS_OPENWRT_" + strings.ToUpper(runtime.GOARCH) + "_IMAGE", ". /etc/openwrt_release && echo \"$DISTRIB_RELEASE\"", "3.0.5"}
)

// apkPod is a client's pod and its namespace; a missing setting is a failure, never a skip.
func apkPod(t testing.TB, img apkImage) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_APK_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_APK_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_APK_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh apk-clients`")
	}
	return ns, prefix + img.name
}

// apkTry runs a shell script as root in a client pod and returns its output (both streams) and the error of a non-zero exit. A token
// reaches the script on its standard input as QUADER_TOKEN, never on a command line.
func apkTry(t testing.TB, img apkImage, token, script string) (string, error) {
	t.Helper()
	ns, pod := apkPod(t, img)
	pre := ""
	var stdin io.Reader
	if token != "" {
		pre, stdin = "read -r QUADER_TOKEN; export QUADER_TOKEN\n", strings.NewReader(token+"\n")
	}
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(args, pod, "--", "sh", "-c", pre+script)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	return out.String(), err
}

// apkMust is apkTry that fails the test on a non-zero exit, with the script and the end of the output.
func apkMust(t testing.TB, img apkImage, token, script string) string {
	t.Helper()
	out, err := apkTry(t, img, token, script)
	if err != nil {
		t.Fatalf("%s: %v\n%s\n%s", img.name, err, script, tailLines(out, 40))
	}
	return out
}

// apkReset removes what a case's snippet and apk add left in a pod: the credential, the repository lines, the keys the image did not
// bring (the entrypoint listed those in /etc/apk/keys.image) and the installed packages.
const apkReset = `rm -f /root/.netrc /etc/apk/repositories.d/quader-*.list
if [ -f /etc/apk/repositories ]; then : >/etc/apk/repositories; fi
for f in /etc/apk/repositories.d/*.list; do if [ -f "$f" ]; then : >"$f"; fi; done
for k in /etc/apk/keys/*; do grep -qxF "${k##*/}" /etc/apk/keys.image || rm -f "$k"; done
apk del -q ` + apkHello + ` ` + apkHelloV3 + ` libfoo >/dev/null 2>&1 || true
`

// apkArch is the architecture a client's apk installs for: the first line of /etc/apk/arch (aarch64_generic on OpenWrt's armsr image).
func apkArch(t testing.TB, img apkImage) string {
	t.Helper()
	return strings.TrimSpace(apkMust(t, img, "", "head -n 1 /etc/apk/arch"))
}

// TestR_APK_020_ApkClients is the smoke test of the client pods (`deploy/dev/e2e.sh apk-clients`): each image is the release its pin
// names with the apk-tools of R-APK-020, and each pod reaches the edge's port with the edge's certificate verified against the dev CA.
//
// e2e, set apk: nine `kubectl exec` of a second or less each, no data.
func TestR_APK_020_ApkClients(t *testing.T) {
	for _, img := range []apkImage{apkAlpine325, apkAlpine322, apkOpenWrt} {
		t.Run("R-APK-020 "+img.name+" is the release its pin names", func(t *testing.T) {
			pin := nugetPinned(t, img.pin)
			ref, _, _ := strings.Cut(pin, "@")
			tag := ref[strings.LastIndex(ref, ":")+1:]
			release := strings.TrimSpace(apkMust(t, img, "", img.releaseCmd))
			if !strings.HasSuffix(tag, release) {
				t.Errorf("the image says release %q, its pin %s names %q", release, img.pin, tag)
			}
			if out := apkMust(t, img, "", "apk --version"); !strings.HasPrefix(out, "apk-tools "+img.apkTools) {
				t.Errorf("apk --version: %q, want apk-tools %s", out, img.apkTools)
			}
		})
		t.Run("R-APK-020 "+img.name+" reaches the edge with its certificate verified", func(t *testing.T) {
			u := "https://localhost:" + edgePort(t) + "/"
			if out, err := apkTry(t, img, "", "wget -q -O /dev/null "+shellQuoteWord(u)); err != nil {
				t.Errorf("wget %s: %v %s", u, err, out)
			}
		})
	}
}

// ── the installation of the set ──────────────────────────────────────────────

// apkEnv is the set's installation: the administrator, the service account's token and the snippets of the virtual repository.
type apkEnv struct {
	adm   *api
	token string
	// snippets are the virtual repository's configure snippets by client, as client-setup renders them with the token's reference.
	snippets map[string]string
}

func newAPKEnv(t *testing.T) *apkEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_APKSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_APKSTUB_HOST is not set; run `deploy/dev/e2e.sh apk`")
	}
	e := &apkEnv{adm: adminAPI(t)}
	stub := newStubControl(t, "svc/apkstub", host, "quader-apkstub", 30*time.Second)
	key := string(stub.send(t, http.MethodGet, "/-/stub/key?name=a", nil))
	ensureSA(t, e.adm, apkSA)
	ensurePolicy(t, e.adm, apkSA, []string{"apk-*"}, [2]any{"sa:" + apkSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, apkSA, 3600, map[string]any{"inherit": true}).Token

	for _, k := range []string{apkVirtual, apkLocal, apkRemote} {
		deleteRepository(t, e.adm, k)
	}
	// All three are private (the default visibility): apk's first request is answered 401.
	e.create(t, map[string]any{
		"key": apkRemote, "class": "remote", "format": "apk",
		"remote": map[string]any{"url": "https://" + host + "/"},
		"apk":    map[string]any{"upstreamKeys": key},
	})
	e.create(t, map[string]any{"key": apkLocal, "class": "local", "format": "apk"})
	e.create(t, map[string]any{
		"key": apkVirtual, "class": "virtual", "format": "apk",
		"virtual": map[string]any{"members": []string{apkLocal, apkRemote}, "deployTarget": apkLocal},
	})
	apkKeysOnEveryReplica(t, e.token, apkLocal, apkVirtual)

	e.snippets = map[string]string{}
	for _, client := range []string{"apk", "apk-openwrt"} {
		var setup struct {
			Snippets []struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"snippets"`
		}
		e.adm.get(repoAPI(apkVirtual)+"/client-setup?client="+client+"&credentials=env").want(t, "client setup of "+apkVirtual+" for "+client, 200).JSON(t, &setup)
		for _, s := range setup.Snippets {
			if s.ID == client+".configure.virtual" {
				e.snippets[client] = s.Content
			}
		}
		if e.snippets[client] == "" {
			t.Fatalf("client-setup of %s for %s has no snippet %s.configure.virtual: %+v", apkVirtual, client, client, setup)
		}
	}
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *apkEnv) create(t *testing.T, body map[string]any) {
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

// apkKeysOnEveryReplica waits until each packages replica lets the token read the key files of the repositories (the bound of
// R-AUTHZ-028 plus the poll): -/keys/ answers 200 and names a key, which no upstream is asked for.
func apkKeysOnEveryReplica(t testing.TB, token string, keys ...string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 15 * time.Second
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		for _, key := range keys {
			start := time.Now()
			for {
				r := a.getOverForward("/api/apk/" + repoRef(key) + "/-/keys/")
				if r.Status == 200 && strings.Contains(string(r.Body), ".rsa.pub") {
					break
				}
				if time.Since(start) > within {
					t.Fatalf("replica %d: the keys of %s answered %s after its creation, want 200 with a key within %s", i, key, r, within)
				}
				time.Sleep(100 * time.Millisecond)
			}
		}
	}
}

// publish uploads a package through the virtual repository into its deploy target, as the publish snippet's curl -T does, and waits
// until the local repository's indexes of the directory list it (R-APK-009, R-API-090).
func (e *apkEnv) publish(t testing.TB, path string, body []byte) {
	t.Helper()
	r := newAPI(t).withToken(e.token).do(http.MethodPut, "/api/apk/"+repoRef(apkVirtual)+"/"+path, body, "Content-Type", "application/octet-stream")
	r.want(t, "publish "+path, 201)
	var up struct {
		Directory string `json:"directory"`
		ChangeSeq int64  `json:"changeSeq"`
	}
	r.JSON(t, &up)
	if up.Directory == "" || up.ChangeSeq == 0 {
		t.Fatalf("the upload answer names no directory and change: %s", r.Body)
	}
	waitFor(t, "the indexes of "+up.Directory+" to list "+path, 2*time.Minute, 200*time.Millisecond, func() bool {
		var s struct {
			Units []struct {
				Unit         string `json:"unit"`
				PublishedSeq int64  `json:"publishedSeq"`
			} `json:"units"`
		}
		e.adm.get(repoAPI(apkLocal)+fmt.Sprintf("/index?waitFor=%s:%d", up.Directory, up.ChangeSeq)).want(t, "index state of "+apkLocal, 200).JSON(t, &s)
		for _, u := range s.Units {
			if u.Unit == up.Directory && u.PublishedSeq >= up.ChangeSeq {
				return true
			}
		}
		return false
	})
}

// configure resets a pod and runs the virtual repository's snippet of the client in it, stopping at its first failed command.
func (e *apkEnv) configure(t testing.TB, img apkImage, client string) string {
	t.Helper()
	return apkMust(t, img, e.token, apkReset+"set -e\n"+e.snippets[client])
}

// installed fails unless each package is installed in the pod with the file its data member holds.
func apkInstalled(t testing.TB, img apkImage, names ...string) {
	t.Helper()
	for _, n := range names {
		if out, err := apkTry(t, img, "", "apk info -e "+n+" && cat /usr/share/"+n+"/README"); err != nil || !strings.Contains(out, n) {
			t.Errorf("%s: %s is not installed with its file: %v %s", img.name, n, err, out)
		}
	}
}

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_APK_020_FiveClientCases is the five cases of R-APK-026, each on a reset pod of one installation.
//
// e2e, set apk: the installation (three repositories, two keys generated, a token), three uploads and five cases of a few `kubectl exec`
// each; the data are two v2 packages of about 600 bytes built here, one v3 package of about 300 bytes made by `apk mkpkg`, and the
// stub's indexes and packages of under 1 KiB each.
func TestR_APK_020_FiveClientCases(t *testing.T) {
	e := newAPKEnv(t)
	alpine := apkArch(t, apkAlpine325)
	if a := apkArch(t, apkAlpine322); a != alpine {
		t.Fatalf("Alpine 3.22 installs for %s, Alpine 3.25 for %s", a, alpine)
	}
	hello := apktest.Build(apktest.Spec{Name: apkHello, Version: apkVersion, Arch: alpine, Data: apkHello + "\n"})
	e.publish(t, "v3.25/main/"+alpine+"/"+apkHello+"-"+apkVersion+".apk", hello)
	e.publish(t, "v3.22/main/"+alpine+"/"+apkHello+"-"+apkVersion+".apk", hello)

	plainLine := regexp.MustCompile(`(?m)^https://localhost:` + edgePort(t) + `/api/apk/` + regexp.QuoteMeta(repoRef(apkVirtual)) + `/v3\.25/main$`)

	t.Run("R-APK-007 R-APK-018 R-APK-020 R-APK-021 apk 3.0.12 installs the local's and the remote's package from the virtual repository's APKINDEX.tar.gz with the credential of .netrc", func(t *testing.T) {
		e.configure(t, apkAlpine325, "apk")
		repos := apkMust(t, apkAlpine325, "", "cat /etc/apk/repositories; stat -c %a /root/.netrc")
		if !plainLine.MatchString(repos) || strings.Contains(repos, e.token) || !strings.HasSuffix(strings.TrimSpace(repos), "600") {
			t.Errorf("the snippet wrote %q: want the virtual repository's plain line without the token and a .netrc of mode 600", repos)
		}
		out := apkMust(t, apkAlpine325, "", "apk add "+apkHello+" libfoo")
		if strings.Contains(out, "UNTRUSTED") {
			t.Errorf("apk add: %s", out)
		}
		apkInstalled(t, apkAlpine325, apkHello)
		if out, err := apkTry(t, apkAlpine325, "", "apk info -e libfoo"); err != nil {
			t.Errorf("the remote's libfoo is not installed: %v %s", err, out)
		}
	})

	t.Run("R-APK-008 R-APK-018 R-APK-020 apk 3.0.12 installs the local's and the remote's package from Packages.adb through a v3 line", func(t *testing.T) {
		e.configure(t, apkAlpine325, "apk")
		apkMust(t, apkAlpine325, "", `sed -i 's#^https://#v3 https://#' /etc/apk/repositories && apk update`)
		if repos := apkMust(t, apkAlpine325, "", "cat /etc/apk/repositories"); !strings.HasPrefix(repos, "v3 https://") {
			t.Fatalf("the line is %q, want a v3 line", repos)
		}
		out := apkMust(t, apkAlpine325, "", "apk add "+apkHello+" libfoo")
		if strings.Contains(out, "UNTRUSTED") {
			t.Errorf("apk add: %s", out)
		}
		apkInstalled(t, apkAlpine325, apkHello)
		if out, err := apkTry(t, apkAlpine325, "", "apk info -e libfoo"); err != nil {
			t.Errorf("the remote's libfoo is not installed: %v %s", err, out)
		}
	})

	t.Run("R-APK-007 R-APK-020 apk 2.14.13 installs the local's package from the virtual repository's APKINDEX.tar.gz", func(t *testing.T) {
		out := e.configure(t, apkAlpine322, "apk")
		if strings.Contains(out, "UNTRUSTED") {
			t.Fatalf("apk 2.14 does not trust the index (H-4024): %s", out)
		}
		apkMust(t, apkAlpine322, "", "apk add "+apkHello)
		apkInstalled(t, apkAlpine322, apkHello)
	})

	t.Run("R-APK-020 without the .netrc apk update prints the status of Quader's 401 and fails", func(t *testing.T) {
		e.configure(t, apkAlpine325, "apk")
		out, err := apkTry(t, apkAlpine325, "", "rm /root/.netrc && apk update")
		if err == nil || !strings.Contains(out, "HTTP 401: Unauthorized") {
			t.Errorf("apk update without a credential: %v %s, want a failure that prints HTTP 401: Unauthorized", err, out)
		}
	})

	t.Run("R-APK-004 R-APK-008 R-APK-020 R-APK-021 OpenWrt's apk installs an unsigned v3 package through its v3 line with the token in the URL", func(t *testing.T) {
		arch := apkArch(t, apkOpenWrt)
		// apk mkpkg of Alpine 3.25 makes the package: OpenWrt's apk 3.0.5 has no mkpkg, and its packages are the same unsigned ADB files.
		raw := apkMust(t, apkAlpine325, "", `d=$(mktemp -d) && mkdir -p "$d/root/usr/share/`+apkHelloV3+`" && echo `+apkHelloV3+` >"$d/root/usr/share/`+apkHelloV3+`/README" &&
apk mkpkg --info name:`+apkHelloV3+` --info version:`+apkVersion+` --info arch:`+arch+` --info description:e2e --info license:MIT --files "$d/root" --output "$d/p.apk" >/dev/null &&
base64 "$d/p.apk" && rm -rf "$d"`)
		pkg, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(raw), ""))
		if err != nil || !bytes.HasPrefix(pkg, []byte("ADB")) {
			t.Fatalf("apk mkpkg made %q (%v)", raw, err)
		}
		e.publish(t, "25.12/main/"+arch+"/"+apkHelloV3+"-"+apkVersion+".apk", pkg)
		e.configure(t, apkOpenWrt, "apk-openwrt")
		list := apkMust(t, apkOpenWrt, "", "ls -l /etc/apk/repositories.d/quader-*.list | cut -c1-10; sed 's#//quader:[^@]*@#//quader:<token>@#' /etc/apk/repositories.d/quader-*.list")
		if !strings.HasPrefix(list, "-rw-------") || !strings.Contains(list, "v3 https://quader:<token>@localhost:"+edgePort(t)+"/api/apk/"+repoRef(apkVirtual)+"/25.12/main") {
			t.Errorf("the snippet wrote %q: want the v3 line with the token in the URL in a file of mode 600", list)
		}
		apkMust(t, apkOpenWrt, "", "apk add "+apkHelloV3)
		apkInstalled(t, apkOpenWrt, apkHelloV3)
	})
}
