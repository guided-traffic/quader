package query

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-VSX-007: the bodies code-server 4.151.0 (User-Agent "VSCode 1.151.0 (code-server)") and VSCodium 1.143.17232 sent to a logging
// stand-in gallery on 2026-12-20 for `--install-extension acme.hello` (flags 950) and `acme.hello@0.9.0` (flags 439), kept as sent.
func TestR_VSX_007_TheEditorsInstallQueriesAreRead(t *testing.T) {
	for _, c := range []struct {
		file  string
		flags Flags
	}{
		{"code-server-950.json", 950}, {"vscodium-950.json", 950}, {"code-server-439.json", 439}, {"vscodium-439.json", 439},
	} {
		body, err := os.ReadFile("testdata/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		q, err := Read(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if q.Flags != c.flags || len(q.Filters) != 1 || q.AssetTypes == nil || len(q.AssetTypes) != 0 {
			t.Fatalf("%s: %+v", c.file, q)
		}
		f := q.Filters[0]
		want := []Criterion{
			{Type: ExtensionName, Value: "acme.hello", HasValue: true},
			{Type: Target, Value: "Microsoft.VisualStudio.Code", HasValue: true},
			{Type: ExcludeWithFlags, Value: "4096", HasValue: true},
		}
		if !slices.Equal(f.Criteria, want) || f.PageNumber != 1 || f.PageSize != 1 || f.SortBy != NoneOrRelevance || f.SortOrder != DefaultOrder {
			t.Errorf("%s: filter %+v", c.file, f)
		}
		if !f.Lookup() || !slices.Equal(f.Values(ExtensionName), []string{"acme.hello"}) {
			t.Errorf("%s: not a lookup of acme.hello", c.file)
		}
		if v, ok := f.Value(Target); !ok || v != "Microsoft.VisualStudio.Code" {
			t.Errorf("%s: target %q", c.file, v)
		}
	}
	latest := IncludeLatestVersionOnly | IncludeStatistics | IncludeAssetURI | ExcludeNonValidated | IncludeVersionProperties |
		IncludeCategoryAndTags | IncludeFiles
	if latest != 950 || latest&^IncludeLatestVersionOnly|IncludeVersions != 439 {
		t.Errorf("the flags' numbers: %d", latest)
	}
	if !Flags(950).Has(IncludeLatestVersionOnly|IncludeFiles) || Flags(439).Has(IncludeLatestVersionOnly) {
		t.Error("Has")
	}
}

