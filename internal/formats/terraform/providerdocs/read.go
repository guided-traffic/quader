// Package providerdocs reads the documentation of a Terraform provider version from the archive a publish carries (formats/terraform.md
// R-TF-023, Q-TF-76, Q-TF-77): a gzip-compressed tar archive of the provider's docs/ folder as tfplugindocs writes it and the public
// registries read it, or of the legacy website/docs/ folder. It is a leaf: the publish reads the archive as it arrives, the reindex reads
// the stored archive again, and both get the same pages. The archive is untrusted input: every entry passes the bounded reader of
// internal/formats/untrusted, links, absolute names and names that leave the archive are refused, and only the known folders and
// Markdown files are taken; every other file is counted and passed over.
package providerdocs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of one archive (R-TF-023). hashicorp/aws 6.75.0 has 2,786 pages on registry.terraform.io (2026-12-11), so MaxPages leaves
// room for the largest provider; a page is cut where the public registries cut it (500 KB); a file above MaxFileBytes is refused.
const (
	// MaxArchiveBytes bounds the archive as it is uploaded.
	MaxArchiveBytes = 64 << 20
	// MaxEntries bounds the entries of the archive, directories and passed-over files included.
	MaxEntries = 10_000
	// MaxPages bounds the pages kept.
	MaxPages = 5_000
	// MaxPageBytes is where a page's Markdown is cut.
	MaxPageBytes = 500_000
	// MaxFileBytes bounds one Markdown file of the archive.
	MaxFileBytes = 16 << 20
	// MaxBytes bounds the Markdown read of the whole archive.
	MaxBytes = 64 << 20
	// MaxDepth bounds the segments of an entry's name.
	MaxDepth = 16
	// The bounds of the front matter's values.
	maxTitleBytes       = 512
	maxSubcategoryBytes = 256
	maxDescriptionBytes = 4096
	maxFrontMatterBytes = 16 << 10
)

// Limits are the bounds of the untrusted reader.
var Limits = untrusted.Limits{
	Entries: MaxEntries, UncompressedBytes: MaxBytes, StreamBytes: 1 << 30, ManifestEntryBytes: MaxFileBytes,
}

// The two layouts the public registries read (the registry's provider documentation page, read on 2026-12-11): the folder docs/ with
// Markdown files *.md, and the legacy folder website/docs/ with *.html.markdown or *.html.md, whose resources and data sources lie in r/
// and d/.
const (
	rootModern = "docs/"
	rootLegacy = "website/docs/"
)

// kindOf is the kind of the pages of a folder below the root: the folders of docs/ are named after their kind; the legacy layout names
// its resources and data sources r/ and d/.
func kindOf(folder string, legacy bool) (string, bool) {
	switch folder {
	case "r":
		return rows.DocResources, legacy
	case "d":
		return rows.DocDataSources, legacy
	case "resources", "data-sources":
		return folder, !legacy
	case rows.DocGuides, rows.DocEphemeralResources, rows.DocListResources, rows.DocActions, rows.DocFunctions:
		return folder, true
	}
	return "", false
}

// stemOf cuts the extension of a page off a file name: .md in docs/, .html.markdown or .html.md in website/docs/.
func stemOf(file string, legacy bool) (string, bool) {
	if !legacy {
		return strings.CutSuffix(file, ".md")
	}
	if stem, ok := strings.CutSuffix(file, ".html.markdown"); ok {
		return stem, true
	}
	return strings.CutSuffix(file, ".html.md")
}

// slugWord is the grammar of a page's name: the file name without its extension and without the provider's prefix.
var slugWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// Read reads the documentation of a provider version from a gzip-compressed tar archive (R-TF-023). The pages of docs/ are taken; the
// pages of website/docs/ only when docs/ holds none, as the registry prefers docs/. An archive that is no gzip-compressed tar archive, an
// entry that is a link, a device, an absolute name, a name that leaves the archive or is nested deeper than MaxDepth, or an archive that
// holds no page answers a refusal (422, untrusted.IsRefused); a bound crossed answers untrusted.TooLarge (413).
func Read(ctx context.Context, r io.Reader) (rows.DocSet, error) {
	ctx, cancel := Limits.Context(ctx)
	defer cancel()
	t := untrusted.NewTarGz(ctx, r, Limits)
	defer t.Close()
	var modern, legacy []rows.DocPage
	ignored, total := 0, int64(0)
	seen := map[string]bool{}
	for {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rows.DocSet{}, err
		}
		name, err := entryName(e.Name, e.Dir)
		if err != nil {
			return rows.DocSet{}, err
		}
		if e.Dir {
			continue
		}
		kind, slug, legacyPage, ok := classify(name)
		key := fmt.Sprintf("%t/%s/%s", legacyPage, kind, slug)
		if !ok || seen[key] {
			ignored++ // a file that is no page, or the second file of a page (x.html.md beside x.html.markdown)
			continue
		}
		seen[key] = true
		if len(modern)+len(legacy) == MaxPages {
			return rows.DocSet{}, untrusted.TooLarge(fmt.Sprintf("the documentation holds more than %d pages", MaxPages))
		}
		body, err := t.ReadEntry(MaxFileBytes)
		if err != nil {
			return rows.DocSet{}, err
		}
		if total += int64(len(body)); total > MaxBytes {
			return rows.DocSet{}, untrusted.TooLarge(fmt.Sprintf("the documentation's Markdown is larger than %d bytes", MaxBytes))
		}
		p := Page(kind, slug, body)
		if legacyPage {
			legacy = append(legacy, p)
		} else {
			modern = append(modern, p)
		}
	}
	pages := modern
	if len(modern) == 0 {
		pages = legacy
	} else {
		ignored += len(legacy)
	}
	if len(pages) == 0 {
		return rows.DocSet{}, untrusted.Refused("The documentation archive holds no page: a page is docs/index.md or a Markdown file " +
			"docs/<guides|resources|data-sources|ephemeral-resources|list-resources|actions|functions>/<name>.md, or the same below " +
			"website/docs/ with r/ and d/ and the extension .html.markdown or .html.md.")
	}
	Sort(pages)
	return rows.DocSet{Source: rows.DocSourcePublish, Pages: pages, Ignored: ignored}, nil
}

