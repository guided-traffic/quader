package docgen

import (
	"fmt"
	"strings"
	"testing"
)

// TestR_ANS_031_TheGeneratorKeepsNoMoreThanItsBudget: everything the generator keeps of an archive (sidecar YAML, root and docs/ Markdown,
// role READMEs and argument specs, changelogs whose names differ only in case, and the literals of the sources) is reserved against one
// budget before it is read, so what it holds never passes the budget, whatever the number of members; a member that does not fit is not
// read and leaves a warning, a source that does not fit is listed without documentation, and the build still succeeds. The reader's
// measurement (200 root files of 512 KiB held 103 MiB, 150 sidecars of 2 MiB held 312 MiB) rebuilt with members of kilobytes against a budget
// of 64 KiB. Unit, milliseconds.
func TestR_ANS_031_TheGeneratorKeepsNoMoreThanItsBudget(t *testing.T) {
	lim := DefaultLimits()
	lim.Held, lim.File, lim.Source = 64<<10, 4<<10, 8<<10
	g := NewGenerator(t.Context(), lim)
	members := map[string]string{}
	add := func(p string, n int, body string) {
		members[p] = body + strings.Repeat("x", max(n-len(body), 0))
	}
	for i := range 200 {
		add(fmt.Sprintf("NOTES_%03d.md", i), 4<<10, "# notes\n")
		add(fmt.Sprintf("docs/page_%03d.md", i), 4<<10, "# page\n")
	}
	for i := range 150 {
		add(fmt.Sprintf("plugins/modules/m%03d.yml", i), 8<<10, "DOCUMENTATION:\n  short_description: x\n#")
		add(fmt.Sprintf("plugins/modules/m%03d.py", i), 8<<10, "DOCUMENTATION = '''\nshort_description: m\n'''\n#")
		add(fmt.Sprintf("roles/r%03d/README.md", i), 4<<10, "# role\n")
		add(fmt.Sprintf("roles/r%03d/meta/argument_specs.yml", i), 4<<10, "argument_specs: {}\n#")
	}
	for i := range 64 {
		name := []byte("changelog.md")
		for j := range 6 {
			if i&(1<<j) != 0 {
				name[j] -= 'a' - 'A'
			}
		}
		add(string(name), 4<<10, "# changes\n")
	}
	var top int64
	for p, body := range members {
		n, ok := g.Wants(p, int64(len(body)))
		if !ok {
			continue
		}
		g.Take(p, []byte(body[:min(int64(len(body)), n)]))
		top = max(top, g.held)
		var kept int64
		for _, m := range []map[string][]byte{g.markdown, g.sidecars, g.roleDocs} {
			for _, b := range m {
				kept += int64(len(b))
			}
		}
		for p, b := range g.changelog.bodies {
			if _, shared := g.markdown[p]; !shared { // a changelog at the root is one slice in both
				kept += int64(len(b))
			}
		}
		for _, files := range g.roleSpecs {
			for _, b := range files {
				kept += int64(len(b))
			}
		}
		for _, it := range g.items {
			for _, l := range it.lits {
				kept += int64(len(l.text))
			}
		}
		if kept > lim.Held || g.held > lim.Held {
			t.Fatalf("after %s the generator holds %d bytes and reserved %d, more than its budget of %d", p, kept, g.held, lim.Held)
		}
	}
	if top < lim.Held-(8<<10) {
		t.Fatalf("the budget was never used: at most %d of %d", top, lim.Held)
	}
	set, err := g.Build("README.md", "acme.tools")
	if err != nil {
		t.Fatal(err)
	}
	exhausted := 0
	for _, w := range set.Warnings {
		if w.Code == CodeBudgetExhausted {
			exhausted++
		}
	}
	if exhausted == 0 || len(set.Entries) < 300 || !g.HasChangelog() {
		t.Fatalf("%d budget warnings, %d entries, changelog seen %v", exhausted, len(set.Entries), g.HasChangelog())
	}
}

// TestR_ANS_053_AChangelogReaderAloneKeepsABoundedShare: the reader a remote's fill uses keeps at most ChangelogHeld bytes, however many
// members spell a changelog's name in another case, and still says it saw a changelog. Unit, microseconds.
func TestR_ANS_053_AChangelogReaderAloneKeepsABoundedShare(t *testing.T) {
	r := NewChangelogReader(t.Context())
	wanted := 0
	for i := range 64 {
		name := []byte("CHANGELOG.MD")
		for j := range 6 {
			if i&(1<<j) != 0 {
				name[j] += 'a' - 'A'
			}
		}
		if _, ok := r.Wants(string(name), ChangelogSource); ok {
			wanted++
		}
	}
	if wanted != 4 || r.held > ChangelogHeld || !r.Seen() {
		t.Fatalf("%d members wanted, %d bytes reserved of %d, seen %v", wanted, r.held, ChangelogHeld, r.Seen())
	}
}