// R-VSX-007: the editors' other queries, built as VS Code 1.151.1's gallery client builds them (query and getExtensions of
// extensionGalleryService.ts; not captured from a run): a search of the extensions view with its category, tag and featured, and an
// update check by gallery UUIDs. An unknown filter type is kept and named (Q-VSX-37).
func TestR_VSX_007_SearchesAndUpdateChecksAreRead(t *testing.T) {
	search := `{"filters":[{"criteria":[{"filterType":5,"value":"Themes"},{"filterType":1,"value":"debuggers"},{"filterType":9},` +
		`{"filterType":10,"value":"yaml"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},{"filterType":12,"value":"4096"},` +
		`{"filterType":99,"value":"future"}],"pageNumber":2,"pageSize":50,"sortBy":4,"sortOrder":0}],"assetTypes":[],"flags":950}`
	q, err := Parse([]byte(search))
	if err != nil {
		t.Fatal(err)
	}
	f := q.Filters[0]
	if f.Lookup() || f.PageNumber != 2 || f.PageSize != 50 || f.SortBy != InstallCount {
		t.Errorf("search: %+v", f)
	}
	if v, _ := f.Value(SearchText); v != "yaml" || !f.Has(Featured) || f.Values(Featured) != nil {
		t.Errorf("search text %q, featured %v", v, f.Has(Featured))
	}
	if c := f.Criteria[2]; c.HasValue || c.Type != Featured {
		t.Errorf("featured: %+v", c)
	}
	if c := f.Criteria[6]; c.Type.Known() || c.Type.String() != "FilterType(99)" || c.Value != "future" {
		t.Errorf("unknown type: %+v %s", c, c.Type)
	}
	if !Category.Known() || ExtensionID.String() != "ExtensionId" {
		t.Error("names of the types")
	}

	ids := make([]string, 3)
	for i := range ids {
		ids[i] = fmt.Sprintf(`{"filterType":4,"value":"%08d-0000-5000-8000-000000000000"}`, i)
	}
	update := `{"filters":[{"criteria":[` + strings.Join(ids, ",") + `,{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":3,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	q, err = Parse([]byte(update))
	if err != nil {
		t.Fatal(err)
	}
	if got := q.Filters[0].Values(ExtensionID); len(got) != 3 || got[2] != "00000002-0000-5000-8000-000000000000" || !q.Filters[0].Lookup() {
		t.Errorf("update check: %v", got)
	}
}

// R-VSX-007, Q-VSX-37: absent members take Open VSX's defaults, unknown members are ignored, and what is no query of the gallery's
// shape is 400 vsx_invalid_query.
func TestR_VSX_007_ABodyOfAnotherShapeIsRefused(t *testing.T) {
	q, err := Parse([]byte(` {"filters":[{"criteria":[{"filterType":7,"value":"a.b"}]}],"extra":{"x":[1,2]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if f := q.Filters[0]; f.PageNumber != 1 || f.PageSize != DefaultPageSize || q.Flags != 0 {
		t.Errorf("defaults: %+v", f)
	}
	if q, err := Parse([]byte(`{"filters":[{"criteria":[],"pageNumber":0,"pageSize":0}]}`)); err != nil || q.Filters[0].PageNumber != 1 ||
		q.Filters[0].PageSize != DefaultPageSize {
		t.Errorf("zeros: %+v, %v", q, err)
	}
	if q, err := Parse([]byte(`{}`)); err != nil || len(q.Filters) != 0 {
		t.Errorf("an empty object: %+v, %v", q, err)
	}
	for _, body := range []string{
		``, `null`, `[]`, `"x"`, `{`, `{"filters":{}}`, `{"filters":[{"criteria":[{"value":"a.b"}]}]}`,
		`{"filters":[{"criteria":[{"filterType":"7","value":"a.b"}]}]}`, `{"filters":[{"criteria":[{"filterType":7,"value":4096}]}]}`,
		`{"filters":[{"criteria":[{"filterType":7.5}]}]}`, `{"filters":[{"criteria":[{"filterType":4294967296}]}]}`,
		`{"filters":[{"pageNumber":-1}]}`, `{"filters":[{"pageSize":-1}]}`, `{"filters":[{"sortBy":-1}]}`, `{"flags":-1}`,
		`{"flags":4294967296}`, `{"flags":950}{}`, `{"filters":[{"pageNumber":2147483648}]}`,
	} {
		if _, err := Parse([]byte(body)); code(err) != errs.CodeVSXInvalidQuery {
			t.Errorf("Parse(%s) = %v, want vsx_invalid_query", body, err)
		}
	}
	_, err = Parse([]byte(`{"filters":[{"criteria":[{"filterType":"7"}]}]}`))
	if err == nil || !strings.Contains(err.Error(), "criteria.0.filterType") {
		t.Errorf("the refusal does not name the member: %v", err)
	}
}

// R-VSX-007, Q-VSX-9, Q-VSX-36: each bound is taken at its value and refused one past it with 413 vsx_query_too_large; an update check
// of a thousand gallery UUIDs fits.
func TestR_VSX_007_EachBoundIsHeld(t *testing.T) {
	criteria := func(n int, c string) string { return strings.TrimSuffix(strings.Repeat(c+",", n), ",") }
	filters := func(n int) string { return strings.TrimSuffix(strings.Repeat(`{"criteria":[]},`, n), ",") }
	uuid := `{"filterType":4,"value":"2e01e907-d762-5bfe-96ff-232535c65e29"}`
	update := `{"filters":[{"criteria":[` + criteria(1000, uuid) + `,{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1000,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	for _, c := range []struct {
		name     string
		ok, over string
	}{
		{
			"the body", `{"filters":[]` + strings.Repeat(" ", MaxBody-len(`{"filters":[]}`)) + `}`,
			`{"filters":[]` + strings.Repeat(" ", MaxBody+1-len(`{"filters":[]}`)) + `}`,
		},
		{"the filters", `{"filters":[` + filters(MaxFilters) + `]}`, `{"filters":[` + filters(MaxFilters+1) + `]}`},
		{
			"the criteria", `{"filters":[{"criteria":[` + criteria(MaxCriteria, `{"filterType":7}`) + `]}]}`,
			`{"filters":[{"criteria":[` + criteria(MaxCriteria+1, `{"filterType":7}`) + `]}]}`,
		},
		{"the page size", fmt.Sprintf(`{"filters":[{"pageSize":%d}]}`, MaxPageSize), fmt.Sprintf(`{"filters":[{"pageSize":%d}]}`, MaxPageSize+1)},
		{
			"a value", `{"filters":[{"criteria":[{"filterType":10,"value":"` + strings.Repeat("ä", MaxValue) + `"}]}]}`,
			`{"filters":[{"criteria":[{"filterType":10,"value":"` + strings.Repeat("a", MaxValue+1) + `"}]}]}`,
		},
	} {
		if _, err := Read(strings.NewReader(c.ok)); err != nil {
			t.Errorf("%s at its bound: %v", c.name, err)
		}
		if _, err := Read(strings.NewReader(c.over)); code(err) != errs.CodeVSXQueryTooLarge {
			t.Errorf("%s past its bound: %v, want vsx_query_too_large", c.name, err)
		}
	}
	if len(update) > MaxBody {
		t.Fatalf("an update check of 1,000 UUIDs is %d bytes", len(update))
	}
	if q, err := Read(strings.NewReader(update)); err != nil || len(q.Filters[0].Values(ExtensionID)) != 1000 {
		t.Errorf("an update check of 1,000 UUIDs: %v", err)
	}
}
