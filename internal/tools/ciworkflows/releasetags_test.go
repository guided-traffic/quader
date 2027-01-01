package ciworkflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestR_HA_047_AReleasesTagIsSetOnce: `image-tags.sh --free` prints the digest the release's tag of an image may be set to. A tag that does
// not exist or names the digest already gives the digest of this build; a tag that names another digest ends the job with the sentence that
// names the way on, or, when failed jobs run again before the charts are out, gives the digest that is out. A registry or a branch that
// does not answer fails. The words of a tag that does not exist are those of `docker buildx imagetools inspect` v0.39.1. Unit, about 0.5 s
// of shell with stubs of docker and git, no network.
func TestR_HA_047_AReleasesTagIsSetOnce(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	one, two := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	bin := t.TempDir()
	for name, stub := range map[string]string{
		"docker": "#!/bin/sh\n[ \"$1 $2 $3\" = \"buildx imagetools inspect\" ] || exit 9\ncase \"$4\" in\n" +
			"  example/app:v1.20.3) echo '{\"digest\":\"" + one + "\"}' ;;\n" +
			"  example/empty:*) echo '{}' ;;\n" +
			"  example/broken:*) echo \"ERROR: unexpected status from HEAD request to https://registry.example/v2/app/manifests/v1.20.3: 500 Internal Server Error\" >&2; exit 1 ;;\n" +
			"  *) echo \"ERROR: docker.io/$4: not found\" >&2; exit 1 ;;\nesac\n",
		// The branch of the charts: fetched unless STUB_FETCH fails, with the packages of v1.20.3 when STUB_CHARTS is set.
		"git": "#!/bin/sh\ncase \"$1\" in\n  fetch) exit \"${STUB_FETCH:-0}\" ;;\n" +
			"  cat-file) [ \"$3\" = FETCH_HEAD:quader-1.20.3.tgz ] && [ -n \"$STUB_CHARTS\" ] ;;\n  *) exit 9 ;;\nesac\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable stub of the test
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, attempt string
		env           []string
		args          []string
		stdout        string
		fails         string // what the failure says; "" = passes
	}{
		{"no such tag", "1", nil, []string{"v1.20.4", "example/app=" + two}, two, ""},
		{"the same digest", "1", nil, []string{"v1.20.3", "example/app=" + one}, one, ""},
		{
			"another digest", "1", nil,
			[]string{"v1.20.3", "example/app=" + two},
			"",
			"example/app:v1.20.3 is released already as " + one + "; run the failed jobs alone: gh run rerun 4711 --failed",
		},
		{
			"another digest in a run started again after its charts are out", "2",
			[]string{"STUB_CHARTS=1"},
			[]string{"v1.20.3", "example/app=" + two},
			"",
			"example/app:v1.20.3 is released already as " + one,
		},
		{"another digest in a run started again before its charts are out", "2", nil, []string{"v1.20.3", "example/app=" + two}, one, ""},
		{"the charts' branch does not answer", "2", []string{"STUB_FETCH=1"}, []string{"v1.20.3", "example/app=" + two}, "", "gh-pages"},
		{"the registry does not answer", "1", nil, []string{"v1.20.3", "example/broken=" + two}, "", "500 Internal Server Error"},
		{"an answer without a digest", "1", nil, []string{"v1.20.3", "example/empty=" + two}, "", "example/empty:v1.20.3"},
		{"no digest", "1", nil, []string{"v1.20.3", "example/app="}, "", "no image digest for example/app"},
		{"two images", "1", nil, []string{"v1.20.3", "example/app=" + one, "example/docs=" + two}, one + "\n" + two, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command("bash", append([]string{".github/scripts/image-tags.sh", "--free"}, c.args...)...)
			cmd.Dir = repoRoot
			cmd.Env = append([]string{
				"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "TMPDIR=" + t.TempDir(),
				"GITHUB_RUN_ID=4711", "GITHUB_RUN_ATTEMPT=" + c.attempt,
			}, c.env...)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if (err == nil) != (c.fails == "") || !strings.Contains(stderr.String(), c.fails) {
				t.Errorf("%v\n%s%s", err, stdout.String(), stderr.String())
			}
			if got := strings.TrimSpace(stdout.String()); got != c.stdout {
				t.Errorf("the digest to set is %q, want %q", got, c.stdout)
			}
		})
	}
}

