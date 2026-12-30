package ciworkflows

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The packages of the web workspace come from one script (deploy/ui-dev/web-packages.sh): it never installs through a link, a git
// worktree clones the main checkout's packages, and UI_NO_INSTALL=1 forbids the install. On 2026-12-26 the npm ci of a render run
// emptied the main checkout's web/node_modules through the link a worktree had there. The scripts run here in a repository of their
// own (newProfileRepo) with a stub of npm.

const (
	packagesDir    = "web/node_modules"
	packagesMarker = "web/node_modules/.package-lock.json"
	packagesFile   = "web/node_modules/tslib/tslib.js"
)

// webPackagesRepo is a main checkout whose packages were installed after its lock file, and a worktree with the same lock file and no
// packages. npm is a stub that does what npm ci does to the folder: it empties it, through a link too, and writes the marker; npx only
// records its call, and curl finds no dev server. node, which checks what an install left behind (web/scripts/installed-packages.mjs),
// is a stub that finds a package missing in its first STUB_INCOMPLETE calls.
func webPackagesRepo(t *testing.T) (r profileRepo, worktree string) {
	t.Helper()
	r = newProfileRepo(t, "wt")
	worktree = r.worktrees["wt"]
	for _, dir := range []string{r.main, worktree} {
		for _, name := range []string{"deploy/ui-dev/web.sh", "deploy/ui-dev/renders.sh", "deploy/ui-dev/web-packages.sh", ".github/scripts/fetch.sh"} {
			write(t, filepath.Join(dir, name), readRepoFile(t, name))
			if err := os.Chmod(filepath.Join(dir, name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		write(t, filepath.Join(dir, "web/package.json"), "{}\n")
		write(t, filepath.Join(dir, "web/package-lock.json"), `{"lock":1}`)
	}
	write(t, filepath.Join(r.main, packagesFile), "main's")
	write(t, filepath.Join(r.main, packagesMarker), "{}")
	setAge(t, filepath.Join(r.main, "web/package-lock.json"), 2*time.Hour)
	setAge(t, filepath.Join(r.main, packagesMarker), time.Hour)
	for name, text := range map[string]string{
		"npm": "echo \"npm $* in $PWD\" >> \"$STUB_LOG\"\nmkdir -p node_modules\nfind node_modules/ -mindepth 1 -delete\n" +
			"echo '{}' > node_modules/.package-lock.json\n",
		"npx":  "echo \"npx $*\" >> \"$STUB_LOG\"\n",
		"node": incompleteNode,
		"curl": "exit 7\n",
	} {
		stub := filepath.Join(r.home, "bin", name)
		write(t, stub, "#!/usr/bin/env bash\n"+text)
		if err := os.Chmod(stub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return r, worktree
}

// incompleteNode is the stub of node: it logs its call and fails the first STUB_INCOMPLETE of them.
const incompleteNode = "echo \"node $*\" >> \"$STUB_LOG\"\n[ \"$(grep -c '^node ' \"$STUB_LOG\")\" -gt \"${STUB_INCOMPLETE:-0}\" ]\n"

func setAge(t *testing.T, path string, age time.Duration) {
	t.Helper()
	at := time.Now().Add(-age)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// npmCalls are the calls of npm and npx so far, one per line.
func (r profileRepo) npmCalls() string {
	raw, _ := os.ReadFile(filepath.Join(r.home, "docker.log"))
	var calls []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "npm ") || strings.HasPrefix(line, "npx ") {
			calls = append(calls, line)
		}
	}
	return strings.Join(calls, "\n")
}

func readOr(path, missing string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return missing
	}
	return string(raw)
}

// The dev server and the renders with a link whose packages are older than the lock file, the state of 2026-12-26; then make web-ci's
// call. The renders stop before their first npx.
func TestWebPackagesAreNeverInstalledThroughALink(t *testing.T) {
	t.Parallel()
	r, wt := webPackagesRepo(t)
	if err := os.Symlink(filepath.Join(r.main, packagesDir), filepath.Join(wt, packagesDir)); err != nil {
		t.Fatal(err)
	}
	setAge(t, filepath.Join(r.main, packagesMarker), 3*time.Hour)
	write(t, filepath.Join(wt, ".dev/ui-dev-2/certs/server.crt"), "certificate")
	for _, script := range []string{"deploy/ui-dev/web.sh", "deploy/ui-dev/renders.sh", "deploy/ui-dev/web-packages.sh --ci"} {
		res := r.sh(t, wt, nil, script)
		if calls := r.npmCalls(); calls != "" {
			t.Errorf("%s ran %q through the link", script, calls)
		}
		if got := readOr(filepath.Join(r.main, packagesFile), "gone"); got != "main's" {
			t.Fatalf("%s: the main checkout's package is %s\n%s", script, got, res.stderr)
		}
		if res.code == 0 || !strings.Contains(res.stderr, "is a symbolic link to "+filepath.Join(r.main, packagesDir)) || !strings.Contains(res.stderr, "Remove the link") {
			t.Errorf("%s: exit %d, want a refusal that names the link and what helps\n%s", script, res.code, res.stderr)
		}
	}

	// web/ itself leads into the main checkout: its node_modules is no link, and an install would empty the same folder.
	if err := os.RemoveAll(filepath.Join(wt, "web")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(r.main, "web"), filepath.Join(wt, "web")); err != nil {
		t.Fatal(err)
	}
	res := r.sh(t, wt, nil, "deploy/ui-dev/web-packages.sh --ci")
	if res.code == 0 || r.npmCalls() != "" || !strings.Contains(res.stderr, "leads to "+filepath.Join(r.main, "web")) {
		t.Errorf("web/ is a link: exit %d, calls %q, want a refusal\n%s", res.code, r.npmCalls(), res.stderr)
	}
}

func TestWebPackagesOfAWorktreeAreClonedFromTheMainCheckout(t *testing.T) {
	t.Parallel()
	r, wt := webPackagesRepo(t)
	// Older packages of the worktree's own, with a file the main checkout's do not have, are replaced, not merged.
	write(t, filepath.Join(wt, packagesDir, "old/old.js"), "old")
	write(t, filepath.Join(wt, packagesMarker), "{}")
	setAge(t, filepath.Join(wt, packagesMarker), 3*time.Hour)

	res := r.sh(t, wt, []string{"UI_NO_INSTALL=1"}, "deploy/ui-dev/web-packages.sh")
	if res.code != 0 || r.npmCalls() != "" || !strings.Contains(res.stderr, "cloned web/node_modules from the main checkout, "+filepath.Join(r.main, packagesDir)) {
		t.Fatalf("exit %d, calls %q, want a clone and its line\n%s", res.code, r.npmCalls(), res.stderr)
	}
	if fi, err := os.Lstat(filepath.Join(wt, packagesDir)); err != nil || !fi.IsDir() {
		t.Fatalf("the worktree's web/node_modules is no folder: %v, %v", fi, err)
	}
	if got := readOr(filepath.Join(wt, packagesFile), "missing"); got != "main's" {
		t.Errorf("the worktree's package is %q, want the main checkout's", got)
	}
	if got := readOr(filepath.Join(wt, packagesDir, "old/old.js"), "gone"); got != "gone" {
		t.Error("a package of the old folder is still there")
	}
	write(t, filepath.Join(wt, packagesFile), "worktree's")
	if got := readOr(filepath.Join(r.main, packagesFile), "missing"); got != "main's" {
		t.Errorf("a write in the worktree reached the main checkout: %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(wt, ".out", "web-packages.*")); len(left) != 0 {
		t.Errorf("the clone left %v", left)
	}

	// The clone counts as installed: the next call says and does nothing.
	if res := r.sh(t, wt, nil, "deploy/ui-dev/web-packages.sh"); res.code != 0 || res.stderr != "" || r.npmCalls() != "" {
		t.Errorf("the second call: exit %d, calls %q, %q", res.code, r.npmCalls(), res.stderr)
	}
}

func TestWebPackagesAreInstalledWhereNoCloneFitsUnlessForbidden(t *testing.T) {
	t.Parallel()
	r, wt := webPackagesRepo(t)
	write(t, filepath.Join(wt, "web/package-lock.json"), `{"lock":2}`)

	res := r.sh(t, wt, []string{"UI_NO_INSTALL=1"}, "deploy/ui-dev/web-packages.sh --ci")
	if res.code == 0 || r.npmCalls() != "" || !strings.Contains(res.stderr, "web/node_modules is missing") || !strings.Contains(res.stderr, "web/package-lock.json is another one") {
		t.Errorf("another lock file, the install forbidden: exit %d, calls %q, want a stop that says what is missing\n%s", res.code, r.npmCalls(), res.stderr)
	}
	want := "npm ci in " + filepath.Join(wt, "web")
	if res := r.sh(t, wt, nil, "deploy/ui-dev/web-packages.sh"); res.code != 0 || r.npmCalls() != want {
		t.Errorf("another lock file: exit %d, calls %q, want %q\n%s", res.code, r.npmCalls(), want, res.stderr)
	}

	// The main checkout: nothing while its packages are up to date, an install once the lock file is newer, and make web-ci's always.
	want += "\nnpm ci in " + filepath.Join(r.main, "web")
	if res := r.sh(t, r.main, nil, "deploy/ui-dev/web-packages.sh && deploy/ui-dev/web-packages.sh --ci"); res.code != 0 || r.npmCalls() != want {
		t.Errorf("the main checkout, up to date: exit %d, calls %q, want %q\n%s", res.code, r.npmCalls(), want, res.stderr)
	}
	setAge(t, filepath.Join(r.main, packagesMarker), 3*time.Hour)
	want += "\nnpm ci in " + filepath.Join(r.main, "web")
	if res := r.sh(t, r.main, nil, "deploy/ui-dev/web-packages.sh"); res.code != 0 || r.npmCalls() != want {
		t.Errorf("the main checkout, a newer lock file: exit %d, calls %q, want %q\n%s", res.code, r.npmCalls(), want, res.stderr)
	}
}

// An install that left a package out has failed, though npm ci says nothing and exits 0: it runs again, three times at most, and a
// folder that stays incomplete keeps no marker, so the next call does not take it for a finished install.
func TestWebPackagesAnInstallThatLeftAPackageOutRunsAgain(t *testing.T) {
	t.Parallel()
	r, _ := webPackagesRepo(t)
	call := "npm ci in " + filepath.Join(r.main, "web")
	res := r.sh(t, r.main, []string{"QUADER_FETCH_PAUSE=0", "STUB_INCOMPLETE=1"}, "deploy/ui-dev/web-packages.sh --ci")
	if want := call + "\n" + call; res.code != 0 || r.npmCalls() != want {
		t.Errorf("a package missing once: exit %d, calls %q, want 0 and %q\n%s", res.code, r.npmCalls(), want, res.stderr)
	}

	r, _ = webPackagesRepo(t)
	call = "npm ci in " + filepath.Join(r.main, "web")
	res = r.sh(t, r.main, []string{"QUADER_FETCH_PAUSE=0", "STUB_INCOMPLETE=9"}, "deploy/ui-dev/web-packages.sh --ci")
	if want := strings.Join([]string{call, call, call}, "\n"); res.code != 1 || r.npmCalls() != want {
		t.Errorf("a package missing every time: exit %d, calls %q, want 1 and %q\n%s", res.code, r.npmCalls(), want, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(r.main, packagesMarker)); !os.IsNotExist(err) {
		t.Errorf("the incomplete folder still holds npm's marker (%v): the next call takes it for a finished install", err)
	}
}

// toolingCommands are the lines of the Makefile and of the scripts of the development tooling that pattern matches, "<file>: <line>".
// Comments, messages and a target's help text name a command without running it, so they are left out.
func toolingCommands(t *testing.T, pattern *regexp.Regexp) []string {
	t.Helper()
	files := []string{"Makefile"}
	for _, glob := range []string{"deploy/ui-dev/*.sh", "deploy/dev/*.sh", "hack/lander/*.sh"} {
		found, err := filepath.Glob(filepath.Join(repoRoot, glob))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range found {
			rel, err := filepath.Rel(repoRoot, f)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	var got []string
	for _, f := range files {
		for _, line := range strings.Split(readRepoFile(t, f), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "echo ") && !strings.Contains(line, ": ## ") && pattern.MatchString(line) {
				got = append(got, f+": "+line)
			}
		}
	}
	return got
}

// No other script and no Make target installs the web packages itself. The Makefile's own install is another one, the release
// tooling's at the root (make test-release-tooling).
func TestWebPackagesAreInstalledByOneScript(t *testing.T) {
	t.Parallel()
	got := toolingCommands(t, regexp.MustCompile(`\bnpm\s+(ci|install|i)\b`))
	want := []string{
		`Makefile: .github/scripts/fetch.sh "npm ci of the release tools" 90 3 npm ci --no-fund --ignore-scripts`,
		`deploy/ui-dev/web-packages.sh: if ! "$root/.github/scripts/fetch.sh" "npm ci of the web workspace" 300 3 bash -c 'npm ci && node scripts/installed-packages.mjs'; then`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the installs of the development tooling are\n%s\nwant\n%s\nA script that needs web/node_modules calls deploy/ui-dev/web-packages.sh",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// npx without a terminal installs a program that is not in node_modules; npx --no fails instead.
func TestWebPackagesAreNotInstalledByNpx(t *testing.T) {
	t.Parallel()
	calls := toolingCommands(t, regexp.MustCompile(`\bnpx\s`))
	if len(calls) == 0 {
		t.Fatal("no call of npx found: the pattern no longer matches")
	}
	for _, call := range calls {
		if !strings.Contains(call, "npx --no ") {
			t.Errorf("%s\nwant npx --no: this call installs a missing program by itself", call)
		}
	}
}
