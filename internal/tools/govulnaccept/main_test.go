package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const config = `{"config":{"protocol_version":"v1.0.0","scanner_name":"govulncheck","scanner_version":"v1.9.0","scan_level":"symbol","scan_mode":"source"}}`

// symbol, pkg and mod are govulncheck's findings of one advisory at its three levels; fixed is the fixed version, empty for none.
func symbol(id, fixed string) string {
	return fmt.Sprintf(`{"finding":{"osv":%q,"fixed_version":%q,"trace":[{"module":"example.com/ar","version":"v0.1.0","package":"example.com/ar","function":"Read","receiver":"*Reader"},{"module":"example.com/m","package":"example.com/m","function":"main"}]}}`, id, fixed)
}

func pkg(id string) string {
	return fmt.Sprintf(`{"finding":{"osv":%q,"trace":[{"module":"example.com/ar","version":"v0.1.0","package":"example.com/ar"}]}}`, id)
}

// repo writes a repository of one module m with the given list and a security page that holds H-1's heading.
func repo(t *testing.T, list string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "m"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "page.md"), []byte("# Page\n\n## What this does not cover\n\n### H-1 · A gap\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if list != "" {
		if err := os.WriteFile(filepath.Join(root, "m", AcceptedFile), []byte(list), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const oneEntry = "accepted:\n  - id: GO-2026-1\n    gap: H-1\n    page: docs/page.md\n    statement: no fix, not reached\n"

func check(t *testing.T, root string, lines ...string) (accepted, problems []string) {
	t.Helper()
	accepted, problems, err := Check(root, "m", strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return accepted, problems
}

// The gate of govulncheck over a module other than the main one fails as govulncheck does on a called advisory, passes one that is
// accepted while it has no fix, and fails again once it has one or is no longer called. Unit, milliseconds, a few hundred bytes each.
func TestAnAcceptedAdvisoryPassesOnlyWhileItIsCalledAndHasNoFix(t *testing.T) {
	cases := []struct {
		name, list string
		lines      []string
		accepted   int
		problem    string
	}{
		{"accepted, called, no fix", oneEntry, []string{config, pkg("GO-2026-1"), symbol("GO-2026-1", "")}, 1, ""},
		{"called, not accepted", "", []string{config, symbol("GO-2026-2", "")}, 0, "GO-2026-2 is called in example.com/ar@v0.1.0 and has no fix"},
		{"called, not accepted, with a fix", "", []string{config, symbol("GO-2026-2", "v0.2.0")}, 0, "it is fixed in example.com/ar@v0.2.0"},
		{"accepted, and a fix appears", oneEntry, []string{config, symbol("GO-2026-1", "v0.2.0")}, 0, "has a fix now, example.com/ar@v0.2.0"},
		{"accepted, no longer called", oneEntry, []string{config, pkg("GO-2026-1")}, 0, "no longer finds it called"},
		{"imported, not called, not accepted", "", []string{config, pkg("GO-2026-3")}, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			accepted, problems := check(t, repo(t, c.list), c.lines...)
			if len(accepted) != c.accepted {
				t.Errorf("accepted %v, want %d", accepted, c.accepted)
			}
			got := strings.Join(problems, "\n")
			if c.problem == "" && got != "" || !strings.Contains(got, c.problem) {
				t.Errorf("problems %q, want one with %q", got, c.problem)
			}
		})
	}
}

// An entry names an advisory, a gap whose heading the page holds, and why; an output that is not govulncheck's complete one is refused.
func TestAnEntryNamesItsGapAndAnIncompleteOutputIsRefused(t *testing.T) {
	for list, want := range map[string]string{
		"accepted:\n  - id: CVE-2026-1\n    gap: H-1\n    page: docs/page.md\n    statement: x\n":    "no advisory of the Go vulnerability database",
		"accepted:\n  - id: GO-2026-1\n    page: docs/page.md\n    statement: x\n":                   "gap (H-<n>) and page",
		"accepted:\n  - id: GO-2026-1\n    gap: H-1\n    page: docs/page.md\n":                       "statement",
		"accepted:\n  - id: GO-2026-1\n    gap: H-2\n    page: docs/page.md\n    statement: x\n":     "has no heading of H-2",
		oneEntry + "  - id: GO-2026-1\n    gap: H-1\n    page: docs/page.md\n    statement: again\n": "listed twice",
	} {
		_, problems := check(t, repo(t, list), config, symbol("GO-2026-1", ""))
		if !strings.Contains(strings.Join(problems, "\n"), want) {
			t.Errorf("list %q: problems %v, want one with %q", list, problems, want)
		}
	}
	if _, _, err := Check(repo(t, "accepted:\n  - id: GO-2026-1\n    reason: x\n"), "m", strings.NewReader(config)); err == nil {
		t.Error("a list with an unknown field was read")
	}
	for _, out := range []string{"", symbol("GO-2026-1", ""), strings.Replace(config, `"symbol"`, `"module"`, 1)} {
		if _, _, err := Check(repo(t, ""), "m", strings.NewReader(out)); err == nil {
			t.Errorf("the output %q passed", out)
		}
	}
}

// The repository's own lists are complete: every entry names a gap whose heading is on its page. A list may be empty: an advisory
// that has a fix is fixed, so a list holds entries only while one has none.
func TestTheRepositorysAcceptedAdvisoriesNameTheirGaps(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	lists, err := filepath.Glob(filepath.Join(root, "cmd", "*", AcceptedFile))
	if err != nil || len(lists) == 0 {
		t.Fatalf("no %s below cmd: %v", AcceptedFile, err)
	}
	for _, l := range lists {
		module, err := filepath.Rel(root, filepath.Dir(l))
		if err != nil {
			t.Fatal(err)
		}
		entries, problems, err := readList(root, module)
		if err != nil || len(problems) > 0 {
			t.Errorf("%s: %d entries, problems %v, error %v", l, len(entries), problems, err)
		}
	}
}
