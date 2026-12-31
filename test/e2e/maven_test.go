//go:build e2e

package e2e

// The Maven acceptance tests (formats/maven.md R-MVN-019, R-MVN-026, Q-MVN-23): Maven and Gradle of their pinned releases in one client pod
// (test/e2e/mavenclients, deploy/dev/maven-clients.yaml; sbt, the pod's third client, has its case in maven_sbt_test.go) against a local repository, a remote repository of the counting Maven repository
// test upstream (test/mavenstub, deploy/dev/mavenstub.yaml) and a virtual repository over both whose deploy target is the local one. Each
// case is one thing a client does that no cheaper tier shows, in a home of the case's own with the client's configuration in the form the
// setup gives (R-MVN-020): a settings.xml whose server and mirror `central` (of `*`) are the virtual repository with the token of
// ${env.QUADER_TOKEN}, and Gradle builds in the Groovy DSL, run with --no-daemon, that read the token from the environment.
//
//  1. mvn deploy:deploy-file through the virtual repository into its deploy target, and dependency:get with --strict-checksums of the
//     deployed artifact, whose POM depends on the stub's dep, whose POM names the stub's parent: every file and checksum file comes from
//     Quader, from the local member and from the remote member.
//  2. A snapshot deployed twice: Maven reads the snapshot version's document before each deploy and numbers the builds 1 and 2; a
//     resolve gets build 2.
//  3. A release deployed again with other bytes: Quader answers 409, Maven names the JAR and the status and stops, and the
//     first bytes stay.
//  4. gradle publish writes a .module beside the POM; a second build resolves `1.+` of the published library through its .module and
//     `1.+` of the stub's range through the remote's document.
//
// What each client sent is read from what Quader answered (quader_http_requests_total of every serving replica, by route and status) and
// from what the test upstream was asked (its counters); what a client wrote, from the files in its home. The layout's rules, the documents,
// the merge and every refusal are the integration tier's (test/integration/mavenlocal, mavenremote, mavenvirtual). The Maven plugins come
// from the image's read-only local repository (the tail of Maven's chained local repository) and Gradle's plugins ship with Gradle, so
// nothing reaches Maven Central or the Gradle plugin portal. The set stays in the default profile; its data are the stub's three artifacts
// and the test's JARs of a few hundred bytes (mavenstub.ZipJAR). docs/developer/e2e.md#the-maven-tests describes the whole.

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/mavenstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

const (
	// The set's repositories: the virtual one's members are the local and the remote one, in that order, and its deploy target the local one.
	mvLocal, mvRemote, mvVirtual = "maven-local", "maven-remote", "maven-all"
	// mvSA reads and deploys on the set's repositories; its token is every client's credential.
	mvSA = "e2e-maven"
	// mvGroup is the group of the artifacts the clients deploy.
	mvGroup = "org.e2e"
	// mvTokenFile is the file of a case's home that holds the token: the scripts read it, no command line carries it.
	mvTokenFile = ".quader-token"
)

// mvPod is the client pod and its namespace; a missing setting is a failure, never a skip.
func mvPod(t testing.TB) (ns, pod string) {
	t.Helper()
	prefix, ns := os.Getenv("QUADER_E2E_MAVEN_CLIENTS_POD_PREFIX"), os.Getenv("QUADER_E2E_MAVEN_CLIENTS_NAMESPACE")
	if prefix == "" || ns == "" {
		t.Fatal("QUADER_E2E_MAVEN_CLIENTS_POD_PREFIX or _NAMESPACE is not set; run `deploy/dev/e2e.sh maven-clients`")
	}
	return ns, prefix + "jdk21"
}

// mvExec runs a command in the client pod with stdin (nil for none) and returns its output (both streams) and the error of a non-zero exit.
func mvExec(t testing.TB, stdin io.Reader, argv ...string) (string, error) {
	t.Helper()
	ns, pod := mvPod(t)
	args := []string{"--context", cfg.kubeContext, "-n", ns, "exec", "-c", "client"}
	if stdin != nil {
		args = append(args, "-i")
	}
	args = append(append(args, pod, "--"), argv...)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &out
	err := cmd.Run()
	return out.String(), err
}

