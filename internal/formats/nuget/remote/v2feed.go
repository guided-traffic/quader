package remote

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The feed of an ID at an upstream that speaks NuGet v2 (R-NUGET-045): FindPackagesById and the pages its next links name, each
// stored as the upstream sent it. A page is read here into the leaves the registration's conversion reads (Convert), so that the
// version list and the registration of a v2 upstream are rendered by the renderer of every other remote, and into what the fill of
// a package needs: the address of its .nupkg and the SHA-512 the entry announces.

// The bounds of one ID's feed (R-NUGET-045, Q-NUGET-237): the entries and the bytes of every page together, as a v3 registration is
// read within MaxLeaves (Q-NUGET-83), and the pages, so that an upstream that names a next page without end costs at most this many
// requests. Chocolatey answers 40 entries a page and the PowerShell Gallery 100, so 32,768 versions are at most 820 pages.
const (
	MaxV2FeedBytes = 32 << 20
	MaxV2Pages     = 1024
)

// V2Page is what one page of an upstream's v2 feed of an ID says.
type V2Page struct {
	// Leaves are the entries of the ID, each as the catalog entry Convert reads, and Versions their versions' URL forms, in order.
	Leaves   []Leaf
	Versions []string
	// Packages are the addresses of the .nupkg the entries name, by the version's URL form; a version without one is asked at the
	// address the remote derives.
	Packages map[string]*url.URL
	// Hashes are the SHA-512 digests the entries announce, by the version's URL form (Q-NUGET-224).
	Hashes map[string][]byte
	// Sizes are the package sizes the entries announce (d:PackageSize), by the version's URL form; a mirror's plan reads them
	// (R-REPO-052).
	Sizes map[string]int64
	// Latest are the latest flags of the entries that state one, by the version's URL form.
	Latest map[string]V2Latest
	// Next is the address of the next page, nil for none.
	Next *url.URL
	// Entries is the number of entries the page holds, Dropped the number of them that are left out: another ID, a version that
	// does not parse, or a package address that cannot be used.
	Entries, Dropped int
}

// V2Latest are the two latest flags an upstream states of a version: d:IsLatestVersion and d:IsAbsoluteLatestVersion.
type V2Latest struct{ Latest, Absolute bool }

func v2LatestOf(e odata.UpstreamEntry) V2Latest {
	flag := func(name string) bool {
		b, err := strconv.ParseBool(strings.TrimSpace(e.Value(name)))
		return err == nil && b
	}
	return V2Latest{Latest: flag("IsLatestVersion"), Absolute: flag("IsAbsoluteLatestVersion")}
}

// ReadV2Page reads a stored page of the feed of lowerID within max bytes and maxEntries entries. A relative address is resolved
// against the feed's xml:base, else against origin, the upstream's address; whether a host may be asked is the engine's to judge
// (the origin and the remote's extra hosts). A page that is no Atom feed, or exceeds a bound, is the 502
// nuget_invalid_upstream_document.
func ReadV2Page(doc []byte, max int64, maxEntries int, lowerID string, origin *url.URL, m *workmem.Meter) (*V2Page, error) {
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	return readV2Page(plain, maxEntries, lowerID, origin, m)
}

func readV2Page(plain []byte, maxEntries int, lowerID string, origin *url.URL, m *workmem.Meter) (*V2Page, error) {
	if err := chargeFeed(plain, m); err != nil {
		return nil, err
	}
	feed, err := odata.ReadFeed(plain, int64(len(plain)), maxEntries)
	if err != nil {
		return nil, invalid("The upstream's NuGet v2 feed of " + lowerID + " cannot be read: " + shorten(err.Error()))
	}
	base := feedBase(feed.Base, origin)
	p := newV2Page()
	for _, e := range feed.Entries {
		p.add(e, lowerID, base)
	}
	if feed.Next != "" && len(feed.Entries) > 0 {
		// A page without an entry ends the feed, whatever it names: the next page could not hold more.
		if u, err := resolve(base, feed.Next); err == nil {
			p.Next = u
		}
	}
	return p, nil
}

func newV2Page() *V2Page {
	return &V2Page{Packages: map[string]*url.URL{}, Hashes: map[string][]byte{}, Sizes: map[string]int64{}, Latest: map[string]V2Latest{}}
}

