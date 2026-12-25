package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// watchStubs stand in for gh and sleep: `gh run view <id>` answers STUB/<id>.<n> at its n-th call and the last file from then on, an
// empty file is a GitHub that does not answer; the lists answer STUB/tag and STUB/release-run; every call is a line of STUB/calls.
var watchStubs = map[string]string{
	"gh": `#!/usr/bin/env bash
echo "$*" >> "$STUB/calls"
case "$1 $2" in
"run view")
  n=$(( $(cat "$STUB/$3.n" 2>/dev/null || echo 0) + 1 ))
  [ -e "$STUB/$3.$n" ] || n=$((n - 1))
  echo "$n" > "$STUB/$3.n"
  [ -s "$STUB/$3.$n" ] || { echo "HTTP 503: No server is currently available" >&2; exit 1; }
  cat "$STUB/$3.$n" ;;
"run list")
  case "$*" in *release.yml*) echo 11 ;; *) cat "$STUB/release-run" 2>/dev/null ;; esac ;;
"api graphql") cat "$STUB/tag" 2>/dev/null ;;
*) exit 9 ;;
esac
exit 0
`,
	"sleep": "#!/usr/bin/env bash\nexit 0\n",
}

// aRun is a run's document as gh writes it: its status and its jobs, each "<name>=<conclusion>", an empty conclusion one that runs.
func aRun(status string, jobs ...string) string {
	out := make([]string, 0, len(jobs))
	for _, j := range jobs {
		name, conclusion, _ := strings.Cut(j, "=")
		state := "completed"
		if conclusion == "" {
			state = "in_progress"
		}
		out = append(out, `{"name":"`+name+`","status":"`+state+`","conclusion":"`+conclusion+`"}`)
	}
	return `{"status":"` + status + `","headSha":"abc123","jobs":[` + strings.Join(out, ",") + `]}`
}

