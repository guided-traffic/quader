package remote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// v2Entry is one entry of a v2 feed page as a gallery writes it; an empty id is Chocolatey's, which names the ID only in the title.
func v2Entry(title, id, ver, src, published, deps, hash string) string {
	props := `<d:Version>` + ver + `</d:Version><d:Published m:type="Edm.DateTime">` + published + `</d:Published>` +
		`<d:Dependencies>` + deps + `</d:Dependencies><d:Description>about ` + ver + `</d:Description>`
	if id != "" {
		props = `<d:Id>` + id + `</d:Id>` + props
	}
	if hash != "" {
		props += `<d:PackageHash>` + hash + `</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>`
	}
	return `<entry><title type="text">` + title + `</title><content type="application/zip" src="` + src + `"/><m:properties>` + props + `</m:properties></entry>`
}

func v2FeedOf(base, next string, entries ...string) []byte {
	doc := `<?xml version="1.0" encoding="utf-8"?><feed xml:base="` + base + `" xmlns="http://www.w3.org/2005/Atom"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata">` +
		strings.Join(entries, "")
	if next != "" {
		doc += `<link rel="next" href="` + next + `"/>`
	}
	return []byte(doc + `</feed>`)
}

// TestR_NUGET_045_AnEntryOfAV2FeedIsReadAsARegistrationLeaf: a Chocolatey page (no d:Id, relative package addresses, a skiptoken
// next link) and a PowerShell Gallery page (d:Id, an xml:base without its slash) each give the leaves of the ID, the address of each
// package resolved against the feed, the SHA-512 an entry announces, and listed false for the 1900 of an unlisted version. An entry
// of another ID and one whose version does not parse are dropped and counted; an empty page names no next page. Microseconds, pages
// of three entries.
func TestR_NUGET_045_AnEntryOfAV2FeedIsReadAsARegistrationLeaf(t *testing.T) {
	origin, _ := url.Parse("https://up.test/api/v2/")
	sum := make([]byte, 64)
	sum[0] = 7
	hash := base64.StdEncoding.EncodeToString(sum)
	choco := v2FeedOf("https://up.test/api/v2/", "FindPackagesById?id='Acme.Widgets'&amp;$skiptoken='1.1.0','Acme.Widgets'",
		v2Entry("Acme.Widgets", "", "1.0.0", "package/Acme.Widgets/1.0.0", "2026-01-02T03:04:05.6", "acme.core:1.3.3:|acme.log::", hash),
		v2Entry("Acme.Widgets", "", "1.1.0", "package/Acme.Widgets/1.1.0", "1900-01-01T00:00:00", "", ""),
		v2Entry("Other.Thing", "", "1.2.0", "package/Other.Thing/1.2.0", "2026-01-02T03:04:05", "", ""),
		v2Entry("Acme.Widgets", "", "not-a-version", "package/Acme.Widgets/x", "2026-01-02T03:04:05", "", ""),
	)
	p, err := ReadV2Page(choco, DefaultV2Bounds(), "acme.widgets", origin, free())
	if err != nil {
		t.Fatal(err)
	}
	if p.Entries != 4 || p.Dropped != 2 || len(p.Leaves) != 2 {
		t.Fatalf("entries %d dropped %d leaves %d, want 4, 2, 2", p.Entries, p.Dropped, len(p.Leaves))
	}
	if got := p.Packages["1.0.0"].String(); got != "https://up.test/api/v2/package/Acme.Widgets/1.0.0" {
		t.Errorf("package of 1.0.0: %s", got)
	}
	if !reflect.DeepEqual(p.Hashes["1.0.0"], sum) || p.Hashes["1.1.0"] != nil {
		t.Errorf("hashes: %v", p.Hashes)
	}
	if p.Next == nil || p.Next.String() != "https://up.test/api/v2/FindPackagesById?id='Acme.Widgets'&$skiptoken='1.1.0','Acme.Widgets'" {
		t.Errorf("next: %v", p.Next)
	}
	leaf := Members(p.Leaves[0].Entry)
	for key, want := range map[string]string{
		"id": `"Acme.Widgets"`, "version": `"1.0.0"`, "listed": `true`, "published": `"2026-01-02T03:04:05.6Z"`, "description": `"about 1.0.0"`,
		"dependencyGroups": `[{"dependencies":[{"id":"acme.core","range":"1.3.3"},{"id":"acme.log"}]}]`,
	} {
		if string(leaf[key]) != want {
			t.Errorf("%s = %s, want %s", key, leaf[key], want)
		}
	}
	if unlisted := Members(p.Leaves[1].Entry)["listed"]; string(unlisted) != "false" {
		t.Errorf("an unlisted version: %s", unlisted)
	}

	gallery := v2FeedOf("https://up.test/api/v2", "",
		v2Entry("Acme.Widgets", "Acme.Widgets", "2.0.0", "https://up.test/api/v2/package/Acme.Widgets/2.0.0", "2026-01-02T03:04:05.753", "acme.core:[1.0.0, ):net8.0", ""))
	if p, err := ReadV2Page(gallery, DefaultV2Bounds(), "acme.widgets", origin, free()); err != nil || len(p.Leaves) != 1 || p.Next != nil {
		t.Errorf("a gallery page: %+v %v", p, err)
	}

	// An empty page ends the feed, whatever it names.
	if p, err := ReadV2Page(v2FeedOf("https://up.test/api/v2/", "FindPackagesById?$skip=100"), DefaultV2Bounds(), "acme.widgets", origin, free()); err != nil || p.Next != nil {
		t.Errorf("an empty page names a next page: %+v %v", p, err)
	}
	// Something that is no feed is the upstream's invalid document.
	if _, err := ReadV2Page([]byte(`<html/>`), DefaultV2Bounds(), "acme.widgets", origin, free()); !isCode(err, errs.CodeNuGetInvalidUpstreamDocument) {
		t.Errorf("no feed: %v", err)
	}
}

