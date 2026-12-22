package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The stubs of the clients image script: go writes STUB_FWD as the forwarder binary, docker answers pull, load, image inspect
// and save with the exit codes the test sets (save writes STUB_SAVED into the tar first), and the set's build.sh in the copied
// tree prints STUB_BUILD_OUTPUT and exits with STUB_BUILD. Every call goes to STUB_LOG.
var clientImageStubs = map[string]string{
	"go": `#!/usr/bin/env bash
echo "go $*" >> "$STUB_LOG"
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "-o" ]; then out="$2"; shift; fi
  shift
done
[ -n "$out" ] && printf '%s' "$STUB_FWD" > "$out"
exit 0
`,
	"docker": `#!/usr/bin/env bash
echo "docker $*" >> "$STUB_LOG"
case "$1" in
  pull) exit "${STUB_PULL:-0}" ;;
  load) exit "${STUB_LOAD:-0}" ;;
  image) exit "${STUB_INSPECT:-0}" ;;
  save)
    [ "$2" = "-o" ] || exit 2
    printf '%s' "$STUB_SAVED" > "$3"
    exit "${STUB_SAVE:-0}" ;;
esac
exit 3
`,
}

// clientTree copies the script, its table and its tar code, the two fetch scripts and tools/versions.env into a new tree and gives every
// set a context directory with a Dockerfile and a build.sh stub, so that the tests can change inputs without touching the repository.
func clientTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyFile := func(from, to string, mode os.FileMode) {
		raw, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, raw, mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"client-images.sh", "client-images.sets", "client-images-tar.sh", "fetch.sh", "apt-install.sh"} {
		copyFile(filepath.Join(repoRoot, ".github", "scripts", f), filepath.Join(root, ".github", "scripts", f), 0o755)
	}
	copyFile(filepath.Join(repoRoot, "tools", "versions.env"), filepath.Join(root, "tools", "versions.env"), 0o644)
	build := "#!/usr/bin/env bash\necho \"build.sh $*\" >> \"$STUB_LOG\"\nprintf '%s' \"${STUB_BUILD_OUTPUT:-}\"\nexit \"${STUB_BUILD:-0}\"\n"
	for _, set := range clientImageSets(t) {
		d := filepath.Join(root, "test", "e2e", set.dir)
		write(t, filepath.Join(d, "Dockerfile"), "FROM scratch\n")
		if err := os.WriteFile(filepath.Join(d, "build.sh"), []byte(build), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, "test", "e2e", "clients", "fwd", "main.go"), "package main\n")
	return root
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

type clientRun struct {
	status int
	stdout string
	stderr string
	calls  []string
	output string // what the script wrote to GITHUB_OUTPUT
}

