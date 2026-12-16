package ciworkflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The Containerfile's stage docs-search-source copies the docs search's packages by name instead of the whole build context, so a
// change outside them keeps the cached index build (R-AGENT-016): COPY . . rebuilt the index, about five minutes of the build
// platform's CPUs, on every change of the tree. A package that joins the closure of the three programs the stages build and is not
// copied would fail the build of the nightly or of a release, so this check finds it at the push.

// docsSearchPrograms are the main packages the stages built on docs-search-source compile: the binary, the model's SPDX writer and
// the nightly's evaluator.
var docsSearchPrograms = []string{"./cmd/quader-docs-search", "./tools/model-spdx", "./hack/docs-search-eval"}

// stageCopies are the build-context sources the COPY lines of one stage of the Containerfile name, from its FROM to the next.
func stageCopies(t *testing.T, containerfile, stage string) []string {
	t.Helper()
	var lines []string
	in := false
	for _, l := range strings.Split(containerfile, "\n") {
		if strings.HasPrefix(l, "FROM ") {
			if in {
				break
			}
			in = strings.HasSuffix(strings.TrimSpace(l), " AS "+stage)
		}
		if in {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		t.Fatalf("the Containerfile has no stage %s", stage)
	}
	return copySources(strings.Join(lines, "\n"))
}

// moduleDeps are the directories, relative to the module, of the module's own packages the programs import for linux/arch with the
// build's GOEXPERIMENT and tag.
func moduleDeps(t *testing.T, arch string, programs []string) []string {
	t.Helper()
	args := append([]string{"list", "-tags", "NODOWNLOAD", "-deps", "-f", "{{if .Module}}{{if .Module.Main}}{{.Dir}}{{end}}{{end}}"}, programs...)
	cmd := exec.Command("go", args...)
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "GOEXPERIMENT=simd", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list for linux/%s: %v", arch, err)
	}
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, d := range strings.Fields(string(out)) {
		rel, err := filepath.Rel(root, d)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, filepath.ToSlash(rel))
	}
	return dirs
}

// notCopied lists the dirs that lie under none of the copied sources.
func notCopied(dirs, copied []string) []string {
	var out []string
	for _, d := range dirs {
		if !slices.ContainsFunc(copied, func(c string) bool { return d == c || strings.HasPrefix(d, c+"/") }) {
			out = append(out, d)
		}
	}
	return out
}

func TestR_AGENT_016_TheIndexSourceCopiesEveryPackageItBuilds(t *testing.T) {
	copied := stageCopies(t, readRepoFile(t, "Containerfile"), "docs-search-source")
	if slices.Contains(copied, ".") || !slices.Contains(copied, "docs/manual") {
		t.Fatalf("docs-search-source copies %v, want the packages by name and the manual among them", copied)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		deps := moduleDeps(t, arch, docsSearchPrograms)
		if missing := notCopied(deps, copied); len(missing) > 0 {
			t.Errorf("the docs search's programs build for linux/%s from packages docs-search-source does not copy:\n  %s",
				arch, strings.Join(missing, "\n  "))
		}
		// The check names a package the stage leaves out.
		if missing := notCopied(deps, slices.DeleteFunc(slices.Clone(copied), func(c string) bool { return c == "internal/panics" })); !slices.Equal(missing, []string{"internal/panics"}) {
			t.Errorf("without internal/panics copied the check found %v", missing)
		}
	}
}
