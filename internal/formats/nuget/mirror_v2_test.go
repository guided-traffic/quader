package nuget

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// v2MirrorPage is a page of FindPackagesById with a size and a publication date per version ("1900" unlists it, as the galleries do).
func v2MirrorPage(id string, rows [][3]string, next string) []byte {
	var b strings.Builder
	b.WriteString(`<feed xml:base="` + v2Upstream + `" xmlns="http://www.w3.org/2005/Atom" xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices"` +
		` xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">`)
	for _, r := range rows {
		fmt.Fprintf(&b, `<entry><title type="text">%s</title><content type="application/zip" src="package/%s/%s"/><m:properties>`+
			`<d:Version>%s</d:Version><d:Published m:type="Edm.DateTime">%s-01-02T03:04:05</d:Published>`+
			`<d:PackageSize m:type="Edm.Int64">%s</d:PackageSize></m:properties></entry>`, id, id, r[0], r[0], r[1], r[2])
	}
	if next != "" {
		b.WriteString(`<link rel="next" href="` + next + `"/>`)
	}
	return []byte(b.String() + `</feed>`)
}

// v2MirrorUpstream is a fake upstream of a mirror whose service index is a v2 service document.
func v2MirrorUpstream() *fakeUpstream {
	f := newFakeUpstream(false, false)
	f.docs[canonDiscovery+"/"+indexFile] = []byte(v2Service)
	return f
}

// TestR_NUGET_045_AMirrorOfAV2UpstreamDiscoversByNamesAlone: a v2 upstream offers the method names alone (Q-NUGET-227), the feed and
// the listing are unavailable without a request, and the names are the include patterns without a wildcard.
func TestR_NUGET_045_AMirrorOfAV2UpstreamDiscoversByNamesAlone(t *testing.T) {
	l := lister(t)
	f := v2MirrorUpstream()
	got, err := l.MirrorMethods(context.Background(), f)
	if err != nil || !slices.Equal(got, []discover.Method{discover.MethodNames}) {
		t.Fatalf("methods %v, %v", got, err)
	}
	for _, m := range []discover.Method{discover.MethodFeed, discover.MethodListing} {
		if _, err := l.MirrorNames(context.Background(), f, discover.PageRequest{Method: m, Scope: admit("")}); !errors.Is(err, discover.ErrMethodUnavailable) {
			t.Errorf("%s: %v", m, err)
		}
	}
	p, err := l.MirrorNames(context.Background(), f, discover.PageRequest{
		Method: discover.MethodNames, Scope: discover.Scope{Include: []string{"Az.Accounts", "7zip.*"}, Admits: admit("").Admits},
	})
	if err != nil || !slices.Equal(p.Names, []string{"az.accounts"}) || !p.Done {
		t.Errorf("names %+v, %v", p, err)
	}
	if len(f.gets) != 0 {
		t.Errorf("requests of its own: %v", f.gets)
	}
}

// TestR_NUGET_045_TheMirrorPlanOfAV2UpstreamIsReadFromTheFeed: the plan of an ID of a v2 upstream reads the pages of its feed through
// the engine, the next page only after the page before names it, and plans every version newest first, the unlisted and the
// pre-release ones included, with the size its entry announces; it reads no version list and sends no request of its own. An ID the
// upstream does not have, or whose feed holds no entry, is an empty plan; a next page the upstream does not have fails the plan.
func TestR_NUGET_045_TheMirrorPlanOfAV2UpstreamIsReadFromTheFeed(t *testing.T) {
	l := lister(t)
	f := v2MirrorUpstream()
	f.docs[V2PagePath("acme.a", 0)] = v2MirrorPage("Acme.A", [][3]string{{"1.0.0", "1900", "1200"}, {"1.1.0", "2026", "1300"}},
		"FindPackagesById?id='Acme.A'&amp;$skiptoken='1.1.0','Acme.A'")
	f.docs[V2PagePath("acme.a", 1)] = v2MirrorPage("Acme.A", [][3]string{{"2.0.0-RC.1", "2026", "0"}, {"2.0.0", "2026", "1500"}}, "")
	plan, err := l.MirrorPlan(context.Background(), f, "Acme.A")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range plan.Items {
		got = append(got, fmt.Sprintf("%s/%v/%d/%s", it.Version, it.Prerelease, it.Size, it.Path))
	}
	want := []string{
		"2.0.0/false/1500/acme.a/2.0.0/acme.a.2.0.0.nupkg", "2.0.0-rc.1/false/0/acme.a/2.0.0-rc.1/acme.a.2.0.0-rc.1.nupkg",
		"1.1.0/false/1300/acme.a/1.1.0/acme.a.1.1.0.nupkg", "1.0.0/false/1200/acme.a/1.0.0/acme.a.1.0.0.nupkg",
	}
	if plan.Name != "acme.a" || !slices.Equal(got, want) {
		t.Fatalf("plan %s %v\nwant %v", plan.Name, got, want)
	}
	if want := []string{".nuget/index.json|doc", "acme.a/.v2/0.xml|doc", "acme.a/.v2/1.xml|doc"}; !slices.Equal(f.docReqs, want) {
		t.Errorf("documents %v, want %v", f.docReqs, want)
	}
	if len(f.gets) != 0 {
		t.Errorf("requests of its own: %v", f.gets)
	}

	f.docs[V2PagePath("acme.empty", 0)] = v2MirrorPage("Acme.Empty", nil, "")
	for _, name := range []string{"acme.missing", "acme.empty"} {
		if plan, err := l.MirrorPlan(context.Background(), f, name); err != nil || len(plan.Items) != 0 || plan.Name != name {
			t.Errorf("%s: %+v, %v", name, plan, err)
		}
	}

	f.docs[V2PagePath("acme.cut", 0)] = v2MirrorPage("Acme.Cut", [][3]string{{"1.0.0", "2026", "10"}}, "FindPackagesById?id='Acme.Cut'&amp;$skip=1")
	if _, err := l.MirrorPlan(context.Background(), f, "acme.cut"); codeOfErr(err) != string(errs.CodeNuGetInvalidUpstreamDocument) {
		t.Errorf("a next page the upstream does not have: %v", err)
	}
}