func runClientImages(t *testing.T, root string, env []string, args ...string) clientRun {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not on PATH")
	}
	stubDir := t.TempDir()
	for name, body := range clientImageStubs {
		if err := os.WriteFile(filepath.Join(stubDir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	state := t.TempDir()
	log := filepath.Join(state, "calls.log")
	out := filepath.Join(state, "github-output")
	cmd := exec.Command(bash, append([]string{filepath.Join(root, ".github", "scripts", "client-images.sh")}, args...)...)
	cmd.Env = append([]string{
		"PATH=" + stubDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + state,
		"TMPDIR=" + state,
		"STUB_LOG=" + log,
		"STUB_FWD=forwarder-1",
		"STUB_SAVED=images",
		"QUADER_FETCH_PAUSE=0",
		"GITHUB_OUTPUT=" + out,
	}, env...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	r := clientRun{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.status = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(log); err == nil {
		r.calls = strings.Split(strings.TrimSpace(string(raw)), "\n")
	}
	if raw, err := os.ReadFile(out); err == nil {
		r.output = string(raw)
	}
	return r
}

func key(t *testing.T, root string, env ...string) string {
	t.Helper()
	r := runClientImages(t, root, env, "key", "npm")
	k := strings.TrimSpace(r.stdout)
	if r.status != 0 || !strings.HasPrefix(k, "e2e-clients-npm-linux-") || len(k) < len("e2e-clients-npm-linux-amd64-")+64 {
		t.Fatalf("key: status %d, key %q:\n%s", r.status, k, r.stderr)
	}
	if !strings.Contains(r.output, "key="+k+"\n") {
		t.Errorf("GITHUB_OUTPUT lacks key=%s: %q", k, r.output)
	}
	return k
}

func setPin(t *testing.T, root, name, value string) {
	t.Helper()
	p := filepath.Join(root, "tools", "versions.env")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	found := false
	for i, l := range lines {
		if strings.HasPrefix(l, name+"=") {
			lines[i] = name + "=" + value
			found = true
		}
	}
	if !found {
		t.Fatalf("tools/versions.env has no %s", name)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

// edit replaces the first old in a file of the tree with new.
func edit(t *testing.T, root, path, old, new string) {
	t.Helper()
	p := filepath.Join(root, path)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s holds no %q", path, old)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(raw), old, new, 1)), 0o755); err != nil {
		t.Fatal(err)
	}
}

// A set's key follows its own rows of client-images.sets and the code every set's tar goes through, and nothing of another set
// (Q-ARCH-1528). On 2026-12-22 one more pin of the set hex rebuilt all 21 sets, about 4.9 GB of new cache entries, and a nightly lost the
// images it had found two hours before: the whole script, which held every set, was an input of every key. Six sets stand for all, so that a
// new format adds no time: hex, whose rows change; npm, whose pin moves into them; pypi and conan, which share a pin; ollama, without the
// forwarder; oci, without a fetch script. Unit, 30 runs of the script with stubs, about 6 CPU seconds on macOS, no data.
func TestClientImagesASetsKeyHoldsNothingOfAnotherSet(t *testing.T) {
	t.Parallel()
	const table, tarCode, script = ".github/scripts/client-images.sets", ".github/scripts/client-images-tar.sh", ".github/scripts/client-images.sh"
	root := clientTree(t)
	sets := []string{"hex", "npm", "pypi", "conan", "ollama", "oci"}
	// keys computes the sets' keys of the tree as it is, side by side.
	keys := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, name := range sets {
			wg.Go(func() {
				r := runClientImages(t, root, nil, "key", name)
				mu.Lock()
				defer mu.Unlock()
				if r.status != 0 {
					t.Errorf("key %s: status %d:\n%s", name, r.status, r.stderr)
				}
				out[name] = strings.TrimSpace(r.stdout)
			})
		}
		wg.Wait()
		return out
	}
	before := keys()
	for _, c := range []struct {
		name  string
		edit  func()
		moved []string // the sets whose key moves; nil for every set
	}{
		{"another pin in the rows of hex", func() {
			edit(t, root, table, "E2E_HEXCLIENTS_CURL_VERSION", "E2E_HEXCLIENTS_CURL_VERSION E2E_CLIENTS_JQ_VERSION")
		}, []string{"hex"}},
		{"another value of a pin of hex", func() { setPin(t, root, "E2E_HEXCLIENTS_CURL_VERSION", "9.9") }, []string{"hex"}},
		{"a new set and a comment in the table, and a changed line of the script beside the tar code", func() {
			edit(t, root, table, "\nhex ", "\n# a comment\n\nnewset dir test/e2e/clients\nnewset images x\nnewset pins E2E_CLIENTS_JQ_VERSION\nhex ")
			edit(t, root, script, "set -euo pipefail\n", "set -euo pipefail\n: changed\n")
		}, []string{}},
		{"a changed line of the tar code", func() { edit(t, root, tarCode, "docker save -o", "docker  save -o") }, nil},
	} {
		c.edit()
		after := keys()
		for _, name := range sets {
			want := c.moved == nil || slices.Contains(c.moved, name)
			if moved := after[name] != before[name]; moved != want {
				t.Errorf("%s: the key of the set %s moved: %v, want %v", c.name, name, moved, want)
			}
		}
		before = after
	}
}

// The rows of a set name exactly what its build reads (Q-ARCH-1528): the pins are the ones its build.sh names, each set in
// tools/versions.env, so a changed pin cannot leave stale images behind an unchanged key; the forwarder is off only where build.sh
// builds none.
func TestTheRowsOfAClientImageSetNameWhatItsBuildReads(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]*)=.`).FindAllStringSubmatch(readRepoFile(t, filepath.Join("tools", "versions.env")), -1) {
		known[m[1]] = true
	}
	for name, set := range clientImageSets(t) {
		var code strings.Builder
		for _, l := range strings.Split(readRepoFile(t, filepath.Join("test", "e2e", set.dir, "build.sh")), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(l), "#") {
				code.WriteString(l + "\n")
			}
		}
		read := map[string]bool{}
		for _, w := range regexp.MustCompile(`[A-Z][A-Z0-9_]*`).FindAllString(code.String(), -1) {
			if known[w] {
				read[w] = true
			}
		}
		for _, pin := range set.pins {
			// {ARCH} stands for the runner's architecture, which build.sh puts into the name itself.
			if prefix, suffix, ok := strings.Cut(pin, "{ARCH}"); ok {
				if !strings.Contains(code.String(), prefix) || !known[prefix+"AMD64"+suffix] || !known[prefix+"ARM64"+suffix] {
					t.Errorf("the set %s: its build.sh or tools/versions.env does not name %s for both architectures", name, pin)
				}
				continue
			}
			if !read[pin] {
				t.Errorf("the set %s names the pin %s, which its build.sh does not read or tools/versions.env does not set", name, pin)
			}
			delete(read, pin)
		}
		for pin := range read {
			t.Errorf("the build.sh of the set %s reads the pin %s, which no row of client-images.sets names: a change of it would not rebuild the images", name, pin)
		}
		if builds := strings.Contains(code.String(), "./test/e2e/clients/fwd"); builds != set.forwarder {
			t.Errorf("the set %s: its build.sh builds the forwarder: %v; its rows say %v", name, builds, set.forwarder)
		}
		if len(set.images) == 0 {
			t.Errorf("the set %s names no image", name)
		}
	}
}

// The key of a set changes with every input of its images (a pin it reads, a file of its build context, the forwarder binary)
// and with nothing else (another set's pin, node_modules, a file outside the context), Q-ARCH-521.
func TestClientImagesTheKeyChangesWithTheInputsOnly(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	base := key(t, root)
	if again := key(t, root); again != base {
		t.Fatalf("the same inputs gave two keys: %s and %s", base, again)
	}
	same := func(what string) {
		t.Helper()
		if k := key(t, root); k != base {
			t.Errorf("%s changed the key", what)
		}
	}
	differs := func(what string, k string) {
		t.Helper()
		if k == base {
			t.Errorf("%s did not change the key", what)
		}
	}

	setPin(t, root, "E2E_NUGETCLIENTS_JQ_VERSION", "9.9")
	same("a pin of another set")
	write(t, filepath.Join(root, "test", "e2e", "clients", "node_modules", "x", "index.js"), "x")
	same("a file under node_modules")
	write(t, filepath.Join(root, "README.md"), "x")
	same("a file outside the build context")

	differs("another forwarder binary", key(t, root, "STUB_FWD=forwarder-2"))

	setPin(t, root, "E2E_CLIENTS_JQ_VERSION", "9.9")
	changed := key(t, root)
	differs("a pin the set reads", changed)
	base = changed
	write(t, filepath.Join(root, "test", "e2e", "clients", "Dockerfile"), "FROM scratch\nRUN true\n")
	differs("a changed Dockerfile", key(t, root))
	write(t, filepath.Join(root, "test", "e2e", "clients", "bin", "npm12"), "#!/bin/sh\n")
	differs("a new file of the build context", key(t, root))
}

// A set whose images carry no forwarder (Ollama's: its server reaches Quader through the test upstream's proxy) does not take the
// forwarder into its key, so a change of the forwarder does not rebuild an image whose cache miss downloads the release's 1.7 GB.
func TestClientImagesASetWithoutTheForwarderDoesNotReadIt(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	ollamaKey := func(fwd string) string {
		t.Helper()
		r := runClientImages(t, root, []string{"STUB_FWD=" + fwd}, "key", "ollama")
		if r.status != 0 || !strings.HasPrefix(strings.TrimSpace(r.stdout), "e2e-clients-ollama-linux-") {
			t.Fatalf("key ollama: status %d, %q:\n%s", r.status, r.stdout, r.stderr)
		}
		if strings.Contains(r.stderr, "client-images: forwarder ") {
			t.Errorf("the key of the set ollama reads the forwarder:\n%s", r.stderr)
		}
		return strings.TrimSpace(r.stdout)
	}
	if ollamaKey("forwarder-1") != ollamaKey("forwarder-2") {
		t.Error("another forwarder binary changed the key of the set ollama")
	}
}

// The key does not depend on the commit or on where the checkout lies (Q-ARCH-595). Four pushes in a row of 2026-11-23 missed the
// cache, and the legs of one nightly missed each other's entries: go build stamped the commit, its time and the main module's
// pseudo-version into the forwarder, whose hash is an input of the key. Here the script runs with the real go, not the stub, in a
// git repository of its own holding the real forwarder: the key is the same after a commit that changes nothing of the images,
// and in a copy of the tree at another path. A key input that follows the commit fails this test.
func TestClientImagesTheKeyDoesNotDependOnTheCommit(t *testing.T) {
	t.Parallel()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	goEnv := func(name string) string {
		out, err := exec.Command(goBin, "env", name).Output()
		if err != nil {
			t.Fatalf("go env %s: %v", name, err)
		}
		return strings.TrimSpace(string(out))
	}
	// The real go with the developer's caches, so the build costs seconds; the stub directory then holds only docker.
	env := []string{
		"GOCACHE=" + goEnv("GOCACHE"), "GOMODCACHE=" + goEnv("GOMODCACHE"), "GOPATH=" + goEnv("GOPATH"),
		"GOTOOLCHAIN=local", "GOFLAGS=", "GOPROXY=off",
	}
	realKey := func(root string) string {
		t.Helper()
		stubDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stubDir, "docker"), []byte(clientImageStubs["docker"]), 0o755); err != nil {
			t.Fatal(err)
		}
		state := t.TempDir()
		cmd := exec.Command("bash", filepath.Join(root, ".github", "scripts", "client-images.sh"), "key", "npm")
		cmd.Env = append([]string{
			"PATH=" + stubDir + string(os.PathListSeparator) + filepath.Dir(goBin) + string(os.PathListSeparator) + os.Getenv("PATH"),
			"HOME=" + state, "TMPDIR=" + state, "STUB_LOG=" + filepath.Join(state, "calls.log"),
		}, env...)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("key in %s: %v\n%s", root, err, stderr.String())
		}
		return strings.TrimSpace(string(out))
	}

	root := clientTree(t)
	goMod := readRepoFile(t, "go.mod")
	goLine := ""
	for _, l := range strings.Split(goMod, "\n") {
		if strings.HasPrefix(l, "go ") {
			goLine = l
		}
	}
	write(t, filepath.Join(root, "go.mod"), "module github.com/guided-traffic/quader\n\n"+goLine+"\n")
	write(t, filepath.Join(root, "test", "e2e", "clients", "fwd", "main.go"), readRepoFile(t, filepath.Join("test", "e2e", "clients", "fwd", "main.go")))
	repo := legsRepo{dir: root, home: t.TempDir()}
	repo.git(t, "init", "-q", "-b", "main")
	repo.git(t, "add", "-A")
	repo.git(t, "commit", "-q", "-m", "first")
	first := realKey(root)

	write(t, filepath.Join(root, "README.md"), "a change outside every input\n")
	repo.git(t, "add", "-A")
	repo.git(t, "commit", "-q", "-m", "second")
	if second := realKey(root); second != first {
		t.Errorf("a commit that changes no input of the images changed the key: %s, then %s", first, second)
	}

	moved := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.CopyFS(moved, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	if elsewhere := realKey(moved); elsewhere != first {
		t.Errorf("the same tree at another path gave another key: %s, then %s", first, elsewhere)
	}
}

// The scripts a set's Dockerfiles run their fetches through (the build context `ci`) are inputs of its key, and of no other
// set's: a changed apt-install.sh rebuilds the sets that install OS packages, a changed fetch.sh those whose builds fetch
// anything else, and the OCI set, whose Dockerfiles fetch nothing, neither (Q-ARCH-639).
func TestClientImagesTheKeyFollowsTheFetchScriptsItsBuildRuns(t *testing.T) {
	t.Parallel()
	for set, facts := range clientImageSets(t) {
		var text strings.Builder
		files, _ := filepath.Glob(filepath.Join(repoRoot, "test", "e2e", facts.dir, "Dockerfile*"))
		for _, f := range files {
			text.WriteString(readRepoFile(t, filepath.Join("test", "e2e", facts.dir, filepath.Base(f))))
		}
		for _, script := range []string{"apt-install.sh", "fetch.sh"} {
			t.Run(set+"/"+script, func(t *testing.T) {
				t.Parallel()
				root := clientTree(t)
				setKey := func() string {
					r := runClientImages(t, root, nil, "key", set)
					if r.status != 0 {
						t.Fatalf("key %s: status %d:\n%s", set, r.status, r.stderr)
					}
					return strings.TrimSpace(r.stdout)
				}
				before := setKey()
				path := filepath.Join(root, ".github", "scripts", script)
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				write(t, path, string(raw)+"\n# changed\n")
				moved := setKey() != before
				if runs := strings.Contains(text.String(), "/ci/"+script); moved != runs {
					t.Errorf("set %s: its Dockerfiles run %s: %v; a change of it moves the key: %v", set, script, runs, moved)
				}
			})
		}
	}
}

// A tar from the cache is loaded and nothing is built, pulled or saved: the hosts the build installs from are not contacted.
func TestClientImagesALoadableTarIsLoadedAndNothingIsBuilt(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	tar := filepath.Join(t.TempDir(), "nuget.tar")
	write(t, tar, "cached")
	r := runClientImages(t, root, nil, "load", "nuget", tar)
	want := []string{"docker load -i " + tar, "docker image inspect quader-e2e-nugetclients:dev"}
	if r.status != 0 || strings.Join(r.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("status %d, calls %q, want 0 and %q:\n%s%s", r.status, r.calls, want, r.stdout, r.stderr)
	}
}

// A leg does not repeat a build that failed (Q-ARCH-638): with the builder's reason, or with a tar that does not load, `load` fails with
// one sentence that names the images and the reason (which fetch failed after how many attempts), and builds nothing.
func TestClientImagesALegWithoutLoadableImagesFailsWithASentence(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	note := filepath.Join(t.TempDir(), "nuget.tar.failure")
	write(t, note, "the nuget clients images (quader-e2e-nugetclients:dev) were not built: fetch: apt-get update failed in 2 attempts\n")
	cases := []struct {
		name, tar, note string
		env             []string
		want            string
	}{
		{"no tar, the builder's reason", filepath.Join(t.TempDir(), "absent.tar"), note, nil, "fetch: apt-get update failed in 2 attempts"},
		{"a tar that does not load", "", "", []string{"STUB_LOAD=1"}, "does not load"},
		{"a tar without the images", "", "", []string{"STUB_INSPECT=1"}, "does not load"},
	}
	for _, c := range cases {
		tar := c.tar
		if tar == "" {
			tar = filepath.Join(t.TempDir(), "nuget.tar")
			write(t, tar, "truncated")
		}
		args := []string{"load", "nuget", tar}
		if c.note != "" {
			args = append(args, c.note)
		}
		r := runClientImages(t, root, c.env, args...)
		if r.status == 0 {
			t.Errorf("%s: the step passed", c.name)
			continue
		}
		line := "::error::client-images: the nuget clients images (quader-e2e-nugetclients:dev) are not there: "
		if !strings.Contains(r.stdout, line) || !strings.Contains(r.stdout, c.want) {
			t.Errorf("%s: want a line %q naming %q:\n%s", c.name, line, c.want, r.stdout)
		}
		for _, call := range r.calls {
			if strings.HasPrefix(call, "build.sh") || strings.HasPrefix(call, "docker pull") || strings.HasPrefix(call, "docker save") {
				t.Errorf("%s: a leg ran %q", c.name, call)
			}
		}
	}
}

// The cache can lose an entry between the builder's look and the leg's restore, hours later in the nightly (2026-12-22: eight legs): no
// tar and no reason of the builder. The leg then builds the set for itself (Q-ARCH-1529): the base images pulled within their bounds, the
// build, no tar; it says so in a warning and names the base images for the step that gives their disk back. A build that fails there
// fails the leg with the sentence that names the fetch.
func TestClientImagesALegBuildsWhatTheCacheHasLost(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	absent := filepath.Join(t.TempDir(), "absent.tar")
	base := pinValue(t, "E2E_CLIENTS_NODE_IMAGE")
	r := runClientImages(t, root, nil, "load", "npm", absent, absent+".failure")
	want := []string{"docker pull --quiet " + base, "build.sh"}
	if r.status != 0 || strings.Join(r.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("status %d, calls %q, want 0 and %q:\n%s%s", r.status, r.calls, want, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stdout, "::warning::client-images: the cache has lost the npm clients images") || r.output != "bases="+base+"\n" {
		t.Errorf("want a warning and GITHUB_OUTPUT bases=%s, got %q:\n%s", base, r.output, r.stdout)
	}
	r = runClientImages(t, root, []string{"STUB_PULL=1"}, "load", "npm", absent, absent+".failure")
	line := "::error::client-images: the npm clients images (quader-e2e-clients:dev) are not there: the cache has lost them since the job " +
		"\"clients images\" of this run, and this leg did not build them: fetch: the pull of the base image " + base + " failed in 3 attempts"
	if r.status != 1 || !strings.Contains(r.stdout, line) || r.output != "" {
		t.Errorf("a failed build in the leg: status %d, output %q, want 1, none and the line %q:\n%s", r.status, r.output, line, r.stdout)
	}
}

// `build` pulls each base image of the set through fetch.sh, builds the set by its build.sh with the names deploy/dev/e2e.sh
// loads, and saves them into the tar.
func TestClientImagesBuildPullsTheBasesBuildsAndSaves(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	tar := filepath.Join(t.TempDir(), "sub", "apt.tar")
	r := runClientImages(t, root, nil, "build", "apt", tar)
	images := "quader-e2e-aptclients-debian13:dev quader-e2e-aptclients-debian12:dev quader-e2e-aptclients-ubuntu2404:dev quader-e2e-aptclients-ubuntu2204:dev"
	var want []string
	for _, pin := range []string{"E2E_APTCLIENTS_DEBIAN13_IMAGE", "E2E_APTCLIENTS_DEBIAN12_IMAGE", "E2E_APTCLIENTS_UBUNTU2404_IMAGE", "E2E_APTCLIENTS_UBUNTU2204_IMAGE"} {
		want = append(want, "docker pull --quiet "+pinValue(t, pin))
	}
	want = append(want, "build.sh ", "docker save -o "+tar+".part "+images)
	if r.status != 0 || strings.Join(r.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("status %d, calls %q, want 0 and %q:\n%s%s", r.status, r.calls, want, r.stdout, r.stderr)
	}
	if raw, err := os.ReadFile(tar); err != nil || string(raw) != "images" {
		t.Errorf("the tar holds %q (%v), want the saved images", raw, err)
	}
	if r.output != "built=true\n" {
		t.Errorf("GITHUB_OUTPUT %q, want built=true", r.output)
	}
}

// A build that fails names the images and the fetch inside the build that failed, as the fetch scripts printed it behind
// BuildKit's step prefix, and leaves the same sentence in <tar>.failure for the legs; a base image that cannot be pulled is
// named with its attempts. Neither leaves a tar (Q-ARCH-639).
func TestClientImagesAFailedBuildNamesTheFetch(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	cases := []struct {
		name string
		env  []string
		want string
	}{
		{
			"a fetch in the build",
			[]string{"STUB_BUILD=1", "STUB_BUILD_OUTPUT=#15 61.03 Get:1 http://archive.ubuntu.com\n#15 300.2 ::error::fetch: npm ci of the npm clients (registry.npmjs.org) failed in 3 attempts of at most 180 s each (1: no end within 180 s; 2: exit 1; 3: exit 1)\n"},
			"fetch: npm ci of the npm clients (registry.npmjs.org) failed in 3 attempts of at most 180 s each (1: no end within 180 s; 2: exit 1; 3: exit 1)",
		},
		{"a build that names no fetch", []string{"STUB_BUILD=2"}, "the build failed with exit 2 and named no fetch; its output is above"},
		{"a base image's pull", []string{"STUB_PULL=1"}, "fetch: the pull of the base image " + pinValue(t, "E2E_CLIENTS_NODE_IMAGE") + " failed in 3 attempts of at most 180 s each (1: exit 1; 2: exit 1; 3: exit 1)"},
		{"the save", []string{"STUB_SAVE=1"}, ""},
	}
	for _, c := range cases {
		dir := t.TempDir()
		tar := filepath.Join(dir, "npm.tar")
		r := runClientImages(t, root, c.env, "build", "npm", tar)
		if r.status == 0 {
			t.Errorf("%s: the step passed", c.name)
			continue
		}
		if _, err := os.Stat(tar); err == nil {
			t.Errorf("%s: a tar was left", c.name)
		}
		if _, err := os.Stat(tar + ".part"); err == nil {
			t.Errorf("%s: a partial tar was left", c.name)
		}
		if strings.Contains(r.output, "built=") {
			t.Errorf("%s: GITHUB_OUTPUT %q, want no built=", c.name, r.output)
		}
		if c.want == "" {
			continue
		}
		line := "::error::client-images: the npm clients images (quader-e2e-clients:dev) were not built: " + c.want
		if !strings.Contains(r.stdout, line+"\n") {
			t.Errorf("%s: want the line %q:\n%s", c.name, line, r.stdout)
		}
		raw, err := os.ReadFile(tar + ".failure")
		if err != nil || strings.TrimSpace(string(raw)) != strings.TrimPrefix(line, "::error::client-images: ") {
			t.Errorf("%s: %s.failure holds %q (%v)", c.name, tar, raw, err)
		}
	}
}

func TestClientImagesAnUnknownSetIsAUsageError(t *testing.T) {
	t.Parallel()
	root := clientTree(t)
	for _, args := range [][]string{{"key", "no-such-set"}, {"load-or-build", "npm", "x.tar"}, {"build", "npm"}, {"load", "npm"}, {"load", "no-such-set", "x.tar"}, {"key"}} {
		if r := runClientImages(t, root, nil, args...); r.status != 2 || len(r.calls) != 0 {
			t.Errorf("%q: status %d, calls %q, want 2 and none", args, r.status, r.calls)
		}
	}
}

// pinValue is the value of a pin of tools/versions.env.
func pinValue(t *testing.T, name string) string {
	t.Helper()
	for _, l := range strings.Split(readRepoFile(t, filepath.Join("tools", "versions.env")), "\n") {
		if v, ok := strings.CutPrefix(l, name+"="); ok {
			return v
		}
	}
	t.Fatalf("tools/versions.env has no %s", name)
	return ""
}

// clientImageSet is what the rows of a set in .github/scripts/client-images.sets say; dir is its directory under test/e2e.
type clientImageSet struct {
	dir          string
	images, pins []string
	forwarder    bool
}

// clientImageSets are the sets of .github/scripts/client-images.sets, so that a new format's set is checked without a list here.
func clientImageSets(t *testing.T) map[string]clientImageSet {
	t.Helper()
	sets := map[string]clientImageSet{}
	for _, l := range strings.Split(readRepoFile(t, filepath.Join(".github", "scripts", "client-images.sets")), "\n") {
		words := strings.Fields(l)
		if len(words) == 0 || strings.HasPrefix(words[0], "#") {
			continue
		}
		if len(words) < 3 {
			t.Fatalf("client-images.sets: a row without a value: %q", l)
		}
		set, ok := sets[words[0]]
		if !ok {
			set.forwarder = true
		}
		switch values := words[2:]; words[1] {
		case "dir":
			dir, under := strings.CutPrefix(values[0], "test/e2e/")
			if set.dir != "" || !under || len(values) != 1 {
				t.Fatalf("client-images.sets: the set %s has a second directory, or one outside test/e2e: %q", words[0], l)
			}
			set.dir = dir
		case "images":
			set.images = append(set.images, values...)
		case "pins":
			set.pins = append(set.pins, values...)
		case "forwarder":
			set.forwarder = values[0] != "no"
		}
		sets[words[0]] = set
	}
	if len(sets) < 5 || sets["npm"].dir != "clients" {
		t.Fatalf("client-images.sets did not parse: %v", sets)
	}
	return sets
}
