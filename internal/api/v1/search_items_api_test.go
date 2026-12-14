package v1

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// TestR_API_028_TheChecksumForms: every form of a checksum the file search reads, and the texts it refuses.
func TestR_API_028_TheChecksumForms(t *testing.T) {
	s512 := sha512.Sum512([]byte("x"))
	hex256 := strings.Repeat("ab", 32)
	cases := []struct {
		raw  string
		want items.Checksum
		ok   bool
	}{
		{hex256, items.Checksum{Kind: "sha256", Hex: hex256}, true},
		{strings.ToUpper(hex256), items.Checksum{Kind: "sha256", Hex: hex256}, true},
		{"sha256:" + strings.ToUpper(hex256), items.Checksum{Kind: "sha256", Hex: hex256}, true},
		{strings.Repeat("a", 32), items.Checksum{Kind: "md5", Hex: strings.Repeat("a", 32)}, true},
		{strings.Repeat("a", 40), items.Checksum{Kind: "sha1", Hex: strings.Repeat("a", 40)}, true},
		{strings.Repeat("a", 128), items.Checksum{Kind: "sha512", Hex: strings.Repeat("a", 128)}, true},
		{"sha512-" + base64.StdEncoding.EncodeToString(s512[:]), items.Checksum{Kind: "sha512", Hex: hex.EncodeToString(s512[:])}, true},
		{"sha1-" + base64.StdEncoding.EncodeToString(make([]byte, 20)), items.Checksum{Kind: "sha1", Hex: strings.Repeat("0", 40)}, true},
		{"sha512-" + base64.StdEncoding.EncodeToString(make([]byte, 20)), items.Checksum{}, false},
		{"sha256:" + hex256[:62], items.Checksum{}, false},
		{strings.Repeat("g", 64), items.Checksum{}, false},
		{"abc", items.Checksum{}, false},
		{"", items.Checksum{}, false},
	}
	for _, c := range cases {
		got, ok := parseChecksum(c.raw)
		if ok != c.ok || got != c.want {
			t.Errorf("parseChecksum(%q) = %+v %v", c.raw, got, ok)
		}
	}
}

// TestR_API_028_AGlobCompiles: a glob becomes the bounds of its literal start, an anchored expression and the LIKE pattern of its last
// segment's literal; no character of it is an operator.
func TestR_API_028_AGlobCompiles(t *testing.T) {
	goRE := func(pg string) *regexp.Regexp {
		u := regexp.MustCompile(`\\u([0-9a-f]{4})|\\U([0-9a-f]{8})`)
		return regexp.MustCompile(u.ReplaceAllString(pg, `\x{$1$2}`))
	}
	g, err := compileGlob("app/**/app.tgz")
	if err != nil || g.low != "app/" || g.high != "app0" || g.like != "app.tgz" {
		t.Fatalf("%+v %v", g, err)
	}
	re := goRE(g.regexp)
	for p, want := range map[string]bool{
		"app/1.0/app.tgz": true, "app/app.tgz": true, "app/1/2/app.tgz": true, "app/1.0/appxtgz": false,
		"xapp/1.0/app.tgz": false, "app/1.0/App.tgz": false,
	} {
		if re.MatchString(p) != want {
			t.Errorf("app/**/app.tgz on %s", p)
		}
	}
	g, _ = compileGlob("**/*.MSI")
	if g.low != "" || g.like != `%.msi` || !goRE(g.regexp).MatchString("a/b.MSI") || goRE(g.regexp).MatchString("a/b.msi") {
		t.Fatalf("%+v", g)
	}
	g, _ = compileGlob("dist/v?/50%_*.bin")
	if g.like != `50\%\_%.bin` || !goRE(g.regexp).MatchString("dist/v1/50%_x.bin") || goRE(g.regexp).MatchString("dist/v12/50%_x.bin") {
		t.Fatalf("%+v", g)
	}
	if g, _ := compileGlob("**/*.x"); g.like != "" {
		t.Fatalf("two literal characters are not selective: %+v", g)
	}
	if _, err := compileGlob(strings.Repeat("a", 1025)); err == nil {
		t.Fatal("a glob of 1025 bytes")
	}
}

// TestR_API_028_TheFileSearchNeedsASelectiveFilter: name, checksum, property or a selective glob, and the parameters' forms (filter_required,
// 400 malformed_request with the parameter as the pointer).
func TestR_API_028_TheFileSearchNeedsASelectiveFilter(t *testing.T) {
	cfg := config.API{PageSizeDefault: 50, PageSizeMax: 500}
	parse := func(query string) (fileSearch, error) {
		lq, err := ParseList(httptest.NewRequest("GET", "/api/v1/search/items?"+query, nil), searchItemsSpec(), cfg)
		if err != nil {
			return fileSearch{}, err
		}
		return parseFileSearch(lq)
	}
	pointer := func(err error) string {
		var e *errs.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 {
			return ""
		}
		return e.Fields[0].Pointer + ":" + e.Fields[0].Code
	}
	for query, want := range map[string]string{
		"":                                    "name:filter_required",
		"repository=web/x&format=generic":     "name:filter_required",
		"pathGlob=app/**":                     "name:filter_required",
		"pathGlob=**/*.x&project=web":         "name:filter_required",
		"name=a":                              "name:invalid",
		"name=%20a%20":                        "name:invalid",
		"checksum=abc":                        "checksum:invalid",
		"name=ab&sort=-name":                  "sort:invalid",
		"name=ab&class=virtual":               "class:invalid",
		"name=ab&createdFrom=yesterday":       "createdFrom:invalid",
		"pathGlob=app/**&repository=web/x":    "",
		"pathGlob=**/*.msi":                   "",
		"name=ab":                             "",
		"checksum=" + strings.Repeat("a", 64): "",
		"property=qa.status%3Dpassed":         "",
		"property=qa.status":                  "property:invalid",
		"property=a%3Bb%3D1":                  "property:invalid",
		"property=%3D1":                       "property:invalid",
		"property=k%3D%01":                    "property:invalid",
		"property=a=1&property=b=1&property=c=1&property=d=1&property=e=1&property=f=1&property=g=1&property=h=1&property=i=1&property=j=1&property=k=1": "property:invalid",
	} {
		_, err := parse(query)
		param, code, _ := strings.Cut(want, ":")
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: %v", query, err)
		case code == "filter_required" && pointer(err) != want:
			t.Errorf("%q: %v, want %s", query, err, want)
		case code == "invalid" && (err == nil || !strings.Contains(err.Error(), `"`+param+`"`)):
			t.Errorf("%q: %v, want a refusal of %s", query, err, param)
		}
	}
	// R-API-028 property: repeated, never split at a comma, cut at the first =, the same pair once.
	props, err := parse("property=build.tag%3Da%3Db,c&property=qa.status%3D&property=qa.status%3D")
	if err != nil || !slices.Equal(props.sq.Properties, []items.PropertyMatch{{Key: "build.tag", Value: "a=b,c"}, {Key: "qa.status", Value: ""}}) {
		t.Errorf("properties = %+v, %v", props.sq.Properties, err)
	}
	fs, _ := parse("name=%C3%96LMANN&sort=-modifiedAt")
	if fs.sq.Text != "ölmann" || fs.sq.Sort != items.SortModified || !fs.sq.Desc {
		t.Fatalf("%+v", fs.sq)
	}
}