// TestR_HA_047_AMovingTagStaysOnTheNewestReleaseOfItsRange: `image-tags.sh --moving` passes on, of the tags it reads, those the release may
// set: its own two always, `v<major>.<minor>`, `v<major>` and `latest` only where the repository has no newer release tag in the tag's range.
// A repository that does not answer ends the job. Unit, about 0.2 s of shell with a stub of git, no network.
func TestR_HA_047_AMovingTagStaysOnTheNewestReleaseOfItsRange(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	// The release tags as `git ls-remote --tags --refs` prints them, v1.9.0 after v1.10.0 by its letters.
	stub := "#!/bin/sh\n[ \"$1 $2 $3 $4\" = \"ls-remote --tags --refs origin\" ] || exit 9\nfor v in $STUB_TAGS; do echo \"" + strings.Repeat("a", 40) +
		"\trefs/tags/$v\"; done\nexit \"${STUB_LIST:-0}\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable stub of the test
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, tag, released string
		want                string // the tags that are set, without the image's name
	}{
		{"the newest release", "v1.10.0", "v0.9.9 v1.10.0 v1.9.0 v1.9.12", "v1.10.0 v1.10 v1 sha-abcdef0 latest"},
		{"a newer patch", "v1.9.0", "v1.9.0 v1.9.12", "v1.9.0 sha-abcdef0"},
		{"a newer minor", "v1.9.12", "v1.10.0 v1.9.0 v1.9.12", "v1.9.12 v1.9 sha-abcdef0"},
		{"a newer major", "v1.10.0", "v1.10.0 v1.9.0 v2.0.0", "v1.10.0 v1.10 v1 sha-abcdef0"},
		{"a tag that is no release", "v1.10.0", "v1.10.0 v1.11.0-rc.1 v2 vnext", "v1.10.0 v1.10 v1 sha-abcdef0 latest"},
		{"a number with leading digits alike", "v1.1.9", "v1.1.9 v1.1.10", "v1.1.9 sha-abcdef0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			minor := c.tag[:strings.LastIndex(c.tag, ".")]
			major := minor[:strings.Index(minor, ".")]
			lines := "example/app:" + strings.Join([]string{c.tag, minor, major, "sha-abcdef0", "latest"}, "\nexample/app:")
			got, stderr, err := movingTags(t, bin, c.tag, lines, "STUB_TAGS="+c.released)
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr)
			}
			if set := strings.Join(strings.Fields(strings.ReplaceAll(got, "example/app:", "")), " "); set != c.want {
				t.Errorf("the tags to set are %q, want %q", set, c.want)
			}
		})
	}
	if got, stderr, err := movingTags(t, bin, "v1.9.0", "example/app:latest", "STUB_LIST=128"); err == nil || got != "" || !strings.Contains(stderr, "release tags") {
		t.Errorf("without the release tags: %v, %q\n%s", err, got, stderr)
	}
}

// movingTags runs `image-tags.sh --moving` for the release with the tags on its standard input.
func movingTags(t *testing.T, bin, tag, lines string, env ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command("bash", ".github/scripts/image-tags.sh", "--moving", tag)
	cmd.Dir = repoRoot
	cmd.Env = append([]string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "TMPDIR=" + t.TempDir()}, env...)
	cmd.Stdin = strings.NewReader(lines + "\n")
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	err = cmd.Run()
	return out.String(), errs.String(), err
}

// TestR_HA_047_EveryTagOfTheReleaseIsAskedForFirst: each `docker buildx imagetools create` of build.yml sets the digest that
// `image-tags.sh --free` gave for the image in the lines before it, and the job hands that digest on, not the one of its build: the chart of
// a run started again names the image that is out. The tags it sets are those `image-tags.sh --moving` passed on.
func TestR_HA_047_EveryTagOfTheReleaseIsAskedForFirst(t *testing.T) {
	t.Parallel()
	free := regexp.MustCompile(`(?s)digest="\$\(\.github/scripts/image-tags\.sh --free "\$GITHUB_REF_NAME" "[^"]+=\$\{(?:DIGEST|digest)\}"\)"\n.*echo "[^"]*digest=\$\{digest\}" >> "\$GITHUB_OUTPUT"\n.*docker buildx imagetools create "\$\{args\[@\]\}" "[^"]+@\$\{digest\}"\n`)
	moving := regexp.MustCompile(`(?s)tags="\$\(\.github/scripts/image-tags\.sh --moving "\$GITHUB_REF_NAME" <<< "\$(?:TAGS|tags)"\)"\n.*done <<< "\$tags"\n`)
	creates := 0
	for id, j := range loadWorkflows(t)["build.yml"].Jobs {
		tagging := map[string]bool{}
		for _, s := range j.Steps {
			n := strings.Count(s.Run, "imagetools create")
			if n == 0 {
				continue
			}
			creates += n
			tagging[s.ID] = true
			if n != 1 || !free.MatchString(s.Run) {
				t.Errorf("job %s step %q sets a tag without the digest of image-tags.sh --free:\n%s", id, s.Name, s.Run)
			}
			if !moving.MatchString(s.Run) {
				t.Errorf("job %s step %q sets a moving tag without image-tags.sh --moving:\n%s", id, s.Name, s.Run)
			}
		}
		for name, out := range j.Outputs {
			m := regexp.MustCompile(`^\$\{\{ steps\.([a-z_]+)\.outputs\.[a-z_]*digest \}\}$`).FindStringSubmatch(out)
			if strings.HasSuffix(name, "digest") && (m == nil || !tagging[m[1]]) {
				t.Errorf("job %s hands on %s as %s, which is not what its step tagged", id, name, out)
			}
		}
	}
	if creates != 4 {
		t.Errorf("build.yml has %d imagetools create, want the 4 this test knows", creates)
	}
}

// TestR_HA_047_ARunOfAnEarlierReleaseLeavesTheMarkLatest: every step that attaches files to a release leaves the mark "Latest" to GitHub's
// own rule (the newest version), so a run started again for an earlier release does not take it. Unit, milliseconds.
func TestR_HA_047_ARunOfAnEarlierReleaseLeavesTheMarkLatest(t *testing.T) {
	t.Parallel()
	steps := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.HasPrefix(s.Uses, "softprops/action-gh-release@") {
					continue
				}
				steps++
				if s.With["make_latest"] != "legacy" {
					t.Errorf("%s, job %s, step %q: make_latest %q, want legacy", file, name, s.Name, s.With["make_latest"])
				}
			}
		}
	}
	if steps == 0 {
		t.Error("no workflow attaches files to a release: the check reads them wrong")
	}
}
