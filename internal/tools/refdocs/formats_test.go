package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	docsmanual "github.com/guided-traffic/quader/docs/manual"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/manual"
)

// notShown are the declarations of a format the generated pages leave out, by the type that holds them, each with the reason.
var notShown = map[string]map[string]string{
	"Capabilities": {
		"ItemsRestorer":        "the restore's hook; every format with rows of its own has it",
		"VersionCopier":        "how a copy finds a version's files; whether it copies is the column Copy and move",
		"MoveKeeper":           "what a move leaves behind; whether it moves is the column Copy and move",
		"ItemLinker":           "how a format's files name each other to a backup's replay; whether they are journaled is the column Stored files journaled",
		"CopyFetcher":          "what a copy out of a remote fetches first; part of Copy and move",
		"PathExposer":          "which stored digests and files an endpoint exposes; what a rule narrows is in the endpoint tables",
		"RemovalLocker":        "the locks of a removal, an inner detail of the format's writers",
		"PackagesLocker":       "the locks of an act of several packages, an inner detail of the format's writers",
		"ServeFacts":           "the rows the serve check reads in one statement, a speed detail",
		"SourceSpeller":        "another spelling of an item, an inner detail of the links",
		"NameSpeller":          "another spelling of a name, an inner detail of the remote",
		"NameSpellingRewriter": "the spelling as rewrite rules, an inner detail of the rules",
		"DocumentRewriter":     "the document's path as rewrite rules, an inner detail of the rules",
		"StoredPather":         "the stored path of a client's path, an inner detail of the routes",
		"ViewSizer":            "how a version's size is counted, an inner detail of the screens",
		"ViewEmbedder":         "files a package embeds for the screens; the format's page says which",
		"DownloadPather":       "the address of a file's download, an inner detail of the screens",
		"ViewRanker":           "the order of a search's matches, an inner detail of the search",
		"ViewWikiFinder":       "the search reads wiki text; the column Wiki content says which formats have one",
		"ViewLatest":           "which version is the latest, an inner detail of the screens",
		"ViewHolderMarks":      "the marks of a repository's copy of a version, an inner detail of the screens",
		"FileNames":            "the words for a file named by a content address, an inner detail of the screens",
		"ViewCurrent":          "the version a remote's stored index lists as current, an inner detail of the screens",
		"SignatureCoverage":    "which signed documents name a file; the kinds are in the table Signatures",
		"SignaturePublishers":  "where a publisher statement is read from; the kinds are in the table Signatures",
		"SignatureCarriers":    "the objects a signature is read with; the kinds are in the table Signatures",
		"AttestationReferrer":  "the receipt attestation on the format's own wire; what is attested is in the table Signatures",
		"ModuleLayout":         "the generic format's layout setting, documented by the format",
		"ReferenceReader":      "how another format's document names an artifact, an inner detail of the screens",
		"PackagePrefixer":      "the prefixes a setup snippet names, an inner detail of the setup",
		"SetupFacter":          "what a setup snippet depends on, an inner detail of the setup",
	},
	"RemoteCaps": {
		"SignatureTargets": "who asks for the fetch of a file's signatures; whether they are fetched is the column Fetched in the background",
		"Discovery":        "the discovery document, an inner detail of the remote",
		"FillLead":         "which hooked file is a version's lead file, an inner detail of the fill",
		"FillBinds":        "the files held to a digest announced for another one; the format's own page says which",
		"Gate":             "the facts gate of a cached artifact, an inner detail of the download",
		"Digests":          "the paths whose announced digest binds; the column Announced digest says the policy",
		"Shared":           "content a missing artifact is linked to, an inner detail of the fill",
		"Stood":            "the reading of a 401 after the handshake; the column Token handshake says who has one",
		"Signs":            "the handshake signs its token request; the column Token handshake says who has one",
		"Refusal":          "the reading of an upstream's 401 or 403, an inner detail of the errors",
		"Exchange":         "the exchange of the stored credential, an inner detail of the handshake",
		"Revalidate":       "the remote's own revalidation request, an inner detail of the cache",
		"AppendOnly":       "documents refreshed by their tail, an inner detail of the cache",
		"Redirects":        "documents named by a redirect, an inner detail of the cache",
		"DocumentNamed":    "artifacts whose address only a document gives, an inner detail of the fill",
		"VersionProbe":     "what a download of a version starts from; every format that looks a name up has it",
		"Index":            "how the catalogue searches; the column Search says whether it does",
		"ProbeNames":       "the facts the stage Format names, an inner detail of the test",
		"ProbeCandidates":  "the files the probe asks where no one path is every remote's; the format's page names them",
		"ProbeSettings":    "the probe's file the settings name; the text under the column Probe says so",
		"SignatureFile":    "the signature the stage Signature reads; the column Stage Signature says who has one",
		"KeyFile":          "the key the stage Signature reads; the column Stage Signature says who has one",
		"Rows":             "rows dropped with a cleaned document, an inner detail of the cleanup",
		"StoredDeletion":   "what a stored document's 404 took with it; part of Versions the upstream offers",
		"Revisions":        "the single revisions a document's 404 took with it; part of Versions the upstream offers",
	},
	"Facts": {
		"NoPassThrough":             "the sentence the save refuses with for a format whose remotes need a stored copy; which remotes can keep none is the column Without a copy",
		"Layout":                    "the one built-in layout's name, equal for every format",
		"RegistryRoot":              "true for OCI alone; the column Client address shows it",
		"BoundPaths":                "the paths of a bound host; endpoints.md lists them",
		"BoundRegistry":             "/v2/ on a bound host; endpoints.md lists them",
		"ProbeBelowValue":           "the grammar of the place holder the column Probe shows",
		"ProbeSignedFile":           "the file the stage Signature reads where the probe's file is missing; the column Stage Signature says who has one",
		"ProbeChallengeReachable":   "the stage Credential follows a challenge; the column Token handshake says who has one",
		"DefaultMetadataTTLSeconds": "a default the create form shows in its field",
		"DefaultNotFoundTTLSeconds": "a default the create form shows in its field",
		"DefaultMaxArtifactBytes":   "a default the create form shows in its field",
		"PatternSubject":            "what include and exclude patterns match, worded in each format's page",
		"RefusedKeys":               "keys a repository cannot have; the format's own page names them with the reason",
		"RefusedKeysReason":         "the reason of RefusedKeys",
		"Bastion":                   "facts a Bastion reads in its handshake, an inner detail of bastion.md",
		"RedirectsHeldToHosts":      "how a remote follows a redirect; the format's own page says it",
		"UpstreamEvidence":          "the settings whose change drops a remote's documents; the format's own page says which",
		"NameScope":                 "the settings whose further entry asks about shadowed names; the format's own page says which",
	},
	"Descriptor": {
		"ContractVersion":        "the contract version, equal for every format",
		"Names":                  "the name rule, worded in each format's page",
		"Fold":                   "the spellings a local repository takes as one name, worded in each format's page",
		"FileProperties":         "the properties of a file; the column Property prefix names their prefix",
		"MaxDocumentBytes":       "a bound, named in each format's page",
		"VerifyAnnouncedDigests": "equal to Facts.ChecksumAlwaysVerified, which the column Announced digest shows",
		"Limits":                 "the bounds of the format's reader, named in each format's page",
		"NotifyAreas":            "the format's areas of change notices, an inner detail of the cluster",
		"DataPort":               "the type of the format's data port, an inner detail of the host",
		"VersionFetch":           "what counts as a version's download, an inner detail of the statistics",
		"Probes":                 "the requests of a remote download's probe; remote-downloads.md of the manual words them per format",
		"NoProbe":                "the reason a format has no Probes",
		"VersionCanon":           "the canonical version, an inner detail of the rules",
		"DownloadUnit":           "what a download link names, an inner detail of the links",
		"MarksUnread":            "a commit hook that marks what an upload would refuse, held by kit check 39; file-transfer.md names the remotes that mark",
		"DocumentRows":           "rows a fill parses from a document, an inner detail of the cache",
		"QueryCredential":        "a query parameter the authentication stage refuses, named in the format's page and R-AUTH-001",
	},
}

