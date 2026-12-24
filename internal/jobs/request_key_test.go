package jobs

import (
	"regexp"
	"strings"
	"testing"
)

// TestR_ARCH_016_ARequestKeyIsTheWholeRequest: equal parts give one key, a part that differs in one field, in its place or in where a
// separator stands gives another, and every key is the kind and 64 hex digits, however long a part is. Unit tier, bytes, microseconds.
func TestR_ARCH_016_ARequestKeyIsTheWholeRequest(t *testing.T) {
	type request struct {
		Path   string `json:"path"`
		DryRun bool   `json:"dryRun,omitempty"`
	}
	form := regexp.MustCompile(`^items-copy:[0-9a-f]{64}$`)
	key := func(parts ...any) string {
		t.Helper()
		k, err := RequestKey("items-copy", parts...)
		if err != nil || !form.MatchString(k) {
			t.Fatalf("%v: %q, %v", parts, k, err)
		}
		return k
	}
	base := key(request{Path: "a"}, int64(1), "x:y", "z")
	if again := key(request{Path: "a"}, int64(1), "x:y", "z"); again != base {
		t.Errorf("the same parts: %s and %s", base, again)
	}
	seen := map[string]string{base: "the base"}
	for name, k := range map[string]string{
		"an option":        key(request{Path: "a", DryRun: true}, int64(1), "x:y", "z"),
		"a path":           key(request{Path: "b"}, int64(1), "x:y", "z"),
		"an id":            key(request{Path: "a"}, int64(2), "x:y", "z"),
		"a moved ':'":      key(request{Path: "a"}, int64(1), "x", "y:z"),
		"two parts in one": key(request{Path: "a"}, int64(1), "x:yz"),
		"a path of 4 KiB":  key(request{Path: strings.Repeat("a", 4096)}, int64(1), "x:y", "z"),
	} {
		if other, ok := seen[k]; ok {
			t.Errorf("%s has the key of %s", name, other)
		}
		seen[k] = name
	}
	if other, err := RequestKey("items-move", request{Path: "a"}, int64(1), "x:y", "z"); err != nil || other == base || !strings.HasPrefix(other, "items-move:") {
		t.Errorf("another kind: %q, %v", other, err)
	}
	if _, err := RequestKey("items-copy", func() {}); err == nil {
		t.Error("a part that is no JSON gave a key")
	}
}
