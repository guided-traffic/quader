//go:build chart

package chart_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// buildWorkflow is .github/workflows/build.yml, the release pipeline of R-HA-047.
type buildWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		If          string            `yaml:"if"`
		RunsOn      string            `yaml:"runs-on"`
		Needs       yaml.Node         `yaml:"needs"`
		Permissions map[string]string `yaml:"permissions"`
		Outputs     map[string]string `yaml:"outputs"`
		Steps       []struct {
			Name             string            `yaml:"name"`
			ID               string            `yaml:"id"`
			If               string            `yaml:"if"`
			Uses             string            `yaml:"uses"`
			ContinueOnError  string            `yaml:"continue-on-error"`
			Run              string            `yaml:"run"`
			WorkingDirectory string            `yaml:"working-directory"`
			With             map[string]string `yaml:"with"`
			Env              map[string]string `yaml:"env"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func loadBuildWorkflow(t *testing.T) buildWorkflow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "build.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var w buildWorkflow
	if err := yaml.Unmarshal(raw, &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// TestR_HA_047_BuildRunsOnReleasesAndNoCommandTakesEventText: build.yml publishes on release events only, and no command of
// a job takes the event's text, which a branch or a tag name could turn into a command.
func TestR_HA_047_BuildRunsOnReleasesAndNoCommandTakesEventText(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	if _, ok := w.On["release"]; !ok || len(w.On) != 1 {
		t.Errorf("build.yml runs on %v, want release events only", w.On)
	}
	injection := regexp.MustCompile(`\$\{\{\s*(inputs|github\.event|github\.head_ref)\b`)
	for name, job := range w.Jobs {
		for i, s := range job.Steps {
			if m := injection.FindString(s.Run); m != "" {
				t.Errorf("job %s step %d (%s) puts %s into a command: pass it through env and quote it", name, i, s.Name, m)
			}
		}
	}
}

// TestR_HA_047_TheTokensHoldWhatTheJobsUse guards the permissions of build.yml (docs/security/data-and-secret-flow.md): the
// workflow reads by default, the two image jobs write contents only, the chart job writes contents and pages, the Terraform provider's
// job writes contents and asks for the ID token it exchanges at the owner's installation (Q-TFP-36), and the scan report's job reads.
func TestR_HA_047_TheTokensHoldWhatTheJobsUse(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		t.Errorf("the workflow permissions are %v, want only contents: read", w.Permissions)
	}
	for name, want := range map[string]map[string]string{
		"build":              {"contents": "write"},
		"docs-search":        {"contents": "write"},
		"scout-report":       {"contents": "read"},
		"release-helm-gh":    {"contents": "write", "pages": "write"}, // pages stays: dropping it gains nothing (Q-HA-164)
		"terraform-provider": {"contents": "write", "id-token": "write"},
	} {
		got := w.Jobs[name].Permissions
		if len(got) != len(want) {
			t.Errorf("job %s permissions are %v, want %v", name, got, want)
			continue
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("job %s permissions are %v, want %v", name, got, want)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "build.yml"))
	if err != nil {
		t.Fatal(err)
	}
	// The release builder takes no network option: host would put every RUN step into the runner's network namespace, and a
	// user-defined network gives it Docker's embedded resolver at 127.0.0.11, which the RUN steps of BuildKit cannot use (release
	// v0.25.1 failed on `go mod download`, Q-HA-166).
	if m := regexp.MustCompile(`(?m)^[^#\n]*network=\S+`).FindString(string(raw)); m != "" {
		t.Errorf("build.yml sets a network for the builder (%s): the builder stays on the default bridge network", strings.TrimSpace(m))
	}
	if !regexp.MustCompile(`(?m)^\s*\[registry\."\$\{\{ steps\.sbom_net\.outputs\.host \}\}"\]\n\s*http = true`).Match(raw) {
		t.Error("build.yml does not mark the address of the generator registry as plain HTTP for the builder")
	}
}

// TestR_HA_047_TheScanReportHoldsNothingBack: the Docker Scout report has no verdict, so it stands in a job of its own behind the two
// that push the images, and no job waits for it (Q-HA-4320). It covers every image the release pushes; a scan that failed neither keeps
// the next one from running nor passes unseen.
func TestR_HA_047_TheScanReportHoldsNothingBack(t *testing.T) {
	t.Parallel()
	const report = "scout-report"
	var pushed, scanned []string
	pushes := regexp.MustCompile(`name=(guidedtraffic/[a-z-]+),`)
	for name, job := range loadBuildWorkflow(t).Jobs {
		var needs []string
		if job.Needs.Kind == yaml.ScalarNode {
			needs = []string{job.Needs.Value}
		} else if !job.Needs.IsZero() {
			if err := job.Needs.Decode(&needs); err != nil {
				t.Fatal(err)
			}
		}
		if slices.Contains(needs, report) {
			t.Errorf("job %s waits for the report", name)
		}
		if name == report || name == "release-helm-gh" {
			if slices.Sort(needs); !slices.Equal(needs, []string{"build", "docs-search"}) {
				t.Errorf("job %s needs %v, want the two jobs that push images", name, needs)
			}
		}
		for _, s := range job.Steps {
			if m := pushes.FindStringSubmatch(s.With["outputs"]); m != nil {
				pushed = append(pushed, m[1]+":${{ steps.version.outputs.version }}")
			}
			if !strings.HasPrefix(s.Uses, "docker/scout-action@") {
				continue
			}
			if name != report {
				t.Errorf("the step %q stands in the job %s: a failed scan would fail that job", s.Name, name)
			}
			if len(scanned) > 0 && s.If != "${{ !cancelled() }}" {
				t.Errorf("the step %q does not run after a scan that failed (if: %q)", s.Name, s.If)
			}
			if s.ContinueOnError != "" {
				t.Errorf("the step %q hides its failure (continue-on-error: %s)", s.Name, s.ContinueOnError)
			}
			scanned = append(scanned, s.With["image"])
		}
	}
	slices.Sort(pushed)
	slices.Sort(scanned)
	if len(pushed) == 0 || !slices.Equal(pushed, scanned) {
		t.Errorf("the report covers %v, the release pushes %v", scanned, pushed)
	}
}

// TestR_HA_047_TheScanReportPullsWithTheAccount: the report's job logs in to Docker Hub with the token that only reads, before its first scan.
// Without the login the scans pull the images against the limit of the runners' shared address, which refused all five for v0.402.0.
func TestR_HA_047_TheScanReportPullsWithTheAccount(t *testing.T) {
	t.Parallel()
	loggedIn, scans := false, 0
	for _, s := range loadBuildWorkflow(t).Jobs["scout-report"].Steps {
		switch {
		case strings.HasPrefix(s.Uses, "docker/login-action@"):
			loggedIn = s.If == "" && s.With["registry"] == "" && s.With["username"] == "guidedtraffic" && s.With["password"] == "${{ secrets.DOCKERHUB_READ_TOKEN }}"
		case strings.HasPrefix(s.Uses, "docker/scout-action@"):
			scans++
			if !loggedIn {
				t.Errorf("the step %q pulls its image without a login to Docker Hub before it", s.Name)
			}
		}
	}
	if scans == 0 {
		t.Error("the job scout-report scans nothing")
	}
}

// TestR_HA_047_TheIndexKeepsTheTimeOfEachRelease runs the publishing step on a chart repository that holds an earlier release, with a
// git that does nothing: the index names the new release beside the earlier one, whose time of release stays (R-OPS-1080 shows it).
func TestR_HA_047_TheIndexKeepsTheTimeOfEachRelease(t *testing.T) {
	t.Parallel()
	var script string
	for _, s := range loadBuildWorkflow(t).Jobs["release-helm-gh"].Steps {
		if s.Name == "Publish to GitHub Pages" {
			script = s.Run
		}
	}
	pages, fresh, bin, chart := t.TempDir(), t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "quader")
	if !strings.Contains(script, "/tmp/helm-charts/") {
		t.Fatal("the publishing step does not read the packages from /tmp/helm-charts")
	}
	script = strings.ReplaceAll(script, "/tmp/helm-charts/", fresh+"/")
	write := func(path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "git"), "#!/bin/sh\nexit 0\n", 0o755)
	if err := os.Mkdir(chart, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(chart, "Chart.yaml"), "apiVersion: v2\nname: quader\nversion: 0.0.0\n", 0o644)
	for version, dir := range map[string]string{"0.1.0": pages, "0.2.0": fresh} {
		if _, stderr, err := helm(t, "package", chart, "--version", version, "--destination", dir); err != nil {
			t.Fatalf("%v: %s", err, stderr)
		}
	}
	const released = "2026-11-02T04:05:06Z"
	write(filepath.Join(pages, "index.yaml"), "apiVersion: v1\nentries:\n  quader:\n  - apiVersion: v2\n    name: quader\n    version: 0.1.0\n    created: \""+released+
		"\"\n    urls: [https://guided-traffic.github.io/quader/quader-0.1.0.tgz]\n", 0o644)
	cmd := exec.CommandContext(t.Context(), "bash", "-euo", "pipefail", "-c", script)
	cmd.Dir, cmd.Env = pages, append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GITHUB_REF_NAME=v0.2.0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(pages, "index.yaml"))
	var index struct {
		Entries map[string][]struct{ Version, Created string }
	}
	if err != nil || yaml.Unmarshal(raw, &index) != nil {
		t.Fatalf("the index does not read: %v\n%s", err, raw)
	}
	got := map[string]string{}
	for _, e := range index.Entries["quader"] {
		got[e.Version] = e.Created
	}
	if len(got) != 2 || got["0.1.0"] != released || got["0.2.0"] == "" || got["0.2.0"] == released {
		t.Errorf("the index dates the releases %v, want 0.1.0 at %s and 0.2.0 at its own time", got, released)
	}
}

