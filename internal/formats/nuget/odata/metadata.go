package odata

import (
	"strconv"
	"strings"
	"time"
)

// The namespaces of the documents. PSResourceGet finds the count and the IDs by their prefixed names (m:count, d:Id), so the
// prefixes are part of the protocol.
const (
	nsAtom     = "http://www.w3.org/2005/Atom"
	nsApp      = "http://www.w3.org/2007/app"
	nsData     = "http://schemas.microsoft.com/ado/2007/08/dataservices"
	nsMetadata = "http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"
	nsScheme   = "http://schemas.microsoft.com/ado/2007/08/dataservices/scheme"
	nsEdmx     = "http://schemas.microsoft.com/ado/2007/06/edmx"
	nsEdm      = "http://schemas.microsoft.com/ado/2006/04/edm"

	// entityType is the entity of every entry, in the schema namespace every v2 server and client uses.
	entityType = "NuGetGallery.OData.V2FeedPackage"
)

// The content types of the documents (R-NUGET-040).
const (
	ContentTypeAtom = "application/atom+xml; charset=utf-8"
	ContentTypeXML  = "application/xml; charset=utf-8"
)

type edmType uint8

const (
	edmString edmType = iota
	edmBoolean
	edmInt64
	edmDateTime
)

var edmNames = [...]string{edmString: "Edm.String", edmBoolean: "Edm.Boolean", edmInt64: "Edm.Int64", edmDateTime: "Edm.DateTime"}

// value is a property's text in an entry; null writes m:null="true".
type value struct {
	text string
	null bool
}

// property is one property of R-NUGET-041: its name, its type, whether it may be null, and how an entry's value is read. The one
// table writes both the $metadata document and every entry, so the two name exactly the same properties.
type property struct {
	name     string
	typ      edmType
	nullable bool
	of       func(e *Entry) value
}

// properties are R-NUGET-041's, in the order an entry writes them.
var properties = [...]property{
	{"Id", edmString, false, func(e *Entry) value { return value{text: e.ID} }},
	{"Version", edmString, false, func(e *Entry) value { return value{text: e.Version} }},
	{"NormalizedVersion", edmString, true, func(e *Entry) value { return text(e.NormalizedVersion) }},
	{"Title", edmString, true, func(e *Entry) value { return text(e.Title) }},
	{"Description", edmString, true, func(e *Entry) value { return text(e.Description) }},
	{"Summary", edmString, true, func(e *Entry) value { return text(e.Summary) }},
	{"ReleaseNotes", edmString, true, func(e *Entry) value { return text(e.ReleaseNotes) }},
	{"Copyright", edmString, true, func(e *Entry) value { return text(e.Copyright) }},
	{"Language", edmString, true, func(e *Entry) value { return text(e.Language) }},
	{"Authors", edmString, true, func(e *Entry) value { return text(e.Authors) }},
	{"Owners", edmString, true, func(e *Entry) value { return text(e.Owners) }},
	{"Tags", edmString, true, func(e *Entry) value { return text(strings.Join(e.Tags, " ")) }},
	{"ProjectUrl", edmString, true, func(e *Entry) value { return text(e.ProjectURL) }},
	{"IconUrl", edmString, true, func(e *Entry) value { return text(e.IconURL) }},
	{"LicenseUrl", edmString, true, func(e *Entry) value { return text(e.LicenseURL) }},
	{"RequireLicenseAcceptance", edmBoolean, false, func(e *Entry) value { return boolean(e.RequireLicenseAcceptance) }},
	{"DevelopmentDependency", edmBoolean, false, func(e *Entry) value { return boolean(e.DevelopmentDependency) }},
	{"MinClientVersion", edmString, true, func(e *Entry) value { return text(e.MinClientVersion) }},
	{"Dependencies", edmString, true, func(e *Entry) value { return text(e.Dependencies) }},
	{"Published", edmDateTime, false, func(e *Entry) value { return dateTime(e.published()) }},
	{"Created", edmDateTime, false, func(e *Entry) value { return dateTime(e.Created) }},
	{"LastUpdated", edmDateTime, false, func(e *Entry) value { return dateTime(e.lastUpdated()) }},
	{"LastEdited", edmDateTime, true, func(e *Entry) value { return dateTime(e.LastEdited) }},
	{"IsPrerelease", edmBoolean, false, func(e *Entry) value { return boolean(e.IsPrerelease) }},
	{"IsLatestVersion", edmBoolean, false, func(e *Entry) value { return boolean(e.IsLatestVersion) }},
	{"IsAbsoluteLatestVersion", edmBoolean, false, func(e *Entry) value { return boolean(e.IsAbsoluteLatestVersion) }},
	{"Listed", edmBoolean, false, func(e *Entry) value { return boolean(e.Listed) }},
	{"DownloadCount", edmInt64, false, func(e *Entry) value { return count(e.DownloadCount) }},
	{"VersionDownloadCount", edmInt64, false, func(e *Entry) value { return count(e.VersionDownloadCount) }},
	{"PackageHash", edmString, true, func(e *Entry) value { return text(e.PackageHash) }},
	{"PackageHashAlgorithm", edmString, true, func(e *Entry) value { return e.hashAlgorithm() }},
	{"PackageSize", edmInt64, true, func(e *Entry) value { return e.size() }},
	{"GalleryDetailsUrl", edmString, true, func(e *Entry) value { return text(e.GalleryDetailsURL) }},
	{"PackageSourceUrl", edmString, true, func(e *Entry) value { return text(e.PackageSourceURL) }},
	{"ProjectSourceUrl", edmString, true, func(e *Entry) value { return text(e.ProjectSourceURL) }},
	{"DocsUrl", edmString, true, func(e *Entry) value { return text(e.DocsURL) }},
	{"BugTrackerUrl", edmString, true, func(e *Entry) value { return text(e.BugTrackerURL) }},
	{"MailingListUrl", edmString, true, func(e *Entry) value { return text(e.MailingListURL) }},
}