// mvTry runs a shell script in the client pod in a home of the case's own (mvHome): it starts in the home with QUADER_TOKEN read from the
// home's token file when there is one, Maven's user home (its settings.xml and local repository below .m2) and Gradle's user home in the
// home too. Java takes its user home from the password database, not from HOME, so MAVEN_OPTS names it.
func mvTry(t testing.TB, home, script string) (string, error) {
	t.Helper()
	pre := `cd "$HOME" || exit 125` + "\n" +
		`if [ -f "$HOME/` + mvTokenFile + `" ]; then QUADER_TOKEN="$(cat "$HOME/` + mvTokenFile + `")"; export QUADER_TOKEN; fi` + "\n" +
		`MAVEN_OPTS="-Duser.home=$HOME" GRADLE_USER_HOME="$HOME/.gradle"; export MAVEN_OPTS GRADLE_USER_HOME` + "\n"
	return mvExec(t, nil, "env", "HOME="+home, "sh", "-c", pre+script)
}

// mvMust is mvTry that fails the test on a non-zero exit, with the script and the end of the output.
func mvMust(t testing.TB, home, script string) string {
	t.Helper()
	out, err := mvTry(t, home, script)
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, script, tailLines(out, 40))
	}
	return out
}

// mvHome makes a home of the case's own in the pod, removed when the test ends, and writes the files into it (relative path to bytes; the
// token file is 0600, everything else 0644).
func mvHome(t *testing.T, files map[string][]byte) string {
	t.Helper()
	out, err := mvExec(t, nil, "mktemp", "-d", "/tmp/quader-home.XXXXXX")
	home := strings.TrimSpace(out)
	if err != nil || !strings.HasPrefix(home, "/tmp/quader-home.") || strings.ContainsAny(home, " \n") {
		t.Fatalf("mktemp: %v %q", err, out)
	}
	t.Cleanup(func() {
		if out, err := mvExec(t, nil, "rm", "-rf", home); err != nil {
			t.Logf("removing %s: %v %s", home, err, out)
		}
	})
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		mode := int64(0o644)
		if name == mvTokenFile {
			mode = 0o600
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(files[name])), Typeflag: tar.TypeReg, ModTime: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if out, err := mvExec(t, &buf, "tar", "-x", "--no-same-owner", "-C", home); err != nil {
		t.Fatalf("writing %v into %s: %v %s", names, home, err, out)
	}
	return home
}

// mvSHA256 is the SHA-256 of a file of a home, read in the pod.
func mvSHA256(t testing.TB, home, rel string) string {
	t.Helper()
	out, err := mvTry(t, home, "sha256sum "+shellQuoteWord(rel))
	if f := strings.Fields(out); err == nil && len(f) == 2 && len(f[0]) == 64 {
		return f[0]
	}
	return fmt.Sprintf("(no file: %v %s)", err, strings.TrimSpace(out))
}

// ── what Quader served ───────────────────────────────────────────────────────

// mvServed is how many requests of each of the format's routes the serving replicas have answered, by "<route> <method> <status>": the
// sum of quader_http_requests_total over every replica that opens the client listener (the route name is the handler label).
type mvServed map[string]float64

var mvRequestLine = regexp.MustCompile(`^quader_http_requests_total\{(.*)\} (\S+)$`)

func mvServedNow(t testing.TB) mvServed {
	t.Helper()
	out := mvServed{}
	for _, p := range livePods(t, selServing) {
		code, body := ops(p.Name, "/metrics")
		if code != 200 {
			t.Fatalf("%s :8081/metrics = %d", p.Name, code)
		}
		for _, l := range strings.Split(body, "\n") {
			m := mvRequestLine.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			labels := map[string]string{}
			for _, kv := range strings.Split(m[1], ",") {
				k, v, _ := strings.Cut(kv, "=")
				labels[k] = strings.Trim(v, `"`)
			}
			if !strings.HasPrefix(labels["handler"], "maven.") {
				continue
			}
			v, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatalf("%s: %q: %v", p.Name, l, err)
			}
			out[labels["handler"]+" "+labels["method"]+" "+labels["code"]] += v
		}
	}
	return out
}

