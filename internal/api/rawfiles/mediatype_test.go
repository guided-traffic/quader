package rawfiles

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
)

// TestR_GENERIC_017_AFormsTypeIsNoFilesType: wget and PowerShell put the type of a form on a body they were not given a type for;
// such a deploy stores none.
func TestR_GENERIC_017_AFormsTypeIsNoFilesType(t *testing.T) {
	for _, v := range []string{"application/x-www-form-urlencoded", "Application/X-WWW-Form-Urlencoded; charset=utf-8"} {
		r := httptest.NewRequest("PUT", "/files/it/r/a", nil)
		r.Header.Set("Content-Type", v)
		if got, err := mediaType(r); err != nil || got != "" {
			t.Errorf("mediaType(%q) = %q, %v", v, got, err)
		}
	}
}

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

// TestR_OPS_034_AStoredTypeWinsUnlessItSaysNothing: a raw download carries the type the deploy stored; a file stored without one or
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
		if got := types.served(items.Item{Path: c.path, MediaType: c.stored}); got != c.want {
			t.Errorf("served(%q stored as %q) = %q, want %q", c.path, c.stored, got, c.want)
		}
	}
}

func TestR_STOR_007_TheStoredMediaTypeIsParsedAndNormalised(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"application/octet-stream", "", true}, // names no type: the table's for the name is stored (Q-OPS-487)
		{"Text/HTML; Charset=UTF-8", "text/html; charset=UTF-8", true},
		{`text/plain; name="a b"`, `text/plain; name="a b"`, true},
		{"not a media type", "", false},
		{"text/html; <script>", "", false},
		{"text/html;;", "", false},
	} {
		t.Run("R-STOR-007 "+c.in, func(t *testing.T) {
			r := httptest.NewRequest("PUT", "/files/it/r/a", nil)
			r.Header.Set("Content-Type", c.in)
			got, err := mediaType(r)
			if c.ok != (err == nil) || got != c.want {
				t.Fatalf("mediaType(%q) = %q, %v", c.in, got, err)
			}
		})
	}
}