// TestR_HA_047_TheChartRepositoryIsPublishedFromItsOwnFolder: the branch gh-pages is checked out beside the repository's files, not over
// them, and what follows works in that folder: git's identity, the publishing step and the files attached to the release.
func TestR_HA_047_TheChartRepositoryIsPublishedFromItsOwnFolder(t *testing.T) {
	t.Parallel()
	folder, after := "", map[string]bool{}
	for _, s := range loadBuildWorkflow(t).Jobs["release-helm-gh"].Steps {
		switch {
		case s.With["ref"] == "gh-pages":
			folder = s.With["path"]
			if folder == "" {
				t.Fatalf("the step %q checks gh-pages out over the repository's files: give it a path", s.Name)
			}
		case strings.Contains(s.Run, "git "):
			after["git"] = after["git"] || strings.Contains(s.Run, "git push")
			if folder == "" || s.WorkingDirectory != folder {
				t.Errorf("the step %q runs git in %q, want the checkout of gh-pages (%q) before it", s.Name, s.WorkingDirectory, folder)
			}
		case s.With["files"] != "":
			after["assets"] = true
			for _, f := range strings.Fields(strings.ReplaceAll(s.With["files"], "${{ steps.version.outputs.version }}", "0")) {
				if !strings.HasPrefix(f, folder+"/") {
					t.Errorf("the step %q attaches %s, which is not in %s", s.Name, f, folder)
				}
			}
		}
	}
	if !after["git"] || !after["assets"] {
		t.Errorf("the chart job's push and release assets were not both found: %v", after)
	}
}