// since is what the replicas answered between before and now; a counter that went down (a replica restarted) fails the test.
func (after mvServed) since(t testing.TB, before mvServed) mvServed {
	t.Helper()
	out := mvServed{}
	for k, v := range after {
		d := v - before[k]
		if d < 0 {
			t.Fatalf("the counter of %s went down from %v to %v: a replica restarted during the step", k, before[k], v)
		}
		if d > 0 {
			out[k] = d
		}
	}
	return out
}

// of is the number of answers of a route ("" for any of the format's) and method whose status starts with the class ("2", "409").
func (s mvServed) of(route, method, status string) float64 {
	n := 0.0
	for k, v := range s {
		f := strings.Fields(k)
		if len(f) == 3 && (route == "" || f[0] == route) && f[1] == method && strings.HasPrefix(f[2], status) {
			n += v
		}
	}
	return n
}

func (s mvServed) String() string {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, s[k]))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// ── the installation of the set ──────────────────────────────────────────────

// mvEnv is the set's installation: the service account's token, the three repositories, the test upstream and the edge's address in the pod.
type mvEnv struct {
	adm   *api
	token string
	stub  *stubControl
	base  string // https://localhost:<edge port>, the address the pod's forwarder carries to the edge
}

func newMVEnv(t *testing.T) *mvEnv {
	t.Helper()
	host := os.Getenv("QUADER_E2E_MAVENSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_MAVENSTUB_HOST is not set; run `deploy/dev/e2e.sh maven`")
	}
	e := &mvEnv{adm: adminAPI(t), base: "https://localhost:" + edgePort(t)}
	e.stub = newStubControl(t, "svc/mavenstub", host, "quader-mavenstub", 30*time.Second)
	ensureSA(t, e.adm, mvSA)
	ensurePolicy(t, e.adm, mvSA, []string{"maven-*"}, [2]any{"sa:" + mvSA, []string{"read", "deploy"}})
	e.token = freshSAToken(t, e.adm, mvSA, 3600, map[string]any{"inherit": true}).Token

	for _, key := range []string{mvVirtual, mvLocal, mvRemote} {
		deleteRepository(t, e.adm, key)
	}
	// The repositories are private (the default visibility): an anonymous request is answered 401 with the Basic challenge.
	e.create(t, map[string]any{
		"key": mvRemote, "class": "remote", "format": "maven",
		"remote": map[string]any{"url": "https://" + host + "/", "cacheFillAction": "read"},
	})
	e.create(t, map[string]any{"key": mvLocal, "class": "local", "format": "maven"})
	e.create(t, map[string]any{
		"key": mvVirtual, "class": "virtual", "format": "maven",
		"virtual": map[string]any{"members": []string{mvLocal, mvRemote}, "deployTarget": mvLocal},
	})
	mvReadableOnEveryReplica(t, e.token, mvVirtual)
	return e
}

