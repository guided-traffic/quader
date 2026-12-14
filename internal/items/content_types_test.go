package items

import (
	"slices"
	"strings"
	"testing"
)

// TestR_GENERIC_017_TheGuessIsAClosedListOfText: a file deployed without a type gets one from the extension of its name for the
// common text types, compared without case; nothing a browser renders or runs is guessed, and an unknown name gets none. The guess
// is the table of R-OPS-034, whose own part holds archives and packages besides text (Q-OPS-486).
func TestR_GENERIC_017_TheGuessIsAClosedListOfText(t *testing.T) {
	types := NewContentTypes(nil)
	for in, want := range map[string]string{
		"README.md": "text/markdown", "docs/guide.MARKDOWN": "text/markdown", "notes.txt": "text/plain", "build/output.log": "text/plain",
		"a.json": "application/json", "values.yaml": "application/yaml", "ci.YML": "application/yaml", "Cargo.toml": "application/toml",
		"table.csv": "text/csv",
		// Never guessed: a browser renders or runs them.
		"index.html": "", "page.htm": "", "evil.svg": "", "feed.xml": "", "app.js": "", "app.mjs": "", "style.css": "", "doc.pdf": "",
		"photo.png": "", "page.xhtml": "",
		// No extension, the extension of a folder, an unknown one.
		"README": "", "dir.md/file": "", "installer.msi": "",
	} {
		if got := types.Lookup(in); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR_OPS_034_TheTableHoldsNoTypeABrowserRendersOrRuns: Quader's own part of the table is text and archives; an operator's
// override adds a suffix or replaces one, and is the only way to a type a browser renders (Q-OPS-486).
func TestR_OPS_034_TheTableHoldsNoTypeABrowserRendersOrRuns(t *testing.T) {
	passive := []string{
		"application/json", "application/yaml", "application/toml", "application/gzip", "application/x-tar", "application/zip",
		"application/java-archive", "application/x-bzip2", "application/x-xz", "application/zstd", "application/x-7z-compressed",
		"application/vnd.debian.binary-package", "application/x-rpm", "application/pgp-signature",
	}
	for ext, mt := range NewContentTypes(nil).suffixes() {
		if !strings.HasPrefix(mt, "text/") && !slices.Contains(passive, mt) {
			t.Errorf("%s is %s, which is neither text nor an archive", ext, mt)
		}
		if strings.Contains(mt, "html") || strings.Contains(mt, "xml") || strings.Contains(mt, "script") || strings.Contains(mt, "css") ||
			strings.HasPrefix(mt, "image/") || mt == "application/pdf" {
			t.Errorf("%s is %s, which a browser renders or runs", ext, mt)
		}
	}
}

// TestR_OPS_034_TheLongestSuffixWins: the table is looked up by the last segment of a path, by its longest matching suffix, without
// case; an override replaces a built-in suffix and adds new ones.
func TestR_OPS_034_TheLongestSuffixWins(t *testing.T) {
	types := NewContentTypes(map[string]string{".sbom.json": "application/vnd.cyclonedx+json", ".MJS": "text/javascript", ".txt": "text/plain; charset=utf-8"})
	for in, want := range map[string]string{
		"@acme/ui/-/ui-2.4.0.tgz": "application/gzip", "dist/a-1.0.tar.gz": "application/gzip", "pkg/A.1.0.0.NUPKG": "application/zip",
		"out/app.sbom.json": "application/vnd.cyclonedx+json", "out/app.json": "application/json", "sbom.json": "application/json",
		"web/app.mjs": "text/javascript", "notes.txt": "text/plain; charset=utf-8", "archive.tar.gz/inner": "", ".bashrc": "",
	} {
		if got := types.Lookup(in); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR_OPS_034_AStoredTypeWinsUnlessItSaysNothing: a raw download and a file's description carry the type the deploy stored; a file stored without one or
// as application/octet-stream (npm's tarballs, NuGet's packages) takes the table's type for its name, and an unknown name stays
// application/octet-stream (Q-OPS-487).
func TestR_OPS_034_AStoredTypeWinsUnlessItSaysNothing(t *testing.T) {
	types := NewContentTypes(nil)
	for _, c := range []struct{ path, stored, want string }{
		{"README.md", "text/plain", "text/plain"},
		{"README.md", "", "text/markdown"},
		{"@acme/ui/-/ui-2.4.0.tgz", "application/octet-stream", "application/gzip"},
		{"index.html", "", "application/octet-stream"},
		{"tool.bin", "application/octet-stream", "application/octet-stream"},
	} {
		if got := types.Served(c.path, c.stored); got != c.want {
			t.Errorf("Served(%q stored as %q) = %q, want %q", c.path, c.stored, got, c.want)
		}
	}
	var none *ContentTypes
	if got := none.Served("README.md", ""); got != "text/markdown" {
		t.Errorf("a nil table: Served = %q, want Quader's own part", got)
	}
}
