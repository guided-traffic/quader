package odata

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// vector is one request a client was seen sending on 2026-12-18 against a stand-in feed that logged every request [V-run], or that
// its source builds [V-doc] (formats/nuget.md R-NUGET-042's table), below <v2feed>, and what the parser must read of it.
type vector struct {
	client string
	fn     Function
	query  string
	// filter is the $filter written anew (Filter.String), matches the rows of sampleRows it keeps ("<id>@<version>").
	filter  string
	matches []string
	check   func(t *testing.T, q Query)
}

// sampleRows are the versions the vectors' filters are evaluated on: three IDs as the clients' runs pushed them.
func sampleRows() []Row {
	tiny := []string{"PSModule", "quader", "PSCommand_Get-QdrTiny", "PSFunction_Get-QdrTiny"}
	rs := []Row{
		{ID: "QdrTiny", Version: version.MustParse("0.1.0"), Description: "A tiny module", Tags: tiny},
		{ID: "QdrTiny", Version: version.MustParse("0.2.0"), Description: "A tiny module", Tags: tiny},
		{ID: "QdrTiny", Version: version.MustParse("0.3.0"), Description: "A tiny module", Tags: tiny},
		{ID: "QdrTiny", Version: version.MustParse("1.0.0-beta"), Description: "A tiny module", Tags: tiny},
		{ID: "qdr-script", Version: version.MustParse("1.0.0"), Description: "A script", Tags: []string{"PSScript"}},
		{
			ID: "QdrDep", Version: version.MustParse("1.0.0"), Title: "Depends on qdrtiny", Description: "Chocolatey package",
			Tags: []string{"tiny", "admin"},
		},
		{ID: "Other", Version: version.MustParse("2.0.0"), Description: "Mentions QDR in its text"},
	}
	// The latest flags as LatestOf computes them per ID.
	byID := map[string][]rows.VersionEntry{}
	for _, r := range rs {
		byID[r.ID] = append(byID[r.ID], rows.VersionEntry{FullVersion: r.Version.FullNormalized(), Listed: true})
	}
	for i := range rs {
		latest, absolute := LatestOf(byID[rs[i].ID], false)
		rs[i].IsLatestVersion = rs[i].Version.URLForm() == latest
		rs[i].IsAbsoluteLatestVersion = rs[i].Version.URLForm() == absolute
	}
	return rs
}

var vectors = []vector{
	{
		client: "PSResourceGet 1.2.0", fn: FindPackagesByID,
		query:  "$filter=Id eq 'QdrTiny' and IsLatestVersion eq true&$inlinecount=allpages&id='QdrTiny'",
		filter: "Id eq 'QdrTiny' and IsLatestVersion eq true", matches: []string{"QdrTiny@0.3.0"},
		check: func(t *testing.T, q Query) {
			want(t, q.ID == "QdrTiny" && q.InlineCount && !q.HasTop && q.Limit() == DefaultPage && q.Pages(), "id, count, page", q)
			if id, ok := q.Filter.ID(); !ok || id != "qdrtiny" {
				t.Errorf("Filter.ID() = %q, %v", id, ok)
			}
		},
	},
	// The same request as PSResourceGet sends it: HttpUtility's encoding, a space as "+".
	{
		client: "PSResourceGet 1.2.0 (as encoded)", fn: FindPackagesByID,
		query:  "%24filter=Id+eq+%27QdrTiny%27+and+IsAbsoluteLatestVersion+eq+true&%24inlinecount=allpages&id=%27QdrTiny%27",
		filter: "Id eq 'QdrTiny' and IsAbsoluteLatestVersion eq true", matches: []string{"QdrTiny@1.0.0-beta"},
	},
	{
		client: "PSResourceGet 1.2.0", fn: FindPackagesByID,
		query:  "$filter=Id eq 'QdrTiny' and NormalizedVersion eq '0.1.0'&$inlinecount=allpages&id='QdrTiny'",
		filter: "Id eq 'QdrTiny' and NormalizedVersion eq '0.1.0'", matches: []string{"QdrTiny@0.1.0"},
	},
	// A version spelled otherwise compares by NuGet's precedence.
	{
		client: "PSResourceGet 1.2.0", fn: FindPackagesByID,
		query:  "$filter=Id eq 'QdrTiny' and NormalizedVersion eq '0.2'&$inlinecount=allpages&id='QdrTiny'",
		filter: "Id eq 'QdrTiny' and NormalizedVersion eq '0.2'", matches: []string{"QdrTiny@0.2.0"},
	},
	{
		client: "PSResourceGet 1.2.0", fn: FindPackagesByID,
		query: "$filter=NormalizedVersion ge '0.1.0' and NormalizedVersion lt '1.0.0' and IsPrerelease eq false and Id eq 'QdrTiny'" +
			"&$inlinecount=allpages&$skip=0&$orderby=NormalizedVersion desc&id='QdrTiny'",
		filter:  "NormalizedVersion ge '0.1.0' and NormalizedVersion lt '1.0.0' and IsPrerelease eq false and Id eq 'QdrTiny'",
		matches: []string{"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0"},
		check: func(t *testing.T, q Query) {
			want(t, q.OrderBy == OrderVersionDesc && q.Skip == 0 && !q.HasTop, "order, skip", q)
		},
	},
	{
		client: "PSResourceGet 1.2.0", fn: Search,
		query:  "$filter=IsLatestVersion and startswith(Id, 'Qdr')&$inlinecount=allpages&$skip=0&$top=100",
		filter: "IsLatestVersion and startswith(Id,'Qdr')", matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, q.HasTop && q.Top == 100 && !q.Pages() && q.Limit() == 100, "top", q)
		},
	},
	{
		client: "PSResourceGet 1.2.0 [V-doc]", fn: Search,
		query:  "$filter=IsLatestVersion and endswith(Id, 'Tiny')&$inlinecount=allpages&$skip=0&$top=100",
		filter: "IsLatestVersion and endswith(Id,'Tiny')", matches: []string{"QdrTiny@0.3.0"},
	},
	{
		client: "PSResourceGet 1.2.0 [V-doc]", fn: Search,
		query:   "$filter=IsLatestVersion and substringof('dr', Id)&$inlinecount=allpages&$skip=0&$top=100",
		filter:  "IsLatestVersion and substringof('dr',Id)",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0"},
	},
	{
		client: "PSResourceGet 1.2.0 [V-doc]", fn: Search,
		query:  "$filter=IsLatestVersion and startswith(Id, 'Qdr') and endswith(Id, 'Dep')&$inlinecount=allpages&$skip=0&$top=100",
		filter: "IsLatestVersion and startswith(Id,'Qdr') and endswith(Id,'Dep')", matches: []string{"QdrDep@1.0.0"},
	},
	{
		client: "PSResourceGet 1.2.0", fn: Search,
		query:   "$filter=IsLatestVersion and substringof('PSModule', Tags) eq true and substringof('quader', Tags) eq true&$inlinecount=allpages&$skip=0&$top=6000",
		filter:  "IsLatestVersion and substringof('PSModule',Tags) eq true and substringof('quader',Tags) eq true",
		matches: []string{"QdrTiny@0.3.0"},
		check:   func(t *testing.T, q Query) { want(t, q.Top == MaxTop, "$top 6000", q) },
	},
	{
		client: "PSResourceGet 1.2.0 [V-doc]", fn: Search,
		query:   "includePrerelease=true&$filter=IsAbsoluteLatestVersion and substringof('PSScript', Tags) eq false&$orderby=Id desc&$inlinecount=allpages&$skip=0&$top=6000",
		filter:  "IsAbsoluteLatestVersion and substringof('PSScript',Tags) eq false",
		matches: []string{"QdrTiny@1.0.0-beta", "QdrDep@1.0.0", "Other@2.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, q.IncludePrerelease && q.OrderBy == OrderIDDesc, "prerelease, Id desc", q)
		},
	},
	{
		client: "PSResourceGet 1.2.0", fn: Search,
		query:   "$filter=IsLatestVersion&searchTerm='tag:PSCommand_Get-QdrTiny'&$inlinecount=allpages&$skip=0&$top=6000",
		filter:  "IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, slices.Equal(q.Tags, []string{"PSCommand_Get-QdrTiny"}) && len(q.Words) == 0, "tag:", q)
		},
	},
	{
		client: "PowerShellGet 2.2.5", fn: FindPackagesByID, query: "id='QdrTiny'&$skip=0&$top=40",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
		check: func(t *testing.T, q Query) {
			want(t, q.Filter == nil && q.ID == "QdrTiny" && q.Top == 40, "no filter", q)
		},
	},
	// A wildcard in id names no ID that exists: an empty feed, not a refusal.
	{
		client: "PowerShellGet 2.2.5", fn: FindPackagesByID, query: "id='Qdr*'&$skip=0&$top=40",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
		check: func(t *testing.T, q Query) { want(t, q.ID == "Qdr*", "id as written", q) },
	},
	{
		client: "PowerShellGet 2.2.5", fn: Search,
		query:   "$filter=IsLatestVersion&searchTerm='Qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=40",
		filter:  "IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, slices.Equal(q.Words, []string{"Qdr"}) && !q.IncludePrerelease && !q.SemVer2, "words", q)
		},
	},
	{
		client: "PowerShellGet 2.2.5", fn: Search,
		query:   "$filter=IsLatestVersion&searchTerm=' tag:PSCommand_Get-QdrTiny'&targetFramework=''&includePrerelease=false&$skip=0&$top=40",
		filter:  "IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, slices.Equal(q.Tags, []string{"PSCommand_Get-QdrTiny"}) && q.SearchTerm == " tag:PSCommand_Get-QdrTiny", "tag", q)
		},
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: Search,
		query:   "$filter=IsLatestVersion&$orderby=Id&searchTerm='qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=30&semVerLevel=2.0.0",
		filter:  "IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
		check: func(t *testing.T, q Query) {
			want(t, q.OrderBy == OrderID && q.SemVer2 && q.Top == 30, "order, semVerLevel", q)
		},
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: Search,
		query:   "$filter=IsAbsoluteLatestVersion&$orderby=Id&searchTerm='qdr'&targetFramework=''&includePrerelease=true&$skip=0&$top=30&semVerLevel=2.0.0",
		filter:  "IsAbsoluteLatestVersion",
		matches: []string{"QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
		check:   func(t *testing.T, q Query) { want(t, q.IncludePrerelease, "includePrerelease", q) },
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: Packages, query: "$filter=(tolower(Id) eq 'qdrtiny') and IsLatestVersion&semVerLevel=2.0.0",
		filter: "tolower(Id) eq 'qdrtiny' and IsLatestVersion", matches: []string{"QdrTiny@0.3.0"},
		check: func(t *testing.T, q Query) {
			if id, ok := q.Filter.ID(); !ok || id != "qdrtiny" {
				t.Errorf("Filter.ID() = %q, %v", id, ok)
			}
		},
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: FindPackagesByID, query: "id='qdrtiny'&semVerLevel=2.0.0",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: Packages,
		query: "$filter=((((Id ne null) and substringof('qdr',tolower(Id))) or ((Description ne null) and substringof('qdr',tolower(Description)))) " +
			"or ((Tags ne null) and substringof(' qdr ',tolower(Tags)))) and IsLatestVersion&$orderby=Id&$skip=0&$top=30&semVerLevel=2.0.0",
		filter: "(Id ne null and substringof('qdr',tolower(Id)) or Description ne null and substringof('qdr',tolower(Description)) " +
			"or Tags ne null and substringof(' qdr ',tolower(Tags))) and IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
	},
	// The same list as NuGet.Client's V2FeedQueryBuilder writes it, the spaces as %20, and a tag found only with its spaces.
	{
		client: "NuGet.Client 7.9.1 [V-doc]", fn: Packages,
		query:  "$filter=((Tags%20ne%20null)%20and%20substringof('%20admin%20',tolower(Tags)))%20and%20IsLatestVersion&$orderby=Id&$skip=0&$top=30&semVerLevel=2.0.0",
		filter: "Tags ne null and substringof(' admin ',tolower(Tags)) and IsLatestVersion", matches: []string{"QdrDep@1.0.0"},
	},
	{
		client: "NuGet.Client 7.9.1 [V-doc]", fn: Packages, query: "semVerLevel=2.0.0",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
	},
	{
		client: ".NET CLI 10.0.403, nuget.exe 7.9.0", fn: FindPackagesByID, query: "id='qdrdep'&semVerLevel=2.0.0",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
		check: func(t *testing.T, q Query) { want(t, q.ID == "qdrdep" && q.SemVer2, "id", q) },
	},
	{
		client: ".NET CLI 10.0.403, nuget.exe 7.9.0", fn: Search,
		query:   "$filter=IsLatestVersion&searchTerm='qdr'&targetFramework=''&includePrerelease=false&$skip=0&$top=20&semVerLevel=2.0.0",
		filter:  "IsLatestVersion",
		matches: []string{"QdrTiny@0.3.0", "qdr-script@1.0.0", "QdrDep@1.0.0", "Other@2.0.0"},
	},
	// A quote inside a quoted value is doubled.
	{
		client: "NuGet.Client 7.9.1 [V-doc]", fn: Search, query: "searchTerm='it''s'&targetFramework='net8.0|netstandard2.0'&$skip=0&$top=20",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
		check: func(t *testing.T, q Query) {
			want(t, q.SearchTerm == "it's" && q.TargetFramework == "net8.0|netstandard2.0", "quotes", q)
		},
	},
	{
		client: "Chocolatey CLI 2.8.0", fn: PackageByKey, query: "",
		matches: []string{
			"QdrTiny@0.1.0", "QdrTiny@0.2.0", "QdrTiny@0.3.0", "QdrTiny@1.0.0-beta", "qdr-script@1.0.0", "QdrDep@1.0.0",
			"Other@2.0.0",
		},
	},
}