// Sort orders pages as the index lists them: by kind in the order of rows.DocKinds, then by name.
func Sort(pages []rows.DocPage) {
	slices.SortStableFunc(pages, func(a, b rows.DocPage) int {
		if d := rows.DocKindOrder(a.Kind) - rows.DocKindOrder(b.Kind); d != 0 {
			return d
		}
		return strings.Compare(a.Slug, b.Slug)
	})
}

// classify names the page a file of the archive is: its kind, its name and whether it is of the legacy layout. ok is false for a file
// that is no page.
func classify(name string) (kind, slug string, legacy, ok bool) {
	rest, found := strings.CutPrefix(name, rootModern)
	if !found {
		if rest, found = strings.CutPrefix(name, rootLegacy); !found {
			return "", "", false, false
		}
		legacy = true
	}
	dir, file := path.Split(rest)
	stem, ok := stemOf(file, legacy)
	if !ok || !slugWord.MatchString(stem) {
		return "", "", false, false
	}
	if dir == "" {
		if stem != "index" {
			return "", "", false, false
		}
		return rows.DocOverview, "index", legacy, true
	}
	kind, ok = kindOf(strings.TrimSuffix(dir, "/"), legacy)
	return kind, stem, legacy, ok
}

// entryName checks one name of the archive: a relative name that stays inside the archive, without a backslash, a NUL or a control
// character, at most MaxDepth segments. The leading "./" that tar writes is dropped; a directory's trailing slash is too.
func entryName(raw string, dir bool) (string, error) {
	name := strings.TrimPrefix(raw, "./")
	if dir {
		name = strings.TrimSuffix(name, "/")
	}
	switch {
	case name == "" && dir:
		return "", nil
	case name == "":
		return "", untrusted.Refused("An entry of the documentation archive has no name.")
	case strings.HasPrefix(name, "/"):
		return "", untrusted.Refused("The entry " + quote(raw) + " of the documentation archive has an absolute name.")
	case strings.ContainsAny(name, "\\\x00") || hasControl(name):
		return "", untrusted.Refused("The entry " + quote(raw) + " of the documentation archive has a backslash or a control character in its name.")
	}
	seg := strings.Split(name, "/")
	if slices.Contains(seg, "..") {
		return "", untrusted.Refused("The entry " + quote(raw) + " of the documentation archive leaves the archive (a \"..\" segment).")
	}
	if len(seg) > MaxDepth {
		return "", untrusted.Refused(fmt.Sprintf("The entry %s of the documentation archive is nested deeper than %d folders.", quote(raw), MaxDepth))
	}
	if path.Clean(name) != name {
		return "", untrusted.Refused("The entry " + quote(raw) + " of the documentation archive has an empty or \".\" segment.")
	}
	return name, nil
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func quote(s string) string {
	if len(s) > 64 {
		s = s[:64] + "..."
	}
	return "\"" + strings.ToValidUTF8(s, "?") + "\""
}

// Page makes the page of one Markdown file: its front matter's page_title, subcategory and description, each cut at its bound, and the
// Markdown after the front matter, cut at MaxPageBytes on a character's start. The page and each value, whose escapes the front matter's
// reader decodes, are text a column takes (columnText).
func Page(kind, slug string, raw []byte) rows.DocPage {
	fm, body := FrontMatter(columnText(string(raw)))
	p := rows.DocPage{
		Kind: kind, Slug: slug,
		Title:       cut(oneLine(columnText(fm["page_title"])), maxTitleBytes),
		Subcategory: cut(oneLine(columnText(fm["subcategory"])), maxSubcategoryBytes),
		Description: cut(strings.TrimSpace(columnText(fm["description"])), maxDescriptionBytes),
	}
	p.Body, p.Truncated = cutBody(body)
	return p
}

// columnText replaces what a text column does not hold: bytes that are no UTF-8, and a NUL. Every text of a page and of an index passes it
// after it is decoded and before it is cut (Q-TF-51480).
func columnText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
}

func cutBody(s string) (string, bool) {
	if len(s) <= MaxPageBytes {
		return s, false
	}
	return cut(s, MaxPageBytes), true
}

// cut cuts s at n bytes on a character's start.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
