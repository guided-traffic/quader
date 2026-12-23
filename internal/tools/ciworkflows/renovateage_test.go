package ciworkflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// renovateRule is what this test reads of one package rule of renovate.json. The two settings stay raw: a rule that does not name
// one leaves the value of the rules before it, and a rule that sets null takes that value back.
type renovateRule struct {
	Description         string          `json:"description"`
	MatchManagers       []string        `json:"matchManagers"`
	MatchDatasources    []string        `json:"matchDatasources"`
	MatchDepTypes       []string        `json:"matchDepTypes"`
	MatchUpdateTypes    []string        `json:"matchUpdateTypes"`
	MatchFileNames      []string        `json:"matchFileNames"`
	MatchDepNames       []string        `json:"matchDepNames"`
	MatchPackageNames   []string        `json:"matchPackageNames"`
	MatchCurrentVersion string          `json:"matchCurrentVersion"`
	MatchCurrentValue   string          `json:"matchCurrentValue"`
	Automerge           json.RawMessage `json:"automerge"`
	MinimumReleaseAge   json.RawMessage `json:"minimumReleaseAge"`
}

// renovateUpdate is one update as the matchers of the package rules see it.
type renovateUpdate struct {
	manager, datasource, depType, file, name, updateType string
}

// matches reports whether every matcher of the rule matches the update.
func (r renovateRule) matches(t *testing.T, u renovateUpdate) bool {
	t.Helper()
	for _, m := range []struct {
		patterns []string
		value    string
	}{
		{r.MatchManagers, u.manager},
		{r.MatchDatasources, u.datasource},
		{r.MatchDepTypes, u.depType},
		{r.MatchUpdateTypes, u.updateType},
		{r.MatchFileNames, u.file},
		{r.MatchDepNames, u.name},
		{r.MatchPackageNames, u.name},
	} {
		if len(m.patterns) > 0 && !slices.ContainsFunc(m.patterns, func(p string) bool { return renovatePattern(p, m.value) }) {
			return false
		}
	}
	if r.MatchCurrentVersion != "" || r.MatchCurrentValue != "" {
		t.Fatalf("%q matches %s by its current version, which this test does not read", r.Description, u.name)
	}
	return true
}

// renovatePattern matches the two forms of a pattern renovate.json uses: /regular expression/ and the exact text.
func renovatePattern(pattern, value string) bool {
	if len(pattern) > 1 && strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		return regexp.MustCompile(pattern[1 : len(pattern)-1]).MatchString(value)
	}
	return pattern == value
}

// TestAutomergedGoModulesAndActionsWaitSevenDays holds the owner's waiting time (ADR-130, 2026-12-23): a Go module or a GitHub Action
// that merges without a review waits until the version is seven days old, and Renovate opens no branch before that. Renovate merges
// every rule that matches an update, the later over the earlier, so the updates are checked against the rules combined: Syft and
// Grype match the rule of the Go modules too, and are still proposed on the day of their release.
func TestAutomergedGoModulesAndActionsWaitSevenDays(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "renovate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		InternalChecksFilter string         `json:"internalChecksFilter"`
		PackageRules         []renovateRule `json:"packageRules"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatalf("renovate.json: %v", err)
	}
	if config.InternalChecksFilter != "strict" {
		t.Errorf("internalChecksFilter is %q, want strict: a version that is too young gets no branch", config.InternalChecksFilter)
	}
	for _, rule := range config.PackageRules {
		waits := slices.Contains(rule.MatchManagers, "gomod") || slices.Contains(rule.MatchManagers, "github-actions")
		if waits && string(rule.Automerge) == "true" && string(rule.MinimumReleaseAge) != `"7 days"` {
			t.Errorf("%q merges by itself with minimumReleaseAge %q, want 7 days", rule.Description, rule.MinimumReleaseAge)
		}
	}

	const waits, none = `"7 days"`, "null"
	module := func(depType, name, updateType string) renovateUpdate {
		return renovateUpdate{"gomod", "go", depType, "go.mod", name, updateType}
	}
	analyser := func(name, updateType string) renovateUpdate {
		return renovateUpdate{"gomod", "go", "require", "cmd/quader-grype/go.mod", name, updateType}
	}
	action := func(updateType string) renovateUpdate {
		return renovateUpdate{"github-actions", "github-tags", "action", ".github/workflows/release.yml", "actions/checkout", updateType}
	}
	for _, c := range []struct {
		update         renovateUpdate
		automerge, age string
	}{
		{module("require", "example.com/module", "minor"), "true", waits},
		{module("require", "example.com/module", "patch"), "true", waits},
		{module("require", "example.com/module", "digest"), "true", waits},
		{module("indirect", "example.com/module", "patch"), "true", waits},
		{module("require", "golang.org/x/net", "minor"), "true", waits},
		{module("require", "example.com/module", "major"), "false", none},
		{action("major"), "true", waits},
		{action("minor"), "true", waits},
		{action("patch"), "true", waits},
		{action("digest"), "true", waits},
		{analyser("github.com/anchore/syft", "minor"), "false", none},
		{analyser("github.com/anchore/syft", "patch"), "false", none},
		{analyser("github.com/anchore/grype", "minor"), "false", none},
		{analyser("github.com/anchore/grype", "patch"), "false", none},
		{renovateUpdate{"gomod", "golang-version", "golang", "go.mod", "go", "patch"}, "true", none},
	} {
		automerge, age := "false", none
		for _, rule := range config.PackageRules {
			if !rule.matches(t, c.update) {
				continue
			}
			if rule.Automerge != nil {
				automerge = string(rule.Automerge)
			}
			if rule.MinimumReleaseAge != nil {
				age = string(rule.MinimumReleaseAge)
			}
		}
		if automerge != c.automerge || age != c.age {
			t.Errorf("%+v: the rules combine to automerge %s, minimumReleaseAge %s; want %s, %s", c.update, automerge, age, c.automerge, c.age)
		}
	}
}
