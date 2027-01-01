package remote

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_NUGET_045_ThePagesOfAFeedAreChargedOneAtATime: what reading a page costs is given back before the next page is read, so three
// pages hold at no time what two do, and what is kept of them until the budget is released. Microseconds, pages of 17 KB of small
// elements, which are charged more than one step of the meter.
func TestR_NUGET_045_ThePagesOfAFeedAreChargedOneAtATime(t *testing.T) {
	origin, _ := url.Parse("https://up.test/api/v2/")
	page := func(ver string) []byte {
		entry := v2Entry("A", "", ver, "package/A/"+ver, "2026-01-02T03:04:05", "", "")
		other := `<entry><m:properties>` + strings.Repeat("<d:X/>", odata.MaxEntryProperties) + `</m:properties></entry>`
		return v2FeedOf("https://up.test/api/v2/", "FindPackagesById?$skip="+ver, entry, strings.Repeat(other, 11))
	}
	read := func(versions ...string) *guard {
		g := &guard{limit: 1 << 30}
		ctx := workmem.With(context.Background(), g)
		b := NewBudget(ctx, DefaultV2Bounds().KeptBytes)
		f := b.V2Feed(DefaultV2Bounds(), "a", origin)
		for _, v := range versions {
			if p, err := f.Read(ctx, page(v)); err != nil || len(p.Leaves) != 1 {
				t.Fatalf("%+v, %v", p, err)
			}
		}
		if g.held == 0 || g.held >= g.most {
			t.Errorf("%d bytes stay charged of at most %d, want what is kept alone", g.held, g.most)
		}
		if b.Release(); g.held != 0 {
			t.Errorf("%d bytes stay charged after the release", g.held)
		}
		return g
	}
	one, three := read("1.0.0"), read("1.0.0", "1.1.0", "2.0.0")
	if one.most <= meterStep || three.most >= 2*one.most {
		t.Errorf("one page is charged %d bytes, three at most %d at once; want more than a step and less than two pages", one.most, three.most)
	}
}

// TestR_NUGET_045_LongTagsLoseTheWordsOfTheCommandsAlone: tags up to the bound stay as they are written; of longer ones the four kinds of
// word written for each command of a module go, whatever their number, and every other word stays in its order, the two a package's kind is
// read from among them (R-NUGET-048).
func TestR_NUGET_045_LongTagsLoseTheWordsOfTheCommandsAlone(t *testing.T) {
	const tags = "Acme  PSModule PSCommand_Get-A PSCmdlet_Get-A PSEdition_Core PSFunction_Set-B PSScript PSDscResource_C PSIncludes_Function PSCommand Commands_X"
	for _, c := range []struct {
		tags, want string
		most       int
		shortened  bool
	}{
		{tags: tags, most: len(tags), want: tags},
		{tags: tags, most: len(tags) - 1, want: "Acme PSModule PSEdition_Core PSScript PSIncludes_Function PSCommand Commands_X", shortened: true},
		{tags: "one  two three", most: 4, want: "one  two three"},
		{tags: "PSCommand_A PSCommand_B", most: 4, want: "", shortened: true},
	} {
		if got, shortened := keptTags(c.tags, c.most); got != c.want || shortened != c.shortened {
			t.Errorf("%d bytes of %q: %q, %v, want %q, %v", c.most, c.tags, got, shortened, c.want, c.shortened)
		}
	}
}

// TestR_NUGET_045_TheKeptFormOfAPageIsChargedBeforeItIsWritten: what writing a page's kept form takes, the text and the copy it is
// written from, is charged before it is written, whatever its texts are escaped to, and given back with the meter; a replica without room
// writes none. Microseconds, a page of 6 KB, a meter that charges byte by byte.
func TestR_NUGET_045_TheKeptFormOfAPageIsChargedBeforeItIsWritten(t *testing.T) {
	origin, _ := url.Parse("https://up.test/api/v2/")
	var entries []string
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0"} {
		e := strings.Replace(everyProperty(), "the Description", strings.Repeat("&lt;&amp;é&quot;", 20), 1)
		e = strings.ReplaceAll(strings.ReplaceAll(e, "1.0.0<", v+"<"), "Acme.A/1.0.0", "Acme.A/"+v+"?a=1&amp;b='&amp;&amp;&amp;'")
		entries = append(entries, e)
	}
	page, err := ReadV2Page(v2FeedOf("https://up.test/api/v2/", "FindPackagesById?$skip=4&amp;a=1", entries...), DefaultV2Bounds(), "acme.a", origin, free())
	if err != nil || len(page.Leaves) != 4 || len(page.Packages) != 4 || len(page.Latest) != 4 {
		t.Fatalf("%+v, %v", page, err)
	}
	g := &guard{limit: 1 << 20}
	m := workmem.NewMeter(workmem.With(context.Background(), g), 1)
	text, err := page.Text(m)
	if err != nil {
		t.Fatal(err)
	}
	if least := 2 * int64(len(text)); g.held < least || g.held > 2*least {
		t.Errorf("%d bytes are charged for a text of %d, want at least twice it and at most four times", g.held, len(text))
	}
	if m.Release(); g.held != 0 {
		t.Errorf("%d bytes stay charged", g.held)
	}
	small := workmem.NewMeter(workmem.With(context.Background(), &guard{limit: int64(len(text))}), 1)
	if text, err := page.Text(small); !errors.Is(err, errNoRoom) || text != nil {
		t.Errorf("a replica without room: %d bytes written, %v", len(text), err)
	}
}

