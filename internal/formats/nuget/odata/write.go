package odata

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// unlistedPublished is the publish time an unlisted version is written with: every v2 client tells an unlisted version by a year
// before 1901 (NuGet.Client's V2FeedPackageInfo.IsListed, R-NUGET-041).
var unlistedPublished = time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC)

// Entry is one version as a v2 feed writes it (R-NUGET-041). A text left "" is written m:null="true"; the writer adds the Atom
// elements (the ID as title, the summary, the authors, the content's address) from the same values.
type Entry struct {
	// ID is the declared ID; Version the version as the feed names it, NormalizedVersion its normalized form (R-NUGET-003).
	ID, Version, NormalizedVersion string
	// The .nuspec's texts.
	Title, Description, Summary, ReleaseNotes, Copyright, Language string
	// Authors and Owners are the .nuspec's elements as written.
	Authors, Owners string
	Tags            []string
	// ProjectURL, IconURL and LicenseURL are the addresses R-NUGET-009 writes into the registration.
	ProjectURL, IconURL, LicenseURL                 string
	RequireLicenseAcceptance, DevelopmentDependency bool
	MinClientVersion                                string
	// Dependencies is the property's text ([Dependencies]).
	Dependencies string
	// Published is the publish time; Listed false writes it as 1900-01-01. Created is the publish time as well; LastEdited the
	// time of the last unlist or relist, zero for none, and LastUpdated the later of the two.
	Published, Created, LastEdited time.Time
	Listed                         bool
	// IsPrerelease, and the latest flags of the versions the request may see ([LatestOf]).
	IsPrerelease, IsLatestVersion, IsAbsoluteLatestVersion bool
	// DownloadCount is the ID's count in the repository, VersionDownloadCount the version's.
	DownloadCount, VersionDownloadCount int64
	// PackageHash is the SHA-512 of the .nupkg in base64 and PackageSize its size; "" and 0 for a version whose bytes are not
	// stored and whose upstream named neither (R-NUGET-045), written as null.
	PackageHash string
	PackageSize int64
	// GalleryDetailsURL is the version's page in Quader's UI.
	GalleryDetailsURL string
	// The Chocolatey elements of the .nuspec (R-NUGET-049).
	PackageSourceURL, ProjectSourceURL, DocsURL, BugTrackerURL, MailingListURL string
}

func (e *Entry) published() time.Time {
	if !e.Listed {
		return unlistedPublished
	}
	return e.Published
}

func (e *Entry) lastUpdated() time.Time {
	if e.LastEdited.After(e.Published) {
		return e.LastEdited
	}
	return e.Published
}

func (e *Entry) hashAlgorithm() value {
	if e.PackageHash == "" {
		return value{null: true}
	}
	return value{text: "SHA512"}
}

func (e *Entry) size() value {
	if e.PackageSize <= 0 {
		return value{null: true}
	}
	return count(e.PackageSize)
}

// Links are the addresses an entry of a stored version names besides its feed's: Feed is the repository's v3 root with its
// trailing slash (<feed>/), whose flat container serves an icon and a licence file the package embeds (R-NUGET-024); Page is the
// version's page in Quader's UI (formats.LinkBuilder.Page), "" when there is none to link.
type Links struct {
	Feed, Page string
}

