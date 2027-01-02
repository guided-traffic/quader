package ciworkflows

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// renovateRule is what this test reads of one package rule of renovate.json. The settings stay raw: a rule that does not name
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
	Undated             json.RawMessage `json:"minimumReleaseAgeBehaviour"`
	GroupName           json.RawMessage `json:"groupName"`
	GroupSize           json.RawMessage `json:"minimumGroupSize"`
	SemanticCommitType  json.RawMessage `json:"semanticCommitType"`
	BranchLimit         json.RawMessage `json:"branchConcurrentLimit"`
	PRLimit             json.RawMessage `json:"prConcurrentLimit"`
}

// renovateUpdate is one update as the matchers of the package rules see it.
type renovateUpdate struct {
	manager, datasource, depType, file, name, updateType, current string
}

// matches reports whether every matcher of the rule matches the update.
func (r renovateRule) matches(u renovateUpdate) bool {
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
	return (r.MatchCurrentVersion == "" || renovatePattern(r.MatchCurrentVersion, u.current)) &&
		(r.MatchCurrentValue == "" || renovatePattern(r.MatchCurrentValue, u.current))
}

// renovatePattern matches the forms of a pattern renovate.json uses: /regular expression/, the exact text, and either behind an
// exclamation mark, which matches everything else. renovate.json names no exclamation mark beside another pattern.
func renovatePattern(pattern, value string) bool {
	if rest, negated := strings.CutPrefix(pattern, "!"); negated {
		return !renovatePattern(rest, value)
	}
	if len(pattern) > 1 && strings.HasPrefix(pattern, "/") && strings.HasSuffix(pattern, "/") {
		return regexp.MustCompile(pattern[1 : len(pattern)-1]).MatchString(value)
	}
	return pattern == value
}

// renovateConfig is what these tests read of renovate.json.
type renovateConfig struct {
	InternalChecksFilter string         `json:"internalChecksFilter"`
	Undated              string         `json:"minimumReleaseAgeBehaviour"`
	PackageRules         []renovateRule `json:"packageRules"`
	CustomManagers       []struct {
		ManagerFilePatterns []string `json:"managerFilePatterns"`
		MatchStrings        []string `json:"matchStrings"`
		DepNameTemplate     string   `json:"depNameTemplate"`
		DatasourceTemplate  string   `json:"datasourceTemplate"`
	} `json:"customManagers"`
}

func loadRenovateConfig(t *testing.T) renovateConfig {
	t.Helper()
	var config renovateConfig
	if err := json.Unmarshal([]byte(readRepoFile(t, "renovate.json")), &config); err != nil {
		t.Fatalf("renovate.json: %v", err)
	}
	return config
}

// renovateSettings is what the rules that match an update combine to.
type renovateSettings struct {
	automerge, age, undated, group, size, commit, branches, prs string
}

// effective combines the rules that match the update, the later over the earlier, as Renovate does. An undated version waits for good
// unless a rule says otherwise: timestamp-required is Renovate's default.
func (c renovateConfig) effective(u renovateUpdate) renovateSettings {
	s := renovateSettings{automerge: "false", age: "null", undated: `"timestamp-required"`, group: "null"}
	for _, rule := range c.PackageRules {
		if !rule.matches(u) {
			continue
		}
		for _, setting := range []struct {
			value    json.RawMessage
			combined *string
		}{
			{rule.Automerge, &s.automerge},
			{rule.MinimumReleaseAge, &s.age},
			{rule.Undated, &s.undated},
			{rule.GroupName, &s.group},
			{rule.GroupSize, &s.size},
			{rule.SemanticCommitType, &s.commit},
			{rule.BranchLimit, &s.branches},
			{rule.PRLimit, &s.prs},
		} {
			if setting.value != nil {
				*setting.combined = string(setting.value)
			}
		}
	}
	return s
}