// everyProperty is an entry of a feed with every property a gallery states, each with a value of its own, beside one no gallery does.
func everyProperty() string {
	var b strings.Builder
	for _, name := range []string{
		"Title", "Description", "Summary", "ReleaseNotes", "Copyright", "Language", "Authors", "Owners", "Tags", "ProjectUrl", "IconUrl",
		"LicenseUrl", "MinClientVersion", "PackageSourceUrl", "ProjectSourceUrl", "DocsUrl", "BugTrackerUrl", "MailingListUrl",
		"GalleryDetailsUrl", "ItemType", "NoSuchProperty",
	} {
		b.WriteString("<d:" + name + ">the " + name + "</d:" + name + ">")
	}
	b.WriteString(`<d:NormalizedVersion>1.0.0</d:NormalizedVersion><d:RequireLicenseAcceptance>true</d:RequireLicenseAcceptance>` +
		`<d:PackageSize>12</d:PackageSize><d:DownloadCount>34</d:DownloadCount><d:VersionDownloadCount>5</d:VersionDownloadCount>` +
		`<d:IsLatestVersion>true</d:IsLatestVersion><d:IsAbsoluteLatestVersion>true</d:IsAbsoluteLatestVersion>`)
	e := v2Entry("Acme.A", "Acme.A", "1.0.0", "package/Acme.A/1.0.0", "2026-01-02T03:04:05", "acme.b:1.0.0:net8.0", strings.Repeat("A", 86)+"==")
	return strings.Replace(e, "</m:properties>", b.String()+"</m:properties>", 1)
}

// TestR_NUGET_045_ThePropertiesQuaderReadsAreTheOnesItKeeps: an entry read with the list of kept properties gives the catalog entry, the
// page and the search entry it gives read whole; a page read from its kept text is the page that was written.
func TestR_NUGET_045_ThePropertiesQuaderReadsAreTheOnesItKeeps(t *testing.T) {
	origin, _ := url.Parse("https://up.test/api/v2/")
	doc := v2FeedOf("https://up.test/api/v2/", "FindPackagesById?$skip=1", everyProperty())
	read := func(keep odata.Properties) odata.UpstreamEntry {
		feed, err := odata.ReadFeed(doc, 1<<20, 1, keep)
		if err != nil {
			t.Fatal(err)
		}
		return feed.Entries[0]
	}
	kept, whole := read(v2Properties()), read(nil)
	if len(kept.Properties) >= len(whole.Properties) || kept.Value("ReleaseNotes") != "" {
		t.Errorf("%d properties kept of %d", len(kept.Properties), len(whole.Properties))
	}
	a, b := newV2Page(), newV2Page()
	a.addOfFeed(kept, "acme.a", origin, 1<<10)
	b.addOfFeed(whole, "acme.a", origin, 1<<10)
	if len(a.Leaves) != 1 || len(a.Hashes) != 1 || len(a.Sizes) != 1 || !reflect.DeepEqual(a, b) {
		t.Errorf("the page of an entry read with the list:\n%+v\nread whole:\n%+v", a, b)
	}
	x, okx := ReadV2Entry(kept)
	y, oky := ReadV2Entry(whole)
	if !okx || !oky || x.Downloads != 34 || !reflect.DeepEqual(x, y) {
		t.Errorf("the search entry read with the list:\n%+v\nread whole:\n%+v", x, y)
	}

	bounds := DefaultV2Bounds()
	bounds.TagBytes = 1
	page, err := ReadV2Page([]byte(strings.Replace(string(doc), "the Tags", "PSCommand_A kept", 1)), bounds, "acme.a", origin, free())
	if err != nil || !page.Shortened["1.0.0"] || page.Next == nil || string(Members(page.Leaves[0].Entry)["tags"]) != `"kept"` {
		t.Fatalf("%+v, %v", page, err)
	}
	text, err := page.Text(free())
	if err != nil {
		t.Fatal(err)
	}
	again, err := readV2PageText(text)
	if err != nil || !reflect.DeepEqual(again, page) {
		t.Errorf("read from its kept text:\n%+v, %v\nwant\n%+v", again, err, page)
	}
	if facts, err := ReadV2PageFacts(text); err != nil || facts != page.Facts() || !facts.More || facts.Entries != 1 {
		t.Errorf("the facts of the text: %+v, %v", facts, err)
	}
	if _, err := ReadV2PageFacts([]byte("no facts")); err == nil {
		t.Error("a text without facts was read")
	}
}
