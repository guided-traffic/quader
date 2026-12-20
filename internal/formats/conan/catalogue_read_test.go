package conan

import (
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CONAN_020_AConanLookupReadsACopiedReferenceCommandOrPage: a package's name, a reference with a version, a revision, a binary and
// a range, the client's commands with --requires and with a reference as their argument, and a recipe's page on ConanCenter with its
// version; a text of no package name is the shape error. Strings, under a millisecond.
func TestR_CONAN_020_AConanLookupReadsACopiedReferenceCommandOrPage(t *testing.T) {
	base, _ := url.Parse(presetURL)
	cases := map[string]discover.Typed{
		"zlib":                                {Name: "zlib"},
		"ZLib":                                {Name: "zlib"},
		"zlib/1.3.1":                          {Name: "zlib", Version: "1.3.1"},
		"zlib/1.3.1@acme/stable":              {Name: "zlib", Version: "1.3.1@acme/stable"},
		"zlib/1.3.1#cac0f6daea041b0":          {Name: "zlib", Version: "1.3.1"},
		"zlib/1.3.1:b647c43bfefae3f":          {Name: "zlib", Version: "1.3.1"},
		"zlib/[>=1.2 <2]":                     {Name: "zlib"},
		"zlib/*":                              {Name: "zlib"},
		"conan install --requires=zlib/1.3.1": {Name: "zlib", Version: "1.3.1"},
		"$ conan install --requires zlib/1.3.1 -r conancenter":             {Name: "zlib", Version: "1.3.1"},
		"conan install . --tool-requires=cmake/3.31.6 --build=missing":     {Name: "cmake", Version: "3.31.6"},
		"conan download zlib/1.3.1 -r conancenter":                         {Name: "zlib", Version: "1.3.1"},
		`conan list "zlib/*" -r conancenter`:                               {Name: "zlib"},
		"conan search -r conancenter boost":                                {Name: "boost"},
		"https://conan.io/center/recipes/zlib":                             {Name: "zlib"},
		"https://conan.io/center/recipes/zlib?version=1.3.1":               {Name: "zlib", Version: "1.3.1"},
		"https://www.conan.io/center/recipes/openssl?version=3.4.1#readme": {Name: "openssl", Version: "3.4.1"},
		"https://conan.io/center/zlib":                                     {Name: "zlib"},
	}
	for text, want := range cases {
		got, err := (remoteAdapter{}).ReadLookup(base, text)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v, want %+v", text, got, err, want)
		}
		if again, err := (remoteAdapter{}).ReadLookup(base, got.Name); err != nil || again.Name != got.Name {
			t.Errorf("%q: its name %q reads as %+v %v", text, got.Name, again, err)
		}
	}
	for _, text := range []string{"", "z", "conan install .", "conan install", "kit core", "-zlib", "https://conan.io/center/", "https://github.com/conan-io/conan-center-index"} {
		if _, err := (remoteAdapter{}).ReadLookup(base, text); err == nil {
			t.Errorf("%q is read as a package", text)
		}
	}
}
