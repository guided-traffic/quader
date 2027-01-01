package ciworkflows

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The decision which e2e legs of Test and Release a change runs (.github/scripts/e2e-legs.sh; owner, 2026-11-20, Q-ARCH-540 to
// Q-ARCH-543; docs/developer/releasing.md#which-e2e-legs-a-change-runs). The script runs here against a git repository of its own
// in a temporary directory: a base commit with the real release.yml and tools/versions.env, and one commit per case. No network.

// e2eFormats are the formats with a leg of their own; e2eLegs are the legs the script decides, in the order of its outputs.
var (
	e2eFormats = []string{"npm", "nuget", "oci", "deb", "ansible", "terraform", "huggingface", "ollama", "pypi", "helm", "go", "maven", "rpm", "apk", "conda", "cargo", "composer", "rubygems", "pub", "conan", "cran", "vsx", "hex"}
	e2eLegs    = append(slices.Clone(e2eFormats), "bastion", "vuln")
)

// gitEnv keeps the developer's git configuration (signing, hooks, templates) out of the test repository.
func gitEnv(home string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + filepath.Join(home, "gitconfig"),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_TEMPLATE_DIR=",
	}
}

// gitCommand runs git in dir without git's own variables of the caller: under a git hook or `git rebase --exec` GIT_DIR names the
// repository the tests are run from, and git would work there and not in dir.
func gitCommand(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = withoutGitVariables()
	return cmd
}

// withoutGitVariables is this process's environment without the variables git reads.
func withoutGitVariables() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
}

type legsRepo struct {
	dir, home, base string
	files           map[string]string // the base commit's files, path to content
}

func (r legsRepo) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = gitEnv(r.home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// newLegsRepo is a repository whose base commit holds the real release.yml, the leg template e2e-leg.yml and tools/versions.env and
// a few files of the tree. It has no working tree: e2e-legs.sh reads commits only, and the commits are written by git fast-import,
// the base and the cases of a test each in one process, where a checkout, an add and a commit per case cost a case about 100 ms.
func newLegsRepo(t *testing.T) legsRepo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	r := legsRepo{dir: t.TempDir(), home: t.TempDir(), files: map[string]string{
		".github/workflows/release.yml":     readRepoFile(t, ".github/workflows/release.yml"),
		".github/workflows/e2e-leg.yml":     readRepoFile(t, ".github/workflows/e2e-leg.yml"),
		"tools/versions.env":                readRepoFile(t, "tools/versions.env"),
		"internal/formats/oci/a.go":         "package oci\n",
		"internal/formats/deb/b.go":         "package deb\n",
		"README.md":                         "# test\n",
		"go.mod":                            "module example\n\ngo 1.27\n\nrequire example.org/x v1.0.0\n",
		"go.sum":                            "example.org/x v1.0.0 h1:x\n",
		".github/workflows/performance.yml": "on: schedule\n",
	}}
	r.git(t, "init", "-q", "-b", "main")
	r.base = r.fastImport(t, "refs/heads/main", "", []map[string]string{r.files})[0]
	return r
}

// change commits, on top of the base, the files of edit (path to content; an empty content removes the file) and returns the commit.
func (r legsRepo) change(t *testing.T, edit map[string]string) string {
	t.Helper()
	return r.changes(t, edit)[0]
}

// changes commits each edit on top of the base, as change does, and returns the commits in the order of the edits. An edit that
// changes nothing, or removes a file the base does not hold, fails the test, as the commit of an unchanged tree would.
func (r legsRepo) changes(t *testing.T, edits ...map[string]string) []string {
	t.Helper()
	for i, edit := range edits {
		same := true
		for p, text := range edit {
			old, held := r.files[p]
			if text == "" && !held {
				t.Fatalf("edit %d removes %s, which the base does not hold", i, p)
			}
			same = same && held && text == old
		}
		if same {
			t.Fatalf("edit %d changes no file of the base", i)
		}
	}
	return r.fastImport(t, "refs/cases/", r.base, edits)
}

// fastImport writes one commit per edit with git fast-import, each with the parent from (none when empty) under the ref (followed
// by the commit's number when it ends in a slash), and returns the commits.
func (r legsRepo) fastImport(t *testing.T, ref, from string, edits []map[string]string) []string {
	t.Helper()
	var in strings.Builder
	for i, edit := range edits {
		name := ref
		if strings.HasSuffix(ref, "/") {
			name = fmt.Sprintf("%s%d", ref, i)
		}
		fmt.Fprintf(&in, "commit %s\nmark :%d\ncommitter test <test@example.invalid> 0 +0000\ndata 7\ncommit\n", name, i+1)
		if from != "" {
			fmt.Fprintf(&in, "from %s\n", from)
		}
		for _, p := range slices.Sorted(maps.Keys(edit)) {
			if strings.ContainsAny(p, " \t\n\"\\") {
				t.Fatalf("fastImport takes no path with a space, a quote or a backslash: %q", p)
			}
			if edit[p] == "" {
				fmt.Fprintf(&in, "D %s\n", p)
				continue
			}
			fmt.Fprintf(&in, "M 100644 inline %s\ndata %d\n%s\n", p, len(edit[p]), edit[p])
		}
	}
	marks := filepath.Join(t.TempDir(), "marks")
	cmd := exec.Command("git", "fast-import", "--quiet", "--export-marks="+marks)
	cmd.Dir = r.dir
	cmd.Env = gitEnv(r.home)
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(marks)
	if err != nil {
		t.Fatal(err)
	}
	commits := make([]string, len(edits))
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var n int
		var sha string
		if _, err := fmt.Sscanf(l, ":%d %s", &n, &sha); err != nil || n < 1 || n > len(edits) {
			t.Fatalf("a line of fast-import's marks: %q (%v)", l, err)
		}
		commits[n-1] = sha
	}
	for i, c := range commits {
		if c == "" {
			t.Fatalf("fast-import wrote no commit for edit %d", i)
		}
	}
	return commits
}

type legsRun struct {
	status  int
	log     string
	outputs map[string]string
	lines   int // lines of GITHUB_OUTPUT
}

func (r legsRepo) run(t *testing.T, event, before, head string) legsRun {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not on PATH")
	}
	script, err := filepath.Abs(filepath.Join(repoRoot, ".github", "scripts", "e2e-legs.sh"))
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	output := filepath.Join(state, "output")
	cmd := exec.Command(bash, script)
	cmd.Dir = r.dir
	cmd.Env = append(gitEnv(r.home), "TMPDIR="+state, "EVENT="+event, "BEFORE="+before, "HEAD="+head,
		"GITHUB_OUTPUT="+output, "GITHUB_STEP_SUMMARY="+filepath.Join(state, "summary"))
	out, err := cmd.CombinedOutput()
	res := legsRun{log: string(out), outputs: map[string]string{}}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		res.status = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(output)
	for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			res.outputs[k] = v
			res.lines++
		}
	}
	return res
}

