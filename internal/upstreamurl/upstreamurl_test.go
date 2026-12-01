package upstreamurl

import (
	"net/url"
	"strings"
	"testing"
)

func TestR_REPO_025_TheUpstreamURLBuilder(t *testing.T) {
	base, err := url.Parse("https://registry.example/root/")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("R-REPO-025 every segment is encoded again: %2e%2e becomes %252e%252e, a b becomes a%20b and ..; becomes ..%3B", func(t *testing.T) {
		for in, want := range map[string]string{
			"pkg/%2e%2e/-/x.tgz":       "https://registry.example/root/pkg/%252e%252e/-/x.tgz",
			"a b/c":                    "https://registry.example/root/a%20b/c",
			"100%/x":                   "https://registry.example/root/100%25/x",
			"@scope/name":              "https://registry.example/root/@scope/name",
			"pool/..;/..;/secret.deb":  "https://registry.example/root/pool/..%3B/..%3B/secret.deb",
			"pool/m/g++_1:2~b_all.deb": "https://registry.example/root/pool/m/g++_1:2~b_all.deb",
			"Ünïcode.pkg/1.0.0":        "https://registry.example/root/%C3%9Cn%C3%AFcode.pkg/1.0.0",
			"":                         "https://registry.example/root/",
		} {
			u, err := Path(base, in)
			if err != nil || u.String() != want {
				t.Errorf("Path(%q) = %v, %v; want %s", in, u, err, want)
			}
		}
	})
	t.Run("R-REPO-025 a slash inside a segment is %2F and no input decodes to a dot segment", func(t *testing.T) {
		u, err := Join(base, "@scope/name", "-", "name-1.tgz")
		if err != nil || u.String() != "https://registry.example/root/@scope%2Fname/-/name-1.tgz" {
			t.Fatalf("%v %v", u, err)
		}
		for _, bad := range [][]string{{".."}, {"."}, {""}, {"a", "..", "b"}, {"a\x00b"}, {`a\b`}} {
			if _, err := Join(base, bad...); err == nil {
				t.Errorf("Join(%q) was accepted", bad)
			}
		}
		for _, in := range []string{"a/../b", "./a", "a//b"} {
			if _, err := Path(base, in); err == nil {
				t.Errorf("Path(%q) was accepted", in)
			}
		}
		for _, in := range []string{"%2e%2e", "%252e%252e", "a%2fb", "..%2f..", "..;", ".;x"} {
			u, err := Path(base, "pkg/"+in)
			if err != nil {
				continue
			}
			for _, seg := range strings.Split(strings.TrimPrefix(u.EscapedPath(), "/root/"), "/") {
				d, _ := url.PathUnescape(seg)
				if d == ".." || d == "." || strings.Contains(seg, ";") {
					t.Errorf("Path(%q) = %s holds a dot segment or a path parameter", in, u)
				}
			}
		}
	})
	t.Run("R-REPO-025 Dir ends in a slash, the base's query and user information are dropped", func(t *testing.T) {
		b, _ := url.Parse("https://u:p@galaxy.example/api/?x=1")
		u, err := Dir(b, "v3", "collections", "ns", "name")
		if err != nil || u.String() != "https://galaxy.example/api/v3/collections/ns/name/" {
			t.Fatalf("%v %v", u, err)
		}
	})
}
