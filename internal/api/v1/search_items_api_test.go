package v1

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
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
	if g, err := compileGlob("**/x"); err != nil || g.regexp != "^(?:.*/)?"+textfold.RegexpLiteral("x")+"$" {
		t.Errorf("a leading **/ compiles to a group without a capture: %+v %v", g, err)
	}
	// Each star wildcard is a repetition of the expression, "**/", "**" and "*" one each: 32 at most, whichever they are. "?" repeats
	// nothing and is not counted.
	for raw, ok := range map[string]bool{
		strings.Repeat("*a", 32):                                  true,
		strings.Repeat("*a", 33):                                  false,
		strings.Repeat("**/", 32) + "a.msi":                       true,
		strings.Repeat("**/", 32) + "*.msi":                       false,
		strings.Repeat("**", 32) + "a":                            true,
		strings.Repeat("**", 33) + "a":                            false,
		strings.Repeat("**/", 11) + strings.Repeat("**a*b", 11):   false,
		strings.Repeat("?", 40) + strings.Repeat("*a", 32) + "??": true,
	} {
		_, err := compileGlob(raw)
		var e *errs.Error
		switch {
		case ok && err != nil:
			t.Errorf("%s: %v", raw, err)
		case !ok && (!errors.As(err, &e) || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "pathGlob" ||
			e.Fields[0].Code != errs.FieldInvalid || !strings.Contains(e.Fields[0].Detail, "at most 32")):
			t.Errorf("%s: %v", raw, err)
		}
	}
}

// TestR_API_028_TheFileSearchNeedsASelectiveFilter: name, checksum, property or a selective glob, and the parameters' forms (filter_required,
// 400 malformed_request with the parameter as the pointer).
func TestR_API_028_TheFileSearchNeedsASelectiveFilter(t *testing.T) {
	cfg := config.API{PageSizeDefault: 50, PageSizeMax: 500}
	parse := func(query string) (fileSearch, error) {
		lq, err := ParseList(httptest.NewRequest("GET", "/api/v1/search/items?"+query, nil), searchItemsSpec(), edgetest.Paging(cfg))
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
		return e.Fields[0].Pointer + ":" + e.Fields[0].Rule()
	}
	for query, want := range map[string]string{
		"":                                    "name:at_least_one",
		"repository=web/x&format=generic":     "name:at_least_one",
		"pathGlob=app/**":                     "name:at_least_one",
		"pathGlob=**/*.x&project=web":         "name:at_least_one",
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
		"property=stage%EF%B8%8F%3Dx":         "", // a key stored before a character that is not displayed was refused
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
		case code == "at_least_one" && pointer(err) != want:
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

// TestR_API_028_AHitOfADisabledRepositorySaysSo: a hit carries whether its repository is disabled, which answers its addresses 404
// (R-REPO-005, Q-UI-2139), and names the package and version of a file that belongs to one, as the file's description does (Q-API-573).
// Pure mapping, no database; microseconds.
func TestR_API_028_AHitOfADisabledRepositorySaysSo(t *testing.T) {
	links := edge.Links{Base: "https://quader.example.com"}
	versions := map[int64]items.HitVersion{7: {Format: "npm", Name: "@web/button", DisplayName: "@web/button", Version: "1.0.0"}}
	hit := items.Hit{Path: "@web/button/-/button-1.0.0.tgz", Name: "button-1.0.0.tgz", VersionID: 7}
	for _, disabled := range []bool{false, true} {
		repo := repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-local"}, Format: "npm", Class: repository.Local, Disabled: disabled}
		got := fileHit(repo, hit, "application/gzip", versions, links)
		if got.Disabled != disabled {
			t.Fatalf("disabled %v: the hit says %v", disabled, got.Disabled)
		}
		if got.Package == nil || got.Package.Key != "@web/button" || got.Package.Version != "1.0.0" || got.Package.Id != view.ID("npm", "@web/button") {
			t.Fatalf("package %+v", got.Package)
		}
	}
	generic := repository.Repository{Name: qname.Repo{Project: "web", Key: "generic-local"}, Format: "generic", Class: repository.Local}
	if got := fileHit(generic, items.Hit{Path: "a/b.bin", Name: "b.bin"}, "application/octet-stream", versions, links); got.Package != nil || got.Disabled {
		t.Fatalf("a generic file names %+v, disabled %v", got.Package, got.Disabled)
	}
}

// TestR_STOR_016_TheDescriptionNamesTheFilesPackageAsTheSearchDoes: the member package of a file's description is the file search's
// (Q-API-573), null where the caller sets none. Pure mapping; microseconds.
func TestR_STOR_016_TheDescriptionNamesTheFilesPackageAsTheSearchDoes(t *testing.T) {
	v := items.HitVersion{Format: "nuget", Name: "acme.widget", DisplayName: "Acme.Widget", Version: "1.4.0"}
	p := filePackage(v)
	it := items.Item{Repository: qname.Repo{Project: "web", Key: "nuget-local"}, Path: "acme.widget/1.4.0/acme.widget.1.4.0.nupkg", Kind: items.KindFile}
	described := edge.DescribeItem(it, edge.Links{Base: "https://quader.example.com"}, nil, edge.ItemAudience{Names: true})
	raw, _ := json.Marshal(described)
	if !strings.Contains(string(raw), `"package":null`) {
		t.Fatalf("a description the caller gave no package: %s", raw)
	}
	described.Package = &p
	raw, _ = json.Marshal(described)
	want := `"package":{"id":"` + view.ID("nuget", "acme.widget") + `","name":"Acme.Widget","key":"acme.widget","version":"1.4.0"}`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("got %s, want %s", raw, want)
	}
}
