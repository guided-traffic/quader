package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The pages of an ID's feed at a v2 upstream are read one at a time (R-NUGET-045, Q-NUGET-81120): a page is reduced to what Quader serves
// and decides by, the memory of its text is given back, and what is kept of every page counts against the bounds of the ID.
//
//	page as sent ─V2Feed.Read─▶ V2Page ─Text─▶ kept text (the serving path keeps it by the page's digest) ─V2Feed.Kept─▶ V2Page
//	  its own meter, given back     └────────────────────── counted and charged: Budget ◀──────────────────────────────────┘

// MaxV2Pages is the most pages of one ID's feed, which the number in the path of a page is held to as well. Chocolatey answers 40 entries
// a page and the PowerShell Gallery 100, so the 32,768 versions of MaxLeaves are at most 820 pages.
const MaxV2Pages = 1024

// V2Bounds are the bounds of one ID's feed (Q-NUGET-81120). The bytes of a page that came compressed are those of its text.
type V2Bounds struct {
	// Pages is the number of pages, at most MaxV2Pages, and Entries the number of entries over them.
	Pages, Entries int
	// PageBytes bounds one page as the upstream sends it, FeedBytes the pages together, KeptBytes what is kept of them together.
	PageBytes, FeedBytes, KeptBytes int64
	// TagBytes is the longest d:Tags that is kept whole (keptTags).
	TagBytes int
}

// DefaultV2Bounds are the bounds every remote reads a feed within.
func DefaultV2Bounds() V2Bounds {
	return V2Bounds{Pages: MaxV2Pages, Entries: MaxLeaves, PageBytes: 32 << 20, FeedBytes: 256 << 20, KeptBytes: 32 << 20, TagBytes: 8 << 10}
}

// v2Properties are the properties of an entry Quader reads, here and in the catalogue's search (v2Hit of the format): what v2Leaf,
// V2Page.add, v2LatestOf and ReadV2Entry name. The reader passes over every other one.
func v2Properties() odata.Properties {
	keep := odata.Properties{
		"Id": true, "Version": true, "NormalizedVersion": true, "RequireLicenseAcceptance": true, "Published": true, "Dependencies": true,
		"PackageHash": true, "PackageHashAlgorithm": true, "PackageSize": true, "IsLatestVersion": true, "IsAbsoluteLatestVersion": true,
		"DownloadCount": true, "VersionDownloadCount": true,
	}
	for _, name := range v2Texts() {
		keep[name] = true
	}
	return keep
}

