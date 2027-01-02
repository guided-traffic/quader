package ciworkflows

import (
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// requirementCode is a requirement, decision or exit criterion code in either spelling, also after a prefix such as Fuzz: R-ARCH-028,
// FuzzR_NUGET_005, Q-ARCH-457, (E0.1).
var requirementCode = regexp.MustCompile(`(?:^|[^A-Z0-9])[RQ][-_][A-Z]{2,}[-_][0-9]+|\(E[0-9]+(\.[0-9]+)?\)`)

// codeIn is the first code in s, without the character before it, or "".
func codeIn(s string) string {
	m := requirementCode.FindString(s)
	if i := strings.IndexAny(m, "RQ("); i > 0 {
		return m[i:]
	}
	return m
}

// matrixRef is a matrix value a job's name takes in: ${{ matrix.<key> }}.
var matrixRef = regexp.MustCompile(`\$\{\{\s*matrix\.([A-Za-z0-9_-]+)\s*\}\}`)

// matrixValues returns every scalar value the matrix gives key, from its list and from its include entries.
func matrixValues(strategy yaml.Node, key string) []string {
	var s struct {
		Matrix map[string]yaml.Node `yaml:"matrix"`
	}
	if strategy.Decode(&s) != nil {
		return nil
	}
	var out []string
	if n, ok := s.Matrix[key]; ok && n.Kind == yaml.SequenceNode {
		for _, v := range n.Content {
			out = append(out, v.Value)
		}
	}
	if n, ok := s.Matrix["include"]; ok && n.Kind == yaml.SequenceNode {
		for _, entry := range n.Content {
			var m map[string]any
			if entry.Decode(&m) == nil {
				if v, ok := m[key]; ok {
					if str, ok := v.(string); ok {
						out = append(out, str)
					}
				}
			}
		}
	}
	return out
}

// matrixScalars returns every scalar value of the matrix.
func matrixScalars(strategy yaml.Node) []string {
	var s struct {
		Matrix yaml.Node `yaml:"matrix"`
	}
	if strategy.Decode(&s) != nil {
		return nil
	}
	var out []string
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			out = append(out, n.Value)
		}
		for i, c := range n.Content {
			if n.Kind != yaml.MappingNode || i%2 == 1 {
				walk(c)
			}
		}
	}
	walk(&s.Matrix)
	return out
}

// Job names say what they do, without requirement codes (owner, 2026-11-10; CLAUDE.md "Stage: CI and releases"): a job's name, and
// every matrix value it takes in or GitHub appends to it (a name without an expression), carries none. The fuzz legs of the closing run were named after targets such as
// FuzzR_NUGET_005_Nuspec, so their job and artifact names carried codes (G3-24 of the triage of 2026-11-23).
func TestNoJobNameCarriesARequirementCode(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		for id, j := range w.Jobs {
			if m := codeIn(j.Name); m != "" {
				t.Errorf("%s job %s is named %q, with the code %s", file, id, j.Name, m)
			}
			for _, ref := range matrixRef.FindAllStringSubmatch(j.Name, -1) {
				for _, v := range matrixValues(j.Strategy, ref[1]) {
					if m := codeIn(v); m != "" {
						t.Errorf("%s job %s is named %q, and its matrix value %q carries the code %s", file, id, j.Name, v, m)
					}
				}
			}
			if !strings.Contains(j.Name, "${{") {
				for _, v := range matrixScalars(j.Strategy) {
					if m := codeIn(v); m != "" {
						t.Errorf("%s job %s is named %q, and GitHub appends its matrix value %q with the code %s", file, id, j.Name, v, m)
					}
				}
			}
			for _, s := range j.Steps {
				if m := codeIn(s.Name); m != "" && !strings.Contains(s.Name, "${{") {
					t.Errorf("%s job %s step %q carries the code %s", file, id, s.Name, m)
				}
			}
		}
	}
}

// No job in GitHub's list of a run is named by a placeholder: GitHub evaluates a job's condition before it expands the matrix, so a
// skipped matrix job is listed once, under its name as written ("e2e (${{ matrix.set }})"). A job that a condition can skip therefore has
// no expression in its name; !cancelled() alone skips a job only in a cancelled run. GitHub appends every matrix value to such a name, so
// its matrix has one dimension, the set, and a leg is "e2e (<set>)" and not "e2e (<set>, <port>, true)". Milliseconds, the workflow files only.
func TestAJobAConditionCanSkipHasNoExpressionInItsName(t *testing.T) {
	t.Parallel()
	conditional := 0
	for file, w := range loadWorkflows(t) {
		for id, j := range w.Jobs {
			if cond := strings.TrimSpace(j.If); cond == "" || cond == "${{ !cancelled() }}" {
				continue
			}
			conditional++
			if strings.Contains(j.Name, "${{") {
				t.Errorf("%s job %s is named %q and runs if %q: skipped, it is listed under that text; write the name without an expression", file, id, j.Name, j.If)
			}
			var s struct {
				Matrix map[string]yaml.Node `yaml:"matrix"`
			}
			if j.Strategy.IsZero() {
				continue
			}
			if err := j.Strategy.Decode(&s); err != nil {
				t.Fatalf("%s job %s: %v", file, id, err)
			}
			if _, rows := s.Matrix["include"]; rows || len(s.Matrix) != 1 {
				t.Errorf("%s job %s has a matrix of more than one dimension, whose values GitHub appends to its name %q; look them up by the one", file, id, j.Name)
			}
		}
	}
	if conditional < 50 {
		t.Fatalf("only %d jobs with a condition found; the test reads the workflows wrongly", conditional)
	}
}