// TestR_NUGET_045_TheUpstreamsFeedIsReadWithinOneBudget: the pages of one ID count against one budget of entries, so that the
// pages together hold at most the bound. Microseconds, two pages of two entries.
func TestR_NUGET_045_TheUpstreamsFeedIsReadWithinOneBudget(t *testing.T) {
	origin, _ := url.Parse("https://up.test/api/v2/")
	page := v2FeedOf("https://up.test/api/v2/", "",
		v2Entry("A", "", "1.0.0", "package/A/1.0.0", "2026-01-02T03:04:05", "", ""),
		v2Entry("A", "", "1.1.0", "package/A/1.1.0", "2026-01-02T03:04:05", "", ""))
	bounds := DefaultV2Bounds()
	bounds.Entries = 3
	f := NewBudget(context.Background(), bounds.KeptBytes).V2Feed(bounds, "a", origin)
	if _, err := f.Read(context.Background(), page); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Read(context.Background(), page); errs.KindOf(err) != errs.UpstreamFailed {
		t.Errorf("the second page past the budget: %v", err)
	}
}

// TestR_NUGET_045_TheAnswersOfASearchAreReadWithinOneBudget: the answers one page of a v2 search is filled from count against one budget
// of bytes; what they hold is charged and given back, a replica without room is told from an answer that is no feed. Microseconds, two
// answers of under 1 KB.
func TestR_NUGET_045_TheAnswersOfASearchAreReadWithinOneBudget(t *testing.T) {
	answer := v2FeedOf("https://up.test/api/v2/", "", v2Entry("A", "", "1.0.0", "package/A/1.0.0", "2026-01-02T03:04:05", "", ""))
	g := &guard{limit: 1 << 20}
	ctx := workmem.With(context.Background(), g)
	b := NewBudget(ctx, int64(2*len(answer)-1))
	if f, err := b.V2Search(answer, 1); err != nil || len(f.Entries) != 1 {
		t.Fatalf("%+v, %v", f, err)
	}
	if g.held < 2*int64(len(answer)) {
		t.Errorf("%d bytes are charged for an answer of %d", g.held, len(answer))
	}
	if _, err := b.V2Search(answer, 1); !isCode(err, errs.CodeUpstreamItemTooLarge) {
		t.Errorf("the second answer past the budget: %v", err)
	}
	if b.Release(); g.held != 0 {
		t.Errorf("%d bytes stay charged", g.held)
	}
	if _, err := NewBudget(ctx, 1<<10).V2Search([]byte("<html/>"), 1); !isCode(err, errs.CodeNuGetInvalidUpstreamDocument) {
		t.Errorf("no feed: %v", err)
	}
	full := workmem.With(context.Background(), &guard{})
	if _, err := NewBudget(full, 1<<20).V2Search(answer, 1); !errors.Is(err, errNoRoom) {
		t.Errorf("a replica without room: %v", err)
	}
}

// TestR_NUGET_045_TheDependenciesOfAV2Entry: d:Dependencies as nuget.org, the PowerShell Gallery and Chocolatey write it.
// Microseconds.
func TestR_NUGET_045_TheDependenciesOfAV2Entry(t *testing.T) {
	for in, want := range map[string]string{
		"":                                  `null`,
		"a:1.0:":                            `[{"dependencies":[{"id":"a","range":"1.0"}]}]`,
		"a:[1.0, ):net8.0|b::net8.0|::net6": `[{"targetFramework":"net8.0","dependencies":[{"id":"a","range":"[1.0, )"},{"id":"b"}]},{"targetFramework":"net6"}]`,
		"a:1.0:NET8.0|b:2.0:net8.0":         `[{"targetFramework":"NET8.0","dependencies":[{"id":"a","range":"1.0"},{"id":"b","range":"2.0"}]}]`,
	} {
		got, _ := json.Marshal(V2Dependencies(in))
		if string(got) != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func isCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
