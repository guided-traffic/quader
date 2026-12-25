package manifest

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestR_OCI_053_ACacheConfigIsKnownByItsBytes: a blob is a build cache's config when it is one JSON object that names each member once and no
// root filesystem (Q-OCI-5740): BuildKit's own, recorded and written by hand, and nothing else. Unit, milliseconds, documents of at most
// 1.2 KB.
func TestR_OCI_053_ACacheConfigIsKnownByItsBytes(t *testing.T) {
	read := func(parts ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"testdata", "buildcache"}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	cache := read("cache-config.json")
	with := func(member string) string { return strings.Replace(cache, "{", "{"+member+",", 1) }
	for _, tc := range []struct {
		name, doc string
		want      CacheConfig
	}{
		{"BuildKit's, recorded", read("recorded", "cache-config.json"), CacheConfigCache},
		{"BuildKit's, by hand", cache, CacheConfigCache},
		{"a cache of nothing", `{}`, CacheConfigCache},
		{"a member of a later version", with(`"version":2`), CacheConfigCache},
		{"rootfs below a member", with(`"note":{"rootfs":1}`), CacheConfigCache},
		{"rootfs", with(`"rootfs":{"type":"layers","diff_ids":[]}`), CacheConfigOther},
		{"rootfs in another case", with(`"RootFS":{}`), CacheConfigOther},
		{"rootfs of null", with(`"rootfs":null`), CacheConfigOther},
		{"rootfs escaped", with(`"\u0072ootfs":{}`), CacheConfigOther},
		{"a member twice", with(`"records":[]`), CacheConfigOther},
		{"no object", `[` + cache + `]`, CacheConfigOther},
		{"no JSON", strings.TrimSuffix(cache, "}"), CacheConfigOther},
		{"two values", cache + cache, CacheConfigOther},
		{"no UTF-8", with("\"a\xff\":1"), CacheConfigOther},
		{"nothing", ``, CacheConfigOther},
	} {
		if got := ReadCacheConfig([]byte(tc.doc)); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestR_OCI_053_ACacheConfigAboveTheBoundIsNotOpened: a stored blob above the bound is no cache's without a byte of it read, and a read that
// fails leaves the config unread (Q-OCI-5740). Unit, microseconds, no payload.
func TestR_OCI_053_ACacheConfigAboveTheBoundIsNotOpened(t *testing.T) {
	opened := 0
	open := func(r io.Reader, err error) func() (io.ReadCloser, error) {
		return func() (io.ReadCloser, error) { opened++; return io.NopCloser(r), err }
	}
	if got, err := ReadStoredCacheConfig(MaxCacheConfigBytes+1, open(strings.NewReader("{}"), nil)); got != CacheConfigOther || err != nil || opened != 0 {
		t.Errorf("above the bound: %v, %v, opened %d times", got, err, opened)
	}
	if CacheConfigCost(MaxCacheConfigBytes+1) != 0 || CacheConfigCost(100) == 0 {
		t.Error("the charge does not follow what is read")
	}
	if got, err := ReadStoredCacheConfig(2, open(strings.NewReader("{}"), nil)); got != CacheConfigCache || err != nil {
		t.Errorf("a stored config: %v, %v", got, err)
	}
	failed := errors.New("the store failed")
	if got, err := ReadStoredCacheConfig(2, open(nil, failed)); got != CacheConfigUnread || !errors.Is(err, failed) {
		t.Errorf("a store that does not open: %v, %v", got, err)
	}
	if got, err := ReadStoredCacheConfig(9, open(io.MultiReader(bytes.NewReader([]byte(`{"a"`)), errReader{failed}), nil)); got != CacheConfigUnread || !errors.Is(err, failed) {
		t.Errorf("a store that breaks off: %v, %v", got, err)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }
