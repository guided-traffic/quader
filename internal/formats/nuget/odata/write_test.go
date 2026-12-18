package odata

import (
	"bytes"
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

var update = flag.Bool("update", false, "rewrite the golden documents in testdata")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden document (run go test -update to see the change):\n got: %s\nwant: %s", name, got, want)
	}
}

const feedBase = "https://quader.example.com/api/nuget/acme/ps-all/v2"

// r041 are the properties of R-NUGET-041's table, as the spec names them.
var r041 = []string{
	"Id", "Version", "NormalizedVersion", "Title", "Description", "Summary", "ReleaseNotes", "Copyright", "Language",
	"Authors", "Owners", "Tags", "ProjectUrl", "IconUrl", "LicenseUrl", "RequireLicenseAcceptance", "DevelopmentDependency",
	"MinClientVersion", "Dependencies", "Published", "Created", "LastUpdated", "LastEdited", "IsPrerelease", "IsLatestVersion",
	"IsAbsoluteLatestVersion", "Listed", "DownloadCount", "VersionDownloadCount", "PackageHash", "PackageHashAlgorithm", "PackageSize",
	"GalleryDetailsUrl", "PackageSourceUrl", "ProjectSourceUrl", "DocsUrl", "BugTrackerUrl", "MailingListUrl",
}

// The documents read the way the clients read them: NuGet.Client's V2FeedParser and LegacyFeedCapabilityResourceV2Feed by
// namespace and local name, PSResourceGet by the prefixed names m:count and d:Id.
type clientFeed struct {
	XMLName xml.Name      `xml:"http://www.w3.org/2005/Atom feed"`
	Base    string        `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Count   string        `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata count"`
	ID      string        `xml:"http://www.w3.org/2005/Atom id"`
	Links   []clientLink  `xml:"http://www.w3.org/2005/Atom link"`
	Entries []clientEntry `xml:"http://www.w3.org/2005/Atom entry"`
}

type clientLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type clientEntry struct {
	ID      string       `xml:"http://www.w3.org/2005/Atom id"`
	Title   string       `xml:"http://www.w3.org/2005/Atom title"`
	Summary *string      `xml:"http://www.w3.org/2005/Atom summary"`
	Links   []clientLink `xml:"http://www.w3.org/2005/Atom link"`
	Author  struct {
		Name string `xml:"http://www.w3.org/2005/Atom name"`
	} `xml:"http://www.w3.org/2005/Atom author"`
	Content struct {
		Type string `xml:"type,attr"`
		Src  string `xml:"src,attr"`
	} `xml:"http://www.w3.org/2005/Atom content"`
	Properties struct {
		Any []clientProperty `xml:",any"`
	} `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata properties"`
}

type clientProperty struct {
	XMLName xml.Name
	Null    string `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata null,attr"`
	Type    string `xml:"http://schemas.microsoft.com/ado/2007/08/dataservices/metadata type,attr"`
	Value   string `xml:",chardata"`
}

// props reads an entry's properties by name; a property outside the data services namespace fails the test.
func (e clientEntry) props(t *testing.T) (map[string]clientProperty, []string) {
	t.Helper()
	m := map[string]clientProperty{}
	var names []string
	for _, p := range e.Properties.Any {
		if p.XMLName.Space != nsData {
			t.Errorf("the property %s is in the namespace %q", p.XMLName.Local, p.XMLName.Space)
		}
		m[p.XMLName.Local] = p
		names = append(names, p.XMLName.Local)
	}
	return m, names
}

// listed is NuGet.Client's V2FeedPackageInfo.IsListed: a published year after 1901.
func listed(t *testing.T, published string) bool {
	t.Helper()
	p, err := time.Parse(time.RFC3339Nano, published)
	if err != nil {
		t.Fatalf("Published %q: %v", published, err)
	}
	return p.Year() > 1901
}