// keptTags is what is kept of the d:Tags of an entry of an ID's feed: the tags as written up to most bytes, and of longer ones every word
// but those the PowerShell Gallery writes for each command of a module. shortened says that a word was left out.
func keptTags(tags string, most int) (kept string, shortened bool) {
	if len(tags) <= most {
		return tags, false
	}
	var b strings.Builder
	for word := range strings.FieldsSeq(tags) {
		if commandTag(word) {
			shortened = true
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(word)
	}
	if !shortened {
		return tags, false
	}
	return b.String(), true
}

// commandTag reports whether a tag names one command of a PowerShell module. None of them decides anything: a package's kind is read from
// PSModule and PSScript (R-NUGET-048).
func commandTag(word string) bool {
	for _, prefix := range [...]string{"PSCommand_", "PSCmdlet_", "PSFunction_", "PSDscResource_"} {
		if strings.HasPrefix(word, prefix) {
			return true
		}
	}
	return false
}

// V2PageFacts is what the bounds of a feed count of a page, and whether it names a next one.
type V2PageFacts struct {
	// Sent is the length of the page's text as the upstream sent it, Kept that of the texts kept of it.
	Sent    int64 `json:"sent"`
	Kept    int64 `json:"kept"`
	Entries int   `json:"entries"`
	More    bool  `json:"more,omitempty"`
}

// Facts are the page's facts.
func (p *V2Page) Facts() V2PageFacts {
	f := V2PageFacts{Sent: p.Sent, Entries: p.Entries, More: p.Next != nil}
	for i, l := range p.Leaves {
		f.Kept += int64(len(l.Entry) + len(p.Versions[i]))
	}
	for v, u := range p.Packages {
		f.Kept += int64(len(v) + len(u.String()))
	}
	for _, sum := range p.Hashes {
		f.Kept += int64(len(sum))
	}
	return f
}

// keptV2Page is a reduced page as its text writes it, after its facts.
type keptV2Page struct {
	Entries   []json.RawMessage   `json:"entries"`
	Versions  []string            `json:"versions"`
	Packages  map[string]string   `json:"packages,omitempty"`
	Hashes    map[string][]byte   `json:"hashes,omitempty"`
	Sizes     map[string]int64    `json:"sizes,omitempty"`
	Latest    map[string]V2Latest `json:"latest,omitempty"`
	Shortened map[string]bool     `json:"shortened,omitempty"`
	Next      string              `json:"next,omitempty"`
	Dropped   int                 `json:"dropped,omitempty"`
}

// Text writes the page for ReadV2PageFacts and V2Feed.Kept: its facts first, so that they are read without the rest. The text holds what
// the upstream says and nothing of who asked. What the writing holds, the text and the copy the encoder makes of it, is charged to m first.
func (p *V2Page) Text(m *workmem.Meter) ([]byte, error) {
	size := p.textBytes()
	if err := m.Add(2*size + entryBytes*int64(len(p.Leaves))); err != nil {
		return nil, err
	}
	k := keptV2Page{
		Entries: make([]json.RawMessage, len(p.Leaves)), Versions: p.Versions, Packages: make(map[string]string, len(p.Packages)),
		Hashes: p.Hashes, Sizes: p.Sizes, Latest: p.Latest, Shortened: p.Shortened, Dropped: p.Dropped,
	}
	for i, l := range p.Leaves {
		k.Entries[i] = l.Entry
	}
	for v, u := range p.Packages {
		k.Packages[v] = u.String()
	}
	if p.Next != nil {
		k.Next = p.Next.String()
	}
	var b bytes.Buffer
	b.Grow(int(size))
	enc := json.NewEncoder(&b) // it ends each value with a line feed
	if err := enc.Encode(p.Facts()); err != nil {
		return nil, internalV2(err)
	}
	if err := enc.Encode(k); err != nil {
		return nil, internalV2(err)
	}
	return b.Bytes(), nil
}

// textBytes is the most bytes Text writes: the entries, which are JSON as the encoder writes it, the page's other texts escaped, and for the
// names and the punctuation of the text and of each member more than they take.
func (p *V2Page) textBytes() int64 {
	const frame, member = 512, 48
	n := int64(frame)
	for i, l := range p.Leaves {
		n += int64(len(l.Entry)) + jsonBytes(p.Versions[i]) + 2
	}
	for v, u := range p.Packages {
		n += jsonBytes(v) + jsonBytes(u.String()) + 2
	}
	for v, sum := range p.Hashes {
		n += jsonBytes(v) + int64(base64.StdEncoding.EncodedLen(len(sum))) + 4
	}
	for v := range p.Sizes {
		n += jsonBytes(v) + member
	}
	for v := range p.Latest {
		n += jsonBytes(v) + member
	}
	for v := range p.Shortened {
		n += jsonBytes(v) + member
	}
	if p.Next != nil {
		n += jsonBytes(p.Next.String())
	}
	return n
}

// jsonBytes is the most bytes the JSON text of s takes: a byte outside plain ASCII, or one the encoder escapes, takes at most six.
func jsonBytes(s string) int64 {
	n := int64(len(s)) + 2
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' || strings.IndexByte(`"\<>&`, c) >= 0 {
			n += 5
		}
	}
	return n
}

// ReadV2PageFacts reads the facts of a page from its text.
func ReadV2PageFacts(text []byte) (V2PageFacts, error) {
	facts, _, _ := bytes.Cut(text, []byte{'\n'})
	var f V2PageFacts
	if err := json.Unmarshal(facts, &f); err != nil {
		return V2PageFacts{}, internalV2(err)
	}
	return f, nil
}