func want(t *testing.T, ok bool, what string, q Query) {
	t.Helper()
	if !ok {
		t.Errorf("%s not read as expected: %+v", what, q)
	}
}

func matching(f *Filter) []string {
	var out []string
	for _, r := range sampleRows() {
		if f.Match(&r) {
			out = append(out, r.ID+"@"+r.Version.FullNormalized())
		}
	}
	return out
}

// TestR_NUGET_042_TheFormsTheClientsSend reads every request of R-NUGET-042's table to the predicate it means, writes it anew to a
// text that reads back to the same query, and refuses every other form with nuget_v2_query_unsupported naming its part.
func TestR_NUGET_042_TheFormsTheClientsSend(t *testing.T) {
	for _, v := range vectors {
		t.Run(v.client+" "+v.fn.String()+"?"+v.query, func(t *testing.T) {
			q, err := ParseQuery(v.fn, v.query)
			if err != nil {
				t.Fatalf("ParseQuery: %v", err)
			}
			if got := q.Filter.String(); got != v.filter {
				t.Errorf("filter written as %q, want %q", got, v.filter)
			}
			if got := matching(q.Filter); !slices.Equal(got, v.matches) {
				t.Errorf("the filter keeps %v, want %v", got, v.matches)
			}
			if v.check != nil {
				v.check(t, q)
			}
			again, err := ParseQuery(v.fn, q.Encode())
			if err != nil || again.Encode() != q.Encode() {
				t.Errorf("the query written anew %q reads back as %q (%v)", q.Encode(), again.Encode(), err)
			}
		})
	}

	// The key of one version, as the Chocolatey CLI and NuGet.Client send it.
	for seg, want := range map[string][2]string{
		"Packages(Id='qdrtiny',Version='0.1.0')":    {"qdrtiny", "0.1.0"},
		"Packages(Id='QdrTiny', Version='1.0.0-b')": {"QdrTiny", "1.0.0-b"},
		"Packages(Id='a''b',Version='1')":           {"a'b", "1"},
	} {
		if id, ver, ok := ParseKey(seg); !ok || id != want[0] || ver != want[1] {
			t.Errorf("ParseKey(%q) = %q, %q, %v", seg, id, ver, ok)
		}
	}
	for _, seg := range []string{
		"Packages()", "Packages(Id='a')", "Packages(Version='1',Id='a')", "Packages(Id='a',Version='1')x",
		"Packages(Id=a,Version=1)", "Packages(Id='a',Version='1',Foo='x')", "FindPackagesById(Id='a',Version='1')",
	} {
		if _, _, ok := ParseKey(seg); ok {
			t.Errorf("ParseKey(%q) accepted", seg)
		}
	}

	refused := []struct {
		fn    Function
		query string
		part  string
	}{
		{Packages, "$expand=Dependencies", `"$expand"`},
		{Packages, "$format=json", `"$format"`},
		{FindPackagesByID, "id='a'&$skiptoken='x'", `"$skiptoken"`},
		{Packages, "$filter=not IsLatestVersion", `"not"`},
		{Packages, "$filter=indexof(Id, 'a') eq 1", `"indexof"`},
		{Packages, "$filter=Authors eq 'x'", `"Authors"`},
		{Packages, "$filter=Id add 'x'", `"add"`},
		{Packages, "$filter=IsLatestVersion gt true", "gt"},
		{Packages, "$filter=Id eq 1", `"1"`},
		{Packages, "$filter=Id eq true", "Id"},
		{Packages, "$filter=IsPrerelease eq 'x'", "IsPrerelease"},
		{Packages, "$filter=NormalizedVersion eq 'abc'", `"abc"`},
		{Packages, "$filter=tolower(Id) gt null", "gt"},
		{Packages, "$filter=tolower(IsPrerelease) eq 'x'", "IsPrerelease"},
		{Packages, "$filter=substringof('a', IsPrerelease)", "IsPrerelease"},
		{Packages, "$filter=startswith(Id,'a') ne true", "ne"},
		{Packages, "$filter=startswith(Id,'a') eq 'x'", "startswith"},
		{Packages, "$filter=Id", "Id"},
		{Packages, "$filter=Id eq 'x' and", "ends"},
		{Packages, "$filter=Id eq 'x", "not closed"},
		{Packages, "$filter=Id eq 'a' xor Id eq 'b'", `"xor"`},
		{Packages, "$filter=" + strings.Repeat("(", MaxDepth+1) + "IsLatestVersion" + strings.Repeat(")", MaxDepth+1), "32"},
		{Packages, "$filter=Id eq '" + strings.Repeat("a", MaxFilterBytes) + "'", "4096"},
		{Packages, "$top=6001", `"6001"`},
		{Packages, "$top=-1", `"-1"`},
		{Packages, "$skip=x", `"x"`},
		{Packages, "$orderby=Title", `"Title"`},
		{Packages, "$orderby=Id,NormalizedVersion", `"Id,NormalizedVersion"`},
		{Packages, "$inlinecount=all", `"all"`},
		{FindPackagesByID, "id=QdrTiny", `"QdrTiny"`},
		{FindPackagesByID, "", "names no id"},
		{FindPackagesByID, "id='a'&id='b'", `"id"`},
		{FindPackagesByID, "id='a'&searchTerm='x'", `"searchTerm"`},
		{FindPackagesByID, "id='a'&includePrerelease=true", `"includePrerelease"`},
		{Search, "includePrerelease=yes", `"yes"`},
		{Search, "semVerLevel=two", `"two"`},
		{Search, "searchTerm='x'y", `"'x'y"`},
		{Search, "foo=bar", `"foo"`},
		{PackageByKey, "$filter=IsLatestVersion", `"$filter"`},
		{Packages, "a=%zz", "URL query"},
	}
	for _, r := range refused {
		_, err := ParseQuery(r.fn, r.query)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != CodeQueryUnsupported || e.Kind != errs.Invalid {
			t.Errorf("%s?%s: %v, want a 400 %s", r.fn, clipTest(r.query), err, CodeQueryUnsupported)
			continue
		}
		if !strings.Contains(e.Detail, r.part) {
			t.Errorf("%s?%s: the message %q does not name %s", r.fn, clipTest(r.query), e.Detail, r.part)
		}
	}
}

