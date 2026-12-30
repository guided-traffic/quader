package repository

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_REPO_040_AFormatsDefaultArtifactLimitIsTheValueInTheField: a remote of a format that declares a default artifact limit
// (catalog.Facts.DefaultMaxArtifactBytes, Q-HF-11) stores it when its document omits the member, as it stores the cache periods; an
// explicit null keeps the system value, an explicit value is kept, and a format without the fact stores null as before.
func TestR_REPO_040_AFormatsDefaultArtifactLimitIsTheValueInTheField(t *testing.T) {
	const fifty = int64(50_000_000_000)
	cat := testCatalog()
	limit := fifty
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "bigfiles", Classes: []Class{Remote}, Layout: "bigfiles", ProtocolBasePath: "/api/bigfiles/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, DefaultMaxArtifactBytes: &limit,
	}, Names: lower{}})
	for name, c := range map[string]struct {
		format, remote string
		want           *int64
	}{
		"omitted limits store the format's limit":               {"bigfiles", `{"url":"https://hub.example/"}`, &limit},
		"limits without the member store the format's limit":    {"bigfiles", `{"url":"https://hub.example/","limits":{"maxConcurrentFetches":8}}`, &limit},
		"an explicit null keeps the system value":               {"bigfiles", `{"url":"https://hub.example/","limits":{"maxArtifactBytes":null}}`, nil},
		"an explicit value is kept":                             {"bigfiles", `{"url":"https://hub.example/","limits":{"maxArtifactBytes":1024}}`, ptr64(1024)},
		"a format without the fact stores the system value":     {"pkgfmt", `{"url":"https://hub.example/"}`, nil},
		"a format without the fact keeps an explicit value too": {"pkgfmt", `{"url":"https://hub.example/","limits":{"maxArtifactBytes":7}}`, ptr64(7)},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := DecodeDocument([]byte(`{"key":"models","class":"remote","format":"` + c.format + `","remote":` + c.remote + `}`))
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if _, v := validate(cat, &d, true); v.err() != nil {
				t.Fatal(v.err())
			}
			got := settingsOf(t, d).Limits.MaxArtifactBytes
			switch {
			case (got == nil) != (c.want == nil):
				t.Fatalf("maxArtifactBytes = %v, want %v", deref(got), deref(c.want))
			case got != nil && *got != *c.want:
				t.Fatalf("maxArtifactBytes = %d, want %d", *got, *c.want)
			}
		})
	}
	t.Run("a member of the wrong type is still refused as the document's shape", func(t *testing.T) {
		if err := checkRemoteShape([]byte(`{"limits":{"maxArtifactBytes":"big"}}`)); err == nil {
			t.Fatal("a string as maxArtifactBytes is accepted")
		}
	})
}

// TestR_REPO_040_AMergePatchTakesTheArtifactLimitAway: a merge patch says null by removing the member, and null is the installation's
// limit as in a PUT, not the format's default; a patch that takes the limits away as a whole asks for their defaults.
func TestR_REPO_040_AMergePatchTakesTheArtifactLimitAway(t *testing.T) {
	limit := int64(50_000_000_000)
	cat := testCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "bigfiles", Classes: []Class{Remote}, Layout: "bigfiles", ProtocolBasePath: "/api/bigfiles/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, DefaultMaxArtifactBytes: &limit,
	}, Names: lower{}})
	for name, c := range map[string]struct {
		stored, patch string
		want          *int64
	}{
		"null takes the limit away":                      {`{}`, `{"remote":{"limits":{"maxArtifactBytes":null}}}`, nil},
		"a stored null stays with a patch of the limits": {`{"maxArtifactBytes":null}`, `{"remote":{"limits":{"maxConcurrentFetches":8}}}`, nil},
		"null for the limits brings the default back":    {`{"maxArtifactBytes":7}`, `{"remote":{"limits":null}}`, &limit},
		"a stored value stays with a patch of the url":   {`{"maxArtifactBytes":7}`, `{"remote":{"url":"https://other.example/"}}`, ptr64(7)},
	} {
		t.Run(name, func(t *testing.T) {
			cur, err := DecodeDocument([]byte(`{"key":"models","class":"remote","format":"bigfiles","remote":{"url":"https://hub.example/","limits":` + c.stored + `}}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, v := validate(cat, &cur, true); v.err() != nil {
				t.Fatal(v.err())
			}
			nd := patched(t, cur, c.patch)
			if _, v := validate(cat, &nd, false); v.err() != nil {
				t.Fatal(v.err())
			}
			if got := settingsOf(t, nd).Limits.MaxArtifactBytes; deref(got) != deref(c.want) {
				t.Fatalf("maxArtifactBytes = %v, want %v", deref(got), deref(c.want))
			}
		})
	}
}

func ptr64(n int64) *int64 { return &n }

func deref(p *int64) any {
	if p == nil {
		return "null"
	}
	return *p
}