// readV2PageText reads a page from the text Text wrote.
func readV2PageText(text []byte) (*V2Page, error) {
	facts, err := ReadV2PageFacts(text)
	if err != nil {
		return nil, err
	}
	_, rest, _ := bytes.Cut(text, []byte{'\n'})
	var k keptV2Page
	if err := json.Unmarshal(rest, &k); err != nil {
		return nil, internalV2(err)
	}
	p := newV2Page()
	p.Sent, p.Entries, p.Dropped, p.Versions = facts.Sent, facts.Entries, k.Dropped, k.Versions
	p.Leaves = make([]Leaf, len(k.Entries))
	for i, e := range k.Entries {
		p.Leaves[i] = Leaf{Entry: e}
	}
	for v, raw := range k.Packages {
		if p.Packages[v], err = url.Parse(raw); err != nil {
			return nil, internalV2(err)
		}
	}
	if k.Next != "" {
		if p.Next, err = url.Parse(k.Next); err != nil {
			return nil, internalV2(err)
		}
	}
	p.keep(k)
	return p, nil
}

// keep takes the maps of a text over; one it does not hold stays empty.
func (p *V2Page) keep(k keptV2Page) {
	if k.Hashes != nil {
		p.Hashes = k.Hashes
	}
	if k.Sizes != nil {
		p.Sizes = k.Sizes
	}
	if k.Latest != nil {
		p.Latest = k.Latest
	}
	if k.Shortened != nil {
		p.Shortened = k.Shortened
	}
}

func internalV2(err error) error {
	return errs.E(errs.Internal, errs.CodeInternal, "The kept form of a NuGet v2 page cannot be written or read.", errs.WithCause(err))
}

// V2Feed reads the pages of one ID's feed, in their order, within the bounds of the feed and the budget it charges what it keeps to.
type V2Feed struct {
	bounds     V2Bounds
	lowerID    string
	origin     *url.URL
	b          *Budget
	pages      int
	entries    int
	sent, kept int64
}

// V2Feed returns a reader of the feed of lowerID; a relative address of a page is resolved against origin, the upstream's address.
func (b *Budget) V2Feed(bounds V2Bounds, lowerID string, origin *url.URL) *V2Feed {
	return &V2Feed{bounds: bounds, lowerID: lowerID, origin: origin, b: b}
}

// Read reads a page as the upstream sent it, under a meter of its own that is given back before Read returns, and keeps its reduced form.
func (f *V2Feed) Read(ctx context.Context, doc []byte) (*V2Page, error) {
	m := NewMeter(ctx)
	defer m.Release()
	p, err := ReadV2Page(doc, f.bounds, f.lowerID, f.origin, m)
	if err != nil {
		return nil, err
	}
	return p, f.keep(p.Facts())
}

// Kept reads a page from its text (V2Page.Text).
func (f *V2Feed) Kept(ctx context.Context, text []byte) (*V2Page, error) {
	m := NewMeter(ctx)
	defer m.Release()
	if err := m.Add(2 * int64(len(text))); err != nil {
		return nil, err
	}
	p, err := readV2PageText(text)
	if err != nil {
		return nil, err
	}
	return p, f.keep(p.Facts())
}

// keep counts a page against the feed's bounds and the budget, and charges what is kept of it.
func (f *V2Feed) keep(p V2PageFacts) error {
	if err := f.Count(p); err != nil {
		return err
	}
	if p.Kept > f.b.bytes {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"What Quader keeps of the upstream's NuGet v2 feed of "+f.lowerID+" is larger than what is left for one document.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, f.b.limit, f.b.limit-f.b.bytes+p.Kept))
	}
	if p.Entries > f.b.leaves {
		return f.tooManyEntries()
	}
	f.b.bytes, f.b.leaves = f.b.bytes-p.Kept, f.b.leaves-p.Entries
	return f.b.m.Add(p.Kept + entryBytes*int64(p.Entries))
}