// EntryOf builds the entry of a stored version from its row (R-NUGET-041): the .nuspec's facts of its metadata object, its owners
// and Chocolatey's five addresses among them (R-NUGET-049), the version's forms, its listing, its publish time and its download
// count, the icon and the licence addressed as the registration addresses them (R-NUGET-009, R-NUGET-024, Q-NUGET-199). The caller
// sets what the row does not hold: the latest flags ([LatestOf]), the ID's download count, the package's hash and size, and the
// time of the last unlist or relist.
func EntryOf(v rows.RegistrationVersion, l Links) (Entry, error) {
	ver, err := version.Parse(v.FullVersion)
	if err != nil {
		return Entry{}, fmt.Errorf("version %q of %q: %w", v.FullVersion, v.DeclaredID, err)
	}
	var m rows.Metadata
	if len(v.Metadata) > 0 {
		if err := json.Unmarshal(v.Metadata, &m); err != nil {
			return Entry{}, fmt.Errorf("the metadata of %q %q: %w", v.DeclaredID, v.FullVersion, err)
		}
	}
	lowerID := id.Lower(v.DeclaredID)
	e := Entry{
		ID: v.DeclaredID, Version: ver.FullNormalized(), NormalizedVersion: ver.Normalized(),
		Title: m.Title, Description: m.Description, Summary: m.Summary, ReleaseNotes: m.ReleaseNotes, Copyright: m.Copyright,
		Language: m.Language, Authors: m.Authors, Owners: m.Owners, Tags: m.Tags, ProjectURL: m.ProjectURL, IconURL: m.IconURL,
		RequireLicenseAcceptance: m.RequireLicenseAcceptance, DevelopmentDependency: m.DevelopmentDependency,
		MinClientVersion: m.MinClientVersion, Dependencies: Dependencies(m.DependencyGroups),
		Published: v.PublishedAt, Created: v.PublishedAt, Listed: v.Listed, IsPrerelease: ver.IsPrerelease(),
		VersionDownloadCount: v.Downloads, GalleryDetailsURL: l.Page,
		PackageSourceURL: m.PackageSourceURL, ProjectSourceURL: m.ProjectSourceURL, DocsURL: m.DocsURL, BugTrackerURL: m.BugTrackerURL,
		MailingListURL: m.MailingListURL,
	}
	if rows.LinkedOf(v.Metadata).Icon != "" {
		e.IconURL = rows.EmbeddedURL(l.Feed, lowerID, v.LowerVersion, "icon")
	}
	e.LicenseURL = rows.LicenseURL(v.Metadata, m.LicenseURL, rows.EmbeddedURL(l.Feed, lowerID, v.LowerVersion, "license"), l.Page)
	return e, nil
}

// Dependencies is the property Dependencies of a version's groups (R-NUGET-041): "<id>:<range>:<framework>" joined by "|", the
// range in NuGet's interval notation ("" for a dependency without one), the framework as the .nuspec names it ("" for a group
// without one), and "::<framework>" for a group without dependencies, as nuget.org writes it. A range NuGet's grammar does not read
// stays as it was written.
func Dependencies(groups []rows.DependencyGroup) string {
	var parts []string
	for _, g := range groups {
		if len(g.Dependencies) == 0 {
			parts = append(parts, "::"+g.TargetFramework)
			continue
		}
		for _, d := range g.Dependencies {
			r := d.Version
			if pr, err := version.ParseRange(d.Version); err == nil && d.Version != "" {
				r = pr.String()
			}
			parts = append(parts, d.ID+":"+r+":"+g.TargetFramework)
		}
	}
	return strings.Join(parts, "|")
}

// LatestOf names the latest versions of an ID among versions, the ones a request may see (R-NUGET-041): latest is the highest
// listed version without a release label, absolute the highest listed version, each by its URL form ("" for none). A SemVer
// 2.0.0 version counts only when semVer2 (R-NUGET-042's semVerLevel). A version that is no NuGet version is passed over.
func LatestOf(versions []rows.VersionEntry, semVer2 bool) (latest, absolute string) {
	var hi, abs version.Version
	for _, v := range versions {
		if !v.Listed || v.IsSemver2 && !semVer2 {
			continue
		}
		pv, err := version.Parse(v.FullVersion)
		if err != nil {
			continue
		}
		if absolute == "" || version.Compare(pv, abs) > 0 {
			abs, absolute = pv, pv.URLForm()
		}
		if !pv.IsPrerelease() && (latest == "" || version.Compare(pv, hi) > 0) {
			hi, latest = pv, pv.URLForm()
		}
	}
	return latest, absolute
}

// Feed is one feed document (R-NUGET-042): the entries of a page, the total when the request asked for it and the next link.
type Feed struct {
	// Base is <v2feed>, absolute and without a trailing slash.
	Base string
	// Function names the resource: the feed's title and the last segment of its id.
	Function Function
	// Updated is the feed's time.
	Updated time.Time
	// Count is the total of the entries the query matched, written as m:count when HasCount ($inlinecount=allpages).
	Count    int64
	HasCount bool
	// Next is the address of the next page ([NextLink]), "" for none.
	Next    string
	Entries []Entry
}