// TestR_HA_047_TheImageAttestationUsesThePinnedSyft guards that the SBOM attestation comes from the generator of
// tools/sbom-generator (the pinned syft, Q-HA-166) and not from BuildKit's bundled scanner.
func TestR_HA_047_TheImageAttestationUsesThePinnedSyft(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	found := false
	for _, s := range w.Jobs["build"].Steps {
		if s.ID != "build" {
			continue
		}
		found = true
		if s.With["sbom"] != "generator=${{ steps.sbom_generator.outputs.image }}" {
			t.Errorf("the build step sets sbom to %q, want the generator of the step sbom_generator", s.With["sbom"])
		}
		if s.With["provenance"] != "true" {
			t.Errorf("the build step sets provenance to %q, want true", s.With["provenance"])
		}
	}
	if !found {
		t.Fatal("the job build has no step with id build")
	}
}

// TestR_HA_047_TheChartsPullTheReleasesImagesByDigest guards that the charts a release publishes name the image indexes the same
// release pushed: the job build hands the digests of its three build steps on, the chart job writes each into the one digest line
// of its chart's values.yaml (quader-bastion takes the Bastion's own image, R-BAS-001), and its check of the packages runs before the
// push to gh-pages. Before a digest is written, the registry must resolve the release's tag of every image to it: the charts name both.
func TestR_HA_047_TheChartsNameTheReleasesImagesByTagAndDigest(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	for out, want := range map[string]string{
		"image_digest":   "${{ steps.build.outputs.digest }}",
		"docs_digest":    "${{ steps.build_docs.outputs.digest }}",
		"bastion_digest": "${{ steps.build_bastion.outputs.digest }}",
	} {
		if got := w.Jobs["build"].Outputs[out]; got != want {
			t.Errorf("job build output %s is %q, want %q", out, got, want)
		}
	}
	job := w.Jobs["release-helm-gh"]
	var needs []string
	if err := job.Needs.Decode(&needs); err != nil || !slices.Contains(needs, "build") {
		t.Errorf("release-helm-gh needs %v (%v), want build among them", needs, err)
	}
	at := map[string]int{}
	for i, s := range job.Steps {
		switch {
		case strings.Contains(s.Run, ".github/scripts/image-tags.sh"):
			at["tags"] = i
			for image, env := range map[string][2]string{
				"quader":                      {"IMAGE_DIGEST", "${{ needs.build.outputs.image_digest }}"},
				"quader-docs":                 {"DOCS_DIGEST", "${{ needs.build.outputs.docs_digest }}"},
				"quader-bastion":              {"BASTION_DIGEST", "${{ needs.build.outputs.bastion_digest }}"},
				"quader-docs-search":          {"SEARCH_DIGEST", "${{ needs.docs-search.outputs.search_digest }}"},
				"quader-docs-search-postgres": {"POSTGRES_DIGEST", "${{ needs.docs-search.outputs.postgres_digest }}"},
			} {
				if arg := `"guidedtraffic/` + image + `=$` + env[0] + `"`; !strings.Contains(s.Run, arg) || s.Env[env[0]] != env[1] {
					t.Errorf("the tag check does not take %s of %s: %q, %v", arg, env[1], s.Run, s.Env)
				}
			}
		case s.ID == "version":
			at["version"] = i
			if s.Env["IMAGE_DIGEST"] != "${{ needs.build.outputs.image_digest }}" || s.Env["DOCS_DIGEST"] != "${{ needs.build.outputs.docs_digest }}" ||
				s.Env["BASTION_DIGEST"] != "${{ needs.build.outputs.bastion_digest }}" {
				t.Errorf("the step version takes the digests %v, want the outputs of the job build", s.Env)
			}
			for _, sed := range []string{
				`sed -i "s/^version:.*$/version: ${VERSION}/" "deploy/helm/${chart}/Chart.yaml"`,
				`sed -i "s/^appVersion:.*$/appVersion: \"${GITHUB_REF_NAME}\"/" "deploy/helm/${chart}/Chart.yaml"`,
				`sed -i "s/^  digest:.*$/  digest: \"${IMAGE_DIGEST}\"/" deploy/helm/quader/values.yaml` + "\n",
				`sed -i "s/^  digest:.*$/  digest: \"${BASTION_DIGEST}\"/" deploy/helm/quader-bastion/values.yaml`,
				`sed -i "s/^  digest:.*$/  digest: \"${DOCS_DIGEST}\"/" deploy/helm/quader-docs/values.yaml`,
			} {
				if !strings.Contains(s.Run, sed) {
					t.Errorf("the step version does not run %s", sed)
				}
			}
		case strings.Contains(s.Run, "helm package"):
			at["package"] = i
		case strings.Contains(s.Run, ".github/scripts/chart-digests.sh deploy/helm/repo"):
			at["check"] = i
			if !strings.Contains(s.Run, `"$IMAGE_DIGEST" "$DOCS_DIGEST" "$BASTION_DIGEST"`) || s.Env["BASTION_DIGEST"] != "${{ needs.build.outputs.bastion_digest }}" {
				t.Errorf("the digest check does not take the Bastion image's digest: %q, %v", s.Run, s.Env)
			}
		case strings.Contains(s.Run, "git push"):
			at["publish"] = i
		}
	}
	if len(at) != 5 || at["tags"] >= at["version"] || at["version"] >= at["package"] || at["package"] >= at["check"] || at["check"] >= at["publish"] {
		t.Errorf("release-helm-gh steps at %v, want the tag check, version, package, the check of the packages and the publish in this order", at)
	}
	for _, chart := range []string{"quader", "quader-bastion", "quader-docs"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, "deploy", "helm", chart, "values.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if n := regexp.MustCompile(`(?m)^  digest:`).FindAll(raw, -1); len(n) != 1 {
			t.Errorf("%s/values.yaml has %d lines starting with two spaces and \"digest:\", want 1 (image.digest, which build.yml rewrites)", chart, len(n))
		}
	}
}
