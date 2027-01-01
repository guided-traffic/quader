package v1

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

func TestR_API_004_ItemPathsFollowTheCanonicalRules(t *testing.T) {
	seg := strings.Repeat("s", repository.MaxSegmentBytes)
	bound := strings.Repeat("a/", repository.MaxPathBytes/2-1) + "bc"
	for _, c := range []struct {
		name, path string
		ok         bool
	}{
		{"R-GENERIC-002 a backslash", `a\b`, false},
		{"R-GENERIC-002 a path of the bound", bound, true},
		{"R-GENERIC-002 one byte more", bound + "d", false},
		{"R-GENERIC-002 a segment of more than 255 bytes", "a/" + seg + "s", false},
		{"R-GENERIC-002 a segment of 255 bytes", "a/" + seg, true},
		{"R-API-004 a path of 1 MiB is refused by its length", strings.Repeat("a", 1<<20), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := CheckItemPath(c.path, PathOptions{})
			if c.ok != (err == nil) {
				t.Fatalf("CheckItemPath(%d bytes) = %v", len(c.path), err)
			}
			if err != nil {
				if _, code, _ := problemOf(t, err); code != codeInvalidPath {
					t.Fatalf("code %q", code)
				}
			}
		})
	}
}

// TestR_API_004_AnOverlongItemPathNamesTheBoundAndItsLength: the management API refuses an overlong path with the sentence every other
// route has (repository.CheckPathLength).
func TestR_API_004_AnOverlongItemPathNamesTheBoundAndItsLength(t *testing.T) {
	_, err := CheckItemPath(strings.Repeat("a/", 1155)+"b", PathOptions{})
	if e, ok := errs.As(err); !ok || e.Detail != "the path is longer than 2048 bytes: it has 2311" {
		t.Fatalf("%v", err)
	}
}

// TestR_API_004_ARefusedItemPathNamesTheRuleItBreaks: the management API names the fault of a path as the other routes do, and nothing for a
// path that is missing, which breaks no rule of a path.
func TestR_API_004_ARefusedItemPathNamesTheRuleItBreaks(t *testing.T) {
	for p, want := range map[string]any{
		"":                         nil,
		"/":                        "empty_segment",
		"a//b":                     "empty_segment",
		"a/../b":                   "dot_segment",
		`a\b`:                      "forbidden_character",
		"a\u202eb":                 "bidirectional_control",
		"a\xff":                    "encoding",
		strings.Repeat("s", 256):   "segment_too_long",
		strings.Repeat("a/", 1100): "too_long",
	} {
		_, err := CheckItemPath(p, PathOptions{AllowTrailingSlash: true})
		e, ok := errs.As(err)
		if !ok || e.Code != codeInvalidPath || e.Extensions["rule"] != want {
			t.Errorf("a path of %d bytes: %v with rule %v, want %v", len(p), err, e.Extensions["rule"], want)
		}
	}
}
