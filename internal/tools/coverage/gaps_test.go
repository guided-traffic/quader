package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gapsReadmeFixture = `# Security architecture

## Gaps

Hand-written prose.

<!-- coverage-gen:begin gaps -->
| Page | Gap headings on the page |
|---|---|
| [old.md](old.md#what-this-does-not-cover) | [H-9](old.md#h-9--gone) |
<!-- coverage-gen:end gaps -->

## What this does not cover

Nothing of its own.
`

// gapsFixture writes a docs/security directory: two pages with gaps, one without, and the README with the marker pair.
func gapsFixture(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "security")
	files := map[string]string{
		"README.md": gapsReadmeFixture,
		"widgets.md": "# Widgets\n\n## Mechanism\n\n### Same\n\n## What this does not cover\n\n" +
			"- [H-3](../spec/widgets.md#h-3--a-spec-gap) is the spec's.\n\n" +
			"### H-20 · A widget `spins`\n\nText.\n\n```text\n### H-99 · In a fence\n```\n\n### H-4 · Same\n",
		"gadgets.md": "# Gadgets\n\n## What this does not cover\n\n### H-7 · Gadgets leak\n",
		"empty.md":   "# Empty\n\n## What this does not cover\n\nNone.\n",
	}
	for name, text := range extra {
		files[name] = text
	}
	for name, text := range files {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "README.md")
}

func mustGenerateGaps(t *testing.T, path string) string {
	t.Helper()
	out, errs, err := generateGaps(path)
	if err != nil || len(errs) > 0 {
		t.Fatalf("err %v, errors %v", err, errs)
	}
	return out
}

func TestGapsIndex(t *testing.T) {
	path := gapsFixture(t, nil)
	out := mustGenerateGaps(t, path)

	t.Run("E0.8 one row per page in file-name order, its own gap headings in page order, none for a page without", func(t *testing.T) {
		want := "<!-- coverage-gen:begin gaps -->\n| Page | Gap headings on the page |\n|---|---|\n" +
			"| [empty.md](empty.md#what-this-does-not-cover) | none |\n" +
			"| [gadgets.md](gadgets.md#what-this-does-not-cover) | [H-7](gadgets.md#h-7--gadgets-leak) |\n" +
			"| [widgets.md](widgets.md#what-this-does-not-cover) | [H-20](widgets.md#h-20--a-widget-spins), " +
			"[H-4](widgets.md#h-4--same) |\n<!-- coverage-gen:end gaps -->"
		if !strings.Contains(out, want) {
			t.Errorf("index:\n%s\nwant\n%s", out, want)
		}
	})
	t.Run("E0.8 the hand-written parts stay and a second run gives the same bytes", func(t *testing.T) {
		head, _, _ := strings.Cut(gapsReadmeFixture, "<!-- coverage-gen:begin gaps -->")
		_, tail, _ := strings.Cut(gapsReadmeFixture, "<!-- coverage-gen:end gaps -->")
		if !strings.HasPrefix(out, head) || !strings.HasSuffix(out, tail) {
			t.Errorf("the text around the markers changed:\n%s", out)
		}
		if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		if again := mustGenerateGaps(t, path); again != out {
			t.Errorf("a second run changed the page:\n%s", again)
		}
	})
	t.Run("E0.8 a row outside the generated part and a missing marker are errors", func(t *testing.T) {
		pages, _, err := loadGapPages(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		stray := out + "\n" + gapRows(out)["gadgets.md"] + "\n"
		if _, errs := renderGaps(pages, stray); len(errs) != 1 || !strings.Contains(errs[0], "stands outside the generated part") {
			t.Errorf("errors: %v", errs)
		}
		if _, errs := renderGaps(pages, strings.Replace(out, "<!-- coverage-gen:end gaps -->", "", 1)); len(errs) != 1 ||
			!strings.Contains(errs[0], `marker pair for block "gaps"`) {
			t.Errorf("errors: %v", errs)
		}
	})
}

func TestGapsRules(t *testing.T) {
	cases := []struct{ name, page, want string }{
		{
			"E0.8 a page without the section What this does not cover is an error",
			"# Bare\n\n## Mechanism\n",
			"docs/security/bare.md: the page has no section `## What this does not cover`",
		},
		{
			"E0.8 a gap heading outside the section What this does not cover is an error",
			"# Bare\n\n## Mechanism\n\n### H-30 · Misplaced\n\n## What this does not cover\n",
			"docs/security/bare.md:5: H-30 stands outside the section `What this does not cover`",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs, err := generateGaps(gapsFixture(t, map[string]string{"bare.md": tc.page}))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(errs, "\n"); !strings.Contains(got, tc.want) {
				t.Errorf("errors:\n%s\nwant %q", got, tc.want)
			}
		})
	}
}

func TestGapsCheck(t *testing.T) {
	good := mustGenerateGaps(t, gapsFixture(t, nil))
	rows := gapRows(good)
	missing := strings.Replace(good, rows["empty.md"]+"\n", "", 1)
	extra := strings.Replace(good, rows["empty.md"], rows["empty.md"]+"\n"+strings.ReplaceAll(rows["empty.md"], "empty.md", "gone.md"), 1)
	short := strings.Replace(good, ", [H-4](widgets.md#h-4--same)", "", 1)

	cases := []struct{ name, committed, want string }{
		{"E0.8 -check names a page without a row", missing, "docs/security/README.md: docs/security/empty.md has no row in the index of gaps"},
		{"E0.8 -check names a row without a page", extra, "docs/security/README.md: the index of gaps has a row for gone.md, which is no page"},
		{
			"E0.8 -check names a row that misses a heading of its page", short,
			"docs/security/README.md: the row of widgets.md no longer names the page's gap headings (docs/security/widgets.md)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(gapsDiff(tc.committed, good), "\n")
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "run `go run ./internal/tools/coverage`") {
				t.Errorf("got:\n%s\nwant a line %q and the command", got, tc.want)
			}
		})
	}
	t.Run("E0.8 -check passes on what the generator wrote", func(t *testing.T) {
		if d := gapsDiff(good, good); len(d) != 0 {
			t.Errorf("differences: %v", d)
		}
	})
}