// TestR_ARCH_008_EveryCapabilityIsShownOrLeftOutByName: a field of the capabilities, of the remote adapter's or of a format's
// declarations is read by the generator of the two pages of formats, or named here with the reason it is not, so that a new capability
// cannot be missing from the pages unnoticed (Q-ARCH-1405).
func TestR_ARCH_008_EveryCapabilityIsShownOrLeftOutByName(t *testing.T) {
	src, err := os.ReadFile("formats.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []struct {
		name  string
		typ   reflect.Type
		reads string // how the generator spells a read of a field
	}{
		{"Capabilities", reflect.TypeFor[formats.Capabilities](), `\bc\.`},
		{"RemoteCaps", reflect.TypeFor[formats.RemoteCaps](), `\b(?:r|c\.Remote)\.`},
		{"Facts", reflect.TypeFor[catalog.Facts](), `\bd\.`},
		{"Descriptor", reflect.TypeFor[formats.Descriptor](), `\bd\.`},
	} {
		out := notShown[part.name]
		for i := range part.typ.NumField() {
			f := part.typ.Field(i)
			if f.Anonymous {
				continue
			}
			shown := regexp.MustCompile(part.reads + f.Name + `\b`).Match(src)
			reason, left := out[f.Name]
			switch {
			case shown && left:
				t.Errorf("%s.%s is on the pages and named as left out", part.name, f.Name)
			case !shown && (!left || reason == ""):
				t.Errorf("%s.%s is neither on a generated page of the formats nor named in notShown with its reason: give it a column in formats.go of this package, or say there why a reader does not look for it", part.name, f.Name)
			}
		}
		for name := range out {
			if _, ok := part.typ.FieldByName(name); !ok {
				t.Errorf("notShown names %s.%s, which does not exist", part.name, name)
			}
		}
	}
}

