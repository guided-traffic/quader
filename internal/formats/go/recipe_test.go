package gomod

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	modzipx "golang.org/x/mod/zip"

	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_GO_006_TheRecipeOfAModuleInAFolderAddsTheRepositorysLicense: the go command zips a module in a folder of its repository with
// the repository's root LICENSE when the folder has none (x/mod zip.CreateFromVCS, the go command's modfetch). `git archive <tag>:<dir>`
// alone lacks it, so its h1: differs from the one go.sum pins; the recipe of R-GO-006 adds it with --add-file and gets the go command's
// h1:. A repository of four files in a temporary directory, no network; skipped without git. Tens of milliseconds.
func TestR_GO_006_TheRecipeOfAModuleInAFolderAddsTheRepositorysLicense(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	const mod, v, tag = "git.example.com/acme/repo/lib", "v1.4.0", "lib/v1.4.0"
	dir := t.TempDir()
	// zip.CreateFromVCS runs git with this environment. It holds none of git's own variables: under a git hook GIT_DIR names the repository
	// the tests are run from, and git would write there. And the tests' git reads no configuration of the machine (signing, hooks, templates).
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, "") // sets it back after the test
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("HOME", dir)
	files := map[string]string{
		"LICENSE":    "Copyright 2026 Acme\n\nPermission is granted.\n",
		"README.md":  "# repo\n",
		"lib/go.mod": "module " + mod + "\n\ngo 1.24\n",
		"lib/lib.go": "package lib\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) []byte {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Acme", "-c", "user.email=dev@acme.example", "-c", "core.autocrlf=input", "-c", "core.eol=lf"}, args...)...)
		cmd.Dir = dir
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, stderr.String())
		}
		return out.Bytes()
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "lib")
	git("tag", tag)

	read := func(data []byte) *modzip.Module {
		t.Helper()
		m, err := modzip.Read(context.Background(), bytes.NewReader(data), int64(len(data)), mod, v, untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	var want bytes.Buffer
	if err := modzipx.CreateFromVCS(&want, module.Version{Path: mod, Version: v}, dir, tag, "lib"); err != nil {
		t.Fatal(err)
	}
	goCommand := read(want.Bytes())
	names := func(m *modzip.Module) []string {
		var out []string
		for _, f := range m.Files {
			out = append(out, f.Name)
		}
		return out
	}
	if !slices.Contains(names(goCommand), "LICENSE") {
		t.Fatalf("the go command's zip holds %q, no LICENSE", names(goCommand))
	}

	prefix := "--prefix=" + mod + "@" + v + "/"
	alone := read(git("archive", "--format=zip", prefix, tag+":lib"))
	if slices.Contains(names(alone), "LICENSE") || alone.ZipHash == goCommand.ZipHash {
		t.Errorf("git archive of the folder alone holds %q with %s; the go command's h1: is %s", names(alone), alone.ZipHash, goCommand.ZipHash)
	}

	// The recipe: the root LICENSE of the tag, added below the prefix.
	license := filepath.Join(t.TempDir(), "LICENSE")
	if err := os.WriteFile(license, git("cat-file", "blob", tag+":LICENSE"), 0o644); err != nil {
		t.Fatal(err)
	}
	recipe := read(git("archive", "--format=zip", prefix, "--add-file="+license, tag+":lib"))
	if recipe.ZipHash != goCommand.ZipHash || recipe.ModHash != goCommand.ModHash {
		t.Errorf("the recipe's zip holds %q with %s %s; the go command's %q with %s %s",
			names(recipe), recipe.ZipHash, recipe.ModHash, names(goCommand), goCommand.ZipHash, goCommand.ModHash)
	}
}