// create makes a repository of the set; one that an aborted run left was deleted before, and its deletion is a job, so a 409 is waited
// out. The repositories go with the test, the virtual one first.
func (e *mvEnv) create(t *testing.T, body map[string]any) {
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

// mvReadableOnEveryReplica waits until each packages replica lets the token read through the virtual repository (the bound of
// R-AUTHZ-028 plus one second for the poll and the request): the stub's range's document answers 200, which needs the remote member and
// the token's right to fill it.
func mvReadableOnEveryReplica(t testing.TB, token, key string) {
	t.Helper()
	addrs, stop := packagesForwardsEvery(t)
	defer stop()
	const within = 10 * time.Second
	doc := "/api/maven/" + repoRef(key) + "/" + mavenstub.DocumentPath(mavenstub.E2EGroup, mavenstub.E2ERange, "")
	for i, addr := range addrs {
		a := apiAtPod(t, addr, token)
		start := time.Now()
		for {
			r := a.getOverForward(doc)
			if r.Status == 200 {
				break
			}
			if time.Since(start) > within {
				t.Fatalf("replica %d: repository %s answered %s to the range's document after its creation, want 200 within %s (R-AUTHZ-028)", i, key, r, within)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// repo is a repository's URL in the pod, with the trailing slash: what a <mirror>, a deploy's -Durl and Gradle's maven { url } take.
func (e *mvEnv) repo(key string) string { return e.base + "/api/maven/" + repoRef(key) + "/" }

// counts reads the test upstream's counters; reset zeroes them.
func (e *mvEnv) counts(t testing.TB) stubkit.Counts {
	t.Helper()
	var c stubkit.Counts
	if err := json.Unmarshal(e.stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (e *mvEnv) reset(t testing.TB) { e.stub.send(t, http.MethodPost, "/-/stub/reset", nil) }

// mvUploader is the creator the API names for a file the set's service account deployed.
const mvUploader = "service_account:" + mvSA

// holds fails unless the local repository holds the file at the path with the bytes, deployed by the set's service account.
func (e *mvEnv) holds(t testing.TB, path string, body []byte) {
	t.Helper()
	if size := e.holdsSHA(t, path, sha256Hex(body)); size >= 0 && size != int64(len(body)) {
		t.Errorf("the local repository's %s has %d bytes, want %d", path, size, len(body))
	}
}

// holdsSHA fails unless the local repository holds the file at the path with the SHA-256, deployed by the set's service account, and
// returns its size (-1 when it holds none).
func (e *mvEnv) holdsSHA(t testing.TB, path, sha string) int64 {
	t.Helper()
	r := e.adm.get(repoAPI(mvLocal) + "/items?path=" + url.QueryEscape(path))
	var it struct {
		Size    int64             `json:"size"`
		Digests map[string]string `json:"digests"`
		Created struct {
			By string `json:"by"`
		} `json:"created"`
	}
	if r.Status != 200 {
		t.Errorf("the local repository's %s: %s, want the file of SHA-256 %s", path, r, sha)
		return -1
	}
	r.JSON(t, &it)
	if it.Digests["sha256"] != sha || it.Created.By != mvUploader {
		t.Errorf("the local repository's %s: %+v, want SHA-256 %s deployed by %s", path, it, sha, mvUploader)
	}
	return it.Size
}

// withToken is the files of a case's home: the token file, Maven's settings.xml and the client's own files.
func (e *mvEnv) withToken(more map[string][]byte) map[string][]byte {
	out := map[string][]byte{mvTokenFile: []byte(e.token), ".m2/settings.xml": e.settings()}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// settings is the settings.xml of the setup (R-MVN-020): the virtual repository as the mirror of every repository, named `central` so the
// plugins the image fetched from Maven Central count as available, and its server with the token from the environment. A mirror keeps
// the policies of the repositories it stands for, and the super POM's central reads no snapshot, so a profile that is always active names
// central again with snapshots on; without it Maven does not ask for a snapshot at all.
func (e *mvEnv) settings() []byte {
	return []byte(`<settings>
  <servers>
    <server>
      <id>central</id>
      <username>quader</username>
      <password>${env.QUADER_TOKEN}</password>
    </server>
  </servers>
  <mirrors>
    <mirror>
      <id>central</id>
      <mirrorOf>*</mirrorOf>
      <url>` + e.repo(mvVirtual) + `</url>
    </mirror>
  </mirrors>
  <profiles>
    <profile>
      <id>quader</id>
      <repositories>
        <repository>
          <id>central</id>
          <url>` + e.repo(mvVirtual) + `</url>
          <snapshots>
            <enabled>true</enabled>
          </snapshots>
        </repository>
      </repositories>
    </profile>
  </profiles>
  <activeProfiles>
    <activeProfile>quader</activeProfile>
  </activeProfiles>
</settings>
`)
}

// mvn is the command line of a Maven plugin's goal, the plugin named by its full coordinates at its pin, with --strict-checksums: a missing
// or wrong checksum file of any file Maven reads fails the command.
func mvn(t testing.TB, plugin, goal string, props ...string) string {
	t.Helper()
	pin := map[string]string{"deploy": "E2E_MAVENCLIENTS_DEPLOY_PLUGIN_VERSION", "dependency": "E2E_MAVENCLIENTS_DEPENDENCY_PLUGIN_VERSION"}[plugin]
	s := "mvn --strict-checksums org.apache.maven.plugins:maven-" + plugin + "-plugin:" + nugetPinned(t, pin) + ":" + goal
	for _, p := range props {
		s += " " + shellQuoteWord("-D"+p)
	}
	return s
}

// deployFile is `mvn deploy:deploy-file` to the virtual repository with the server's credential.
func (e *mvEnv) deployFile(t testing.TB, props ...string) string {
	t.Helper()
	return mvn(t, "deploy", "deploy-file", append(props, "repositoryId=central", "url="+e.repo(mvVirtual))...)
}

// mvPOM is a POM of packaging jar in the group mvGroup, with one dependency (group:artifact:version) or none.
func mvPOM(artifact, v string, dep ...string) []byte {
	deps := ""
	if len(dep) == 3 {
		deps = "\n  <dependencies>\n    <dependency>\n      <groupId>" + dep[0] + "</groupId>\n      <artifactId>" + dep[1] +
			"</artifactId>\n      <version>" + dep[2] + "</version>\n    </dependency>\n  </dependencies>"
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>` + mvGroup + `</groupId>
  <artifactId>` + artifact + `</artifactId>
  <version>` + v + `</version>` + deps + `
</project>
`)
}

// newestBuild is the stamp and number of the newest build the local repository's document of a snapshot version names
// (<versioning><snapshot>): the build Maven numbered from the document it read before the deploy. Maven's own output names no file with
// --no-transfer-progress, which the image sets.
func (e *mvEnv) newestBuild(t testing.TB, dir string) (stamp, number string) {
	t.Helper()
	r := e.adm.get("/api/maven/" + repoRef(mvLocal) + "/" + dir + "maven-metadata.xml")
	var doc struct {
		Snapshot struct {
			Timestamp   string `xml:"timestamp"`
			BuildNumber string `xml:"buildNumber"`
		} `xml:"versioning>snapshot"`
	}
	if r.Status != 200 {
		t.Fatalf("the local repository's document of %s: %s, want 200", dir, r)
	}
	if err := xml.Unmarshal(r.Body, &doc); err != nil || !mvStamp.MatchString(doc.Snapshot.Timestamp) {
		t.Fatalf("the local repository's document of %s names no build (%v):\n%s", dir, err, r.Body)
	}
	return doc.Snapshot.Timestamp, doc.Snapshot.BuildNumber
}

// mvStamp is the form of a snapshot build's stamp, yyyyMMdd.HHmmss.
var mvStamp = regexp.MustCompile(`^[0-9]{8}\.[0-9]{6}$`)

// ── the cases ────────────────────────────────────────────────────────────────

// TestR_MVN_026_MavenClients is the smoke test of the client pod (`deploy/dev/e2e.sh maven-clients`): each client is the release its pin
// names, Java trusts the dev CA and nothing else, and the pod reaches the edge's port with the edge's certificate verified.
//
// e2e, set maven: five `kubectl exec` of under a second to three seconds each (JVM starts), no data.
func TestR_MVN_026_MavenClients(t *testing.T) {
	home := mvHome(t, map[string][]byte{"Probe.java": []byte(`import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;

class Probe {
    public static void main(String[] args) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(args[0])).build();
        System.out.println("status " + HttpClient.newHttpClient().send(req, HttpResponse.BodyHandlers.discarding()).statusCode());
    }
}
`)})
	t.Run("R-MVN-026 R-MVN-031 Maven, Gradle and sbt are the releases their pins name", func(t *testing.T) {
		for _, c := range []struct{ cmd, pin, want string }{
			{"mvn --version", "MAVEN_VERSION", `(?m)^Apache Maven %s `},
			{"gradle --version", "GRADLE_VERSION", `(?m)^Gradle %s$`},
			// the runner script's version, which is the release's; it starts no JVM (sbt's own version is the case's, TestR_MVN_031_Sbt)
			{"sbt --script-version", "E2E_MAVENCLIENTS_SBT_VERSION", `(?m)^%s$`},
		} {
			out := mvMust(t, home, c.cmd)
			if want := regexp.MustCompile(fmt.Sprintf(c.want, regexp.QuoteMeta(nugetPinned(t, c.pin)))); !want.MatchString(out) {
				t.Errorf("`%s` says %q, want %s (tools/versions.env %s)", c.cmd, tailLines(out, 10), want, c.pin)
			}
		}
	})

	t.Run("R-MVN-026 Java trusts the dev CA and nothing else", func(t *testing.T) {
		out := mvMust(t, home, `keytool -list -keystore "$QUADER_TRUSTSTORE" -storetype PKCS12 -storepass quader-e2e`)
		if !strings.Contains(out, "Your keystore contains 1 entry") || !strings.Contains(out, "quader-dev-ca,") {
			t.Errorf("the truststore of JAVA_TOOL_OPTIONS holds more or other than the dev CA:\n%s", out)
		}
	})

	// Any HTTP status proves that the handshake passed; a failed verification is Java's exception and never reaches Quader.
	t.Run("R-MVN-026 the pod reaches the edge's port with the edge's certificate verified", func(t *testing.T) {
		u := "https://localhost:" + edgePort(t) + "/api/v1/formats"
		out := mvMust(t, home, "java Probe.java "+shellQuoteWord(u))
		if m := regexp.MustCompile(`(?m)^status ([0-9]{3})$`).FindStringSubmatch(out); m == nil {
			t.Errorf("%s answered %q", u, tailLines(out, 10))
		}
	})
}

// TestR_MVN_026_MavenAndGradle is the four cases of R-MVN-026's e2e row, each in a home of its own on one installation.
//
// e2e, set maven: the installation (three repositories, a token) and four cases of one to three client runs each; the data are the stub's
// three artifacts and five JARs of a few hundred bytes built here (mavenstub.ZipJAR) and Gradle's own.
func TestR_MVN_026_MavenAndGradle(t *testing.T) {
	e := newMVEnv(t)

	t.Run("R-MVN-006 R-MVN-012 R-MVN-016 R-MVN-026 mvn deploys through the virtual repository and resolves both members' files with --strict-checksums", func(t *testing.T) {
		jar := mavenstub.ZipJAR(mvGroup + ":app:1.0")
		pub := mvHome(t, e.withToken(map[string][]byte{
			"app.jar": jar, "app.pom": mvPOM("app", "1.0", mavenstub.E2EGroup, mavenstub.E2EDep, "1.0"),
		}))
		before := mvServedNow(t)
		mvMust(t, pub, e.deployFile(t, "file=app.jar", "pomFile=app.pom"))
		mid := mvServedNow(t)
		d := mid.since(t, before)
		t.Logf("Quader answered %v to the deploy", d)
		// The JAR and the POM, each with its .sha1 and .md5, and the artifact's document with its checksum files.
		if d.of("maven.put", "PUT", "2") < 2 || d.of("maven.step.put", "PUT", "2") < 4 || d.of("", "PUT", "4") != 0 {
			t.Errorf("Quader answered %v to the deploy, want every PUT answered 2xx", d)
		}
		e.holds(t, "org/e2e/app/1.0/app-1.0.jar", jar)
		e.holds(t, "org/e2e/app/1.0/app-1.0.pom", mvPOM("app", "1.0", mavenstub.E2EGroup, mavenstub.E2EDep, "1.0"))

		e.reset(t)
		use := mvHome(t, e.withToken(nil))
		out := mvMust(t, use, mvn(t, "dependency", "get", "artifact="+mvGroup+":app:1.0"))
		d = mvServedNow(t).since(t, mid)
		t.Logf("Quader answered %v to the resolve", d)
		repo := ".m2/repository/"
		for rel, want := range map[string][]byte{
			"org/e2e/app/1.0/app-1.0.jar":  jar,
			"org/stub/dep/1.0/dep-1.0.jar": mavenstub.ZipJAR(mavenstub.E2EGroup + ":" + mavenstub.E2EDep + ":1.0"),
		} {
			if got := mvSHA256(t, use, repo+rel); got != sha256Hex(want) {
				t.Errorf("the resolved %s has SHA-256 %s, want %s:\n%s", rel, got, sha256Hex(want), tailLines(out, 20))
			}
		}
		if got := mvSHA256(t, use, repo+"org/stub/parent/1.0/parent-1.0.pom"); len(got) != 64 {
			t.Errorf("Maven did not resolve the dep's parent POM: %s", got)
		}
		if d.of("", "GET", "2") == 0 || d.of("", "GET", "4") > d.of("", "GET", "401") || d.of("", "PUT", "") != 0 {
			t.Errorf("Quader answered %v to the resolve, want every file and checksum file answered 2xx", d)
		}
		c := e.counts(t)
		for _, p := range []string{
			mavenstub.Path(mavenstub.E2EGroup, mavenstub.E2EDep, "1.0", "1.0", "pom"), mavenstub.Path(mavenstub.E2EGroup, mavenstub.E2EDep, "1.0", "1.0", "jar"),
			mavenstub.Path(mavenstub.E2EGroup, mavenstub.E2EParent, "1.0", "1.0", "pom"),
		} {
			if n := c.Requests(http.MethodGet, "/"+p); n != 1 {
				t.Errorf("the upstream was asked %d times for %s, want once: %+v", n, p, c)
			}
		}
	})

	t.Run("R-MVN-008 R-MVN-010 R-MVN-026 a snapshot deployed twice is numbered by Maven from Quader's document and resolves to its newest build", func(t *testing.T) {
		s1, s2 := mavenstub.ZipJAR(mvGroup+":snap:1.0-SNAPSHOT build one"), mavenstub.ZipJAR(mvGroup+":snap:1.0-SNAPSHOT build two")
		home := mvHome(t, e.withToken(map[string][]byte{"s1.jar": s1, "s2.jar": s2}))
		coords := []string{"groupId=" + mvGroup, "artifactId=snap", "version=1.0-SNAPSHOT", "packaging=jar"}
		const dir = "org/e2e/snap/1.0-SNAPSHOT/"
		var builds [][]string
		for _, f := range []string{"s1.jar", "s2.jar"} {
			mvMust(t, home, e.deployFile(t, append([]string{"file=" + f}, coords...)...))
			stamp, n := e.newestBuild(t, dir)
			builds = append(builds, []string{stamp, n})
		}
		if builds[0][1] != "1" || builds[1][1] != "2" {
			t.Errorf("Maven numbered the builds %s and %s, want 1 and 2", builds[0][1], builds[1][1])
		}
		for i, b := range [][]byte{s1, s2} {
			e.holds(t, dir+"snap-1.0-"+builds[i][0]+"-"+builds[i][1]+".jar", b)
		}

		use := mvHome(t, e.withToken(nil))
		out := mvMust(t, use, mvn(t, "dependency", "get", "artifact="+mvGroup+":snap:1.0-SNAPSHOT"))
		local := ".m2/repository/" + dir
		for _, rel := range []string{local + "snap-1.0-SNAPSHOT.jar", local + "snap-1.0-" + builds[1][0] + "-2.jar"} {
			if got := mvSHA256(t, use, rel); got != sha256Hex(s2) {
				t.Errorf("the resolved %s has SHA-256 %s, want build 2's %s:\n%s", rel, got, sha256Hex(s2), tailLines(out, 20))
			}
		}
	})

	t.Run("R-MVN-006 R-MVN-026 a release deployed again with other bytes is refused with 409 and Maven prints the status", func(t *testing.T) {
		r1, r2 := mavenstub.ZipJAR(mvGroup+":fixed:1.0"), mavenstub.ZipJAR(mvGroup+":fixed:1.0 with other bytes")
		home := mvHome(t, e.withToken(map[string][]byte{"r1.jar": r1, "r2.jar": r2}))
		coords := []string{"groupId=" + mvGroup, "artifactId=fixed", "version=1.0", "packaging=jar"}
		mvMust(t, home, e.deployFile(t, append([]string{"file=r1.jar"}, coords...)...))
		before := mvServedNow(t)
		out, err := mvTry(t, home, e.deployFile(t, append([]string{"file=r2.jar"}, coords...)...))
		d := mvServedNow(t).since(t, before)
		t.Logf("Quader answered %v to the second deploy:\n%s", d, tailLines(out, 15))
		if err == nil || !strings.Contains(out, "Could not transfer artifact "+mvGroup+":fixed:jar:1.0 from/to central") ||
			!strings.Contains(out, "HTTP Status: 409") {
			t.Errorf("the deploy of other bytes: %v, want a failure that names the JAR and the 409:\n%s", err, tailLines(out, 20))
		}
		if d.of("maven.put", "PUT", "409") != 1 {
			t.Errorf("Quader answered %v to the deploy of other bytes, want one 409, where Maven stops", d)
		}
		e.holds(t, "org/e2e/fixed/1.0/fixed-1.0.jar", r1)
	})

	t.Run("R-MVN-019 R-MVN-026 gradle publishes a .module beside the POM and resolves 1.+ through it and through the remote's document", func(t *testing.T) {
		repoBlock := `repositories {
    maven {
        url = uri(System.getenv('QUADER_REPO'))
        credentials {
            username = 'quader'
            password = System.getenv('QUADER_TOKEN')
        }
    }
}
`
		home := mvHome(t, e.withToken(map[string][]byte{
			"pub/settings.gradle": []byte("rootProject.name = 'glib'\n"),
			"pub/build.gradle": []byte(`plugins {
    id 'java-library'
    id 'maven-publish'
}
group = '` + mvGroup + `'
version = '1.0'
publishing {
    publications {
        lib(MavenPublication) {
            from components.java
        }
    }
    ` + strings.ReplaceAll(repoBlock, "\n", "\n    ") + `}
`),
			"use/settings.gradle": []byte("rootProject.name = 'use'\n"),
			"use/build.gradle": []byte(`plugins {
    id 'java'
}
` + repoBlock + `dependencies {
    implementation '` + mvGroup + `:glib:1.+'
    implementation '` + mavenstub.E2EGroup + `:` + mavenstub.E2ERange + `:1.+'
}
def classpath = configurations.runtimeClasspath
tasks.register('resolved') {
    def root = classpath.incoming.resolutionResult.rootComponent
    doLast {
        root.get().dependencies.each { d ->
            if (d instanceof org.gradle.api.artifacts.result.ResolvedDependencyResult) {
                println "resolved ${d.selected.moduleVersion} ${d.resolvedVariant.displayName}"
            } else {
                println "unresolved ${d.requested}: ${d.failure}"
            }
        }
    }
}
`),
		}))
		gradle := `export QUADER_REPO=` + shellQuoteWord(e.repo(mvVirtual)) + `; gradle --no-daemon --console=plain --warning-mode=all `

		before := mvServedNow(t)
		out := mvMust(t, home, "cd pub && "+gradle+"publish")
		mid := mvServedNow(t)
		d := mid.since(t, before)
		t.Logf("Quader answered %v to gradle publish", d)
		if d.of("maven.put", "PUT", "2") < 3 || d.of("", "PUT", "4") != 0 {
			t.Errorf("Quader answered %v to gradle publish, want every PUT answered 2xx:\n%s", d, tailLines(out, 20))
		}
		// What Gradle built is what the deploy target holds: the module file, the POM and the JAR.
		for stored, built := range map[string]string{
			"glib-1.0.module": "pub/build/publications/lib/module.json", "glib-1.0.pom": "pub/build/publications/lib/pom-default.xml",
			"glib-1.0.jar": "pub/build/libs/glib-1.0.jar",
		} {
			e.holdsSHA(t, "org/e2e/glib/1.0/"+stored, mvSHA256(t, home, built))
		}

		e.reset(t)
		out = mvMust(t, home, "cd use && "+gradle+"resolved")
		d = mvServedNow(t).since(t, mid)
		t.Logf("Quader answered %v to the resolve:\n%s", d, tailLines(out, 20))
		for _, want := range []string{
			"resolved " + mvGroup + ":glib:1.0 runtimeElements",
			"resolved " + mavenstub.E2EGroup + ":" + mavenstub.E2ERange + ":1.2 runtime",
		} {
			if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(want) + `$`).MatchString(out) {
				t.Errorf("gradle did not print %q:\n%s", want, tailLines(out, 20))
			}
		}
		// Gradle picked 1.2 from the documents Quader served; the range's comes from the remote's document, which the remote read when
		// the set began (mvReadableOnEveryReplica). The upstream is asked for the POM of the version Gradle picked and for no other.
		if d.of("maven.metadata.get", "GET", "200") == 0 {
			t.Errorf("Quader answered %v to the resolve, want the documents of 1.+ answered 200", d)
		}
		c := e.counts(t)
		for _, v := range mavenstub.E2ERangeVersions {
			want := map[bool]int{true: 1, false: 0}[v == "1.2"]
			if n := c.Requests(http.MethodGet, "/"+mavenstub.Path(mavenstub.E2EGroup, mavenstub.E2ERange, v, v, "pom")); n != want {
				t.Errorf("the upstream was asked %d times for the range's POM %s, want %d: %+v", n, v, want, c)
			}
		}
	})
}
