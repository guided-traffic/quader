package ciworkflows

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// A set-up step must succeed, a cache is optional: Node.js is set up without a cache, and the npm cache is restored by a step of its own
// that a slow cache can only turn into a miss (Q-ARCH-72460, docs/developer/releasing.md#the-caches).

func isSetupNode(s step) bool { return strings.HasPrefix(s.Uses, "actions/setup-node@") }
func isNpmCache(s step) bool  { return s.Uses == "./.github/actions/npm-cache" }

// npmCacheExempt are the jobs that set up Node.js and restore no npm cache, with the reason.
var npmCacheExempt = map[string]string{
	"release.yml/versions":         "installs no package",
	"release.yml/release-tooling":  "installs the release tooling as the release does, without a cache",
	"release.yml/semantic-release": "publishes, so it takes nothing from a cache a test job can write (Q-ARCH-1682)",
}

// No step that sets up Node.js restores a cache, by its inputs or by the action's own default, and each has a bound. Milliseconds.
func TestNoNodeSetUpRestoresACache(t *testing.T) {
	t.Parallel()
	found := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !isSetupNode(s) {
					continue
				}
				found++
				where := file + " job " + name + " step " + s.Name
				for _, input := range []string{"cache", "cache-dependency-path"} {
					if v, ok := s.With[input]; ok {
						t.Errorf("%s: %s is %q; restore the npm cache with .github/actions/npm-cache, in a step of its own", where, input, v)
					}
				}
				if v := s.With["package-manager-cache"]; v != "false" {
					t.Errorf("%s: package-manager-cache is %q, want false: by default the action caches by itself when package.json names a package manager", where, v)
				}
				if _, ok := minutes(s.TimeoutMinutes); !ok {
					t.Errorf("%s has no timeout-minutes", where)
				}
			}
		}
	}
	if found < 15 {
		t.Fatalf("%d steps set up Node.js, want 15 or more: the test reads the workflows wrongly", found)
	}
}

// Every job that sets up Node.js restores the npm cache in the step right after, under the same condition, unless npmCacheExempt says why
// not. One job saves the entry: web, after its install succeeded and only when its own restore ran and found none. Milliseconds.
func TestEveryJobThatInstallsTheWebPackagesRestoresTheNpmCacheInItsOwnStep(t *testing.T) {
	t.Parallel()
	const saver = "release.yml/web"
	all := loadWorkflows(t)
	for key, reason := range npmCacheExempt {
		file, name, _ := strings.Cut(key, "/")
		if stepIndex(all[file].Jobs[name], isSetupNode) < 0 {
			t.Errorf("exemption %s (%s) names no job that sets up Node.js", key, reason)
		}
	}
	saves := 0
	for file, w := range all {
		for name, j := range w.Jobs {
			key := file + "/" + name
			at, uses := stepIndex(j, isSetupNode), stepIndex(j, isNpmCache)
			if reason, exempt := npmCacheExempt[key]; exempt || at < 0 {
				if uses >= 0 {
					t.Errorf("%s uses .github/actions/npm-cache; it sets up no Node.js or is exempt (%s)", key, reason)
				}
				continue
			}
			if at+1 >= len(j.Steps) || !isNpmCache(j.Steps[at+1]) || j.Steps[at+1].With["save"] == "true" {
				t.Errorf("%s: the step after %q does not restore the npm cache with .github/actions/npm-cache", key, j.Steps[at].Name)
				continue
			}
			restore := j.Steps[at+1]
			if restore.If != j.Steps[at].If {
				t.Errorf("%s: the restore runs if %q, the set-up of Node.js if %q", key, restore.If, j.Steps[at].If)
			}
			for i, s := range j.Steps {
				if !isNpmCache(s) || s.With["save"] != "true" {
					continue
				}
				saves++
				if key != saver {
					t.Errorf("%s saves the npm cache; only %s does", key, saver)
					continue
				}
				install := stepIndex(j, func(s step) bool { return strings.TrimSpace(s.Run) == "make web-ci" })
				if install < 0 || i < install {
					t.Errorf("%s saves the npm cache in step %d, not after make web-ci (step %d)", key, i, install)
				}
				for _, want := range []string{"steps." + restore.ID + ".outcome == 'success'", "steps." + restore.ID + ".outputs.cache-hit != 'true'"} {
					if restore.ID == "" || !strings.Contains(s.If, want) {
						t.Errorf("%s step %q runs if %q; it needs %s", key, s.Name, s.If, want)
					}
				}
				if strings.Contains(s.If, "always()") {
					t.Errorf("%s step %q runs if %q, after a failed install too", key, s.Name, s.If)
				}
			}
		}
	}
	if saves != 1 {
		t.Errorf("%d steps save the npm cache, want one, in %s", saves, saver)
	}
}

// onlyRestoresACache: the step does nothing but restore a cache, so its job can go on without it.
func onlyRestoresACache(s step) bool {
	return strings.HasPrefix(s.Uses, "actions/cache/restore@") || (isNpmCache(s) || isGoBuildCache(s)) && s.With["save"] != "true"
}

