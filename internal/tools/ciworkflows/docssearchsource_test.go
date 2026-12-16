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

// stageLines are the lines of one stage of the Containerfile, from its FROM to the next.
func stageLines(t *testing.T, containerfile, stage string) []string {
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
	return lines
}

// stageCopies are the build-context sources the COPY lines of one stage of the Containerfile name, from its FROM to the next.
func stageCopies(t *testing.T, containerfile, stage string) []string {
	t.Helper()
	return copySources(strings.Join(stageLines(t, containerfile, stage), "\n"))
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

// The indexer the stage docs-search-index runs is built before the stage declares COMMIT or DATE and without either in its ldflags:
// a declared build argument enters the cache key of every later RUN, so either would make each commit build another binary and embed
// the whole manual again, though nothing of them reaches the index (R-AGENT-016).
func TestR_AGENT_016_TheIndexerCarriesNoCommitAndNoDate(t *testing.T) {
	lines := stageLines(t, readRepoFile(t, "Containerfile"), "docs-search-indexer")
	build := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "RUN ") && strings.Contains(l, "go build") })
	if build < 0 {
		t.Fatal("the stage docs-search-indexer builds no binary")
	}
	end := build
	for end < len(lines)-1 && strings.HasSuffix(strings.TrimSpace(lines[end]), "\\") {
		end++
	}
	for _, l := range lines[:end+1] {
		if strings.HasPrefix(l, "ARG COMMIT") || strings.HasPrefix(l, "ARG DATE") || strings.Contains(l, "buildinfo.commit") ||
			strings.Contains(l, "buildinfo.date") {
			t.Errorf("the indexer's build sees the commit or the date: %q", l)
		}
	}
	if !strings.Contains(strings.Join(lines[build:end+1], "\n"), "-o /out/quader-docs-search ./cmd/quader-docs-search") {
		t.Errorf("the first go build of docs-search-indexer is not quader-docs-search: %q", lines[build:end+1])
	}
}