// Bytes writes the feed.
func (f Feed) Bytes() []byte {
	var b strings.Builder
	title := f.Function.String()
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><feed xml:base="`)
	escapeTo(&b, f.Base+"/")
	b.WriteString(`" xmlns="` + nsAtom + `" xmlns:d="` + nsData + `" xmlns:m="` + nsMetadata + `">`)
	if f.HasCount {
		b.WriteString(`<m:count>` + strconv.FormatInt(f.Count, 10) + `</m:count>`)
	}
	b.WriteString(`<id>`)
	escapeTo(&b, f.Base+"/"+title)
	b.WriteString(`</id><title type="text">` + title + `</title><updated>` + atomTime(f.Updated) + `</updated>`)
	b.WriteString(`<link rel="self" title="` + title + `" href="`)
	escapeTo(&b, f.Base+"/"+title)
	b.WriteString(`"/>`)
	for i := range f.Entries {
		writeEntry(&b, f.Base, &f.Entries[i], false)
	}
	if f.Next != "" {
		b.WriteString(`<link rel="next" href="`)
		escapeTo(&b, f.Next)
		b.WriteString(`"/>`)
	}
	b.WriteString(`</feed>`)
	return []byte(b.String())
}

// EntryDocument writes one entry as the document of Packages(Id,Version) (R-NUGET-040): base is <v2feed>, absolute and without a
// trailing slash.
func EntryDocument(base string, e Entry) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>`)
	writeEntry(&b, base, &e, true)
	return []byte(b.String())
}

// DownloadURL is the address of a version's package below base, <v2feed>/package/<id>/<version> (R-NUGET-040).
func DownloadURL(base, pkgID, ver string) string {
	return base + "/package/" + url.PathEscape(pkgID) + "/" + url.PathEscape(ver)
}

// EntryURL is the address of one version, <v2feed>/Packages(Id='<id>',Version='<version>').
func EntryURL(base, pkgID, ver string) string {
	return base + "/Packages(Id='" + url.PathEscape(pkgID) + "',Version='" + url.PathEscape(ver) + "')"
}

// writeEntry writes an entry without white space between its elements: PSResourceGet walks an entry's children as elements.
func writeEntry(b *strings.Builder, base string, e *Entry, root bool) {
	self := EntryURL(base, e.ID, e.NormalizedVersion)
	download := DownloadURL(base, e.ID, e.NormalizedVersion)
	b.WriteString(`<entry`)
	if root {
		b.WriteString(` xml:base="`)
		escapeTo(b, base+"/")
		b.WriteString(`" xmlns="` + nsAtom + `" xmlns:d="` + nsData + `" xmlns:m="` + nsMetadata + `"`)
	}
	b.WriteString(`><id>`)
	escapeTo(b, self)
	b.WriteString(`</id><category term="` + entityType + `" scheme="` + nsScheme + `"/>`)
	b.WriteString(`<link rel="edit" title="V2FeedPackage" href="`)
	escapeTo(b, self)
	b.WriteString(`"/><link rel="edit-media" title="V2FeedPackage" href="`)
	escapeTo(b, download)
	b.WriteString(`"/><title type="text">`)
	escapeTo(b, e.ID)
	b.WriteString(`</title>`)
	if e.Summary != "" {
		// NuGet.Client reads a package's summary from the Atom element, not from the property.
		b.WriteString(`<summary type="text">`)
		escapeTo(b, e.Summary)
		b.WriteString(`</summary>`)
	}
	b.WriteString(`<updated>` + atomTime(e.lastUpdated()) + `</updated><author><name>`)
	escapeTo(b, e.Authors)
	b.WriteString(`</name></author><content type="application/zip" src="`)
	escapeTo(b, download)
	b.WriteString(`"/><m:properties>`)
	for i := range properties {
		p := &properties[i]
		v := p.of(e)
		b.WriteString(`<d:` + p.name)
		if p.typ != edmString {
			b.WriteString(` m:type="` + edmNames[p.typ] + `"`)
		}
		if v.null {
			b.WriteString(` m:null="true"/>`)
			continue
		}
		b.WriteString(`>`)
		escapeTo(b, v.text)
		b.WriteString(`</d:` + p.name + `>`)
	}
	b.WriteString(`</m:properties></entry>`)
}

// atomTime is an Atom date: UTC to the second; the zero time is the start of 1900.
func atomTime(t time.Time) string {
	if t.IsZero() {
		t = unlistedPublished
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// escapeTo writes s as XML character data or an attribute value: the markup characters, both quotes, tab and line ends as
// references, and a character XML cannot hold as U+FFFD.
func escapeTo(b *strings.Builder, s string) {
	_ = xml.EscapeText(b, []byte(s))
}