// TestTheWatchFollowsTheReleaseAPushMade: hack/lander/watch.sh follows, beside the run Test and Release of a push, the run Release
// Docker & Helm of the version that push published (Q-ARCH-1536): it says that run's first failed job while other jobs run and counts
// it, waits for no second run where nothing was released, and takes a GitHub that does not answer for no answer. Unit, about 1 s of
// shell with stand-ins for gh and sleep, files of a few hundred bytes.
func TestTheWatchFollowsTheReleaseAPushMade(t *testing.T) {
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	const image, chart, semantic = "Build Docker Image", "Release Helm Chart to GitHub Pages", "Semantic Release"
	for _, c := range []struct {
		name  string
		files map[string]string
		exit  int
		says  []string // in this order
		never []string // neither said nor called
	}{
		{
			name: "a failed job of the release is said at once and counted",
			files: map[string]string{
				"tag": "v0.9.1", "release-run": "22",
				"11.1": aRun("in_progress", "Unit=success", semantic+"=", "e2e (npm)="),
				"11.2": aRun("in_progress", "Unit=success", semantic+"=success", "e2e (npm)="),
				"11.3": aRun("completed", "Unit=success", semantic+"=success", "e2e (npm)=success"),
				"22.1": aRun("in_progress", image+"=", "Release the Terraform provider="),
				"22.2": aRun("in_progress", image+"=failure", "Release the Terraform provider="),
				"22.3": aRun("completed", image+"=failure", "Release the Terraform provider=success", chart+"=skipped"),
			},
			exit: 1,
			says: []string{
				"Semantic Release: success, v0.9.1", "release run 22 of v0.9.1", "RED in the release of v0.9.1: Build Docker Image (failure)",
				"run 11 ended without a failed or cancelled job", "release run 22 of v0.9.1 ended; failed: Build Docker Image (failure)",
			},
		},
		{
			name: "a release without a failed job",
			files: map[string]string{
				"tag": "v0.9.1", "release-run": "22",
				"11.1": aRun("completed", semantic+"=success"),
				"22.1": aRun("in_progress", image+"="), "22.2": aRun("completed", image+"=success", chart+"=success"),
			},
			says: []string{"run 11 ended without", "release run 22 of v0.9.1 ended without a failed or cancelled job"},
		},
		{
			name:  "a push that released nothing waits for no release",
			files: map[string]string{"11.1": aRun("in_progress", semantic+"=success", "e2e (npm)="), "11.2": aRun("completed", semantic+"=success", "e2e (npm)=success")},
			says:  []string{"Semantic Release: success, no new version", "run 11 ended without a failed or cancelled job"},
			never: []string{"release run", "build.yml"},
		},
		{
			name:  "a failed gating job skips the release",
			files: map[string]string{"11.1": aRun("completed", "Unit=failure", semantic+"=skipped")},
			exit:  1,
			says:  []string{"RED: Unit (failure)", "Semantic Release: skipped, no new version", "run 11 ended; failed: Unit (failure)"},
			never: []string{"build.yml"},
		},
		{
			name: "a GitHub that does not answer is asked again",
			files: map[string]string{
				"tag": "v0.9.1", "release-run": "22",
				"11.1": "", "11.2": aRun("completed", semantic+"=success"),
				"22.1": "", "22.2": aRun("completed", image+"=failure"),
			},
			exit: 1,
			says: []string{"release run 22 of v0.9.1", "RED in the release of v0.9.1", "failed: Build Docker Image (failure)"},
		},
		{
			name:  "a release that starts no run is a failure",
			files: map[string]string{"tag": "v0.9.1", "11.1": aRun("completed", semantic+"=success")},
			exit:  1,
			says:  []string{"RED: v0.9.1 started no run of Release Docker & Helm within 20 minutes"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			stub, bin := t.TempDir(), t.TempDir()
			for name, text := range c.files {
				write(t, filepath.Join(stub, name), text)
			}
			for name, body := range watchStubs {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("bash", filepath.Join(repoRoot, "hack", "lander", "watch.sh"), "abc123")
			cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STUB=" + stub, "HOME=" + stub}
			raw, err := cmd.CombinedOutput()
			var ended *exec.ExitError
			if err != nil && !errors.As(err, &ended) {
				t.Fatal(err)
			}
			out := string(raw)
			if got := cmd.ProcessState.ExitCode(); got != c.exit {
				t.Errorf("exit %d, want %d", got, c.exit)
			}
			rest := out
			for _, want := range c.says {
				_, after, found := strings.Cut(rest, want)
				if !found {
					t.Fatalf("does not say %q in its place:\n%s", want, out)
				}
				rest = after
			}
			calls, err := os.ReadFile(filepath.Join(stub, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range c.never {
				if strings.Contains(out+string(calls), bad) {
					t.Errorf("%q was said or called:\n%s\n%s", bad, out, calls)
				}
			}
		})
	}
}

// TestAReleasesTagsAndLabelsComeFromTheCheckoutAlone: .github/scripts/image-meta.sh writes the tags and the labels of a release's image
// from the tag, the commit and the checkout, with no call of GitHub's API (Q-ARCH-1537), and build.yml takes them from it for every
// image. Unit, about 0.1 s of shell and git, a few hundred bytes.
func TestAReleasesTagsAndLabelsComeFromTheCheckoutAlone(t *testing.T) {
	head, err := exec.Command("git", "-C", repoRoot, "log", "-1", "--format=%H").Output()
	if err != nil {
		t.Skipf("no git checkout: %v", err)
	}
	sha := strings.TrimSpace(string(head))
	run := func(ref string) (string, error) {
		out := filepath.Join(t.TempDir(), "output")
		cmd := exec.Command("bash", ".github/scripts/image-meta.sh", "example/app", "app", "An app, with a comma")
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "GITHUB_REF_NAME="+ref, "GITHUB_SHA="+sha, "GITHUB_OUTPUT="+out)
		if err := cmd.Run(); err != nil {
			return "", err
		}
		raw, err := os.ReadFile(out)
		return string(raw), err
	}
	got, err := run("v1.20.3")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"tags<<TAGS\nexample/app:v1.20.3\nexample/app:v1.20\nexample/app:v1\nexample/app:sha-" + sha[:7] + "\nexample/app:latest\nTAGS\n",
		"labels<<LABELS\n", "\norg.opencontainers.image.description=An app, with a comma\n", "\norg.opencontainers.image.title=app\n",
		"\norg.opencontainers.image.revision=" + sha + "\n", "\norg.opencontainers.image.version=v1.20.3\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the outputs lack %q:\n%s", want, got)
		}
	}
	for _, ref := range []string{"main", "v1.2", "v1.2.3-rc.1"} {
		if _, err := run(ref); err == nil {
			t.Errorf("%s was taken for a release's tag", ref)
		}
	}
	wf, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "build.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if builds, metas := strings.Count(string(wf), "uses: docker/build-push-action@"), strings.Count(string(wf), "run: .github/scripts/image-meta.sh "); builds != metas {
		t.Errorf("build.yml builds %d images and names the tags of %d with image-meta.sh", builds, metas)
	}
}

// TestR_HA_047_AReleasesTagResolvesToTheDigestBesideIt: .github/scripts/image-tags.sh passes when the registry resolves the release's tag of
// every image to the digest the release pushed, and fails on a tag that names another image, on a tag that does not exist, on a missing
// digest and on a tag without the v. The registry is a stub of `docker buildx imagetools`. Unit, about 0.2 s of shell, no network.
func TestR_HA_047_AReleasesTagResolvesToTheDigestBesideIt(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	one, two := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	bin := t.TempDir()
	stub := "#!/bin/sh\n[ \"$1 $2 $3\" = \"buildx imagetools inspect\" ] || exit 9\ncase \"$4\" in\n" +
		"  example/app:v1.20.3) echo '{\"digest\":\"" + one + "\"}' ;;\n" +
		"  example/docs:v1.20.3) echo '{\"digest\":\"" + two + "\"}' ;;\n  *) echo not found >&2; exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable stub of the test
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		args []string
		want string // "" = passes
	}{
		{"both tags resolve", []string{"v1.20.3", "example/app=" + one, "example/docs=" + two}, ""},
		{"a tag names another image", []string{"v1.20.3", "example/app=" + one, "example/docs=" + one}, "example/docs:v1.20.3 resolves to " + two},
		{"a tag does not exist", []string{"v1.20.4", "example/app=" + one}, "example/app:v1.20.4 resolves to nothing"},
		{"no digest", []string{"v1.20.3", "example/app="}, "no image digest for example/app"},
		{"a tag without the v", []string{"1.20.3", "example/app=" + one}, "not vX.Y.Z"},
	} {
		cmd := exec.Command("bash", append([]string{".github/scripts/image-tags.sh"}, c.args...)...)
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if (err == nil) != (c.want == "") || !strings.Contains(string(out), c.want) {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}