// add reads an entry into the page; one that is no version of lowerID, or whose package address cannot be used, is counted and left out.
func (p *V2Page) add(e odata.UpstreamEntry, lowerID string, base *url.URL) {
	p.Entries++
	leaf, ver, ok := v2Leaf(e, lowerID)
	if !ok {
		p.Dropped++
		return
	}
	if e.ContentSrc != "" {
		u, err := resolve(base, e.ContentSrc)
		if err != nil {
			p.Dropped++ // an address that cannot be used names no package
			return
		}
		p.Packages[ver] = u // its host is the engine's to judge when the package is fetched (R-REPO-043)
	}
	if strings.EqualFold(e.Value("PackageHashAlgorithm"), "SHA512") {
		if sum, err := base64.StdEncoding.DecodeString(strings.TrimSpace(e.Value("PackageHash"))); err == nil && len(sum) == 64 {
			p.Hashes[ver] = sum
		}
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(e.Value("PackageSize")), 10, 64); err == nil && n > 0 {
		p.Sizes[ver] = n
	}
	if l := v2LatestOf(e); l != (V2Latest{}) {
		p.Latest[ver] = l
	}
	p.Leaves, p.Versions = append(p.Leaves, leaf), append(p.Versions, ver)
}

// ReadV2EntryPage reads an upstream's answer of one version, Packages(Id='…',Version='…') (Q-NUGET-66240), within max bytes as a page
// that holds its one entry, no other ID's and no other version's: an answer that is not the entry of ver of lowerID is the 502
// nuget_invalid_upstream_document. The address of its package is resolved as a page's is.
func ReadV2EntryPage(doc []byte, max int64, lowerID, ver string, origin *url.URL, m *workmem.Meter) (*V2Page, error) {
	plain, err := decode(doc, max, m)
	if err != nil {
		return nil, err
	}
	if err := chargeFeed(plain, m); err != nil {
		return nil, err
	}
	e, base, err := odata.ReadEntry(plain, max)
	if err != nil {
		return nil, invalid("The upstream's NuGet v2 entry of " + lowerID + " cannot be read: " + shorten(err.Error()))
	}
	p := newV2Page()
	p.add(*e, lowerID, feedBase(base, origin))
	if len(p.Versions) != 1 || p.Versions[0] != ver {
		return nil, invalid("The upstream's NuGet v2 entry asked for " + lowerID + " " + ver + " is not the entry of that version.")
	}
	return p, nil
}

// chargeFeed charges what reading a feed holds: an entry's texts are copied twice, into the feed and into its catalog entry, and each
// property is a member of a map; the reader bounds the entries and their properties.
func chargeFeed(plain []byte, m *workmem.Meter) error {
	return m.Add(2*int64(len(plain)) + valueBytes*int64(bytes.Count(plain, []byte{'<'})))
}

// V2Search reads one answer of an upstream's v2 search, of at most maxEntries entries, within what is left of the bytes: the answers one
// page of a client is filled from are read within them together (Q-NUGET-3840). An answer that is no Atom feed, or exceeds a bound, is
// the upstream's failure.
func (b *Budget) V2Search(doc []byte, maxEntries int) (*odata.UpstreamFeed, error) {
	plain, err := decode(doc, b.bytes, b.m)
	if err != nil {
		return nil, err
	}
	b.bytes -= int64(len(plain))
	if err := chargeFeed(plain, b.m); err != nil {
		return nil, err
	}
	feed, err := odata.ReadFeed(plain, int64(len(plain)), maxEntries)
	if err != nil {
		return nil, invalid("The upstream's NuGet v2 search answer cannot be read: " + shorten(err.Error()))
	}
	return feed, nil
}

// V2Entry is one entry of an upstream's v2 search as a remote reads it (R-NUGET-045): the version as the registration's conversion
// reads it, the SHA-512 and the size the entry announces (nil and 0 for none), its download counts and the latest flags the upstream
// stated.
type V2Entry struct {
	LowerID                           string
	Version                           Version
	SHA512                            []byte
	Size, Downloads, VersionDownloads int64
	IsLatest, IsAbsoluteLatest        bool
}