// running are the legs whose output is true; the script must write every leg exactly once, and the screens once.
func (res legsRun) running(t *testing.T) []string {
	t.Helper()
	if res.status != 0 {
		t.Fatalf("e2e-legs.sh exited %d:\n%s", res.status, res.log)
	}
	if res.lines != len(e2eLegs)+1 {
		t.Errorf("GITHUB_OUTPUT holds %d lines, want one per leg (%d) and the screens:\n%s", res.lines, len(e2eLegs), res.log)
	}
	if res.outputs["screens"] == "" {
		t.Errorf("no output screens:\n%s", res.log)
	}
	var on []string
	for _, leg := range e2eLegs {
		switch res.outputs[leg] {
		case "true":
			on = append(on, leg)
		case "false":
		default:
			t.Errorf("output %s=%q, want true or false", leg, res.outputs[leg])
		}
	}
	return on
}

// replaceAfter replaces the first old after the first line equal to anchor.
func replaceAfter(t *testing.T, text, anchor, old, repl string) string {
	t.Helper()
	at := strings.Index(text, "\n"+anchor+"\n")
	if at < 0 {
		t.Fatalf("no line %q", anchor)
	}
	rest := text[at:]
	i := strings.Index(rest, old)
	if i < 0 {
		t.Fatalf("no %q after %q", old, anchor)
	}
	return text[:at] + rest[:i] + repl + rest[i+len(old):]
}