func text(s string) value { return value{text: s, null: s == ""} }

func boolean(b bool) value { return value{text: strconv.FormatBool(b)} }

func count(n int64) value { return value{text: strconv.FormatInt(n, 10)} }

// dateTime writes a time in UTC with its zone, so that a client reads the same instant in every zone; the zero time is null.
func dateTime(t time.Time) value {
	if t.IsZero() {
		return value{null: true}
	}
	return value{text: t.UTC().Format("2006-01-02T15:04:05.999Z07:00")}
}

// MetadataDocument is $metadata (R-NUGET-040): the EDMX of the entity V2FeedPackage with exactly the properties of R-NUGET-041,
// the entity set Packages and the functions Search and FindPackagesById. The Chocolatey CLI reads it before a search and searches
// by Search() only when the function is named (NuGet.Client's LegacyFeedCapabilityResourceV2Feed).
func MetadataDocument() []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><edmx:Edmx Version="1.0" xmlns:edmx="` + nsEdmx + `">`)
	b.WriteString(`<edmx:DataServices m:DataServiceVersion="2.0" m:MaxDataServiceVersion="2.0" xmlns:m="` + nsMetadata + `">`)
	b.WriteString(`<Schema Namespace="NuGetGallery.OData" xmlns="` + nsEdm + `">`)
	b.WriteString(`<EntityType Name="V2FeedPackage" m:HasStream="true"><Key><PropertyRef Name="Id"/><PropertyRef Name="Version"/></Key>`)
	for i := range properties {
		p := &properties[i]
		b.WriteString(`<Property Name="` + p.name + `" Type="` + edmNames[p.typ] + `"`)
		if !p.nullable {
			b.WriteString(` Nullable="false"`)
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</EntityType></Schema>`)
	b.WriteString(`<Schema Namespace="NuGetGallery" xmlns="` + nsEdm + `">`)
	b.WriteString(`<EntityContainer Name="V2FeedContext" m:IsDefaultEntityContainer="true">`)
	b.WriteString(`<EntitySet Name="Packages" EntityType="` + entityType + `"/>`)
	b.WriteString(`<FunctionImport Name="Search" ReturnType="Collection(` + entityType + `)" EntitySet="Packages">`)
	b.WriteString(`<Parameter Name="searchTerm" Type="Edm.String"/><Parameter Name="targetFramework" Type="Edm.String"/>`)
	b.WriteString(`<Parameter Name="includePrerelease" Type="Edm.Boolean" Nullable="false"/><Parameter Name="semVerLevel" Type="Edm.String"/>`)
	b.WriteString(`</FunctionImport>`)
	b.WriteString(`<FunctionImport Name="FindPackagesById" ReturnType="Collection(` + entityType + `)" EntitySet="Packages">`)
	b.WriteString(`<Parameter Name="id" Type="Edm.String"/><Parameter Name="semVerLevel" Type="Edm.String"/>`)
	b.WriteString(`</FunctionImport>`)
	b.WriteString(`</EntityContainer></Schema></edmx:DataServices></edmx:Edmx>`)
	return []byte(b.String())
}

// ServiceDocument is the service document at <v2feed> (R-NUGET-040): feed is <v2feed>, absolute and without a trailing slash; the
// workspace Default holds the one collection Packages, as the PowerShell Gallery's does.
func ServiceDocument(feed string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><service xml:base="`)
	escapeTo(&b, feed+"/")
	b.WriteString(`" xmlns="` + nsApp + `" xmlns:atom="` + nsAtom + `"><workspace><atom:title type="text">Default</atom:title>`)
	b.WriteString(`<collection href="Packages"><atom:title type="text">Packages</atom:title></collection></workspace></service>`)
	return []byte(b.String())
}