func sampleFeed(t *testing.T) Feed {
	t.Helper()
	published := time.Date(2026, 12, 18, 9, 30, 15, 123e6, time.UTC)
	full, err := EntryOf(rows.RegistrationVersion{
		VersionEntry: rows.VersionEntry{
			LowerVersion: "1.2.3", FullVersion: "1.2.3+build.7", Downloads: 4, DeclaredID: "Acme.Tool",
			Listed: true, IsSemver2: true, PublishedAt: published,
		},
		Metadata: []byte(`{"title":"Acme Tool","summary":"Installs <the> tool","description":"A tool & more\r\nOn two lines",` +
			`"releaseNotes":"Fixed \"quotes\" and 'apostrophes'","copyright":"(c) Acme","language":"en-US","authors":"Acme, Inc.",` +
			`"tags":["chocolatey","admin","PSModule"],"projectUrl":"https://acme.example/tool","iconUrl":"https://acme.example/icon.png",` +
			`"licenseUrl":"https://licenses.nuget.org/MIT","license":{"type":"expression","value":"MIT"},"icon":"icon.png",` +
			`"embeddedWithinLimits":{"icon":true},"requireLicenseAcceptance":true,"developmentDependency":true,"minClientVersion":"2.8",` +
			`"dependencyGroups":[{"dependencies":[{"id":"chocolatey-core.extension","version":"1.3.3"}]},` +
			`{"targetFramework":"net8.0","dependencies":[{"id":"Acme.Lib","version":"[1.0, 2.0)"},{"id":"Acme.Any"}]},` +
			`{"targetFramework":".NETStandard2.0"}]}`),
	}, Links{Feed: "https://quader.example.com/api/nuget/acme/ps-all/v3/", Page: "https://quader.example.com/ui/acme/ps-all/acme.tool/1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	// What the caller sets beside the row.
	full.IsLatestVersion, full.IsAbsoluteLatestVersion, full.DownloadCount = true, true, 41
	full.PackageHash, full.PackageSize = "PGauQH1KFoc9mL7ib9rdIT+DEHKeDwP3vuyAum6n/cu06ZOZYyooxW75Rx8LFLjIloLO2+gDb8a4/lRwPqTSmQ==", 2048
	full.Owners = "acme-team"
	full.PackageSourceURL, full.ProjectSourceURL = "https://github.com/acme/tool-pkg", "https://github.com/acme/tool"
	full.DocsURL, full.BugTrackerURL, full.MailingListURL = "https://acme.example/docs", "https://acme.example/issues", "https://acme.example/list"
	full.LastEdited = published.Add(time.Hour)

	unlisted, err := EntryOf(rows.RegistrationVersion{
		VersionEntry: rows.VersionEntry{
			LowerVersion: "1.0.0-beta", FullVersion: "1.0.0-beta", DeclaredID: "Acme.Tool",
			Listed: false, IsPrerelease: true, PublishedAt: published.Add(-24 * time.Hour),
		},
		Metadata: []byte(`{"authors":"Acme"}`),
	}, Links{})
	if err != nil {
		t.Fatal(err)
	}
	// A version of a remote whose bytes are not stored and whose upstream named no hash: every value it lacks is null.
	bare := Entry{ID: "Bare", Version: "0.1.0", NormalizedVersion: "0.1.0", Listed: true, Published: published, Created: published}
	return Feed{
		Base: feedBase, Function: FindPackagesByID, Updated: published, Count: 7, HasCount: true,
		Next:    NextLink(feedBase, Query{Function: FindPackagesByID, ID: "Acme.Tool"}, 3),
		Entries: []Entry{full, unlisted, bare},
	}
}

// TestR_NUGET_041_AnEntryHoldsWhatTheClientsRead writes a feed of a version with every member set, an unlisted one and one without
// values, and reads it back as NuGet.Client and PSResourceGet read it.
func TestR_NUGET_041_AnEntryHoldsWhatTheClientsRead(t *testing.T) {
	f := sampleFeed(t)
	doc := f.Bytes()
	golden(t, "feed.xml", doc)
	one := EntryDocument(feedBase, f.Entries[0])
	golden(t, "entry.xml", one)

	// PSResourceGet walks an entry's children as elements and finds the count and the IDs by their prefixed names.
	for _, d := range [][]byte{doc, one} {
		if bytes.ContainsAny(d, "\n\r\t") || bytes.Contains(d, []byte("> <")) {
			t.Error("a document holds white space between elements")
		}
	}
	if bytes.Count(doc, []byte("<m:count>7</m:count>")) != 1 || bytes.Count(doc, []byte("<d:Id>")) != 3 {
		t.Error("m:count or d:Id is not written with its prefix")
	}

	var feed clientFeed
	if err := xml.Unmarshal(doc, &feed); err != nil {
		t.Fatal(err)
	}
	if feed.Base != feedBase+"/" || feed.Count != "7" || feed.ID != feedBase+"/FindPackagesById" {
		t.Errorf("the feed's base, count or id: %q %q %q", feed.Base, feed.Count, feed.ID)
	}
	next := ""
	for _, l := range feed.Links {
		if !strings.HasPrefix(l.Href, feedBase+"/") {
			t.Errorf("the link %s is not absolute below the feed: %s", l.Rel, l.Href)
		}
		if l.Rel == "next" {
			next = l.Href
		}
	}
	if next != feedBase+"/FindPackagesById()?id=%27Acme.Tool%27&$skip=3" {
		t.Errorf("next link %q", next)
	}
	if len(feed.Entries) != 3 {
		t.Fatalf("%d entries", len(feed.Entries))
	}

	e := feed.Entries[0]
	p, names := e.props(t)
	if !slices.Equal(names, r041) {
		t.Errorf("an entry writes %v,\n R-NUGET-041 names %v", names, r041)
	}
	if e.ID != feedBase+"/Packages(Id='Acme.Tool',Version='1.2.3')" || e.Title != "Acme.Tool" || e.Author.Name != "Acme, Inc." ||
		e.Summary == nil || *e.Summary != "Installs <the> tool" {
		t.Errorf("the Atom elements: %q %q %q %v", e.ID, e.Title, e.Author.Name, e.Summary)
	}
	if e.Content.Type != "application/zip" || e.Content.Src != feedBase+"/package/Acme.Tool/1.2.3" {
		t.Errorf("content %+v", e.Content)
	}
	for name, want := range map[string]string{
		"Id": "Acme.Tool", "Version": "1.2.3+build.7", "NormalizedVersion": "1.2.3", "Title": "Acme Tool",
		"Description": "A tool & more\r\nOn two lines", "ReleaseNotes": `Fixed "quotes" and 'apostrophes'`, "Tags": "chocolatey admin PSModule",
		"Dependencies":      "chocolatey-core.extension:[1.3.3, ):|Acme.Lib:[1.0.0, 2.0.0):net8.0|Acme.Any::net8.0|::.NETStandard2.0",
		"IconUrl":           "https://quader.example.com/api/nuget/acme/ps-all/v3/flatcontainer/acme.tool/1.2.3/icon",
		"LicenseUrl":        "https://licenses.nuget.org/MIT",
		"GalleryDetailsUrl": "https://quader.example.com/ui/acme/ps-all/acme.tool/1.2.3",
		"Published":         "2026-12-18T09:30:15.123Z", "LastEdited": "2026-12-18T10:30:15.123Z", "LastUpdated": "2026-12-18T10:30:15.123Z",
		"IsLatestVersion": "true", "IsPrerelease": "false", "Listed": "true", "RequireLicenseAcceptance": "true",
		"DownloadCount": "41", "VersionDownloadCount": "4", "PackageHashAlgorithm": "SHA512", "PackageSize": "2048",
		"Owners": "acme-team", "MailingListUrl": "https://acme.example/list",
	} {
		if p[name].Value != want || p[name].Null != "" {
			t.Errorf("%s = %q (null %q), want %q", name, p[name].Value, p[name].Null, want)
		}
	}
	if p["PackageSize"].Type != "Edm.Int64" || p["Published"].Type != "Edm.DateTime" || p["Listed"].Type != "Edm.Boolean" {
		t.Error("a typed property lacks its m:type")
	}
	if !listed(t, p["Published"].Value) {
		t.Error("a listed version reads as unlisted")
	}
	// NuGet.Client splits the dependencies by | and :, and reads each range.
	for _, d := range strings.Split(p["Dependencies"].Value, "|") {
		if parts := strings.Split(d, ":"); len(parts) != 3 {
			t.Errorf("the dependency %q has %d parts", d, len(parts))
		} else if parts[1] != "" {
			if _, err := version.ParseRange(parts[1]); err != nil {
				t.Errorf("the range of %q: %v", d, err)
			}
		}
	}

	u, _ := feed.Entries[1].props(t)
	if u["Published"].Value != "1900-01-01T00:00:00Z" || listed(t, u["Published"].Value) || u["Listed"].Value != "false" ||
		u["IsPrerelease"].Value != "true" || feed.Entries[1].Summary != nil {
		t.Errorf("the unlisted version: Published %q, Listed %q, IsPrerelease %q", u["Published"].Value, u["Listed"].Value, u["IsPrerelease"].Value)
	}
	b, _ := feed.Entries[2].props(t)
	for _, name := range []string{
		"Title", "Description", "Tags", "Dependencies", "IconUrl", "LicenseUrl", "LastEdited", "PackageHash",
		"PackageHashAlgorithm", "PackageSize", "GalleryDetailsUrl", "Owners", "DocsUrl",
	} {
		if b[name].Null != "true" || b[name].Value != "" {
			t.Errorf("%s of a version without it: %q, null %q", name, b[name].Value, b[name].Null)
		}
	}

	var root clientEntry
	if err := xml.Unmarshal(one, &root); err != nil || root.Title != "Acme.Tool" || len(root.Properties.Any) != len(r041) {
		t.Errorf("the entry document: %v, %q, %d properties", err, root.Title, len(root.Properties.Any))
	}
}

// TestR_NUGET_041_TheLatestVersions: the latest version is the highest listed one without a release label, the absolute latest the
// highest listed one, of the versions the request may see.
func TestR_NUGET_041_TheLatestVersions(t *testing.T) {
	vs := []rows.VersionEntry{
		{FullVersion: "1.0.0", Listed: true},
		{FullVersion: "1.1.0-beta", Listed: true},
		{FullVersion: "3.0.0", Listed: false},
		{FullVersion: "2.0.0-rc.1", Listed: true, IsSemver2: true},
		{FullVersion: "1.2.0+build", Listed: true, IsSemver2: true},
	}
	for _, tc := range []struct {
		semVer2          bool
		latest, absolute string
	}{
		{false, "1.0.0", "1.1.0-beta"},
		{true, "1.2.0", "2.0.0-rc.1"},
	} {
		latest, absolute := LatestOf(vs, tc.semVer2)
		if latest != tc.latest || absolute != tc.absolute {
			t.Errorf("semVer2 %v: %q, %q, want %q, %q", tc.semVer2, latest, absolute, tc.latest, tc.absolute)
		}
	}
	if l, a := LatestOf(vs[2:3], true); l != "" || a != "" {
		t.Errorf("only an unlisted version: %q, %q", l, a)
	}
}

// TestR_NUGET_040_TheServiceDocumentAndTheMetadata: the service document names the feed and its one collection, and $metadata the
// entity with exactly the properties an entry writes, the set Packages and the functions Search and FindPackagesById, as NuGet.Client
// reads them.
func TestR_NUGET_040_TheServiceDocumentAndTheMetadata(t *testing.T) {
	svc := ServiceDocument(feedBase)
	golden(t, "service.xml", svc)
	var s struct {
		Base       string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
		Title      string `xml:"http://www.w3.org/2007/app workspace>title"`
		Collection struct {
			Href string `xml:"href,attr"`
		} `xml:"http://www.w3.org/2007/app workspace>collection"`
	}
	if err := xml.Unmarshal(svc, &s); err != nil || s.Base != feedBase+"/" || s.Collection.Href != "Packages" {
		t.Errorf("service document: %v %+v", err, s)
	}

	md := MetadataDocument()
	golden(t, "metadata.xml", md)
	var edmx struct {
		Schemas []struct {
			Namespace string `xml:"Namespace,attr"`
			Entity    []struct {
				Name  string `xml:"Name,attr"`
				Props []struct {
					Name string `xml:"Name,attr"`
				} `xml:"Property"`
			} `xml:"EntityType"`
			Container []struct {
				Sets []struct {
					Name       string `xml:"Name,attr"`
					EntityType string `xml:"EntityType,attr"`
				} `xml:"EntitySet"`
				Functions []struct {
					Name string `xml:"Name,attr"`
				} `xml:"FunctionImport"`
			} `xml:"EntityContainer"`
		} `xml:"DataServices>Schema"`
	}
	if err := xml.Unmarshal(md, &edmx); err != nil {
		t.Fatal(err)
	}
	var props, functions []string
	set := ""
	for _, sc := range edmx.Schemas {
		for _, e := range sc.Entity {
			if sc.Namespace+"."+e.Name == entityType {
				for _, p := range e.Props {
					props = append(props, p.Name)
				}
			}
		}
		for _, c := range sc.Container {
			set = c.Sets[0].Name + " " + c.Sets[0].EntityType
			for _, f := range c.Functions {
				functions = append(functions, f.Name)
			}
		}
	}
	if !slices.Equal(props, r041) {
		t.Errorf("$metadata names %v,\n R-NUGET-041 %v", props, r041)
	}
	if set != "Packages "+entityType || !slices.Equal(functions, []string{"Search", "FindPackagesById"}) {
		t.Errorf("$metadata: set %q, functions %v", set, functions)
	}
}