// The cases of a push, each with the legs it runs.
func TestE2ELegsOfAPush(t *testing.T) {
	t.Parallel()
	r := newLegsRepo(t)
	workflow := readRepoFile(t, ".github/workflows/release.yml")
	pins := readRepoFile(t, "tools/versions.env")
	cases := []struct {
		name string
		edit map[string]string
		want []string
	}{
		{"documentation only (such a push starts no run at all)", map[string]string{"docs/developer/releasing.md": "x\n", "docs/spec/formats/oci.md": "x\n"}, nil},
		{"only the OCI format's package", map[string]string{"internal/formats/oci/handlers.go": "package oci\n"}, []string{"oci"}},
		{"only the npm format's package", map[string]string{"internal/formats/npm/handlers.go": "package npm\n"}, []string{"npm"}},
		{"only the Go format's package", map[string]string{"internal/formats/go/proxy.go": "package gomod\n"}, []string{"go"}},
		{"Go's file in a shared package, named by its package clause", map[string]string{"internal/backup/fixup/gomod.go": "package fixup\n"}, []string{"go"}},
		{"Go's test upstream and its e2e test", map[string]string{"test/gostub/stub.go": "package gostub\n", "test/e2e/go_test.go": "package e2e\n"}, []string{"go"}},
		{"a shared file named go", map[string]string{"internal/app/go.go": "package app\n"}, []string{"npm"}},
		{"a screen named after Go", map[string]string{"web/src/app/features/repositories/go-settings.ts": "export {};\n"}, nil},
		{"only the Maven format's package", map[string]string{"internal/formats/maven/deploy.go": "package maven\n"}, []string{"maven"}},
		{"Maven's file in a shared package, named after it", map[string]string{"internal/config/maven.go": "package config\n"}, []string{"maven"}},
		{"Maven's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/mavenstub/stub.go": "package mavenstub\n", "test/e2e/maven_test.go": "package e2e\n", "test/e2e/mavenclients/Dockerfile": "FROM scratch\n",
			"deploy/dev/mavenstub.yaml": "x: 1\n", "deploy/dev/maven-clients.yaml": "x: 1\n",
		}, []string{"maven"}},
		{"a screen named after Maven", map[string]string{"web/src/app/features/repositories/maven-settings.ts": "export {};\n"}, nil},
		{"only the RPM format's package", map[string]string{"internal/formats/rpm/upload.go": "package rpm\n"}, []string{"rpm"}},
		{"RPM's queries and migration in the shared packages, named after it", map[string]string{
			"internal/meta/postgres/queries/rpm_index.sql": "-- x\n", "internal/meta/postgres/migrations/00999_rpm_x.sql": "-- x\n",
		}, []string{"rpm"}},
		{"RPM's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/rpmstub/stub.go": "package rpmstub\n", "test/e2e/rpm_test.go": "package e2e\n", "test/e2e/rpmclients/Dockerfile": "FROM scratch\n",
			"deploy/dev/rpmstub.yaml": "x: 1\n", "deploy/dev/rpm-clients.yaml": "x: 1\n",
		}, []string{"rpm"}},
		{"the key custody RPM shares with Debian, shared code", map[string]string{"internal/repokeys/custody.go": "package repokeys\n"}, []string{"npm"}},
		{"apk's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/apkstub/cmd/apkstub/main.go": "package main\n", "test/e2e/apk_clients_test.go": "package e2e\n", "test/e2e/apkclients/Dockerfile": "FROM scratch\n",
			"deploy/dev/apkstub.yaml": "x: 1\n", "deploy/dev/apk-clients.yaml": "x: 1\n",
		}, []string{"apk"}},
		{"a shared file with apk inside a word", map[string]string{"internal/app/wire_condapkg.go": "package app\n"}, []string{"npm"}},
		{"conda's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/condastub/cmd/condastub/main.go": "package main\n", "test/e2e/conda_test.go": "package e2e\n", "test/e2e/condaclients/Dockerfile": "FROM scratch\n",
			"deploy/dev/condastub.yaml": "x: 1\n", "deploy/dev/conda-clients.yaml": "x: 1\n",
		}, []string{"conda"}},
		{"conda's settings and migration in the shared packages, named after it", map[string]string{
			"internal/config/conda.go": "package config\n", "internal/meta/postgres/migrations/00999_conda_x.sql": "-- x\n",
		}, []string{"conda"}},
		{"Cargo's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/cargostub/cmd/cargostub/main.go": "package main\n", "test/e2e/cargo_test.go": "package e2e\n", "test/e2e/cargoclients/Dockerfile": "FROM scratch\n",
			"deploy/dev/cargostub.yaml": "x: 1\n", "deploy/dev/cargo-clients.yaml": "x: 1\n",
		}, []string{"cargo"}},
		{"Cargo's files of the shared packages", map[string]string{
			"internal/app/wire_cargo_remote.go": "package app\n", "internal/backup/fixup/cargo.go": "package fixup\n",
			"internal/meta/postgres/queries/cargo.sql": "-- x\n",
		}, []string{"cargo"}},
		{"Composer's test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/composerstub/cmd/composerstub/main.go": "package main\n", "test/e2e/composer_test.go": "package e2e\n",
			"test/e2e/composerclients/Dockerfile": "FROM scratch\n", "deploy/dev/composerstub.yaml": "x: 1\n", "deploy/dev/composer-clients.yaml": "x: 1\n",
		}, []string{"composer"}},
		{"Composer's files of the shared packages", map[string]string{
			"internal/app/wire_composer_remote.go": "package app\n", "internal/backup/fixup/composer.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_composer_x.sql": "-- x\n",
		}, []string{"composer"}},
		{"RubyGems' test upstream, its e2e test, its clients and their manifests", map[string]string{
			"test/rubygemsstub/cmd/rubygemsstub/main.go": "package main\n", "test/e2e/rubygems_test.go": "package e2e\n",
			"test/e2e/rubygemsclients/Dockerfile": "FROM scratch\n", "deploy/dev/rubygemsstub.yaml": "x: 1\n", "deploy/dev/rubygems-clients.yaml": "x: 1\n",
		}, []string{"rubygems"}},
		{"RubyGems' files of the shared packages", map[string]string{
			"internal/app/wire_rubygems_index.go": "package app\n", "internal/backup/fixup/rubygems.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_rubygems_x.sql": "-- x\n", "internal/config/rubygems.go": "package config\n",
		}, []string{"rubygems"}},
		{"pub's test upstream, its e2e test, its client and their manifests", map[string]string{
			"test/pubstub/cmd/pubstub/main.go": "package main\n", "test/e2e/pub_test.go": "package e2e\n",
			"test/e2e/pubclients/Dockerfile": "FROM scratch\n", "deploy/dev/pubstub.yaml": "x: 1\n", "deploy/dev/pub-clients.yaml": "x: 1\n",
		}, []string{"pub"}},
		{"pub's files of the shared packages", map[string]string{
			"internal/app/wire_pub_remote.go": "package app\n", "internal/backup/fixup/pub.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_pub.sql": "-- x\n", "internal/meta/postgres/queries/pub_view.sql": "-- x\n",
		}, []string{"pub"}},
		{"Conan's test upstream, its e2e test, its client and their manifests", map[string]string{
			"test/conanstub/cmd/conanstub/main.go": "package main\n", "test/e2e/conan_test.go": "package e2e\n",
			"test/e2e/conanclients/constraints.txt": "x==1\n", "deploy/dev/conanstub.yaml": "x: 1\n", "deploy/dev/conan-clients.yaml": "x: 1\n",
		}, []string{"conan"}},
		{"Conan's files of the shared packages", map[string]string{
			"internal/app/wire_conan_remote.go": "package app\n", "internal/backup/fixup/conan.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_conan.sql": "-- x\n", "internal/meta/postgres/queries/conan_remote.sql": "-- x\n",
		}, []string{"conan"}},
		// The scheme of Conan's signing plugin carries no separator after the word: shared code, as the set signs nothing.
		{"the scheme of Conan's signing plugin", map[string]string{"internal/signatures/scheme/conanplugin/conanplugin.go": "package conanplugin\n"}, []string{"npm"}},
		{"CRAN's test upstream, its e2e test, its client and their manifests", map[string]string{
			"test/cranstub/cmd/cranstub/main.go": "package main\n", "test/e2e/cran_test.go": "package e2e\n",
			"test/e2e/cranclients/fetch.R": "x <- 1\n", "deploy/dev/cranstub.yaml": "x: 1\n", "deploy/dev/cran-clients.yaml": "x: 1\n",
		}, []string{"cran"}},
		{"CRAN's files of the shared packages", map[string]string{
			"internal/app/wire_cran_remote.go": "package app\n", "internal/backup/fixup/cran.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_cran.sql": "-- x\n", "internal/meta/postgres/queries/cran_view.sql": "-- x\n",
			"internal/signatures/scheme/openpgp/cran.go": "package openpgp\n",
		}, []string{"cran"}},
		// A push that changes no CRAN code starts no CRAN leg: the shared code CRAN's package calls, and a word that only holds cran.
		{"shared code CRAN's package calls, and a word that holds cran", map[string]string{
			"internal/formats/untrusted/x.go": "package untrusted\n", "internal/scrambled/x.go": "package scrambled\n",
		}, []string{"npm"}},
		{"the VS Code extension format's test upstream, its e2e test, its client and their manifests", map[string]string{
			"test/vsxstub/cmd/vsxstub/main.go": "package main\n", "test/e2e/vsx_test.go": "package e2e\n",
			"test/e2e/vsxclients/entrypoint.sh": "#!/bin/sh\n", "deploy/dev/vsxstub.yaml": "x: 1\n", "deploy/dev/vsx-clients.yaml": "x: 1\n",
		}, []string{"vsx"}},
		{"the VS Code extension format's files of the shared packages", map[string]string{
			"internal/app/wire_vsx_remote.go": "package app\n", "internal/backup/fixup/vsx.go": "package fixup\n",
			"internal/meta/postgres/migrations/00999_vsx.sql": "-- x\n", "internal/meta/postgres/queries/vsx.sql": "-- x\n",
		}, []string{"vsx"}},
		// A push that changes no code of the VS Code extension format starts no vsx leg: the scheme of Open VSX's signature, which the set
		// checks nothing of, the shared code the format's package calls, and a word that only holds vsx.
		{"Open VSX's signature scheme, shared code the format's package calls, and a word that holds vsx", map[string]string{
			"internal/signatures/scheme/openvsx/openvsx.go": "package openvsx\n", "internal/formats/untrusted/x.go": "package untrusted\n",
			"internal/vsxlike/x.go": "package vsxlike\n",
		}, []string{"npm"}},
		{"Hex's test upstream, its e2e test, its client and their manifests", map[string]string{
			"test/hexstub/cmd/hexstub/main.go": "package main\n", "test/e2e/hex_test.go": "package e2e\n",
			"test/e2e/hexclients/entrypoint.sh": "#!/bin/sh\n", "deploy/dev/hexstub.yaml": "x: 1\n", "deploy/dev/hex-clients.yaml": "x: 1\n",
		}, []string{"hex"}},
		{"Hex's files of the shared packages", map[string]string{
			"internal/backup/fixup/hex.go": "package fixup\n", "internal/repository/validate_hex.go": "package repository\n",
			"internal/meta/postgres/migrations/00999_hex.sql": "-- x\n", "internal/meta/postgres/queries/hex_remote.sql": "-- x\n",
		}, []string{"hex"}},
		// A push that changes no Hex code starts no hex leg: the shared code Hex's package calls, and words that only hold hex.
		{"shared code Hex's package calls, and words that hold hex", map[string]string{
			"internal/formats/untrusted/x.go": "package untrusted\n", "internal/hexdump/x.go": "package hexdump\n",
			"internal/encoding/tohex.go": "package encoding\n",
		}, []string{"npm"}},
		{"a public key of OpenPGP's tests, which ends in .pub", map[string]string{"internal/openpgp/openpgptest/testdata/rsa-4096.pub.asc": "x\n"}, []string{"npm"}},
		{"only the HTTP server, shared code", map[string]string{"internal/httpserver/server.go": "package httpserver\n"}, []string{"npm"}},
		{"a new directory under internal/ on no list", map[string]string{"internal/brandnew/thing.go": "package brandnew\n"}, []string{"npm"}},
		{"a path outside every list", map[string]string{"newtopdir/file.txt": "x\n"}, []string{"npm"}},
		{"only web/", map[string]string{"web/src/app/app.ts": "export {};\n", "web/src/app/shared/button.html": "<button></button>\n"}, nil},
		// A format's journeys start its leg; the screens they open, the harness they run on and the web workspace start none (Q-ARCH-1095).
		{"a screen named after a format", map[string]string{"web/src/app/features/packages/ansible-docs.ts": "export {};\n"}, nil},
		{"its unit test", map[string]string{"web/src/app/features/packages/ansible-docs.spec.ts": "export {};\n"}, nil},
		{"the web workspace's lockfile", map[string]string{"web/package-lock.json": "{}\n"}, nil},
		{"the journeys' harness", map[string]string{"web/e2e/support.ts": "x\n", "web/e2e/playwright.formats.config.ts": "x\n"}, nil},
		{"npm's browser journey", map[string]string{"web/e2e/formats/npm/packages.spec.ts": "x\n"}, []string{"npm"}},
		{"NuGet's and Debian's browser journeys", map[string]string{"web/e2e/formats/nuget/repository.spec.ts": "x\n", "web/e2e/formats/deb/repository.spec.ts": "x\n"}, []string{"nuget", "deb"}},
		{"a format's e2e test", map[string]string{"test/e2e/deb_local_test.go": "package e2e\n"}, []string{"deb"}},
		{"a format's unit test", map[string]string{"internal/formats/oci/a_test.go": "package oci\n"}, nil},
		{"an integration test of a format", map[string]string{"test/integration/ociremote/x_test.go": "package ociremote\n"}, nil},
		{"the client of Ollama's request sequences, which only the integration tier imports", map[string]string{"test/ollamaclient/client.go": "package ollamaclient\n"}, nil},
		{"the Ollama key's reader", map[string]string{"internal/auth/ollamakey/ollamakey.go": "package ollamakey\n"}, []string{"ollama"}},
		{"a format's file in a shared package", map[string]string{"internal/config/nuget.go": "package config\n"}, []string{"nuget"}},
		{"the forwarder of every client image", map[string]string{"test/e2e/clients/fwd/main.go": "package main\n"}, []string{"npm"}},
		{"npm's client image", map[string]string{"test/e2e/clients/Dockerfile": "FROM scratch\n"}, []string{"npm"}},
		{"Ansible's browser journey", map[string]string{"web/e2e/formats/ansible/docs.spec.ts": "x\n"}, []string{"ansible"}},
		{"two formats", map[string]string{"internal/formats/oci/b.go": "package oci\n", "internal/formatdata/deb/c.go": "package deb\n"}, []string{"oci", "deb"}},
		{"a file moved out of a format", map[string]string{"internal/formats/oci/a.go": "", "internal/shared/a.go": "package oci\n"}, []string{"npm", "oci"}},
		{"the Bastion's code", map[string]string{"internal/bastion/engine.go": "package bastion\n"}, []string{"npm", "bastion"}},
		{"the Bastion's chart", map[string]string{"deploy/helm/quader-bastion/values.yaml": "x: 1\n"}, []string{"bastion"}},
		{"the e2e harness", map[string]string{"deploy/dev/e2e.sh": "#!/bin/sh\n"}, []string{"npm", "vuln"}},
		{"the scanning's queries", map[string]string{"internal/meta/postgres/queries/vuln_api.sql": "-- x\n"}, []string{"npm", "vuln"}},
		// The malware scanner reads a blob of any format with the blob token, so it is shared code and the malware scanning's; the rest
		// of the token service is OCI's.
		{"the malware scanner's blob token", map[string]string{"internal/auth/registrytoken/blob.go": "package registrytoken\n"}, []string{"npm", "vuln"}},
		{"the registry's token service", map[string]string{"internal/auth/registrytoken/token.go": "package registrytoken\n"}, []string{"oci"}},
		{"release.yml: a line of the OCI job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  e2e-oci:", "bastion: true", "bastion: false"),
		}, []string{"oci"}},
		{"release.yml: the comment above the Debian job", map[string]string{
			".github/workflows/release.yml": strings.Replace(workflow, "  # The Debian (APT) acceptance suite", "  # The Debian (APT) suite", 1),
		}, []string{"deb"}},
		{"release.yml: a line of the unit job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  unit:", "timeout-minutes: 129", "timeout-minutes: 130"),
		}, nil},
		// Every format's leg calls the template: it is shared code, which runs the reference leg; every format's leg runs it in the
		// nightly.
		{"the leg template", map[string]string{
			".github/workflows/e2e-leg.yml": strings.Replace(readRepoFile(t, ".github/workflows/e2e-leg.yml"), "default: 90", "default: 91", 1),
		}, []string{"npm"}},
		{"release.yml: the header", map[string]string{
			".github/workflows/release.yml": strings.Replace(workflow, `GOMAXPROCS: "8"`, `GOMAXPROCS: "6"`, 1),
		}, []string{"npm"}},
		{"release.yml: a line of the Bastion job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  e2e-bastion:", "timeout-minutes: 90", "timeout-minutes: 91"),
		}, []string{"bastion"}},
		{"versions.env: the Docker image of the OCI clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_OCICLIENTS_DOCKER_IMAGE=.*$`).ReplaceAllString(pins, "E2E_OCICLIENTS_DOCKER_IMAGE=docker:0"),
		}, []string{"oci"}},
		{"versions.env: Gradle's version of the Maven clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^GRADLE_VERSION=.*$`).ReplaceAllString(pins, "GRADLE_VERSION=0.0.0"),
		}, []string{"maven"}},
		{"versions.env: the Fedora image of the RPM clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_RPMCLIENTS_FEDORA_IMAGE=.*$`).ReplaceAllString(pins, "E2E_RPMCLIENTS_FEDORA_IMAGE=fedora:0"),
		}, []string{"rpm"}},
		{"release.yml: a line of the RPM job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  e2e-rpm:", `port: "8128"`, `port: "8129"`),
		}, []string{"rpm"}},
		{"versions.env: OpenWrt's image of the apk clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_APKCLIENTS_OPENWRT_AMD64_IMAGE=.*$`).ReplaceAllString(pins, "E2E_APKCLIENTS_OPENWRT_AMD64_IMAGE=openwrt/rootfs:0"),
		}, []string{"apk"}},
		{"versions.env: pixi's version of the conda clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_CONDACLIENTS_PIXI_VERSION=.*$`).ReplaceAllString(pins, "E2E_CONDACLIENTS_PIXI_VERSION=v0.0.0"),
		}, []string{"conda"}},
		{"versions.env: the image of the Cargo client", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_CARGOCLIENTS_IMAGE=.*$`).ReplaceAllString(pins, "E2E_CARGOCLIENTS_IMAGE=rust:0"),
		}, []string{"cargo"}},
		{"versions.env: the image of the Composer client", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_COMPOSERCLIENTS_IMAGE=.*$`).ReplaceAllString(pins, "E2E_COMPOSERCLIENTS_IMAGE=composer:0"),
		}, []string{"composer"}},
		{"versions.env: the image of the RubyGems clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_RUBYGEMSCLIENTS_IMAGE=.*$`).ReplaceAllString(pins, "E2E_RUBYGEMSCLIENTS_IMAGE=ruby:0"),
		}, []string{"rubygems"}},
		{"versions.env: the image of the pub client", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_PUBCLIENTS_IMAGE=.*$`).ReplaceAllString(pins, "E2E_PUBCLIENTS_IMAGE=dart:0"),
		}, []string{"pub"}},
		{"versions.env: the release of the Conan client", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_CONANCLIENTS_CONAN_VERSION=.*$`).ReplaceAllString(pins, "E2E_CONANCLIENTS_CONAN_VERSION=0.0.0"),
		}, []string{"conan"}},
		// The PyPI set's Python image is the Conan client image's base too.
		{"versions.env: the Python image of the PyPI and the Conan clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_PYPICLIENTS_IMAGE=.*$`).ReplaceAllString(pins, "E2E_PYPICLIENTS_IMAGE=python:0"),
		}, []string{"pypi", "conan"}},
		{"versions.env: the release of pak of the CRAN clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_CRANCLIENTS_PAK_VERSION=.*$`).ReplaceAllString(pins, "E2E_CRANCLIENTS_PAK_VERSION=0.0.0"),
		}, []string{"cran"}},
		{"versions.env: the release of code-server of the VS Code extension client", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_VSXCLIENTS_CODESERVER_VERSION=.*$`).ReplaceAllString(pins, "E2E_VSXCLIENTS_CODESERVER_VERSION=0.0.0"),
		}, []string{"vsx"}},
		{"versions.env: the rebar3 escript of the Hex clients", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_HEXCLIENTS_REBAR3_SHA256=.*$`).ReplaceAllString(pins, "E2E_HEXCLIENTS_REBAR3_SHA256=0"),
		}, []string{"hex"}},
		{"release.yml: a line of the Maven job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  e2e-maven:", `port: "8127"`, `port: "8128"`),
		}, []string{"maven"}},
		{"versions.env: a pin every leg uses", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^KIND_VERSION=.*$`).ReplaceAllString(pins, "KIND_VERSION=v0.0.0"),
		}, []string{"npm"}},
		// The set vuln loads ClamAV's image into kind; no other leg runs it (G3-16). Trivy's image stays the leg's, which scans with
		// Grype since R-VULN-057, so that it does not start the reference leg as a shared pin.
		{"versions.env: Trivy's image", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^TRIVY_IMAGE=.*$`).ReplaceAllString(pins, "TRIVY_IMAGE=docker.io/aquasec/trivy:0"),
		}, []string{"vuln"}},
		{"versions.env: ClamAV's image", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^CLAMAV_IMAGE=.*$`).ReplaceAllString(pins, "CLAMAV_IMAGE=docker.io/clamav/clamav-debian:0"),
		}, []string{"vuln"}},
	}
	var edits []map[string]string
	for _, c := range cases {
		edits = append(edits, c.edit)
	}
	heads := r.changes(t, edits...)
	for i, c := range cases {
		res := r.run(t, "push", r.base, heads[i])
		got := res.running(t)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: legs %v, want %v\nlog:\n%s", c.name, got, c.want, res.log)
		}
	}
}

// A pull request is decided like a push, from what its head changed since the merge base with its base, so that a dependency
// bot's pull requests take the legs their change concerns and not every leg on the shared runners.
func TestE2ELegsOfAPullRequest(t *testing.T) {
	t.Parallel()
	r := newLegsRepo(t)
	workflow := readRepoFile(t, ".github/workflows/release.yml")
	pins := readRepoFile(t, "tools/versions.env")
	cases := []struct {
		name string
		edit map[string]string
		want []string
	}{
		{"only a format's paths", map[string]string{"internal/formats/deb/handlers.go": "package deb\n", "test/e2e/deb_local_test.go": "package e2e\n"}, []string{"deb"}},
		{"only shared code", map[string]string{"internal/mirror/pass.go": "package mirror\n"}, []string{"npm"}},
		{"only documentation", map[string]string{"docs/developer/releasing.md": "x\n"}, nil},
		{"a dependency bump of go.mod and go.sum", map[string]string{"go.mod": "module example\n\ngo 1.27\n\nrequire example.org/x v1.0.1\n", "go.sum": "example.org/x v1.0.1 h1:x\n"}, []string{"npm"}},
		{"a bump of one client pin", map[string]string{
			"tools/versions.env": regexp.MustCompile(`(?m)^E2E_OCICLIENTS_DOCKER_IMAGE=.*$`).ReplaceAllString(pins, "E2E_OCICLIENTS_DOCKER_IMAGE=docker:0"),
		}, []string{"oci"}},
		// The format legs' steps are the template's, shared code: the reference leg runs, and the legs whose own jobs use it.
		{"a bump of an action that every job uses", map[string]string{
			".github/workflows/release.yml": strings.ReplaceAll(workflow, "actions/checkout@v7", "actions/checkout@v8"),
			".github/workflows/e2e-leg.yml": strings.ReplaceAll(readRepoFile(t, ".github/workflows/e2e-leg.yml"), "actions/checkout@v7", "actions/checkout@v8"),
		}, []string{"npm", "bastion", "vuln"}},
		{"a bump of an action in the nightly alone", map[string]string{".github/workflows/performance.yml": "on: push\n"}, nil},
	}
	var edits []map[string]string
	for _, c := range cases {
		edits = append(edits, c.edit)
	}
	// The base branch moved on after the pull request was opened (moved), and the pull request's head: the last two commits.
	edits = append(edits, map[string]string{"internal/formats/nuget/later.go": "package nuget\n"}, map[string]string{"internal/formats/oci/b.go": "package oci\n"})
	heads := r.changes(t, edits...)
	for i, c := range cases {
		res := r.run(t, "pull_request", r.base, heads[i])
		got := res.running(t)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: legs %v, want %v\nlog:\n%s", c.name, got, c.want, res.log)
		}
	}
	// The base's own commits are not the pull request's.
	moved, head := heads[len(cases)], heads[len(cases)+1]
	res := r.run(t, "pull_request", moved, head)
	if got := res.running(t); !slices.Equal(got, []string{"oci"}) {
		t.Errorf("a pull request behind its base: legs %v, want [oci]\n%s", got, res.log)
	}
	if !strings.Contains(res.log, "merge base "+r.base[:12]) {
		t.Errorf("the log does not name the merge base %s:\n%s", r.base[:12], res.log)
	}
}

// A dispatch runs every leg. A change that cannot be judged (a push without a commit to compare with, a pull request whose base
// is not in the clone, a failing script) runs what shared code runs, npm, and the legs that are no format's, with a warning: at
// 25 formats every leg would be 25 legs, and every format's set runs in the nightly.
func TestE2ELegsWithoutAChangeToJudge(t *testing.T) {
	t.Parallel()
	r := newLegsRepo(t)
	head := r.change(t, map[string]string{"internal/formats/oci/b.go": "package oci\n"})
	undecided := []string{"npm", "bastion", "vuln"}
	for _, c := range []struct {
		name, event, before, head, says string
		want                            []string
		screens                         string
	}{
		{"a dispatch", "workflow_dispatch", "", head, "runs every e2e leg", e2eLegs, "all"},
		{"a pull request whose base is not in the clone", "pull_request", "1234567890123456789012345678901234567890", head, "no commit to compare with", undecided, "npm"},
		{"the first push of a branch", "push", "0000000000000000000000000000000000000000", head, "no commit to compare with", undecided, "npm"},
		{"a push without before", "push", "", head, "no commit to compare with", undecided, "npm"},
		{"a before that is not in the clone", "push", "1234567890123456789012345678901234567890", head, "no commit to compare with", undecided, "npm"},
		{"a head that is not in the clone", "push", r.base, "1234567890123456789012345678901234567890", "decision which e2e legs run failed", undecided, "npm"},
	} {
		res := r.run(t, c.event, c.before, c.head)
		if got := res.running(t); !slices.Equal(got, c.want) {
			t.Errorf("%s: legs %v, want %v\n%s", c.name, got, c.want, res.log)
		}
		if got := res.outputs["screens"]; got != c.screens {
			t.Errorf("%s: screens %q, want %q\n%s", c.name, got, c.screens, res.log)
		}
		if !strings.Contains(res.log, c.says) {
			t.Errorf("%s: the log does not say %q:\n%s", c.name, c.says, res.log)
		}
		if warns := strings.Contains(res.log, "::warning::"); warns != (c.event != "workflow_dispatch") {
			t.Errorf("%s: a warning in the log is %v, want %v:\n%s", c.name, warns, !warns, res.log)
		}
	}
}

// Which formats' screens the UI layout checks of a push render whole (Q-ARCH-1096): the formats whose leg the push starts, npm's for
// shared code and for web/ (a unit test and the browser journeys render none), the format a file under web/ is named after, and the
// packages of the formats without a leg; the rest of each format's screens renders as far as its budget names them. Each case is a
// push of its own against the test repository, like the legs' cases; about 1.4 CPU seconds in the unit job's mode.
func TestE2ELegsDecideWhichFormatsScreensRenderWhole(t *testing.T) {
	t.Parallel()
	r := newLegsRepo(t)
	workflow := readRepoFile(t, ".github/workflows/release.yml")
	cases := []struct {
		name string
		edit map[string]string
		want string
	}{
		{"only documentation", map[string]string{"docs/developer/web-ui.md": "x\n"}, "none"},
		{"a format's package", map[string]string{"internal/formats/deb/handlers.go": "package deb\n"}, "deb"},
		{"shared code", map[string]string{"internal/httpserver/server.go": "package httpserver\n"}, "npm"},
		{"a screen named after a format", map[string]string{"web/src/app/features/repositories/deb-signing-keys.ts": "export {};\n"}, "deb"},
		{"its unit test", map[string]string{"web/src/app/features/repositories/deb-signing-keys.spec.ts": "export {};\n"}, "none"},
		{"a screen of every format", map[string]string{"web/src/app/shell/top-bar.ts": "export {};\n"}, "npm"},
		{"the render set's screens", map[string]string{"web/e2e/renders/screens.ts": "export {};\n"}, "npm"},
		{"a render walk named after a format", map[string]string{"web/e2e/renders/clamav.ts": "export {};\n"}, "clamav"},
		{"a browser journey", map[string]string{"web/e2e/formats/npm/packages.spec.ts": "export {};\n"}, "none"},
		{"the package of a format without a leg", map[string]string{"internal/formats/generic/generic.go": "package generic\n"}, "generic"},
		{"Go's package", map[string]string{"internal/formats/go/proxy.go": "package gomod\n"}, "go"},
		{"Maven's package", map[string]string{"internal/formats/maven/deploy.go": "package maven\n"}, "maven"},
		{"RPM's package", map[string]string{"internal/formats/rpm/upload.go": "package rpm\n"}, "rpm"},
		{"apk's package", map[string]string{"internal/formats/apk/upload.go": "package apk\n"}, "apk"},
		{"conda's package", map[string]string{"internal/formats/conda/upload.go": "package conda\n"}, "conda"},
		{"Cargo's package", map[string]string{"internal/formats/cargo/publish.go": "package cargo\n"}, "cargo"},
		{"Composer's package", map[string]string{"internal/formats/composer/upload.go": "package composer\n"}, "composer"},
		{"RubyGems' package", map[string]string{"internal/formats/rubygems/push.go": "package rubygems\n"}, "rubygems"},
		{"pub's package", map[string]string{"internal/formats/pub/publish.go": "package pub\n"}, "pub"},
		{"Conan's package", map[string]string{"internal/formats/conan/upload.go": "package conan\n"}, "conan"},
		{"CRAN's package", map[string]string{"internal/formats/cran/upload.go": "package cran\n"}, "cran"},
		{"the VS Code extension format's package", map[string]string{"internal/formats/vsx/gallery.go": "package vsx\n"}, "vsx"},
		{"Hex's package", map[string]string{"internal/formats/hex/publish.go": "package hex\n"}, "hex"},
		{"two formats and a screen", map[string]string{
			"internal/formats/oci/x.go":                    "package oci\n",
			"web/src/app/views/packages/ansible-docs.html": "<p></p>\n",
		}, "ansible,oci"},
		{"release.yml: a line of the OCI job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  e2e-oci:", "bastion: true", "bastion: false"),
		}, "oci"},
		{"release.yml: a line of the UI layout job", map[string]string{
			".github/workflows/release.yml": replaceAfter(t, workflow, "  ui-layout:", "timeout-minutes: 45", "timeout-minutes: 46"),
		}, "none"},
	}
	var edits []map[string]string
	for _, c := range cases {
		edits = append(edits, c.edit)
	}
	heads := r.changes(t, edits...)
	for i, c := range cases {
		res := r.run(t, "push", r.base, heads[i])
		res.running(t)
		if got := res.outputs["screens"]; got != c.want {
			t.Errorf("%s: screens %q, want %q\nlog:\n%s", c.name, got, c.want, res.log)
		}
	}
}

// Every pattern of every list matches a file of the tree, so a list cannot hold a pattern that never starts its leg (the old
// list of the vuln leg had two: queries/vuln_ anchored at the root, internal/api/v1/vuln_api).
func TestE2ELegsEveryPatternMatchesAFile(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	raw, err := gitCommand(repoRoot, "ls-files").Output()
	if err != nil {
		t.Skipf("the tree is not a git checkout: %v", err)
	}
	files := strings.Split(strings.TrimSpace(string(raw)), "\n")
	lists := exec.Command("bash", filepath.Join(repoRoot, ".github", "scripts", "e2e-legs.sh"), "--lists")
	out, err := lists.Output()
	if err != nil {
		t.Fatalf("e2e-legs.sh --lists: %v", err)
	}
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		list, pattern, ok := strings.Cut(l, "\t")
		if !ok {
			t.Fatalf("a line of --lists without a tab: %q", l)
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			t.Errorf("list %s: pattern %q: %v", list, pattern, err)
			continue
		}
		n++
		if !slices.ContainsFunc(files, re.MatchString) {
			t.Errorf("list %s: pattern %q matches no file of the tree", list, pattern)
		}
	}
	if n < 50 {
		t.Fatalf("only %d patterns; --lists is read wrongly", n)
	}
}

// The legs take their run from the job e2e-scope: each needs it and the job image; npm, bastion and vuln run unless the decision
// said false and the other formats' legs only when it said true (an empty output, as from a failed decision, runs what an undecided
// change runs); none has a scope step of its own; e2e-scope runs on the standard runners and
// outputs every leg; the coverage evidence still runs when a leg was skipped; Semantic Release needs neither the decision nor a leg.
func TestTheE2ELegsTakeTheirRunFromTheDecision(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["release.yml"]
	scope, ok := w.Jobs["e2e-scope"]
	if !ok {
		t.Fatal("release.yml has no job e2e-scope")
	}
	if scope.RunsOn != "self-hosted" {
		t.Errorf("e2e-scope runs on %q; it belongs on the standard runners (self-hosted)", scope.RunsOn)
	}
	if !slices.ContainsFunc(scope.Steps, func(s step) bool { return strings.Contains(s.Run, ".github/scripts/e2e-legs.sh") }) {
		t.Error("e2e-scope does not run .github/scripts/e2e-legs.sh")
	}
	needsOf := func(name string, j job) []string {
		var needs []string
		if err := j.Needs.Decode(&needs); err != nil {
			var one string
			if err := j.Needs.Decode(&one); err != nil {
				t.Fatalf("the needs of %s: %v", name, err)
			}
			needs = []string{one}
		}
		return needs
	}
	for _, leg := range e2eLegs {
		name := "e2e-" + leg
		if want := "${{ steps.decide.outputs." + leg + " }}"; scope.Outputs[leg] != want {
			t.Errorf("e2e-scope output %s is %q, want %q", leg, scope.Outputs[leg], want)
		}
		j, ok := w.Jobs[name]
		if !ok {
			t.Errorf("release.yml has no job %s", name)
			continue
		}
		needs := needsOf(name, j)
		if !slices.Contains(needs, "e2e-scope") || !slices.Contains(needs, "image") {
			t.Errorf("%s needs %v, want e2e-scope and image", name, needs)
		}
		// A decision that failed or wrote nothing runs what an undecided change runs: npm and the legs that are no format's.
		runs := " != 'false'"
		if slices.Contains(e2eFormats, leg) && leg != "npm" {
			runs = " == 'true'"
		}
		for _, part := range []string{"!cancelled()", "needs.image.result == 'success'", "needs.e2e-scope.outputs." + leg + runs} {
			if !strings.Contains(j.If, part) {
				t.Errorf("%s runs if %q, which lacks %q", name, j.If, part)
			}
		}
		for _, s := range j.Steps {
			if s.ID == "scope" || strings.Contains(s.If, "steps.scope") {
				t.Errorf("%s step %q still decides its scope itself", name, s.Name)
			}
		}
	}
	// The evidence runs past a skipped, failed or cancelled leg (Q-ARCH-811): its condition names the result of no leg. It waits for
	// every leg, so that a leg's report is in the record of its run.
	evidence := w.Jobs["coverage-evidence"]
	for _, leg := range e2eLegs {
		if !slices.Contains(needsOf("coverage-evidence", evidence), "e2e-"+leg) {
			t.Errorf("coverage-evidence does not need e2e-%s: the leg's report would miss the record of its run", leg)
		}
	}
	if !strings.Contains(evidence.If, "!cancelled()") {
		t.Errorf("coverage-evidence runs if %q, which lacks !cancelled(): a skipped leg would skip it", evidence.If)
	}
	for _, leg := range append([]string{""}, e2eLegs...) {
		name := strings.TrimSuffix("e2e-"+leg, "-")
		if strings.Contains(evidence.If, "needs."+name+".") {
			t.Errorf("coverage-evidence runs if %q, which asks for the result of %s: a red leg would cost the record", evidence.If, name)
		}
	}
	needs := needsOf("semantic-release", w.Jobs["semantic-release"])
	for _, leg := range append([]string{"scope"}, e2eLegs...) {
		if slices.Contains(needs, "e2e-"+leg) {
			t.Errorf("semantic-release needs e2e-%s; until the first stable release no e2e leg gates it (Q-ARCH-457)", leg)
		}
	}
}

// A format's paths match only its own files: every file of a format's package and data port starts that format's leg alone, a Go
// test file none, and never another format's. A pattern that matched files of every package fails here: the format ID go as a word in
// a path matches every .go file (step 5.3 of the format readiness plan). The places that are a format's by its ID alone start its leg
// alone too: its counting test upstream (test/<f>stub/) and its manifest (deploy/dev/<f>stub.yaml), its e2e tests (test/e2e/<f>_) and
// its browser journeys (web/e2e/formats/<f>/); and the directory of every set of client-images.sets starts exactly one format's leg.
// Those places are prefix patterns of format_paths, so one file of each stands for the place (about 25 files, milliseconds); a place
// missing from a format's list would start npm as shared code. About 2.3 CPU seconds in the unit job's mode, the bash classification
// of the packages' files.
func TestE2ELegsAFormatsPathsMatchOnlyItsOwnFiles(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	raw, err := gitCommand(repoRoot, "ls-files", "internal/formats", "internal/formatdata", "test", "deploy/dev", "web/e2e/formats").Output()
	if err != nil {
		t.Skipf("the tree is not a git checkout: %v", err)
	}
	tracked := strings.Split(strings.TrimSpace(string(raw)), "\n")
	// owners: a path to classify and the format whose leg it must start alone; "" for a clients directory, any one format's.
	owners := map[string]string{}
	var paths []string
	for _, p := range tracked {
		if parts := strings.Split(p, "/"); len(parts) > 3 && parts[0] == "internal" && slices.Contains(e2eFormats, parts[2]) {
			owners[p] = parts[2]
			paths = append(paths, p)
		}
	}
	packaged := len(paths)
	// first is the first tracked file directly in the place dir/ (a directory of its own) or with the prefix (a file name), but a Go
	// test file of a directory.
	first := func(place string) (string, bool) {
		for _, p := range tracked {
			rest, ok := strings.CutPrefix(p, place)
			if !ok || (strings.HasSuffix(place, "/") && (strings.Contains(rest, "/") || strings.HasSuffix(rest, "_test.go"))) {
				continue
			}
			return p, true
		}
		return "", false
	}
	for _, f := range e2eFormats {
		for _, place := range []string{"test/" + f + "stub/", "deploy/dev/" + f + "stub.yaml", "test/e2e/" + f + "_", "web/e2e/formats/" + f + "/"} {
			if p, ok := first(place); ok {
				owners[p] = f
				paths = append(paths, p)
			}
		}
	}
	for name, set := range clientImageSets(t) {
		p, ok := first("test/e2e/" + set.dir + "/")
		if !ok {
			t.Errorf("the set %s of client-images.sets has no file in test/e2e/%s/", name, set.dir)
			continue
		}
		owners[p] = ""
		paths = append(paths, p)
	}
	classify := exec.Command("bash", filepath.Join(".github", "scripts", "e2e-legs.sh"), "--classify")
	classify.Dir = repoRoot
	classify.Env = append(os.Environ(), "GITHUB_OUTPUT="+os.DevNull)
	classify.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")
	out, err := classify.Output()
	if err != nil {
		t.Fatalf("e2e-legs.sh --classify: %v", err)
	}
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		path, class, ok := strings.Cut(l, "\t")
		if !ok {
			t.Fatalf("a line of --classify without a tab: %q", l)
		}
		owner, known := owners[path]
		if !known {
			t.Fatalf("--classify answered a path it was not asked: %q", path)
		}
		n++
		legs, _, _ := strings.Cut(class, " + ")
		got := strings.Fields(legs)
		switch {
		case owner == "" && (len(got) != 1 || !slices.Contains(e2eFormats, got[0])):
			t.Errorf("%s, a file of a clients images' directory, starts %s: add the directory to the format_paths of the format whose leg loads the images (.github/scripts/e2e-legs.sh)", path, legs)
		case owner == "":
		case strings.HasPrefix(path, "internal/") && strings.HasSuffix(path, "_test.go") && legs == "none":
		case !slices.Equal(got, []string{owner}):
			t.Errorf("%s, a file of the format %s, starts %s: its place belongs in format_paths %s of .github/scripts/e2e-legs.sh, and in no other format's list", path, owner, legs, owner)
		}
	}
	if n != len(paths) || packaged < 500 || n-packaged < 15 {
		t.Fatalf("%d of %d paths classified, %d of the formats' packages and %d by place; the output or the tree is read wrongly", n, len(paths), packaged, n-packaged)
	}
}

// A package that several formats import is shared code, whatever format it began in: OpenPGP (internal/openpgp) signs Debian's
// archives, reads Helm's provenance and Terraform's provider keys, and the repositories and the signature anchors import it, so a
// change there starts the reference leg and not Debian's alone. Milliseconds, one classification.
func TestE2ELegsCountAPackageSeveralFormatsImportAsSharedCode(t *testing.T) {
	t.Parallel()
	classify := exec.Command("bash", filepath.Join(".github", "scripts", "e2e-legs.sh"), "--classify")
	classify.Dir = repoRoot
	classify.Env = append(os.Environ(), "GITHUB_OUTPUT="+os.DevNull)
	classify.Stdin = strings.NewReader("internal/openpgp/openpgp.go\n")
	out, err := classify.Output()
	if err != nil {
		t.Fatalf("e2e-legs.sh --classify: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "internal/openpgp/openpgp.go\tshared" {
		t.Errorf("--classify answered %q, want internal/openpgp shared code", got)
	}
}

// The two lists of e2e-legs.sh that answer a default for a name they do not know name every format: the job e2e-<f> belongs to the
// leg <f> (an edit of it starts no leg otherwise), and every pin of a clients image in tools/versions.env belongs to a leg (shared
// code otherwise, which starts npm instead of the format's leg).
func TestE2ELegsOwnEveryFormatsJobAndClientsPins(t *testing.T) {
	t.Parallel()
	// owners asks the script once for the owners of the names, one line per name.
	owners := func(kind string, names []string) []string {
		cmd := exec.Command("bash", append([]string{filepath.Join(".github", "scripts", "e2e-legs.sh"), "--owner", kind}, names...)...)
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "GITHUB_OUTPUT="+os.DevNull)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("e2e-legs.sh --owner %s %v: %v", kind, names, err)
		}
		got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if len(got) != len(names) {
			t.Fatalf("e2e-legs.sh --owner %s answered %d lines for %d names:\n%s", kind, len(got), len(names), out)
		}
		return got
	}
	var jobs []string
	for _, f := range e2eFormats {
		jobs = append(jobs, "e2e-"+f)
	}
	for i, got := range owners("job", jobs) {
		if f := e2eFormats[i]; got != f {
			t.Errorf("workflow_job_owner gives the job e2e-%s to %q, want %s", f, got, f)
		}
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "tools", "versions.env"))
	if err != nil {
		t.Fatal(err)
	}
	var pins []string
	for _, m := range regexp.MustCompile(`(?m)^(?:export )?(E2E_[A-Z]*CLIENTS_[A-Z0-9_]*)=`).FindAllStringSubmatch(string(raw), -1) {
		pins = append(pins, m[1])
	}
	if len(pins) == 0 {
		t.Fatal("tools/versions.env names no pin of a clients image; the pattern reads it wrongly")
	}
	for i, got := range owners("pin", pins) {
		if got == "shared" || got == "none" {
			t.Errorf("pin_owner gives the clients pin %s to %s: name the format whose leg loads the image", pins[i], got)
		}
	}
}

// Every format has its set in deploy/dev/e2e.sh: an unknown set runs as a pattern of its own name, without client pods or a stub.
func TestEveryFormatHasItsSetInE2ESh(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "dev", "e2e.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range e2eFormats {
		if !regexp.MustCompile(`(?m)^  (?:[a-z0-9-]+\|)*` + regexp.QuoteMeta(f) + `(?:\|[a-z0-9-]+)*\) run=`).Match(raw) {
			t.Errorf("deploy/dev/e2e.sh has no set %s", f)
		}
	}
}

// Every registered format has an e2e leg of its own, so a new format that has none fails here instead of running nowhere. generic
// has none: its /files/ protocol is curl's, which the sets push (e03, e16) and edge drive; clamav is the scanner's signature
// database, which no client fetches.
func TestEveryRegisteredFormatHasAnE2ELeg(t *testing.T) {
	t.Parallel()
	without := map[string]bool{"generic": true, "clamav": true}
	for _, id := range registeredFormats(t) {
		if !without[id] && !slices.Contains(e2eFormats, id) {
			t.Errorf("the format %s has no e2e leg: add it to FORMATS of .github/scripts/e2e-legs.sh and e2eFormats here (docs/developer/e2e.md, \"What a new format adds to the tests\")", id)
		}
	}
	for _, id := range e2eFormats {
		if !slices.Contains(registeredFormats(t), id) {
			t.Errorf("e2eFormats names %s, which internal/formats/all does not register", id)
		}
	}
}

// Every format's set runs in the nightly (owner, 2026-11-20: what only another format's client shows of a change of shared code is
// found there); TestThePerfJobsStartAfterEveryLane holds that latency waits for it on the large class.
func TestEveryFormatSetRunsInTheNightly(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	for _, set := range e2eFormats {
		if !slices.ContainsFunc(slices.Collect(maps.Values(w.Jobs)), func(j job) bool { return slices.Contains(setsOfJob(j), set) }) {
			t.Errorf("no job of performance.yml runs the set %s", set)
		}
	}
}