// Count counts a page against the feed's bounds alone: a page past one is refused with the figure of that bound, and so is a page that
// names a next one past the last Quader reads.
func (f *V2Feed) Count(p V2PageFacts) error {
	f.pages, f.entries, f.sent, f.kept = f.pages+1, f.entries+p.Entries, f.sent+p.Sent, f.kept+p.Kept
	switch {
	case f.sent > f.bounds.FeedBytes:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The pages of the upstream's NuGet v2 feed of "+f.lowerID+" are together larger than Quader reads of one ID.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, f.bounds.FeedBytes, f.sent))
	case f.kept > f.bounds.KeptBytes:
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"What Quader keeps of the upstream's NuGet v2 feed of "+f.lowerID+" is larger than it keeps of one ID.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, f.bounds.KeptBytes, f.kept))
	case f.entries > f.bounds.Entries:
		return f.tooManyEntries()
	case p.More && f.pages >= f.bounds.Pages:
		return invalid("The upstream's NuGet v2 feed of " + f.lowerID + " has more than " + strconv.Itoa(f.bounds.Pages) +
			" pages; Quader reads at most that many of one ID.")
	}
	return nil
}

func (f *V2Feed) tooManyEntries() error {
	return invalid("The upstream's NuGet v2 feed of "+f.lowerID+" has more than "+strconv.Itoa(f.bounds.Entries)+
		" entries; Quader reads at most that many of one ID.", errs.WithBound(errs.BoundUpstreamListEntries, int64(f.bounds.Entries), int64(f.entries)))
}

// pageTooLarge is the refusal of a page past the bound of one page, for a decoder's refusal err.
func pageTooLarge(bounds V2Bounds, lowerID string, err error) error {
	seen, _ := errs.BoundOf(err)
	return V2PageTooLarge(bounds, lowerID, seen.Value)
}

// V2PageTooLarge is the refusal of a page of size bytes or more, past the bound of one page.
func V2PageTooLarge(bounds V2Bounds, lowerID string, size int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"A page of the upstream's NuGet v2 feed of "+lowerID+" is larger than Quader reads of one page.",
		errs.WithBound(errs.BoundUpstreamDocumentBytes, bounds.PageBytes, size))
}

// readV2Page reads the plain text of a page (ReadV2Page).
func readV2Page(plain []byte, bounds V2Bounds, lowerID string, origin *url.URL, m *workmem.Meter) (*V2Page, error) {
	if err := chargeFeed(plain, m); err != nil {
		return nil, err
	}
	feed, err := odata.ReadFeed(plain, int64(len(plain)), bounds.Entries, v2Properties())
	if err != nil {
		return nil, invalid("The upstream's NuGet v2 feed of " + lowerID + " cannot be read: " + shorten(err.Error()))
	}
	base := feedBase(feed.Base, origin)
	p := newV2Page()
	p.Sent = int64(len(plain))
	for _, e := range feed.Entries {
		p.addOfFeed(e, lowerID, base, bounds.TagBytes)
	}
	if feed.Next != "" && len(feed.Entries) > 0 {
		// A page without an entry ends the feed, whatever it names: the next page could not hold more.
		if u, err := resolve(base, feed.Next); err == nil {
			p.Next = u
		}
	}
	return p, nil
}

// CutV2PageServes reports whether the start of a page of the feed of lowerID, whose rest was cut off, holds an entry of the ID that was read
// whole, by the rules of ReadV2Page. A start that shows none says nothing of the ID, and neither does one that cannot be read or that came
// compressed.
func CutV2PageServes(start []byte, bounds V2Bounds, lowerID string, origin *url.URL) bool {
	if gzipCoded(start) || int64(len(start)) > bounds.PageBytes {
		return false
	}
	feed, err := odata.ReadFeedStart(start, bounds.Entries, v2Properties())
	if err != nil {
		return false
	}
	base, p := feedBase(feed.Base, origin), newV2Page()
	return slices.ContainsFunc(feed.Entries, func(e odata.UpstreamEntry) bool {
		_, ok := p.add(e, lowerID, base)
		return ok
	})
}

// addOfFeed is add for an entry of an ID's feed, whose tags are kept by keptTags.
func (p *V2Page) addOfFeed(e odata.UpstreamEntry, lowerID string, base *url.URL, tagBytes int) {
	tags, shortened := keptTags(e.Value("Tags"), tagBytes)
	if shortened {
		e.Properties["Tags"] = odata.UpstreamProperty{Value: tags}
	}
	if ver, ok := p.add(e, lowerID, base); ok && shortened {
		p.Shortened[ver] = true
	}
}
