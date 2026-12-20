package pub

import (
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_APubLookupReadsACopiedCommandOrPage: a package's name as written, dart pub add and flutter pub add with each form of
// their descriptor, a line of a pubspec, a page of pub.dev with its version; a text of no package name is the shape error. Strings,
// under a millisecond.
func TestR_CUR_029_APubLookupReadsACopiedCommandOrPage(t *testing.T) {
	base, _ := url.Parse("https://pub.dev/")
	cases := map[string]discover.Typed{
		"http":                                    {Name: "http"},
		"dart pub add http":                       {Name: "http"},
		"$ flutter pub add flutter_bloc":          {Name: "flutter_bloc"},
		"dart pub add http:1.6.0":                 {Name: "http", Version: "1.6.0"},
		"dart pub add http@1.6.0":                 {Name: "http", Version: "1.6.0"},
		"dart pub add 'http:^1.6.0'":              {Name: "http"},
		"flutter pub add dev:mocktail:1.0.4":      {Name: "mocktail", Version: "1.0.4"},
		"dart pub add -C app override:http@1.6.0": {Name: "http", Version: "1.6.0"},
		`dart pub add "acme_core:{hosted: https://quader.example.com/api/pub/acme/dart/, version: 1.2.0+3}"`: {Name: "acme_core", Version: "1.2.0+3"},
		`dart pub add 'acme_core:{"hosted":"https://quader.example.com/","version":"^1.2.0"}'`:               {Name: "acme_core"},
		"dart pub global activate melos":          {Name: "melos"},
		"dart pub cache add http --version 1.6.0": {Name: "http", Version: "1.6.0"},
		"http: ^1.6.0":                           {Name: "http"},
		"dev: 1.0.0":                             {Name: "dev", Version: "1.0.0"},
		"https://pub.dev/packages/http":          {Name: "http"},
		"https://pub.dev/packages/http/versions": {Name: "http"},
		"https://pub.dev/packages/http/versions/1.5.0/changelog": {Name: "http", Version: "1.5.0"},
		"https://pub.dev/packages/http#installing":               {Name: "http"},
		"https://pub.dev/documentation/http/latest/":             {Name: "http"},
	}
	for text, want := range cases {
		got, err := (remoteAdapter{}).ReadLookup(base, text)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v, want %+v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "dart pub add", "kit core", "9lives", "https://pub.dev/publishers/dart.dev/packages"} {
		if _, err := (remoteAdapter{}).ReadLookup(base, text); err == nil {
			t.Errorf("%q is read as a package", text)
		}
	}
}