// ReadV2Entry reads an entry of an upstream's v2 search, which names its own ID: d:Id, else the Atom title, as an ID's feed does
// (v2Leaf). ok is false for an entry that names no NuGet ID or whose version does not parse; it is left out of the answer.
func ReadV2Entry(e odata.UpstreamEntry) (V2Entry, bool) {
	declared := strings.TrimSpace(e.Value("Id"))
	if declared == "" {
		declared = e.Title
	}
	if id.ValidateUpstream(declared) != nil {
		return V2Entry{}, false
	}
	lowerID := id.Lower(declared)
	leaf, _, ok := v2Leaf(e, lowerID)
	if !ok {
		return V2Entry{}, false
	}
	v, ok := Convert(leaf, lowerID)
	if !ok {
		return V2Entry{}, false
	}
	out := V2Entry{LowerID: lowerID, Version: v}
	if strings.EqualFold(e.Value("PackageHashAlgorithm"), "SHA512") {
		if sum, err := base64.StdEncoding.DecodeString(strings.TrimSpace(e.Value("PackageHash"))); err == nil && len(sum) == 64 {
			out.SHA512 = sum
		}
	}
	count := func(name string) int64 {
		n, err := strconv.ParseInt(strings.TrimSpace(e.Value(name)), 10, 64)
		if err != nil {
			return 0
		}
		return max(n, 0)
	}
	out.Size, out.Downloads, out.VersionDownloads = count("PackageSize"), count("DownloadCount"), count("VersionDownloadCount")
	l := v2LatestOf(e)
	out.IsLatest, out.IsAbsoluteLatest = l.Latest, l.Absolute
	return out, true
}

// ReadV2EntryDocument reads an upstream's answer of one version, Packages(Id='…',Version='…'), into the catalog entry of lowerID
// (formats/nuget.md Q-NUGET-254); ok is false for an entry of another ID or whose version does not parse. A document that is no Atom
// entry is the 502 nuget_invalid_upstream_document.
func ReadV2EntryDocument(doc []byte, max int64, lowerID string) (Leaf, string, bool, error) {
	plain, err := Decode(doc, max)
	if err != nil {
		return Leaf{}, "", false, err
	}
	e, _, err := odata.ReadEntry(plain, max)
	if err != nil {
		return Leaf{}, "", false, invalid("The upstream's NuGet v2 entry of " + lowerID + " cannot be read: " + shorten(err.Error()))
	}
	leaf, ver, ok := v2Leaf(*e, lowerID)
	return leaf, ver, ok, nil
}

// v2Leaf turns an entry into the catalog entry Convert reads (R-NUGET-041's properties in the registration's names): the ID from
// d:Id, else from the Atom title; listed is a Published after 1901; the dependencies of d:Dependencies. Only the properties a
// registration has are carried, and the five addresses of Chocolatey's .nuspec that mark a Chocolatey package (rows.IsChocolatey,
// R-NUGET-048, Q-NUGET-254), which Convert does not read: the galleries' own (ItemType, IsApproved and the rest) are not (Q-NUGET-229).
// ok is false for an entry of another ID or whose version does not parse.
func v2Leaf(e odata.UpstreamEntry, lowerID string) (Leaf, string, bool) {
	declared := e.Value("Id")
	if declared == "" {
		declared = e.Title
	}
	if declared == "" || id.Lower(declared) != lowerID {
		return Leaf{}, "", false
	}
	raw := e.Value("Version")
	if raw == "" {
		raw = e.Value("NormalizedVersion")
	}
	v, err := version.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Leaf{}, "", false
	}
	entry := map[string]json.RawMessage{}
	put := func(key string, value any) {
		if b, err := json.Marshal(value); err == nil {
			entry[key] = b
		}
	}
	put("id", declared)
	put("version", strings.TrimSpace(raw))
	for key, prop := range map[string]string{
		"title": "Title", "summary": "Summary", "description": "Description", "language": "Language", "authors": "Authors",
		"tags": "Tags", "projectUrl": "ProjectUrl", "iconUrl": "IconUrl", "licenseUrl": "LicenseUrl", "minClientVersion": "MinClientVersion",
		"packageSourceUrl": "PackageSourceUrl", "projectSourceUrl": "ProjectSourceUrl", "docsUrl": "DocsUrl", "bugTrackerUrl": "BugTrackerUrl",
		"mailingListUrl": "MailingListUrl",
	} {
		if s := strings.TrimSpace(e.Value(prop)); s != "" {
			put(key, s)
		}
	}
	if b, err := strconv.ParseBool(strings.TrimSpace(e.Value("RequireLicenseAcceptance"))); err == nil {
		put("requireLicenseAcceptance", b)
	}
	if t, ok := edmTime(e.Value("Published")); ok {
		put("published", t.Format(time.RFC3339Nano))
		put("listed", t.Year() > 1901)
	}
	if groups := V2Dependencies(e.Value("Dependencies")); len(groups) > 0 {
		put("dependencyGroups", groups)
	}
	text, err := json.Marshal(entry)
	if err != nil { // texts that were written as JSON a moment ago
		return Leaf{}, "", false
	}
	return Leaf{Entry: text}, v.URLForm(), true
}