// savesACache: the step does nothing but save a cache.
func savesACache(s step) bool {
	return strings.HasPrefix(s.Uses, "actions/cache/save@") || (isNpmCache(s) || isGoBuildCache(s)) && s.With["save"] == "true"
}

// A step that only restores or only saves a cache has a bound and cannot fail its job: a restore that does not finish is a miss, and a
// save that does not finish leaves the next run a miss. No workflow uses actions/cache itself, which does both in one step. A cache
// other than npm's and the Go build's is removed by the next step unless its restore names a cache it restored (cache-hit is empty after a miss, a failed download and a step
// that was ended), so nothing reads a part of one.
// Milliseconds.
func TestAStepThatOnlyRestoresOrSavesACacheCannotEndItsJob(t *testing.T) {
	t.Parallel()
	removed := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for i, s := range j.Steps {
				where := file + " job " + name + " step " + s.Name
				if strings.HasPrefix(s.Uses, "actions/cache@") {
					t.Errorf("%s uses actions/cache; restore with actions/cache/restore in a step of its own", where)
				}
				if !onlyRestoresACache(s) && !savesACache(s) {
					continue
				}
				if _, bounded := minutes(s.TimeoutMinutes); !bounded || s.ContinueOnError != "true" {
					t.Errorf("%s can end its job: timeout-minutes %q, continue-on-error %q; it needs a bound and true", where, s.TimeoutMinutes.Value, s.ContinueOnError)
				}
				if !strings.HasPrefix(s.Uses, "actions/cache/restore@") {
					continue
				}
				removed++
				var next step
				if i+1 < len(j.Steps) {
					next = j.Steps[i+1]
				}
				if s.ID == "" || next.If != "steps."+s.ID+".outputs.cache-hit == ''" || strings.TrimSpace(next.Run) != "rm -rf "+s.With["path"] {
					t.Errorf("%s: the next step, %q, runs %q if %q; it removes %s when the restore names no cache", where, next.Name, next.Run, next.If, s.With["path"])
				}
			}
		}
	}
	if removed < 2 {
		t.Fatalf("%d steps restore a cache with actions/cache/restore, want 2 or more: the test reads the workflows wrongly", removed)
	}
}

// The entry is one lockfile's: its key holds the runner's OS and architecture and the hash of web/package-lock.json, nothing older is
// taken in its place, and the save writes what the restore reads. A stalled download is given up before the step's bound. Milliseconds.
func TestTheNpmCacheIsKeyedByTheLockfileOfTheWebWorkspace(t *testing.T) {
	t.Parallel()
	var a struct {
		Outputs map[string]struct {
			Value string `yaml:"value"`
		} `yaml:"outputs"`
		Runs struct {
			Steps []step `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal([]byte(readRepoFile(t, filepath.Join(".github", "actions", "npm-cache", "action.yml"))), &a); err != nil {
		t.Fatal(err)
	}
	find := func(uses string) step {
		i := slices.IndexFunc(a.Runs.Steps, func(s step) bool { return strings.HasPrefix(s.Uses, uses) })
		if i < 0 {
			t.Fatalf("the action has no step %s", uses)
		}
		return a.Runs.Steps[i]
	}
	restore, save := find("actions/cache/restore@"), find("actions/cache/save@")
	if want := "npm-cache-${{ runner.os }}-${{ runner.arch }}-${{ hashFiles('web/package-lock.json') }}"; restore.With["key"] != want {
		t.Errorf("the restore's key is %q, want %q", restore.With["key"], want)
	}
	if v, ok := restore.With["restore-keys"]; ok {
		t.Errorf("the restore takes an entry of another lockfile (restore-keys %q)", v)
	}
	if restore.Env["SEGMENT_DOWNLOAD_TIMEOUT_MINS"] == "" {
		t.Error("the restore waits for a stalled segment as long as the action's default")
	}
	if save.With["key"] != restore.With["key"] || save.With["path"] != restore.With["path"] {
		t.Errorf("the save writes %q under %q, the restore reads %q under %q", save.With["path"], save.With["key"], restore.With["path"], restore.With["key"])
	}
	if restore.If != "inputs.save != 'true'" || save.If != "inputs.save == 'true'" {
		t.Errorf("the restore runs if %q, the save if %q; want one of the two by the input save", restore.If, save.If)
	}
	if want := "${{ steps." + restore.ID + ".outputs.cache-hit }}"; restore.ID == "" || a.Outputs["cache-hit"].Value != want {
		t.Errorf("the output cache-hit is %q, want %q", a.Outputs["cache-hit"].Value, want)
	}
	m := regexp.MustCompile(`^\$\{\{ steps\.([a-z_]+)\.outputs\.dir \}\}$`).FindStringSubmatch(restore.With["path"])
	if m == nil || !slices.ContainsFunc(a.Runs.Steps, func(s step) bool { return s.ID == m[1] && strings.Contains(s.Run, "npm config get cache") }) {
		t.Errorf("the path %q is not what a step reads from npm config get cache", restore.With["path"])
	}
}