// TestR_UI_050_TheFormatsPages: the manual's page has a row per format a person can create in each of its tables, the remote table only
// the formats with the class remote, and none for a format of the product's own; the developer's page has a row per registered format in
// each of its tables; the set of the UI that names the formats with an upload is read from the UI's source, and a name in it that is no
// registered format stops the generator.
func TestR_UI_050_TheFormatsPages(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(uploadSource)))
	if err != nil {
		t.Fatal(err)
	}
	uploads, err := uploadFormats(src)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := readFormats(formats.List(), uploads)
	if err != nil {
		t.Fatal(err)
	}
	manualText, err := overviewPage(facts)
	if err != nil {
		t.Fatal(err)
	}
	devText, err := capabilityReference(facts)
	if err != nil {
		t.Fatal(err)
	}
	tables := func(text []byte) []string { return strings.Split(string(text), "\n## ")[1:] }
	for _, f := range facts {
		row := "| " + cell(f.d.DisplayName) + " |"
		for _, part := range tables(manualText) {
			heading := part[:strings.Index(part, "\n")]
			want := !f.d.SystemOnly && (heading != "Remote repositories" || f.remote())
			if got := strings.Contains(part, row); got != want {
				t.Errorf("the manual's table %q has a row of %s: %v, want %v", heading, f.d.ID, got, want)
			}
		}
		for _, part := range tables(devText) {
			heading := part[:strings.Index(part, "\n")]
			if heading == "Upstream presets" {
				continue
			}
			if !strings.Contains(part, "| "+code(string(f.d.ID))+" |") {
				t.Errorf("the developer's table %q has no row of %s", heading, f.d.ID)
			}
		}
	}
	wantAll(t, devText, "| `npm` | `upstream` | yes | yes | yes |")
	// The page links to pages of every section, so it is loaded in the manual as it is committed, with the generated text in place.
	fsys := fstest.MapFS{}
	if err := fs.WalkDir(docsmanual.Files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := fs.ReadFile(docsmanual.Files, p)
		fsys[p] = &fstest.MapFile{Data: data}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fsys["reference/formats.md"] = &fstest.MapFile{Data: manualText}
	m, err := manual.Load(fsys, "/docs/")
	if err != nil {
		t.Fatalf("the manual does not load with the page:\n%v", err)
	}
	if p, ok := m.Page("reference/formats"); !ok || p.Kind != manual.KindReference {
		t.Errorf("the page is not a reference page of the manual: %v %v", ok, p.Kind)
	}

	if _, err := uploadFormats([]byte("const OTHER = new Set(['npm']);")); err == nil {
		t.Error("a source without the set passed")
	}
	if _, err := readFormats(formats.List(), map[string]bool{"cobol": true}); err == nil {
		t.Error("an upload of an unknown format passed")
	}
}

// TestR_ANS_061_TheScreensUploadIsOfferedForEveryFormatThatPublishesByTheScreen: the set UPLOAD_FORMATS of the UI, which the content
// screen offers the upload of a package for, names every registered format that declares formats.ScreenPublisher, which issues the
// upload's token, and no other: the set is kept by hand in the UI's source, and a format the server lets publish by the screen would
// otherwise have no upload, one without the token an upload that fails. Milliseconds; the UI's source file and the registered formats.
func TestR_ANS_061_TheScreensUploadIsOfferedForEveryFormatThatPublishesByTheScreen(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(uploadSource)))
	if err != nil {
		t.Fatal(err)
	}
	uploads, err := uploadFormats(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		publishes := formats.CapabilitiesOf(f).ScreenPublisher != nil
		switch {
		case publishes && !uploads[id]:
			t.Errorf("%s publishes by the screen (formats.ScreenPublisher) and is not in UPLOAD_FORMATS of %s", id, uploadSource)
		case !publishes && uploads[id]:
			t.Errorf("UPLOAD_FORMATS of %s names %s, which does not publish by the screen (no formats.ScreenPublisher)", uploadSource, id)
		}
	}
}