func clipTest(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

// TestR_NUGET_042_TheBounds holds the parser's bounds at their edge: 4 KiB of $filter, 32 parentheses open at once, $top 6,000.
func TestR_NUGET_042_TheBounds(t *testing.T) {
	text := "Id eq '" + strings.Repeat("a", MaxFilterBytes-len("Id eq ''")) + "'"
	if _, err := ParseFilter(text); len(text) != MaxFilterBytes || err != nil {
		t.Errorf("a $filter of %d bytes: %v", len(text), err)
	}
	if _, err := ParseFilter(text + " "); err == nil {
		t.Error("a $filter of 4097 bytes is read")
	}
	// The bound holds for the text written anew, which a next link carries.
	grows := strings.TrimSuffix(strings.Repeat("Id eq'a' or ", 341), " or ")
	if _, err := ParseFilter(grows); len(grows) > MaxFilterBytes || err == nil {
		t.Errorf("a $filter of %d bytes written anew in more than 4096 is read", len(grows))
	}
	deep := strings.Repeat("(", MaxDepth) + "IsLatestVersion" + strings.Repeat(")", MaxDepth)
	if _, err := ParseFilter(deep); err != nil {
		t.Errorf("32 parentheses: %v", err)
	}
	// A function's parentheses count as well.
	if _, err := ParseFilter(strings.Repeat("(", MaxDepth-1) + "substringof('a',Id)" + strings.Repeat(")", MaxDepth-1)); err != nil {
		t.Errorf("31 parentheses and a function: %v", err)
	}
	if _, err := ParseFilter(strings.Repeat("(", MaxDepth) + "substringof('a',Id)" + strings.Repeat(")", MaxDepth)); err == nil {
		t.Error("32 parentheses and a function's are read")
	}
	if q, err := ParseQuery(Search, "$top=6000"); err != nil || q.Limit() != MaxTop {
		t.Errorf("$top=6000: %v, %d", err, q.Limit())
	}
	if q, err := ParseQuery(Search, "$top=0"); err != nil || q.Limit() != 0 {
		t.Errorf("$top=0: %v, %d", err, q.Limit())
	}
}

// TestR_NUGET_042_TheNextLinkAndTheOrder: a next link is the query written anew with the next $skip on Quader's own address, and the
// order asked falls back to ID and version, so that a page boundary loses and repeats no entry.
func TestR_NUGET_042_TheNextLinkAndTheOrder(t *testing.T) {
	q, err := ParseQuery(FindPackagesByID, "id='Az.Accounts'&$filter=IsLatestVersion%20eq%20true&semVerLevel=2.0.0&$select=Id,Version&$inlinecount=allpages")
	if err != nil {
		t.Fatal(err)
	}
	const feed = "https://quader.example.com/api/nuget/acme/ps-all/v2"
	got := NextLink(feed, q, 100)
	const want = feed + "/FindPackagesById()?$filter=IsLatestVersion%20eq%20true&id=%27Az.Accounts%27&semVerLevel=2.0.0&$inlinecount=allpages&$skip=100"
	if got != want {
		t.Errorf("NextLink = %s\n want %s", got, want)
	}

	a := Row{ID: "B", Version: version.MustParse("1.0.0")}
	b := Row{ID: "a", Version: version.MustParse("2.0.0")}
	c := Row{ID: "A", Version: version.MustParse("1.0.0")}
	for _, tc := range []struct {
		o    Order
		want []string
	}{
		{OrderNone, []string{"A@1.0.0", "a@2.0.0", "B@1.0.0"}},
		{OrderID, []string{"A@1.0.0", "a@2.0.0", "B@1.0.0"}},
		{OrderIDDesc, []string{"B@1.0.0", "A@1.0.0", "a@2.0.0"}},
		{OrderVersion, []string{"A@1.0.0", "B@1.0.0", "a@2.0.0"}},
		{OrderVersionDesc, []string{"a@2.0.0", "A@1.0.0", "B@1.0.0"}},
	} {
		rs := []Row{a, b, c}
		slices.SortFunc(rs, func(x, y Row) int { return tc.o.Compare(&x, &y) })
		var got []string
		for _, r := range rs {
			got = append(got, r.ID+"@"+r.Version.FullNormalized())
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("order %d: %v, want %v", tc.o, got, tc.want)
		}
	}
}

// FuzzQuery feeds the parser arbitrary queries (R-NUGET-042, R-ARCH-028): it never panics, refuses only with
// nuget_v2_query_unsupported, and a query it reads is written anew to a text it reads back to the same query.
func FuzzQuery(f *testing.F) {
	for _, v := range vectors {
		f.Add(uint8(v.fn), v.query)
	}
	f.Add(uint8(Packages), "$filter="+strings.Repeat("(", MaxDepth+1)+"IsLatestVersion")
	f.Add(uint8(Search), "$filter=substringof('''',tolower(Title)) eq false or not Id&$orderby=Id desc")
	// A text that grows when it is written anew.
	f.Add(uint8(Packages), "$filter="+strings.TrimSuffix(strings.Repeat("Id eq'a' or ", 341), " or "))
	rs := sampleRows()
	f.Fuzz(func(t *testing.T, fn uint8, query string) {
		fun := Function(fn%4 + 1)
		q, err := ParseQuery(fun, query)
		if err != nil {
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != CodeQueryUnsupported || e.Kind != errs.Invalid {
				t.Fatalf("an unexpected error: %#v", err)
			}
			return
		}
		for i := range rs {
			q.Filter.Match(&rs[i])
		}
		text := q.Encode()
		again, err := ParseQuery(fun, text)
		if err != nil {
			t.Fatalf("the query written anew %q is refused: %v", text, err)
		}
		if again.Encode() != text || again.Filter.String() != q.Filter.String() {
			t.Fatalf("%q reads back as %q", text, again.Encode())
		}
	})
}

// TestR_NUGET_045_TheTextsAFilterCompares: the texts of a filter's comparisons and functions, in the order written, are what a remote
// asks the withheld-query rule about before the filter leaves for its upstream. Microseconds.
func TestR_NUGET_045_TheTextsAFilterCompares(t *testing.T) {
	q, err := ParseQuery(Packages, "$filter="+url.QueryEscape("(tolower(Id) eq 'acme.secret' or startswith(Id,'Acme.')) and IsLatestVersion"))
	if err != nil {
		t.Fatal(err)
	}
	if got := q.Filter.Texts(); !slices.Equal(got, []string{"acme.secret", "Acme."}) {
		t.Errorf("texts %q", got)
	}
	if got := (*Filter)(nil).Texts(); got != nil {
		t.Errorf("no filter: %q", got)
	}
}