// V2DependencyGroup is a dependency group as the registration writes it.
type V2DependencyGroup struct {
	TargetFramework string         `json:"targetFramework,omitempty"`
	Dependencies    []V2Dependency `json:"dependencies,omitempty"`
}

// V2Dependency is one dependency of a group.
type V2Dependency struct {
	ID    string `json:"id"`
	Range string `json:"range,omitempty"`
}

// V2Dependencies reads d:Dependencies: "<id>:<range>:<framework>" joined by "|" (nuget.org and the PowerShell Gallery), "<id>:<range>:"
// without a framework (Chocolatey), and "::<framework>" for a group without dependencies. The groups keep the order of their first
// dependency; an empty range is any version.
func V2Dependencies(s string) []V2DependencyGroup {
	var out []V2DependencyGroup
	index := map[string]int{}
	for _, part := range strings.Split(s, "|") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		fields := strings.SplitN(part, ":", 3)
		for len(fields) < 3 {
			fields = append(fields, "")
		}
		depID, rng, fw := strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1]), strings.TrimSpace(fields[2])
		i, ok := index[strings.ToLower(fw)]
		if !ok {
			i = len(out)
			index[strings.ToLower(fw)] = i
			out = append(out, V2DependencyGroup{TargetFramework: fw})
		}
		if depID != "" {
			out[i].Dependencies = append(out[i].Dependencies, V2Dependency{ID: depID, Range: rng})
		}
	}
	return out
}

// edmTime reads an Edm.DateTime as the galleries write it, without a zone and in UTC ("2014-06-13T02:21:13.803"), or with one.
func edmTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// feedBase is the base a relative address of the feed resolves against: its xml:base when that is an absolute http or https
// address, else the upstream's own.
func feedBase(xmlBase string, origin *url.URL) *url.URL {
	if u, err := ContentURL(xmlBase); err == nil {
		if !strings.HasSuffix(u.Path, "/") {
			u.Path += "/"
		}
		return u
	}
	return origin
}

// resolve resolves an address of the feed against its base and checks its shape (ContentURL); the host is the engine's to judge,
// or the caller's.
func resolve(base *url.URL, raw string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if base != nil {
		ref = base.ResolveReference(ref)
	}
	return ContentURL(ref.String())
}

// V2Page reads a stored page of a v2 feed within the budget: its bytes and its entries count against what is left of the ID's
// (MaxV2FeedBytes, MaxLeaves), so the pages of one ID together are read within them.
func (b *Budget) V2Page(doc []byte, lowerID string, origin *url.URL) (*V2Page, error) {
	plain, err := decode(doc, b.bytes, b.m)
	if e, ok := errs.As(err); ok && e.Code == errs.CodeUpstreamItemTooLarge {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The pages of the upstream's NuGet v2 feed of "+lowerID+" are together larger than the bound of one ID's feed.", b.crossed(err))
	}
	if err != nil {
		return nil, err
	}
	p, err := readV2Page(plain, b.leaves, lowerID, origin, b.m)
	if err != nil {
		return nil, err
	}
	b.bytes, b.leaves = b.bytes-int64(len(plain)), b.leaves-p.Entries
	return p, nil
}