// TestAutomergedGoModulesAndActionsWaitSevenDays holds the owner's waiting time (ADR-130, 2026-12-23): a Go module or a GitHub Action
// that merges without a review waits until the version is seven days old, and Renovate opens no branch before that. Renovate merges
// every rule that matches an update, the later over the earlier, so the updates are checked against the rules combined: Syft and
// Grype match the rule of the Go modules too, and are still proposed on the day of their release.
func TestAutomergedGoModulesAndActionsWaitSevenDays(t *testing.T) {
	config := loadRenovateConfig(t)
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
		return renovateUpdate{"gomod", "go", depType, "go.mod", name, updateType, "v1.0.0"}
	}
	analyser := func(name, updateType string) renovateUpdate {
		return renovateUpdate{"gomod", "go", "require", "cmd/quader-grype/go.mod", name, updateType, "v1.0.0"}
	}
	action := func(updateType string) renovateUpdate {
		return renovateUpdate{"github-actions", "github-tags", "action", ".github/workflows/release.yml", "actions/checkout", updateType, "v7"}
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
	} {
		got := config.effective(c.update)
		if got.automerge != c.automerge || got.age != c.age {
			t.Errorf("%+v: the rules combine to automerge %s, minimumReleaseAge %s; want %s, %s", c.update, got.automerge, got.age, c.automerge, c.age)
		}
		if got.undated != `"timestamp-required"` {
			t.Errorf("%+v: the rules combine to minimumReleaseAgeBehaviour %s: an undated version has to wait", c.update, got.undated)
		}
	}
}

// renovatePin is one pin a custom manager of renovate.json reads: the name of its line in tools/versions.env, else its file.
type renovatePin struct {
	pin    string
	update renovateUpdate
}

// pins reads the files with the custom managers of renovate.json, so a new pin is checked as soon as Renovate reads it.
func (c renovateConfig) pins(t *testing.T, files ...string) []renovatePin {
	t.Helper()
	line := regexp.MustCompile(`(?m)^([A-Z0-9_]+)=`)
	var pins []renovatePin
	for _, file := range files {
		text := readRepoFile(t, file)
		for _, m := range c.CustomManagers {
			if !slices.ContainsFunc(m.ManagerFilePatterns, func(p string) bool { return renovatePattern(p, file) }) {
				continue
			}
			for _, expression := range m.MatchStrings {
				re := regexp.MustCompile(expression)
				for _, match := range re.FindAllStringSubmatch(text, -1) {
					p := renovatePin{file, renovateUpdate{manager: "custom.regex", datasource: m.DatasourceTemplate, file: file, name: m.DepNameTemplate}}
					if name := line.FindStringSubmatch(match[0]); name != nil {
						p.pin = name[1]
					}
					for i, group := range re.SubexpNames() {
						switch group {
						case "datasource":
							p.update.datasource = match[i]
						case "depName":
							p.update.name = match[i]
						case "currentValue":
							p.update.current = match[i]
						}
					}
					pins = append(pins, p)
				}
			}
		}
	}
	return pins
}

