package repository

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/sidecar"
)

func TestCleanPath(t *testing.T) {
	ok := []struct {
		name, in string
		want     Cleaned
	}{
		{"plain file", "tools/widget.bin", Cleaned{Path: "tools/widget.bin"}},
		{"leading slash is the route's", "/tools/widget.bin", Cleaned{Path: "tools/widget.bin"}},
		{"trailing slash marks a folder", "a/b/", Cleaned{Path: "a/b", Folder: true}},
		{"root", "", Cleaned{Folder: true}},
		{"root slash", "/", Cleaned{Folder: true}},
		{"escapes decode once", "a%20b/c%2Bd", Cleaned{Path: "a b/c+d"}},
		{"an encoded slash becomes a separator", "@acme%2futil/-/util-1.0.tgz", Cleaned{Path: "@acme/util/-/util-1.0.tgz"}},
		{"double encoding stays one literal level", "a/%252e%252e", Cleaned{Path: "a/%2e%2e"}},
		{"case is kept", "Report.pdf", Cleaned{Path: "Report.pdf"}},
		{"dots inside names are names", "a/.hidden/b..c", Cleaned{Path: "a/.hidden/b..c"}},
		{"non-ASCII", "r%C3%A4ume/%E2%82%AC.txt", Cleaned{Path: "räume/€.txt"}},
	}
	for _, c := range ok {
		t.Run("R-GENERIC-002 R-ARCH-005 accepts "+c.name, func(t *testing.T) {
			got, err := CleanPath(c.in)
			if err != nil || got != c.want {
				t.Fatalf("CleanPath(%q) = %+v, %v; want %+v", c.in, got, err, c.want)
			}
		})
	}
	bad := map[string]string{
		"dot segment":             "a/./b",
		"dot-dot segment":         "a/../b",
		"encoded dot-dot":         "a/%2e%2e/x",
		"encoded dot-dot upper":   "a/%2E%2E/x",
		"encoded dot-dot slash":   "a%2f..%2fx",
		"empty segment":           "a//b",
		"leading empty segment":   "//a",
		"encoded leading slash":   "%2fa",
		"NUL":                     "a%00b",
		"encoded backslash":       "a%5Cb",
		"literal backslash":       `a\b`,
		"control character":       "a%0Ab",
		"DEL":                     "a%7Fb",
		"C1 control":              "a%C2%85b",
		"malformed escape":        "a%zzb",
		"truncated escape":        "a%2",
		"invalid UTF-8":           "a%FFb",
		"segment of 256 bytes":    strings.Repeat("a", 256),
		"path over the bound":     strings.Repeat("a/", MaxPathBytes/2) + "b",
		"only a dot":              ".",
		"only dot-dot with slash": "../",
	}
	for name, in := range bad {
		t.Run("R-GENERIC-002 R-ARCH-005 refuses "+name, func(t *testing.T) {
			_, err := CleanPath(in)
			e, isErr := errs.As(err)
			if !isErr || e.Code != errs.CodeInvalidPath || e.Status() != 400 {
				t.Fatalf("CleanPath(%q) error = %v; want 400 invalid_path", in, err)
			}
		})
	}
	t.Run("R-GENERIC-002 limits are inclusive", func(t *testing.T) {
		seg := strings.Repeat("a", MaxSegmentBytes)
		if _, err := CleanPath(seg); err != nil {
			t.Fatalf("255-byte segment: %v", err)
		}
		var parts []string
		for len(strings.Join(parts, "/")) < MaxPathBytes-MaxSegmentBytes-1 {
			parts = append(parts, seg)
		}
		long := strings.Join(parts, "/")
		long += "/" + strings.Repeat("b", MaxPathBytes-len(long)-1)
		if len(long) != MaxPathBytes {
			t.Fatalf("test path is %d bytes", len(long))
		}
		if _, err := CleanPath(long); err != nil {
			t.Fatalf("a path of the bound: %v", err)
		}
		_, err := CleanPath(long + "c")
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidPath || e.Detail != "the path is longer than 2048 bytes: it has 2049" {
			t.Fatalf("one byte more: %v", err)
		}
	})
}

// TestR_GENERIC_002_AChecksumFilesEndingIsNotCounted: the path of a checksum file is clean when the path of its file is, at both bounds;
// the path of a stored file or a folder counts every byte (Q-GENERIC-21220). Strings of 2 KB, microseconds.
func TestR_GENERIC_002_AChecksumFilesEndingIsNotCounted(t *testing.T) {
	segment := strings.Repeat("a", MaxSegmentBytes)
	path := strings.Repeat("b/", MaxPathBytes/2-1) + "bc"
	for _, alg := range sidecar.Algorithms {
		for _, dots := range []string{"a/." + alg.Suffix(), "a/.." + alg.Suffix()} {
			c, err := CleanPath(dots)
			if stored := CheckPath(dots); err != nil || c.Path != dots || stored != nil {
				t.Errorf("%s names a file: as a request's path %q, %v, as a stored one %v", dots, c.Path, err, stored)
			}
		}
		for _, file := range []string{segment, path} {
			p := file + alg.Suffix()
			if c, err := CleanPath(p); err != nil || c.Path != p {
				t.Errorf("the %s of a file at the bound: %v", alg, err)
			}
			if e, _ := errs.As(CheckPath(p)); e == nil || e.Code != errs.CodeInvalidPath {
				t.Errorf("a file stored at the path of the %s: %v, want invalid_path", alg, e)
			}
			for _, over := range []string{file + "a" + alg.Suffix(), p + "/", p + alg.Suffix(), segment + alg.Suffix() + "/x"} {
				_, err := CleanPath(over)
				if e, _ := errs.As(err); e == nil || e.Code != errs.CodeInvalidPath {
					t.Errorf("a path of %d bytes over the bound: %v, want invalid_path", len(over), err)
				}
			}
		}
	}
}

// TestR_ARCH_005_ARefusedPathNamesTheRuleItBreaks: each fault of a path has its own value of the problem's member rule, for a request's
// path and for one that is stored. Strings of at most 2 KB, microseconds.
func TestR_ARCH_005_ARefusedPathNamesTheRuleItBreaks(t *testing.T) {
	rule := func(err error) any {
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeInvalidPath {
			t.Fatalf("%v, want invalid_path", err)
		}
		return e.Extensions["rule"]
	}
	for _, c := range []struct{ name, in, want string }{
		{"a malformed escape", "a%zzb", "encoding"},
		{"bytes that are no UTF-8", "a%FFb", "encoding"},
		{"a path over the bound", strings.Repeat("a/", MaxPathBytes/2) + "b", "too_long"},
		{"a segment over the bound", "a/" + strings.Repeat("a", MaxSegmentBytes+1), "segment_too_long"},
		{"two slashes in a row", "a//b", "empty_segment"},
		{"a slash at the start", "%2fa", "empty_segment"},
		{"a dot", "a/./b", "dot_segment"},
		{"two dots", "a/%2e%2e/b", "dot_segment"},
		{"a backslash", "a%5Cb", "forbidden_character"},
		{"a control character", "a%0Ab", "forbidden_character"},
		{"a bidirectional control", "a%E2%80%AEb", "bidirectional_control"},
	} {
		_, err := CleanPath(c.in)
		if got := rule(err); got != c.want {
			t.Errorf("%s: rule %v, want %s", c.name, got, c.want)
		}
	}
	if got := rule(CheckPath("a\xff")); got != "encoding" {
		t.Errorf("a stored path that is no UTF-8: rule %v", got)
	}
}