// TestTheGoVersionAndThePinsWaitSevenDays holds the owner's second answer of the same day: the Go version and every pin of
// tools/versions.env wait as well, but Syft's two, which move at once (2026-12-26). The copies of these pins in the chart's values and the Docker Compose setup wait with them, because chart tests
// refuse a copy that differs; Quader's own image in the Compose setup is no such pin. A pin without a release date moves at once (his
// third answer), a Go version without one waits. The two PostgreSQL images, which make versions-check holds to one version, are one
// group, so that an update of one never holds the other pins back.
func TestTheGoVersionAndThePinsWaitSevenDays(t *testing.T) {
	config := loadRenovateConfig(t)
	updates := []renovateUpdate{{manager: "gomod", datasource: "golang-version", depType: "golang", file: "go.mod", name: "go"}}
	for _, p := range config.pins(t, "go.mod", "tools/versions.env", "deploy/helm/quader/values.yaml", "deploy/compose/compose.yaml") {
		updates = append(updates, p.update)
	}
	composeImage := regexp.MustCompile(`(?m)^\s+image: ([a-z0-9./_-]+):([A-Za-z0-9._-]+)@sha256:`)
	for _, match := range composeImage.FindAllStringSubmatch(readRepoFile(t, "deploy/compose/compose.yaml"), -1) {
		updates = append(updates, renovateUpdate{
			manager: "docker-compose", datasource: "docker", file: "deploy/compose/compose.yaml", name: match[1], current: match[2],
		})
	}

	if config.Undated != "" {
		t.Errorf("minimumReleaseAgeBehaviour is %q for the whole file; only the rule of the pins sets it", config.Undated)
	}
	naming := 0
	for _, rule := range config.PackageRules {
		if rule.Undated != nil {
			naming++
		}
	}
	if naming != 1 {
		t.Errorf("%d rules set minimumReleaseAgeBehaviour, want the rule of the pins alone", naming)
	}

	seen := map[string]int{}
	for _, u := range updates {
		seen[u.file+" "+u.datasource]++
		age, undated := `"7 days"`, `"timestamp-optional"`
		if u.name == "docker.io/guidedtraffic/quader" {
			age, undated = "null", `"timestamp-required"`
		}
		if u.name == "anchore/syft" || u.name == "docker.io/anchore/syft" {
			age = "null"
		}
		if u.datasource == "golang-version" {
			undated = `"timestamp-required"`
		}
		postgres := u.name == "docker.io/library/postgres" || u.name == "ghcr.io/cloudnative-pg/postgresql"
		if postgres {
			seen[u.file+" "+u.name]++
		}
		for _, updateType := range []string{"major", "minor", "patch", "digest"} {
			u.updateType = updateType
			got := config.effective(u)
			if got.age != age || got.undated != undated {
				t.Errorf("%+v: the rules combine to minimumReleaseAge %s, minimumReleaseAgeBehaviour %s; want %s, %s", u, got.age, got.undated, age, undated)
			}
			if (got.group == `"PostgreSQL"`) != postgres {
				t.Errorf("%+v: the rules combine to the group %s; the group PostgreSQL is the two PostgreSQL images and nothing else", u, got.group)
			}
		}
	}
	for _, kind := range []string{
		"go.mod golang-version", "tools/versions.env docker", "tools/versions.env github-releases", "tools/versions.env go",
		"tools/versions.env gradle-version", "tools/versions.env helm", "tools/versions.env maven", "tools/versions.env nuget",
		"tools/versions.env pypi", "deploy/helm/quader/values.yaml docker", "deploy/compose/compose.yaml docker",
		"tools/versions.env docker.io/library/postgres", "tools/versions.env ghcr.io/cloudnative-pg/postgresql",
		"deploy/compose/compose.yaml docker.io/library/postgres",
	} {
		if seen[kind] == 0 {
			t.Errorf("no pin of the kind %q was read: this test checks nothing for it", kind)
		}
	}
}

// TestTheComposeSetupsQuaderReleaseMovesWithItsDigest holds how the Docker Compose setup's own image is kept current (Q-ARCH-1681): the
// custom manager reads version and digest of the default, and the update is a branch of its own that no limit holds back. In the group
// of the non-major updates it waited behind three open pull requests. Its commit is a chore: the file ships in no image and
// no chart, so it starts no release.
func TestTheComposeSetupsQuaderReleaseMovesWithItsDigest(t *testing.T) {
	const file, image = "deploy/compose/compose.yaml", "docker.io/guidedtraffic/quader"
	config, found := loadRenovateConfig(t), false
	for _, m := range config.CustomManagers {
		if !slices.ContainsFunc(m.ManagerFilePatterns, func(p string) bool { return renovatePattern(p, file) }) {
			continue
		}
		re := regexp.MustCompile(m.MatchStrings[0])
		match := re.FindStringSubmatch(readRepoFile(t, file))
		if match == nil || match[re.SubexpIndex("depName")] != image {
			t.Fatalf("%s reads %q in %s, want the default of QUADER_VERSION", m.MatchStrings[0], match, file)
		}
		found = true
		if i := re.SubexpIndex("currentDigest"); i < 0 || !strings.HasPrefix(match[i], "sha256:") {
			t.Errorf("%s reads no digest", m.MatchStrings[0])
		}
	}
	if !found {
		t.Fatalf("no custom manager of renovate.json reads %s", file)
	}
	for _, updateType := range []string{"minor", "patch", "digest"} {
		got := config.effective(renovateUpdate{
			manager: "custom.regex", datasource: "docker", file: file, name: image, current: "v0.441.0", updateType: updateType,
		})
		if got.automerge != "true" || got.commit != `"chore"` || got.group != `"Quader in the Compose setup"` || got.branches != "0" || got.prs != "0" {
			t.Errorf("%s: the rules combine to %+v, want a chore of a group of its own that merges by itself and waits behind no limit", updateType, got)
		}
	}
}
