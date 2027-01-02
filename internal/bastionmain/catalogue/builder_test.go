package catalogue_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
)

// The builder of the public catalogue against a fake management API (R-BAS-104 to R-BAS-108): what it renders, what it strips,
// how it rewrites links and when it renders again. No database; the documents are bytes.

const (
	mainOrigin = "https://quader.example.com"
	otherBase  = "https://other.example.com"
	bastionURL = "https://packages.example.com"
	regID      = "0192f1c4-0000-7000-8000-0000000000b1"
	sigObject  = "5d41402abc4b2a76b9719d911017c592ae2c7f7d6b2f3e1a0e2b1c3d4e5f6a7b"
	pkgID      = "pkg_npmleftpad"
)

// fakeAPI answers the management API's reads by path; the query is ignored, every list is one page. now stands for the time of
// a check, which a rescan moves.
type fakeAPI struct {
	mu    sync.Mutex
	now   string
	bases map[string]bool
	// bastions are the registrations the reads were asked through (R-AUTHZ-043, Q-BAS-523).
	bastions map[string]bool
	reads    map[string]int
	// gone removes the package from the index.
	gone bool
	// latest is the package's latest version, which a publish moves.
	latest string
	// daily is the daily of the signatures in use (R-MAL-040), 0 while the scanning is off.
	daily int
	// oci makes the package an image, whose versions are also listed by content (R-BAS-130).
	oci bool
	// deb makes the package a Debian one, whose package file's contents and scripts are read (R-UI-221).
	deb bool
	// scripted is the package's format, one of which the main installation reads the scripts alone; runs is what such or a Debian version
	// says it runs.
	scripted string
	runs     string
	// second gives the generic repository a second file, in a folder, checked once at a time no rescan moves.
	second bool
	// described counts the reads of a generic file's description by its path, reported those of its report of its signatures.
	described map[string]int
	reported  map[string]int
	// unlisted makes the generic repository unlisted: the anonymous caller lists nothing of it (R-GENERIC-018).
	unlisted bool
	// long is a file of the generic repository beside tool.bin, at its root's listing.
	long string
	// copies lists the package that many times, each under an ID of its own that answers as the package does; 0 lists it once.
	copies int
	// scripts are the items of the package file's scripts, text the JSON string of its changelog and its copyright file, quoted what the
	// version's metadata has beside the fake's own; "" for the fake's own.
	scripts, text, quoted string
	// object is a signature object stored as an in-toto statement, "" for one of bytes.
	object string
	// disabled marks the npm repository disabled, as the management API still lists it (R-REPO-004).
	disabled bool
	// pathCount is the number of files a Debian package's contents name, rereads how often its package file is read again right after
	// the first page of them was answered; pages are the queries of the contents' reads, in order.
	pathCount, rereads int
	pages              []string
	// listed, key and kind are the package's name as the lists say it, its normalized one and its versions' metadata.kind, "" for the
	// fake's own; role is the package name of an Ansible role's facts.
	listed, key, kind, role string
	// client gives the scripted format a client.
	client bool
	// queries are the raw queries of the reads of the versions' list and of the client set-ups.
	queries []string
}

func newFake() *fakeAPI {
	return &fakeAPI{
		now: "2026-11-26T10:00:00Z", bases: map[string]bool{}, bastions: map[string]bool{}, reads: map[string]int{}, latest: "1.0.0", daily: 28201,
		described: map[string]int{}, reported: map[string]int{},
	}
}

func (f *fakeAPI) Get(_ context.Context, bastion, base, target string) (catalogue.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bases[base], f.bastions[bastion] = true, true
	u, err := url.Parse(target)
	if err != nil {
		return catalogue.Answer{}, err
	}
	f.reads[u.Path]++
	if strings.HasSuffix(u.Path, "/versions") || strings.HasSuffix(u.Path, "/client-setup") {
		f.queries = append(f.queries, u.RawQuery)
	}
	u.Path = copyOf.ReplaceAllString(u.Path, pkgID+"$1")
	body, ok := f.body(base, u)
	switch {
	case (u.Path == "/api/v1/malware/signatures" || u.Path == "/api/v1/vulnerabilities/database") && f.daily == 0:
		return catalogue.Answer{Status: http.StatusServiceUnavailable, ContentType: "application/problem+json", Body: []byte(`{"status":503,"code":"unavailable"}`)}, nil
	case !ok:
		return catalogue.Answer{Status: http.StatusNotFound, ContentType: "application/problem+json", Body: []byte(`{"status":404}`)}, nil
	case strings.HasPrefix(u.Path, "/api/v1/signatures/objects/") && f.object != "":
		return catalogue.Answer{Status: http.StatusOK, ContentType: "application/vnd.in-toto+json", Body: []byte(f.object)}, nil
	case strings.HasPrefix(u.Path, "/api/v1/signatures/objects/"):
		return catalogue.Answer{Status: http.StatusOK, ContentType: "application/octet-stream", Body: []byte(body)}, nil
	}
	return catalogue.Answer{Status: http.StatusOK, ContentType: "application/json; charset=utf-8", Body: []byte(body)}, nil
}

func (f *fakeAPI) body(base string, u *url.URL) (string, bool) {
	v := "/api/v1/packages/" + pkgID + "/versions/1.0.0"
	format, deb := "npm", ""
	if f.oci {
		format = "oci"
	}
	runs := ""
	if f.scripted != "" {
		clients := ""
		if f.client {
			clients = `{"id":"tool","displayName":"Tool"}`
		}
		format, deb = f.scripted, `{"name":"`+f.scripted+`","displayName":"Scripted","clients":[`+clients+`],"upstreamPresets":[]},`
		runs = `"runs":` + f.runs + `,`
	}
	if f.deb {
		if f.runs != "" {
			runs = `"runs":` + f.runs + `,`
		}
		format, deb = "deb", `{"name":"deb","displayName":"Debian","clients":[],"upstreamPresets":[]},`
	}
	// A malware member as the main installation answers it, of a unit (files) or of a file.
	check := `"state":"clean","scannedAt":"` + f.now + `","database":"27001","databaseBuiltAt":"2026-11-26T07:58:00Z","engine":"1.5.5",
		"scannerInstance":"quader-malware-scanner-clamav-7d9f8","age":"current","pressure":3,"due":false,"nextCheckInDays":29,"downloadsSince":4,"recheck":null`
	unit := `{` + check + `,"files":1,"currentFiles":1,"decidedBy":{"sha256":"aa","path":"left-pad/-/left-pad-1.0.0.tgz"}}`
	old := `"state":"clean","scannedAt":"2026-11-20T08:00:00Z","database":"26995","databaseBuiltAt":"2026-11-20T07:58:00Z"`
	switch u.Path {
	case "/api/v1/malware/signatures":
		d := strconv.Itoa(f.daily)
		return `{"version":"main-63.daily-` + d + `.bytecode-339","daily":` + d + `,"builtAt":"2026-11-26T07:58:00Z",
			"importedAt":"2026-11-26T09:14:05Z","stale":false,"scanner":"malware-scanner-clamav","engine":"1.5.5","cycleDays":30,
			"overdueAfterDays":7}`, true
	case "/api/v1/vulnerabilities/database":
		return `{"scanner":"vuln-scanner-trivy","digest":"sha256:5a0c` + strconv.Itoa(f.daily) + `","builtAt":"2026-11-26T06:12:40Z",
			"syncedAt":"2026-11-26T06:23:05Z","stale":false}`, true
	case "/api/v1/formats":
		return `{"formats":[{"name":"npm","displayName":"npm","wiki":true,"clients":[{"id":"npm","displayName":"npm"}],
				"upstreamPresets":[{"url":"https://registry.npmjs.org"}],"defaultMetadataTtlSeconds":600,"settingsSchema":{"type":"object"},
				"namespaces":{"kind":"scope","separator":"/","marker":"@","nested":false},"signatureKinds":[{"name":"registry signature","role":"registry"}]},
			{"name":"oci","displayName":"OCI (Docker)","clients":[{"id":"docker","displayName":"Docker CLI"}],"upstreamPresets":[]},
			` + deb + `{"name":"generic","displayName":"Generic","patternSubject":"path","clients":[{"id":"curl","displayName":"curl"}],"upstreamPresets":[]}],
			"baseUrl":"` + mainOrigin + `"}`, true
	case "/api/v1/projects":
		return `{"items":[{"key":"acme","displayName":"Acme platform","description":"See ` + mainOrigin + `/ui/en/projects/acme",
			"owners":["user:alice"],"visibility":"public","members":3}],"nextCursor":null}`, true
	case "/api/v1/projects/acme/repositories":
		return `{"items":[{"key":"npm-local","format":"npm","class":"local","disabled":` + strconv.FormatBool(f.disabled) + `,
			"visibility":{"artifacts":"public","wiki":"public"}},
			{"key":"files","format":"generic","class":"local","visibility":{"artifacts":"public","wiki":"private"}}]}`, true
	case "/api/v1/packages":
		if f.gone {
			return `{"items":[]}`, true
		}
		return `{"items":[{"id":"` + pkgID + `","format":"` + format + `","name":"` + cmp.Or(f.listed, "left-pad") + `","key":"` + cmp.Or(f.key, "left-pad") + `","latestVersion":"` + f.latest + `","downloadCount":51,"repositories":["acme/npm-local"],
			"vulnerabilityGrade":{"grade":"B","checkedAt":"` + f.now + `"},
			"malware":{"state":"clean","scannedAt":"` + f.now + `","database":"27001","databaseBuiltAt":"2026-11-26T07:58:00Z","files":1,
				"currentFiles":1,"decidedBy":{"sha256":"aa","path":"left-pad/-/left-pad-1.0.0.tgz"},"engine":"1.5.5","age":"current",
				"pressure":3,"due":false}}` + f.more() + `],"nextCursor":null}`, true
	case "/api/v1/packages/" + pkgID:
		return `{"id":"` + pkgID + `","name":"left-pad","downloadCount":51,"latestVersion":"` + f.latest + `"}`, true
	case "/api/v1/packages/" + pkgID + "/vulnerabilities":
		return `{"packageId":"` + pkgID + `","versions":[{"version":"1.0.0","grade":{"grade":"B","open":{"critical":0,"high":0,"medium":1,
			"low":0,"none":0,"unknown":0},"fixable":1,"eosl":false,"checkedAt":"` + f.now + `","state":"checked","stateSince":null,
			"stateCode":null,"repository":"acme/npm-local","scanner":"vuln-scanner-trivy","scannerVersion":"0.77.0",
			"database":{"digest":"sha256:d1","builtAt":"` + f.now + `"}}}]}`, true
	case "/api/v1/packages/" + pkgID + "/versions":
		return `{"items":[{"version":"1.0.0",` + runs + `"downloadCount":3,"lastDownloadedAt":"` + f.now + `","malware":` + unit + `}]}`, true
	case v:
		return `{"version":"1.0.0",` + runs + `"repositories":[{"key":"acme/npm-local","class":"local"}],
			"metadata":{"publisher":"sa:release-bot","earlierBuilds":[{"number":2,"uploader":"carol"}]` + f.quoted + f.told() + `},
			"files":[{"path":"left-pad/-/left-pad-1.0.0.tgz","downloadUrl":"` + base + `/api/npm/acme/npm-local/left-pad/-/left-pad-1.0.0.tgz",
			"contentUrl":"/api/v1/projects/acme/repositories/npm-local/content/left-pad/-/left-pad-1.0.0.tgz",
			"upstreamUrl":"https://npm.internal.corp/left-pad.tgz",
			"malware":{"state":"clean","scannedAt":"` + f.now + `","database":"27001","databaseBuiltAt":"` + f.now + `","releasedBy":"user:alice",
				"scanner":"malware-scanner-clamav","engine":"1.5.5","scannerInstance":"quader-malware-scanner-clamav-7d9f8","age":"current",
				"pressure":3,"due":false,"nextCheckInDays":29,"downloadsSince":4}}],
			"malware":{"state":"clean","scannedAt":"` + f.now + `","database":"27001","databaseBuiltAt":"` + f.now + `","files":1,"currentFiles":1,
				"decidedBy":{"sha256":"aa","path":"left-pad/-/left-pad-1.0.0.tgz"},"engine":"1.5.5","age":"current","pressure":3,"due":false},
			"homepage":"` + mainOrigin + `/ui/en/projects/acme"}`, true
	case v + "/contents":
		return f.contents(u.Query()), f.deb
	case v + "/scripts":
		if f.scripts != "" {
			return `{"file":"pool/l/left-pad.deb","state":"read","items":` + f.scripts + `}`, f.deb || f.scripted != ""
		}
		return `{"file":"pool/l/left-pad.deb","state":"read","items":[{"name":"postinst","kind":"text","text":"echo x"}]}`, f.deb || f.scripted != ""
	case v + "/readme":
		return `{"html":"<p>See <a href=\"` + otherBase + `/api/v1/packages\">the API</a></p>"}`, true
	case v + "/vulnerabilities":
		return `{"syncedAt":"` + f.now + `","grade":{"grade":"B","open":1,"checkedAt":"` + f.now + `","stateCode":"evaluated",
			"scanner":"vuln-scanner-trivy","scannerVersion":"0.77.0","database":{"digest":"sha256:d1","builtAt":"` + f.now + `"}},
			"images":[{"digest":"sha256:aa","state":"scanned","scannedAt":"` + f.now + `","scannerVersion":"0.77.0",
				"database":{"digest":"sha256:d1","builtAt":"` + f.now + `"}}],
			"findings":[{"id":"GHSA-1","status":"confirmed","statusChangedBy":"user:bob","comment":"we know","history":[]}]}`, true
	case v + "/signatures":
		return `{"repositories":[{"repository":"acme/npm-local","origin":{"kind":"uploaded","principalKind":"user","principalName":"alice",
			"ci":{"project_path":"acme/web"},"at":"2026-11-01T00:00:00Z"},
			"attestations":[{"source":"issued","attestation":{"origin":{"kind":"uploaded","principalKind":"ci","principalName":null,"ci":null}}}],
			"signatures":[{"original":"` + base + `/api/v1/signatures/objects/` + sigObject + `","computedAt":"` + f.now + `",
			"trust":{"state":"internal","anchors":[{"id":3,"title":"Company release CA","scope":"installation"},{"id":1,"title":"Public Sigstore","scope":"shipped"}]}}]}]}`, true
	case "/api/v1/signatures/objects/" + sigObject:
		return "\x30\x82signature", true
	case "/api/v1/projects/acme/repositories/npm-local/client-setup", "/api/v1/projects/acme/repositories/files/client-setup":
		return `{"snippets":[{"content":"npm config set registry ` + base + `/api/npm/acme/npm-local/ # ` + u.Query().Get("client") + `"}]}`, true
	case "/api/v1/projects/acme/repositories/files/children":
		switch {
		case f.unlisted:
			return "", false
		case f.long != "":
			return `{"items":[{"path":"` + f.long + `","kind":"file"},{"path":"tool.bin","kind":"file","malware":{` + check + `}}]}`, true
		case u.Query().Get("path") == "lib" && f.second:
			return `{"items":[{"path":"lib/old.bin","kind":"file","malware":{` + old + `}}]}`, true
		case f.second:
			return `{"items":[{"path":"lib","kind":"folder"},{"path":"tool.bin","kind":"file","malware":{` + check + `}}]}`, true
		}
		return `{"items":[{"path":"tool.bin","kind":"file","malware":{` + check + `}}]}`, true
	case "/api/v1/projects/acme/repositories/files/items":
		p := u.Query().Get("path")
		f.described[p]++
		if p == "lib/old.bin" {
			return `{"path":"lib/old.bin","digests":{"sha256":"bb"},"malware":{` + old + `},"signatures":{"state":"none","stale":false}}`, true
		}
		return `{"path":"tool.bin","digests":{"sha256":"aa"},"upstreamUrl":"https://files.internal.corp/tool.bin","releasedBy":"user:carol",
			"malware":{` + check + `},"signatures":{"state":"verified_internal","stale":false}}`, true
	case "/api/v1/projects/acme/repositories/files/signatures":
		// The main installation answers a report for every file it holds, an unsigned one's too (R-SIG-034).
		p := u.Query().Get("path")
		f.reported[p]++
		if p == "lib/old.bin" {
			return `{"repository":"acme/files","path":"lib/old.bin","sha256":"bb","state":"none","stale":false,"signatures":[],
				"attestations":[],"receiptPending":false,"covering":[],"origin":{"kind":"uploaded","principalKind":"user","principalName":"carol",
				"at":"2026-11-20T08:00:00Z"}}`, true
		}
		return `{"repository":"acme/files","path":"tool.bin","sha256":"aa","state":"verified_internal","stale":false,
			"signatures":[{"id":11,"role":"publisher","scheme":"sigstore-bundle","state":"valid","checkedAt":"` + f.now + `",
				"identity":"release@acme.example","timeProof":"log","provenAt":"2026-11-01T00:00:00Z",
				"original":"` + base + `/api/v1/signatures/objects/` + sigObject + `",
				"trust":{"state":"internal","computedAt":"` + f.now + `","anchors":[{"id":3,"title":"Company release CA","scope":"installation"},
					{"id":1,"title":"Public Sigstore","scope":"shipped"}]}}],
			"attestations":[],"receiptPending":false,"covering":[],
			"origin":{"kind":"fetched","upstreamUrl":"https://files.internal.corp/tool.bin","principalKind":"user","principalName":"carol",
				"ci":{"project_path":"acme/web"},"at":"2026-11-01T00:00:00Z"}}`, true
	}
	return "", false
}

// contents answers a page of a Debian package's contents as the main installation does: 200 files without a limit, the changelog and the
// copyright file unless texts=false.
func (f *fakeAPI) contents(q url.Values) string {
	f.pages = append(f.pages, q.Encode())
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(cmp.Or(q.Get("limit"), "200"))
	items := make([]string, 0, limit)
	for i := offset; i < min(offset+limit, f.pathCount); i++ {
		items = append(items, `{"path":"f/`+strconv.Itoa(i)+`","kind":"file","size":1}`)
	}
	texts := ""
	if q.Get("texts") != "false" {
		text := cmp.Or(f.text, `"c"`)
		texts = `"changelog":{"file":"changelog.gz","text":` + text + `,"truncated":false},"copyright":{"text":` + text + `,"truncated":false,"licenses":[]},`
	}
	n := strconv.Itoa(f.pathCount)
	out := `{"state":"available","readAt":"2026-11-26T10:00:0` + strconv.Itoa(f.rereads) + `Z",` + texts +
		`"files":{"total":` + n + `,"kept":` + n + `,"matched":` + n + `,"offset":` + strconv.Itoa(offset) + `,"items":[` + strings.Join(items, ",") + `]}}`
	if offset == 0 && f.rereads > 0 {
		f.rereads--
	}
	return out
}

// told is what the version's metadata has of its kind and of a role's package.
func (f *fakeAPI) told() string {
	out := ""
	if f.kind != "" {
		out += `,"kind":"` + f.kind + `"`
	}
	if f.role != "" {
		out += `,"role":{"packageName":"` + f.role + `"}`
	}
	return out
}

// copyOf matches the path of a copy of the package (copies).
var copyOf = regexp.MustCompile("(?:" + pkgID + ")[0-9]+(/|$)")

// more are the entries of the package's copies in the index.
func (f *fakeAPI) more() string {
	var out strings.Builder
	for i := 1; i < f.copies; i++ {
		out.WriteString(`,{"id":"` + pkgID + strconv.Itoa(i) + `","format":"npm","name":"left-pad","latestVersion":"` + f.latest + `"}`)
	}
	return out.String()
}

func (f *fakeAPI) set(fn func(*fakeAPI)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func builder(store catalogue.Store, api catalogue.Renderer) *catalogue.Builder {
	return builderOf(store, api, mainOrigin, otherBase, bastionURL)
}

// builderOf is a builder of a main installation with these origins.
func builderOf(store catalogue.Store, api catalogue.Renderer, origins ...string) *catalogue.Builder {
	return builderAt(store, api, time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC), origins...)
}

// builderAt is builderOf at a time of the day: what failed at a run of builder is tried again a minute after it.
func builderAt(store catalogue.Store, api catalogue.Renderer, now time.Time, origins ...string) *catalogue.Builder {
	return catalogue.New(catalogue.Options{
		Store: store, Renderer: api, Main: origins, PolicyHash: "policy-1", Workers: 2,
		Ecosystems: map[string][]string{"npm": {"npm"}},
		Now:        func() time.Time { return now },
	})
}

func reg(gui, docs bool) catalogue.Registration {
	return catalogue.Registration{ID: regID, Name: "partners", GUI: gui, Docs: docs, BaseURL: bastionURL}
}

func run(t *testing.T, b *catalogue.Builder, regs ...catalogue.Registration) catalogue.Report {
	t.Helper()
	rep, err := b.Run(context.Background(), regs, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// TestR_BAS_104_TheBuilderRendersEveryDocumentOnTheBastionsBase: a registration's build reads the management API on the
// Bastion's base URL alone, every read through the registration, whose distribution bounds it (Q-BAS-523), and keeps every document of section C for an npm package and a generic file: the index, the package, its
// versions, the version with its README, open findings, signatures, set-up and state, the repository's set-up, the generic folder,
// file and set-up, the signature object the signatures name, and the catalogue's state.
func TestR_BAS_104_TheBuilderRendersEveryDocumentOnTheBastionsBase(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1"}
	rep := run(t, builder(store, api), reg(true, true))
	if len(rep.Built) != 1 || rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	if len(api.bases) != 1 || !api.bases[bastionURL] {
		t.Fatalf("the renderer was asked on %v, want the Bastion's base URL alone", api.bases)
	}
	if len(api.bastions) != 1 || !api.bastions[regID] {
		t.Fatalf("the renderer was asked through %v, want the registration alone", api.bastions)
	}
	docs := store.Raw(regID)
	v := "packages/" + pkgID + "/versions/1.0.0"
	for _, p := range []string{
		"index/0", "packages/" + pkgID, "packages/" + pkgID + "/versions", "packages/" + pkgID + "/vulnerabilities", v, v + "/readme", v + "/vulnerabilities", v + "/signatures",
		v + "/state", "setup/acme/npm-local/npm/" + pkgID + "/1.0.0", "setup/acme/npm-local/npm", "setup/acme/files/curl",
		"files/acme/files/folder", "files/acme/files/file/tool.bin", "files/acme/files/setup/curl/tool.bin",
		"signatures/objects/" + sigObject, "state", "formats",
	} {
		if _, ok := docs[p]; !ok {
			t.Errorf("no document %s; the catalogue holds %v", p, keys(docs))
		}
	}
	pub, err := store.Public(context.Background(), regID)
	if err != nil || len(pub.Repositories) != 2 || !pub.Repositories[1].Wiki || pub.Repositories[0].Wiki {
		t.Fatalf("the public set: %+v %v", pub, err)
	}
}

// TestR_BAS_129_TheCatalogueNamesTheFormatsAndTheirClients: the document formats is the main installation's formats in their order,
// each with its name, its clients by id and name, its namespaces and signature kinds, and every list written; nothing else of the
// answer travels: no preset, no default, no settings' schema and not the installation's base URL. Microseconds, bytes.
func TestR_BAS_129_TheCatalogueNamesTheFormatsAndTheirClients(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	run(t, builder(store, api), reg(true, false))
	raw, ok := store.Raw(regID)["formats"]
	if !ok {
		t.Fatalf("no document formats; the catalogue holds %v", keys(store.Raw(regID)))
	}
	want := `{"formats":[` +
		`{"name":"npm","displayName":"npm","classes":[],"clients":[{"id":"npm","displayName":"npm"}],"patternSubject":"","packageNames":false,` +
		`"systemOnly":false,"namespaces":{"kind":"scope","separator":"/","marker":"@","nested":false},` +
		`"signatureKinds":[{"name":"registry signature","role":"registry"}],"vulnerabilityScanning":false,"wiki":true},` +
		`{"name":"oci","displayName":"OCI (Docker)","classes":[],"clients":[{"id":"docker","displayName":"Docker CLI"}],"patternSubject":"",` +
		`"packageNames":false,"systemOnly":false,"namespaces":null,"signatureKinds":[],"vulnerabilityScanning":false,"wiki":false},` +
		`{"name":"generic","displayName":"Generic","classes":[],"clients":[{"id":"curl","displayName":"curl"}],"patternSubject":"path",` +
		`"packageNames":false,"systemOnly":false,"namespaces":null,"signatureKinds":[],"vulnerabilityScanning":false,"wiki":false}]}`
	if string(raw) != want {
		t.Fatalf("the document formats:\n%s\nwant\n%s", raw, want)
	}
	if none, err := catalogue.FormatsDocument(nil); err != nil || string(none) != `{"formats":[]}` {
		t.Fatalf("no answer gives %s %v", none, err)
	}
}

// TestR_GENERIC_018_TheCatalogueLeavesAnUnlistedRepositoryOut: a generic repository whose root the anonymous caller may not list is
// unlisted, and the public set, the pages and the sitemap built from it name nothing of it: no repository entry, no folder, no file
// and no set-up. The listed package repository beside it is built as before.
func TestR_GENERIC_018_TheCatalogueLeavesAnUnlistedRepositoryOut(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.unlisted = true
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1"}
	if rep := run(t, builder(store, api), reg(true, true)); len(rep.Built) != 1 || rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	pub, err := store.Public(context.Background(), regID)
	if err != nil || len(pub.Repositories) != 1 || pub.Repositories[0].Name != "acme/npm-local" {
		t.Fatalf("the public set: %+v %v", pub, err)
	}
	for p := range store.Raw(regID) {
		if strings.HasPrefix(p, "files/acme/files") || strings.HasPrefix(p, "setup/acme/files") {
			t.Errorf("the catalogue holds %s of the unlisted repository", p)
		}
	}
	if api.reads["/api/v1/projects/acme/repositories/files/items"] != 0 {
		t.Error("the builder read an item of the unlisted repository")
	}
}

// TestR_BAS_112_ADisabledRepositoryLeavesThePublicSet: the management API keeps listing a disabled repository (R-REPO-004), and the
// builder leaves it out of the public set, so the Bastion's round after the feed's grants entry, the same entry that makes it refuse
// the repository, hides its page and set-up and the packages only it holds. The generic repository beside it stays.
func TestR_BAS_112_ADisabledRepositoryLeavesThePublicSet(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1"}
	b := builder(store, api)
	run(t, b, reg(true, true))
	api.set(func(f *fakeAPI) { f.disabled = true })
	if rep := run(t, b, reg(true, true)); len(rep.Built) != 1 || rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	pub, err := store.Public(context.Background(), regID)
	if err != nil || len(pub.Repositories) != 1 || pub.Repositories[0].Name != "acme/files" {
		t.Fatalf("the public set: %+v %v", pub, err)
	}
	for p := range store.Raw(regID) {
		if strings.HasPrefix(p, "setup/acme/npm-local") {
			t.Errorf("the catalogue holds %s of the disabled repository", p)
		}
	}
}

// TestR_BAS_128_TheCatalogueNamesItsProjectsAndAPackagesGradePerVersion: the public set carries each project's key, display name and
// description as the anonymous caller reads them, its links on the Bastion and nothing else of the project (no owner); a package's
// open findings per version are a document of their own, the grade and the counts of each version without the time of their check.
func TestR_BAS_128_TheCatalogueNamesItsProjectsAndAPackagesGradePerVersion(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	run(t, builder(store, api), reg(true, true))
	pub, err := store.Public(context.Background(), regID)
	if err != nil || len(pub.Projects) != 1 {
		t.Fatalf("the public set: %+v %v", pub, err)
	}
	if p := pub.Projects[0]; p.Key != "acme" || p.DisplayName != "Acme platform" || p.Description != "See "+bastionURL+"/ui/en/projects/acme" {
		t.Errorf("the project: %+v", p)
	}
	raw, _ := json.Marshal(pub)
	if strings.Contains(string(raw), "alice") || strings.Contains(string(raw), "members") {
		t.Errorf("the public set names more of the project than its names: %s", raw)
	}
	doc := string(store.Raw(regID)["packages/"+pkgID+"/vulnerabilities"])
	for _, want := range []string{`"packageId":"` + pkgID + `"`, `"version":"1.0.0"`, `"grade":"B"`, `"medium":1`, `"fixable":1`, `"state":"checked"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("the package's findings lack %s: %s", want, doc)
		}
	}
	if strings.Contains(doc, "checkedAt") {
		t.Errorf("the package's findings carry the time of their check: %s", doc)
	}
}

// TestR_BAS_106_NoDocumentNamesAnInternalIdentityOrTheMainInstallation: no document holds a principal (who uploaded, released or
// triaged), an internal anchor's title, a state code, a download count, an upstream that is no public registry, a base URL of the
// main installation or another Bastion, or the management API's path; the shipped anchor's title and the word of the state stay.
func TestR_BAS_106_NoDocumentNamesAnInternalIdentityOrTheMainInstallation(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	run(t, builder(store, api), reg(true, true))
	docs := store.Raw(regID)
	// A package's own texts, which are quoted and hold no link (R-BAS-107), name no origin of the main installation either.
	quoting, quoted := cataloguetest.New(), newFake()
	quoted.deb, quoted.runs, quoted.text = true, `[{"kind":"maintainer-scripts","names":["`+otherBase+`/x"]}]`, `"`+mainOrigin+`/a `+otherBase+`"`
	quoted.scripts = `[{"name":"` + otherBase + `","interpreter":"` + mainOrigin + `","kind":"text","text":"` + mainOrigin + otherBase + `"}]`
	run(t, builder(quoting, quoted), reg(true, true))
	for p, b := range quoting.Raw(regID) {
		if s := string(b); strings.Contains(s, mainOrigin) || strings.Contains(s, otherBase) {
			t.Errorf("%s names the main installation: %s", p, s)
		}
	}
	if b := string(quoting.Raw(regID)["packages/"+pkgID+"/versions/1.0.0/readme"]); !strings.Contains(b, bastionURL+"/ui/data/v1/packages") {
		t.Errorf("the README's link: %s", b)
	}
	for p, b := range docs {
		s := string(b)
		for _, bad := range []string{
			"alice", "bob", "carol", "acme/web", "release-bot", "/content/", "Company release CA", "stateCode", "downloadCount", "lastDownloadedAt", "internal.corp",
			mainOrigin, otherBase, "/api/v1/", "we know",
		} {
			if strings.Contains(s, bad) {
				t.Errorf("%s holds %q: %s", p, bad, s)
			}
		}
	}
	sig := string(docs["packages/"+pkgID+"/versions/1.0.0/signatures"])
	// Who uploaded is null and never absent, in the version's origin and in the one a receipt states; a build keeps its other members.
	for _, want := range []string{
		`"origin":{"at":"2026-11-01T00:00:00Z","ci":null,"kind":"uploaded","principalKind":null,"principalName":null}`,
		`"attestation":{"origin":{"ci":null,"kind":"uploaded","principalKind":null,"principalName":null}}`,
	} {
		if !strings.Contains(sig, want) {
			t.Errorf("the signatures lack %s: %s", want, sig)
		}
	}
	if !strings.Contains(sig, "Public Sigstore") || !strings.Contains(sig, `"state":"internal"`) ||
		!strings.Contains(sig, bastionURL+"/ui/data/v1/signatures/objects/"+sigObject) {
		t.Errorf("the signatures lost what they show: %s", sig)
	}
	if v := string(docs["packages/"+pkgID+"/versions/1.0.0"]); !strings.Contains(v, bastionURL+"/ui/en/projects/acme") || !strings.Contains(v, `"releasedBy":null`) ||
		!strings.Contains(v, `"contentUrl":"/api/npm/acme/npm-local/left-pad/-/left-pad-1.0.0.tgz"`) || !strings.Contains(v, `"publisher":null`) || !strings.Contains(v, `"earlierBuilds":[{"number":2}]`) {
		t.Errorf("the version: %s", v)
	}
}

// TestR_BAS_103_NoDocumentCarriesATimeOfItsCheck: the times of building and checking leave every document for the version's state,
// so a rescan or a sync that finds the same changes no document, and the state holds them by JSON pointer.
func TestR_BAS_103_NoDocumentCarriesATimeOfItsCheck(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	b := builder(store, api)
	run(t, b, reg(true, true))
	docs := store.Raw(regID)
	for p, d := range docs {
		if p == "state" || strings.HasSuffix(p, "/state") {
			continue
		}
		// A page of a list keeps each row's check (the owner, 2026-11-29; Q-MAL-133 as revised): a package's newest version's, a
		// version's, a folder's file's, when and under which set, so that the list's mark classes it; and so does a generic file's
		// description, which has no state to put it back from. The rest of the strip holds there too.
		if isList(p) || strings.HasPrefix(p, "files/acme/files/file/") {
			row := string(d)
			if !strings.Contains(row, `"scannedAt":"2026-11-26T10:00:00Z"`) || !strings.Contains(row, `"database":"27001"`) ||
				!strings.Contains(row, `"databaseBuiltAt":"2026-11-26T07:58:00Z"`) {
				t.Errorf("%s lost its rows' check: %s", p, d)
			}
			d = []byte(strings.NewReplacer(`"scannedAt"`, "", `"database"`, "", `"databaseBuiltAt"`, "").Replace(row))
		}
		// Nor what a malware state says of the main installation's scanners, its demand or the set in use (B.15, R-MAL-039); the part that
		// decides a unit moves with its check. A grade's database moves with its check, and the analyser's version is the main
		// installation's (R-VULN-051, Q-VULN-296).
		for _, k := range []string{
			`"scannedAt"`, `"checkedAt"`, `"syncedAt"`, `"builtAt"`, `"computedAt"`, `"databaseBuiltAt"`, `"database"`, `"scannerVersion"`,
			`"engine"`, `"scannerInstance"`, `"age"`, `"pressure"`, `"due"`, `"nextCheckInDays"`, `"downloadsSince"`, `"currentFiles"`, `"decidedBy"`,
			`"recheck"`,
		} {
			if strings.Contains(string(d), k) {
				t.Errorf("%s carries %s: %s", p, k, d)
			}
		}
	}
	var st struct {
		Times map[string]map[string]any `json:"times"`
	}
	if err := json.Unmarshal(docs["packages/"+pkgID+"/versions/1.0.0/state"], &st); err != nil ||
		st.Times["version"]["/files/0/malware/scannedAt"] != "2026-11-26T10:00:00Z" || st.Times["vulnerabilities"]["/grade/checkedAt"] == nil ||
		st.Times["version"]["/malware/decidedBy"] == nil || st.Times["vulnerabilities"]["/grade/database"] == nil ||
		st.Times["vulnerabilities"]["/images/0/database"] == nil {
		t.Fatalf("the version's state: %+v %v", st, err)
	}
}

// TestR_BAS_105_TheReconciliationRendersOnlyWhatChanged: a second run renders no unit whose fingerprint is unchanged, even though every
// time moved, and writes only the pages of the lists of packages, whose rows keep their newest version's check; a rescan, a change of a
// unit's checks alone, writes what carries a check (Q-MAL-133): its lists, its version's state with the times of the version's own
// document, its file's description, keeping its other documents and the signature objects they name; a run after it writes nothing; a changed fingerprint renders the package again, and a document whose bytes
// are equal is not written; a package gone from the index is deleted whole.
func TestR_BAS_105_TheReconciliationRendersOnlyWhatChanged(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	key := catalogue.PackageKey{Format: "npm", Name: "left-pad"}
	store.Packages[key] = catalogue.Facts{Content: "f1", Checks: "c1"}
	store.Repositories["acme/files"] = catalogue.Facts{Content: "r1", Checks: "c1"}
	b := builder(store, api)
	run(t, b, reg(true, true))
	pages := 0
	for p := range store.Raw(regID) {
		if p == "index/0" || strings.HasSuffix(p, "/index/0") {
			pages++
		}
	}
	versions, folder := "packages/"+pkgID+"/versions", "files/acme/files/folder"
	state := string(store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0/state"])

	api.set(func(f *fakeAPI) { f.now = "2026-11-26T11:00:00Z" })
	rep := run(t, b, reg(true, true))
	if rep.Rendered != 0 || rep.Listed != 0 || rep.Documents != pages {
		t.Fatalf("a run with every time moved: %+v (want no unit rendered and only the %d pages of the lists written)", rep, pages)
	}
	if i := string(store.Raw(regID)["index/0"]); !strings.Contains(i, `"scannedAt":"2026-11-26T11:00:00Z"`) {
		t.Fatalf("the index kept the older check: %s", i)
	}

	// The rescan: the checks of the package's and the repository's files moved.
	store.Packages[key] = catalogue.Facts{Content: "f1", Checks: "c2"}
	store.Repositories["acme/files"] = catalogue.Facts{Content: "r1", Checks: "c2"}
	rep = run(t, b, reg(true, true))
	if rep.Rendered != 0 || rep.Listed != 2 || rep.Documents != 4 || rep.Deleted != 0 {
		t.Fatalf("a rescan: %+v (want the two units' lists, the version's state and the file's description written)", rep)
	}
	docs := store.Raw(regID)
	stateNow := "packages/" + pkgID + "/versions/1.0.0/state"
	for _, p := range []string{versions, folder, "files/acme/files/file/tool.bin", stateNow} {
		if !strings.Contains(string(docs[p]), `scannedAt":"2026-11-26T11:00:00Z"`) {
			t.Errorf("%s kept the older check: %s", p, docs[p])
		}
	}
	// The state's other kinds keep the times of the version's last whole render: a rescan reads the version's own document alone.
	var was, now struct {
		Times map[string]map[string]any `json:"times"`
	}
	if json.Unmarshal([]byte(state), &was) != nil || json.Unmarshal(docs[stateNow], &now) != nil ||
		now.Times["vulnerabilities"]["/grade/checkedAt"] != was.Times["vulnerabilities"]["/grade/checkedAt"] ||
		now.Times["version"]["/files/0/malware/scannedAt"] != "2026-11-26T11:00:00Z" {
		t.Errorf("the version's state after a rescan: %s (was %s)", docs[stateNow], state)
	}
	// The rest of the units stays as it was rendered, and so do the signature objects their documents name.
	for _, p := range []string{"packages/" + pkgID + "/versions/1.0.0/signatures", "signatures/objects/" + sigObject} {
		if _, ok := docs[p]; !ok {
			t.Errorf("a rescan dropped %s", p)
		}
	}
	seq := store.Seq(regID)
	rep = run(t, b, reg(true, true))
	if rep.Rendered != 0 || rep.Listed != 0 || rep.Documents != 0 || store.Seq(regID) != seq {
		t.Fatalf("an unchanged catalogue was written: %+v, seq %d to %d", rep, seq, store.Seq(regID))
	}

	store.Packages[key] = catalogue.Facts{Content: "f2", Checks: "c2"}
	rep = run(t, b, reg(true, true))
	if rep.Rendered != 1 || rep.Documents != 1 {
		t.Fatalf("a changed fingerprint: %+v (want the package rendered and only its version's state written)", rep)
	}

	api.set(func(f *fakeAPI) { f.gone = true })
	rep = run(t, b, reg(true, true))
	docs = store.Raw(regID)
	for p := range docs {
		if strings.Contains(p, pkgID) {
			t.Errorf("%s of a package gone is still held", p)
		}
	}
	if rep.Deleted == 0 {
		t.Fatalf("nothing deleted: %+v", rep)
	}
	ch, err := store.Changes(context.Background(), regID, seq, 1000)
	if err != nil || ch.Validate(seq) != nil {
		t.Fatalf("the change list after the deletion: %+v %v", ch, err)
	}
}

// TestR_BAS_105_ANewAddressOfTheMainInstallationRendersTheCatalogueWhole: the run after an address of the main installation was added writes
// the Bastion's in its place in the documents of every package, changed or not; the same addresses in another order, or one of them twice,
// render nothing; and an address another one begins with is not replaced inside it. One package with a README of 70 bytes; milliseconds.
func TestR_BAS_105_ANewAddressOfTheMainInstallationRendersTheCatalogueWhole(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1", Checks: "c1"}
	store.Repositories["acme/files"] = catalogue.Facts{Content: "r1", Checks: "c1"}
	run(t, builderOf(store, api, mainOrigin, bastionURL), reg(true, true))
	readme := func() string { return string(store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0/readme"]) }
	if !strings.Contains(readme(), "See") {
		t.Fatalf("no README: %q", readme())
	}
	if rep := run(t, builderOf(store, api, mainOrigin, bastionURL, otherBase), reg(true, true)); rep.Rendered != 2 {
		t.Errorf("the run after an address was added: %+v, want both units rendered", rep)
	}
	if b := readme(); strings.Contains(b, otherBase) || !strings.Contains(b, bastionURL+"/ui/data/v1/packages") {
		t.Errorf("the README after an address was added: %s", b)
	}
	if rep := run(t, builderOf(store, api, otherBase, bastionURL, mainOrigin, otherBase), reg(true, true)); rep.Rendered != 0 || rep.Documents != 0 {
		t.Errorf("the same addresses in another order: %+v", rep)
	}
	// An address another one begins with, the Bastion's own included, is not replaced inside it, whichever is named first.
	for _, short := range []string{strings.TrimSuffix(otherBase, "m"), strings.TrimSuffix(bastionURL, "m")} {
		run(t, builderOf(store, api, short, mainOrigin, otherBase, bastionURL), reg(true, true))
		if b := readme(); !strings.Contains(b, bastionURL+"/ui/data/v1/packages") {
			t.Errorf("the README beside the address %s: %s", short, b)
		}
		if b := string(store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0"]); !strings.Contains(b, `"`+bastionURL+"/api/npm/acme/npm-local/left-pad/") {
			t.Errorf("the version's file beside the address %s: %s", short, b)
		}
	}
}

// TestR_BAS_107_ASignatureObjectIsKeptAsItsBytesAre: an object stored as JSON keeps the order of its members, its spaces, its links and
// a member the strip takes out of an answer, so that the signature over its bytes verifies at a Bastion. Unit, milliseconds, 100 bytes.
func TestR_BAS_107_ASignatureObjectIsKeptAsItsBytesAre(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1", Checks: "c1"}
	api.object = `{"subject":[], "_type":"x","uploader":"alice","note":"` + mainOrigin + `/api/v1/signatures/objects/` + strings.Repeat("ab", 32) + `"}`
	run(t, builder(store, api), reg(true, true))
	if b := string(store.Raw(regID)["signatures/objects/"+sigObject]); b != api.object {
		t.Errorf("the object is kept as %q, want %q", b, api.object)
	}
}

// TestR_BAS_105_ARescanWritesWhatCarriesTheMovedChecks: a generic file's description carries its check as its folder's row does, from
// which the Bastion's file page classes it (Q-MAL-133); a rescan of one of a repository's files reads that file's description again and
// no other, writes the listing that holds it and not the one that does not, and writes the version's state with the version's own
// document read again; a new signature set alone writes nothing but the catalogue's state.
func TestR_BAS_105_ARescanWritesWhatCarriesTheMovedChecks(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.set(func(f *fakeAPI) { f.second = true })
	key := catalogue.PackageKey{Format: "npm", Name: "left-pad"}
	store.Packages[key] = catalogue.Facts{Content: "f1", Checks: "c1"}
	store.Repositories["acme/files"] = catalogue.Facts{Content: "r1", Checks: "c1"}
	b := builder(store, api)
	run(t, b, reg(true, true))
	docs := store.Raw(regID)
	if d := string(docs["files/acme/files/file/lib/old.bin"]); !strings.Contains(d, `"scannedAt":"2026-11-20T08:00:00Z"`) ||
		!strings.Contains(d, `"database":"26995"`) || !strings.Contains(d, `"databaseBuiltAt":"2026-11-20T07:58:00Z"`) {
		t.Fatalf("the file's description lost its check: %s", d)
	}
	if d := string(docs["files/acme/files/file/tool.bin"]); strings.Contains(d, "engine") || strings.Contains(d, "scannerInstance") ||
		strings.Contains(d, "nextCheckInDays") {
		t.Fatalf("the file's description carries what a new set or the installation changes: %s", d)
	}
	lib := string(docs["files/acme/files/folder/lib"])

	api.set(func(f *fakeAPI) { f.now = "2026-11-26T11:00:00Z" })
	store.Packages[key] = catalogue.Facts{Content: "f1", Checks: "c2"}
	store.Repositories["acme/files"] = catalogue.Facts{Content: "r1", Checks: "c2"}
	rep := run(t, b, reg(true, true))
	// The package's versions and its version's state, the root folder and tool.bin's description, and the pages of the lists of packages
	// whose row is the version's; lib/ and old.bin are as they were.
	pages := 0
	for p := range docs {
		if p == "index/0" || strings.HasSuffix(p, "/index/0") {
			pages++
		}
	}
	if rep.Rendered != 0 || rep.Listed != 2 || rep.Documents != 4+pages {
		t.Fatalf("a rescan of tool.bin: %+v (%d pages of lists of packages)", rep, pages)
	}
	if api.described["tool.bin"] != 2 || api.described["lib/old.bin"] != 1 {
		t.Errorf("the descriptions read: %v (want tool.bin's again and old.bin's once)", api.described)
	}
	docs = store.Raw(regID)
	if !strings.Contains(string(docs["files/acme/files/file/tool.bin"]), `"scannedAt":"2026-11-26T11:00:00Z"`) ||
		string(docs["files/acme/files/folder/lib"]) != lib {
		t.Errorf("after the rescan: tool.bin %s, lib/ %s", docs["files/acme/files/file/tool.bin"], docs["files/acme/files/folder/lib"])
	}

	api.set(func(f *fakeAPI) { f.daily = 28202 })
	if rep := run(t, b, reg(true, true)); rep.Rendered != 0 || rep.Listed != 0 || rep.Documents != 1 {
		t.Fatalf("a new set: %+v (want the catalogue's state alone written)", rep)
	}
}

// TestR_BAS_105_ANewerCheckForVulnerabilitiesMovesTheVersionsState: a check of a package's versions for vulnerabilities that finds the
// same, a sync of the advisory data for a package matched by its name and a scan for an image, writes the versions' states with the
// time and the database of the check and no other document, and leaves the catalogue's own time; a sync within the hour of the one the
// states carry writes nothing, and so does a run after either. Bytes, milliseconds.
func TestR_BAS_105_ANewerCheckForVulnerabilitiesMovesTheVersionsState(t *testing.T) {
	const statePath = "packages/" + pkgID + "/versions/1.0.0/state"
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for name, c := range map[string]struct {
		oci bool
		// check moves the facts to a check at a time.
		check func(*cataloguetest.Memory, string)
		// within is a check the states do not follow, "" for none.
		within string
	}{
		"advisories": {check: func(m *cataloguetest.Memory, s string) { m.Syncs["npm"] = at(s) }, within: "2026-11-26T10:50:00Z"},
		"image": {oci: true, check: func(m *cataloguetest.Memory, s string) {
			f := m.Packages[catalogue.PackageKey{Format: "oci", Name: "left-pad"}]
			f.Scans = "scanned " + s
			m.Packages[catalogue.PackageKey{Format: "oci", Name: "left-pad"}] = f
		}},
	} {
		t.Run(name, func(t *testing.T) {
			store, api := cataloguetest.New(), newFake()
			api.oci = c.oci
			for _, f := range []string{"npm", "oci"} {
				store.Packages[catalogue.PackageKey{Format: f, Name: "left-pad"}] = catalogue.Facts{Content: "f1", Checks: "c1"}
			}
			c.check(store, api.now)
			b := builder(store, api)
			run(t, b, reg(true, true))
			// settle takes the pages of the lists of packages, whose rows follow every run, out of what the next run counts.
			settle := func(now string) map[string][]byte {
				api.set(func(f *fakeAPI) { f.now = now })
				run(t, b, reg(true, true))
				return store.Raw(regID)
			}
			if c.within != "" {
				was := settle(c.within)
				c.check(store, c.within)
				if rep := run(t, b, reg(true, true)); rep.Checked != 0 || rep.Documents != 0 || !bytes.Equal(was[statePath], store.Raw(regID)[statePath]) {
					t.Fatalf("a check within the hour: %+v", rep)
				}
			}
			const now = "2026-11-26T11:05:00Z"
			was := settle(now)
			c.check(store, now)
			rep := run(t, b, reg(true, true))
			docs := store.Raw(regID)
			if rep.Rendered != 0 || rep.Listed != 0 || rep.Checked != 1 || rep.Documents != 1 || rep.Deleted != 0 || rep.Failed != 0 {
				t.Fatalf("a newer check: %+v (want the version's state written and nothing else)", rep)
			}
			for p, d := range docs {
				if p != statePath && !bytes.Equal(d, was[p]) {
					t.Errorf("a newer check wrote %s", p)
				}
			}
			var before, after struct {
				Times map[string]map[string]any `json:"times"`
			}
			if err := errors.Join(json.Unmarshal(was[statePath], &before), json.Unmarshal(docs[statePath], &after)); err != nil {
				t.Fatal(err)
			}
			for ptr, v := range after.Times["vulnerabilities"] {
				if strings.HasSuffix(ptr, "At") && v != now {
					t.Errorf("the state's %s is %v, want the newer check's %s", ptr, v, now)
				}
			}
			if after.Times["vulnerabilities"]["/grade/checkedAt"] != now || after.Times["vulnerabilities"]["/syncedAt"] != now {
				t.Errorf("the state after a newer check: %s", docs[statePath])
			}
			if !reflect.DeepEqual(before.Times["version"], after.Times["version"]) || !reflect.DeepEqual(before.Times["signatures"], after.Times["signatures"]) {
				t.Errorf("a check for vulnerabilities moved another kind's times: %s (was %s)", docs[statePath], was[statePath])
			}
			seq := store.Seq(regID)
			if rep := run(t, b, reg(true, true)); rep.Checked != 0 || rep.Documents != 0 || store.Seq(regID) != seq {
				t.Errorf("the run after it: %+v", rep)
			}
		})
	}
}

// TestR_BAS_105_ARunThatWaitsEndsTheStatesOfNewerChecks: the states that only take the time of a newer check are left to the next run once
// a run waits and theirs lasted statesFor, so a change that hides something does not wait for all of them; the next run takes the rest,
// and without a run that waits one takes all. Bytes, milliseconds.
func TestR_BAS_105_ARunThatWaitsEndsTheStatesOfNewerChecks(t *testing.T) {
	const packages = 10 // three rounds of the four workers
	for _, waits := range []bool{true, false} {
		store, api := cataloguetest.New(), newFake()
		api.copies = packages
		store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1"}
		now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
		store.Syncs["npm"] = now.Add(-2 * time.Hour)
		b := catalogue.New(catalogue.Options{
			Store: store, Renderer: api, Main: []string{mainOrigin}, Ecosystems: map[string][]string{"npm": {"npm"}}, Workers: 4,
			Waiting: func(context.Context) bool { return waits },
			// Every look at the clock is 3 s after the last, so the second round ends after statesFor.
			Now: func() time.Time { now = now.Add(3 * time.Second); return now },
		})
		run(t, b, reg(true, false))
		store.Syncs["npm"] = now
		var checked []int
		for {
			rep := run(t, b, reg(true, false))
			checked = append(checked, rep.Checked)
			if rep.Rendered != 0 || rep.Failed != 0 {
				t.Fatalf("%+v", rep)
			}
			if rep.Unchecked == 0 {
				break
			}
		}
		want := []int{packages}
		if waits {
			want = []int{8, 2}
		}
		if !slices.Equal(checked, want) {
			t.Errorf("a run waits %v: the runs took the states of %v packages, want %v", waits, checked, want)
		}
	}
}

// TestR_BAS_104_ASignedGenericFileGetsItsReportOfSignatures: a generic file whose badge names a signature gets the main installation's
// report of its signatures as a document of its own (R-BAS-103): the signer, the anchor that knows it, what proves its time and where the
// file came from, through the strip (no uploader, no internal anchor's title, no upstream that is no public registry, no time of a
// check) and with its original on the Bastion, which the catalogue then holds. A file without a signature gets none, and its report is
// not even asked for.
func TestR_BAS_104_ASignedGenericFileGetsItsReportOfSignatures(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.set(func(f *fakeAPI) { f.second = true })
	if rep := run(t, builder(store, api), reg(true, true)); rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	docs := store.Raw(regID)
	sig := string(docs["files/acme/files/signatures/tool.bin"])
	for _, want := range []string{
		`"state":"verified_internal"`, `"identity":"release@acme.example"`, `"timeProof":"log"`, `"provenAt":"2026-11-01T00:00:00Z"`,
		`"title":"Public Sigstore"`, `"scope":"installation"`, `"kind":"fetched"`, `"at":"2026-11-01T00:00:00Z"`,
		`"original":"` + bastionURL + `/ui/data/v1/signatures/objects/` + sigObject + `"`,
	} {
		if !strings.Contains(sig, want) {
			t.Errorf("the signed file's report lacks %s: %s", want, sig)
		}
	}
	for _, bad := range []string{"carol", "Company release CA", "internal.corp", "acme/web", "checkedAt", "computedAt"} {
		if strings.Contains(sig, bad) {
			t.Errorf("the signed file's report holds %q: %s", bad, sig)
		}
	}
	if _, ok := docs["signatures/objects/"+sigObject]; !ok {
		t.Error("the catalogue does not hold the original the file's report names")
	}
	if _, ok := docs["files/acme/files/signatures/lib/old.bin"]; ok {
		t.Error("the unsigned file has a report of signatures")
	}
	if api.reported["lib/old.bin"] != 0 || api.reported["tool.bin"] != 1 {
		t.Errorf("the reports read: %v (want tool.bin's once and old.bin's never)", api.reported)
	}
}

// TestR_BAS_103_ADocumentWithoutAPathLeavesTheRestOfItsRepository: a generic file whose description still has a path of the grammar while
// its set-up and its report of its signatures, whose paths are longer, have none, keeps its description, and the other files of the
// repository keep all their documents: the unit does not fail.
func TestR_BAS_103_ADocumentWithoutAPathLeavesTheRestOfItsRepository(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	file := "files/acme/files/file/"
	long := strings.Repeat("a/", iface.MaxCataloguePathBytes)[:iface.MaxCataloguePathBytes-len(file)-1] + "b" // exactly the bound as a description's path
	api.set(func(f *fakeAPI) { f.long = long })
	if rep := run(t, builder(store, api), reg(true, true)); rep.Failed != 0 {
		t.Fatalf("report %+v", rep)
	}
	docs := store.Raw(regID)
	for _, p := range []string{file + long, file + "tool.bin", "files/acme/files/setup/curl/tool.bin", "files/acme/files/signatures/tool.bin", "files/acme/files/folder"} {
		if docs[p] == nil {
			t.Errorf("the catalogue lacks %.60s (%d bytes)", p, len(p))
		}
	}
	for p := range docs {
		if _, err := iface.ParseCataloguePath(p); err != nil {
			t.Errorf("the catalogue holds a path of %d bytes the grammar refuses: %.60s", len(p), p)
		}
	}
}

// TestR_MAL_042_TheStateCarriesTodaysSignaturesAndNothingOfTheInstallation: the catalogue's state document carries the set in use,
// its daily, its build time, the unit that checks and the two bounds of a check's class, never the engine, the time of the import or
// whether the set is stale (W-36's B.15); a run that finds the same set writes nothing, a new set writes the state alone with the time
// of the last run that changed a document, and the scanning switched off leaves the member null.
func TestR_MAL_042_TheStateCarriesTodaysSignaturesAndNothingOfTheInstallation(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	store.Packages[catalogue.PackageKey{Format: "npm", Name: "left-pad"}] = catalogue.Facts{Content: "f1"}
	b := builder(store, api)
	run(t, b, reg(true, true))
	read := func() iface.CatalogueStateDocument {
		t.Helper()
		var st iface.CatalogueStateDocument
		if err := iface.DecodeStrict(bytes.NewReader(store.Raw(regID)["state"]), &st); err != nil {
			t.Fatalf("the state: %v %s", err, store.Raw(regID)["state"])
		}
		return st
	}
	st := read()
	if st.BaseURL != bastionURL {
		t.Errorf("the state names the base URL %q, rendered on %q (R-BAS-135)", st.BaseURL, bastionURL)
	}
	if m := st.Malware; m == nil || m.Version == nil || *m.Version != "main-63.daily-28201.bytecode-339" || m.Daily == nil || *m.Daily != 28201 ||
		m.BuiltAt == nil || *m.BuiltAt != "2026-11-26T07:58:00Z" || m.Scanner != "malware-scanner-clamav" || m.CycleDays != 30 || m.OverdueAfterDays != 7 {
		t.Fatalf("the state's signatures: %+v", st.Malware)
	}
	// Today's vulnerability database beside it, in the same raise (R-VULN-052): the unit, the digest, the build time; not when it was
	// confirmed, not whether that is stale.
	if v := st.Vulnerabilities; v == nil || v.Scanner != "vuln-scanner-trivy" || v.Digest == nil || *v.Digest != "sha256:5a0c28201" ||
		v.BuiltAt == nil || *v.BuiltAt != "2026-11-26T06:12:40Z" {
		t.Fatalf("the state's vulnerability database: %+v", st.Vulnerabilities)
	}
	for _, bad := range []string{"engine", "importedAt", "stale", "1.5.5", "syncedAt"} {
		if bytes.Contains(store.Raw(regID)["state"], []byte(bad)) {
			t.Errorf("the state names %q: %s", bad, store.Raw(regID)["state"])
		}
	}
	builtAt, seq := st.BuiltAt, store.Seq(regID)
	if rep := run(t, b, reg(true, true)); rep.Documents != 0 || store.Seq(regID) != seq {
		t.Fatalf("the same set wrote %+v", rep)
	}
	api.set(func(f *fakeAPI) { f.daily = 28202 })
	rep := run(t, b, reg(true, true))
	if st := read(); rep.Rendered != 0 || rep.Listed != 0 || rep.Documents != 1 || *st.Malware.Daily != 28202 || st.BuiltAt != builtAt {
		t.Fatalf("a new set: %+v, the state %+v", rep, st)
	}
	api.set(func(f *fakeAPI) { f.daily = 0 })
	run(t, b, reg(true, true))
	if st := read(); st.Malware != nil || st.Vulnerabilities != nil {
		t.Fatalf("the scanning off: %+v %+v", st.Malware, st.Vulnerabilities)
	}
}

// TestR_BAS_102_TheSwitchesDecideWhatIsBuilt: with docs off no documentation is built and switching it off deletes the README;
// with gui off the registration's catalogue is dropped whole; without a base URL the builder stops and records why.
func TestR_BAS_102_TheSwitchesDecideWhatIsBuilt(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	b := builder(store, api)
	run(t, b, reg(true, true))
	readme := "packages/" + pkgID + "/versions/1.0.0/readme"
	if _, ok := store.Raw(regID)[readme]; !ok {
		t.Fatal("no README with docs on")
	}
	run(t, b, reg(true, false))
	if _, ok := store.Raw(regID)[readme]; ok {
		t.Fatal("the README stays with docs off")
	}
	rep := run(t, b, reg(false, false))
	if len(rep.Dropped) != 1 || len(store.Raw(regID)) != 0 {
		t.Fatalf("gui off: %+v, %d documents", rep, len(store.Raw(regID)))
	}
	noBase := reg(true, true)
	noBase.BaseURL = ""
	rep = run(t, b, noBase)
	st, ok, _ := store.State(context.Background(), regID)
	if len(rep.Stopped) != 1 || !ok || st.Stopped != catalogue.CodeBaseURLUnknown {
		t.Fatalf("no base URL: %+v %+v", rep, st)
	}
}

// TestR_BAS_106_ThePackageFilesScriptsTravelInItsContents: a Debian version's contents carry the main installation's answer of its
// scripts, with the documentation on and off; the changelog and the copyright only while it is on. Unit, milliseconds, bytes.
func TestR_BAS_106_ThePackageFilesScriptsTravelInItsContents(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.deb = true
	b := builder(store, api)
	for _, docs := range []bool{true, false} {
		run(t, b, reg(true, docs))
		var got struct {
			Changelog, Copyright *struct{ Text string }
			Scripts              struct{ Items []struct{ Name, Text string } }
		}
		raw := store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0/contents"]
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("docs %t: %v: %s", docs, err, raw)
		}
		if len(got.Scripts.Items) != 1 || got.Scripts.Items[0].Text != "echo x" || (got.Changelog != nil) != docs || (got.Copyright != nil) != docs {
			t.Errorf("docs %t: %s", docs, raw)
		}
	}
}

// TestR_BAS_106_TheContentsHoldEveryFileTheMainInstallationKeeps: a Debian version's contents hold the whole kept list of its files, read
// in pages and joined, with the changelog and the copyright file read once; a list of one page is one read. A package file read again
// between two pages starts the reading once more, and one read again during that too leaves the package as the catalogue has it until the
// next run. Unit, milliseconds, 1,001 short names.
func TestR_BAS_106_TheContentsHoldEveryFileTheMainInstallationKeeps(t *testing.T) {
	const path = "packages/" + pkgID + "/versions/1.0.0/contents"
	type contents struct {
		ReadAt    string
		Changelog *struct{ Text string }
		Scripts   *struct{ File string }
		Files     struct {
			Total, Kept, Matched, Offset int
			Items                        []struct{ Path string }
		}
	}
	first, rest := "limit=1000", "limit=1000&offset=1000&texts=false"
	for _, c := range []struct {
		name           string
		files, rereads int
		failed, held   int
		pages          []string
	}{
		{"one page", 3, 0, 0, 3, []string{first}},
		{"two pages", 1001, 0, 0, 1001, []string{first, rest}},
		{"read again once", 1001, 1, 0, 1001, []string{first, rest, first, rest}},
		{"read again twice", 1001, 2, 1, 0, []string{first, rest, first, rest}},
	} {
		store, api := cataloguetest.New(), newFake()
		api.deb, api.pathCount, api.rereads = true, c.files, c.rereads
		b := builder(store, api)
		if rep := run(t, b, reg(true, true)); rep.Failed != c.failed || !slices.Equal(api.pages, c.pages) {
			t.Fatalf("%s: failed %d, the reads %q, want %d and %q", c.name, rep.Failed, api.pages, c.failed, c.pages)
		}
		var got contents
		raw, held := store.Raw(regID)[path]
		if held != (c.held > 0) {
			t.Fatalf("%s: the contents are held: %t", c.name, held)
		}
		if !held {
			run(t, builderAt(store, api, time.Date(2026, 11, 26, 12, 1, 0, 0, time.UTC), mainOrigin, otherBase, bastionURL), reg(true, true))
			c.held, raw = c.files, store.Raw(regID)[path]
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v: %s", c.name, err, raw)
		}
		f := got.Files
		if f.Total != c.held || f.Kept != c.held || f.Matched != c.held || f.Offset != 0 || len(f.Items) != c.held || f.Items[c.held-1].Path != "f/"+strconv.Itoa(c.held-1) {
			t.Errorf("%s: %d files of %+v", c.name, len(f.Items), got)
		}
		if got.ReadAt != "2026-11-26T10:00:00Z" || got.Changelog == nil || got.Changelog.Text != "c" || got.Scripts == nil {
			t.Errorf("%s: read at %s, changelog %v, scripts %v", c.name, got.ReadAt, got.Changelog, got.Scripts)
		}
	}
}

// TestR_BAS_104_AVersionsSetupIsTheOneItsPageAsksFor: the builder asks for a version's client set-up by the name and the kind its page
// asks with, a NuGet tool's `metadata.kind`, a Hugging Face dataset's Hub ID with the kind dataset and an Ansible role's package, and for
// the versions' platforms, which their list shows. Unit, milliseconds, bytes.
func TestR_BAS_104_AVersionsSetupIsTheOneItsPageAsksFor(t *testing.T) {
	for _, c := range []struct{ format, name, kind, role, pkg, want string }{
		{format: "npm", name: "left-pad", pkg: "left-pad"},
		{format: "nuget", name: "Acme.Tool", kind: "dotnet-tool", pkg: "Acme.Tool", want: "dotnet-tool"},
		{format: "huggingface", name: "acme/tiny-llm", pkg: "acme/tiny-llm"},
		{format: "huggingface", name: "datasets/acme/tickets", pkg: "acme/tickets", want: "dataset"},
		{format: "ansible", name: "acme.web", role: "role/16", pkg: "role/16"},
	} {
		store, api := cataloguetest.New(), newFake()
		if c.format != "npm" {
			api.scripted, api.runs, api.client = c.format, `[]`, true
		}
		api.listed, api.kind, api.role = c.name, c.kind, c.role
		run(t, builder(store, api), reg(true, true))
		var setups, versions []url.Values
		for _, raw := range api.queries {
			q, err := url.ParseQuery(raw)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case q.Has("version"):
				setups = append(setups, q)
			case q.Has("include"):
				versions = append(versions, q)
			}
		}
		if len(setups) != 1 || setups[0].Get("package") != c.pkg || setups[0].Get("kind") != c.want || setups[0].Has("kind") != (c.want != "") {
			t.Errorf("%s %s: the version's set-up was asked with %v, want the package %q and the kind %q", c.format, c.name, setups, c.pkg, c.want)
		}
		if len(versions) == 0 || !slices.Contains(versions[0]["include"], "platforms") {
			t.Errorf("%s: the versions were asked with %v, want their platforms", c.format, versions)
		}
	}
}

// TestR_BAS_105_APackageIsRenderedByItsNormalizedName: a package whose shown name differs from its normalized one (a NuGet ID's casing)
// is rendered again when the facts kept under the normalized name change. Unit, milliseconds, bytes.
func TestR_BAS_105_APackageIsRenderedByItsNormalizedName(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.listed, api.key = "Left.Pad", "left.pad"
	key := catalogue.PackageKey{Format: "npm", Name: "left.pad"}
	store.Packages[key] = catalogue.Facts{Content: "f1"}
	b := builder(store, api)
	run(t, b, reg(true, true))
	before := api.reads["/api/v1/packages/"+pkgID]
	store.Packages[key] = catalogue.Facts{Content: "f2"}
	if rep := run(t, b, reg(true, true)); rep.Rendered == 0 || api.reads["/api/v1/packages/"+pkgID] == before {
		t.Errorf("the package's facts changed and it was not rendered again: %+v", rep)
	}
}

// TestR_BAS_106_APackagesScriptsAloneAreItsContents: a version of a format of whose packages the main installation reads the scripts alone
// has a document of them where its package runs something, or may, and none where it runs nothing. Unit, milliseconds, bytes.
func TestR_BAS_106_APackagesScriptsAloneAreItsContents(t *testing.T) {
	const scripts = `{"scripts":{"file":"pool/l/left-pad.deb","items":[{"kind":"text","name":"postinst","text":"echo x"}],"state":"read"}}`
	for _, format := range []string{"rpm", "apk", "conda"} {
		for runs, want := range map[string]string{`[{"kind":"scriptlets","names":["%post"]}]`: scripts, `null`: scripts, `[]`: ""} {
			store, api := cataloguetest.New(), newFake()
			api.scripted, api.runs = format, runs
			run(t, builder(store, api), reg(true, true))
			if got := string(store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0/contents"]); got != want {
				t.Errorf("%s: a version that runs %s has the contents %s, want %s", format, runs, got, want)
			}
		}
	}
}

// TestR_BAS_106_ScriptsThatDoNotFitAreNamedInTheState: a version's state names the scripts where they are left out at the bound of a
// document, beside a file list that fits, alone, and with a file list that does not fit; the file list stays wherever it fits, and a
// version names no scripts where it runs nothing or this is not known. Unit, milliseconds, a bound of 8 KiB.
func TestR_BAS_106_ScriptsThatDoNotFitAreNamedInTheState(t *testing.T) {
	const at, bound = "packages/" + pkgID + "/versions/1.0.0/", 8 << 10
	const maintainer = `[{"kind":"maintainer-scripts","names":["postinst"]}]`
	items := func(n int) string {
		return `[{"name":"postinst","kind":"text","text":"` + strings.Repeat("x", n) + `"}]`
	}
	for _, c := range []struct {
		name, scripted, runs string
		scripts, files       int
		omitted              []string
		held                 []string
	}{
		{"both fit", "", maintainer, 100, 10, nil, []string{"files", "scripts", "state"}},
		{"together above the bound", "", maintainer, 5 << 10, 100, []string{"scripts"}, []string{"files", "state"}},
		{"the scripts above the bound", "", maintainer, 9 << 10, 10, []string{"scripts"}, []string{"files", "state"}},
		{"the scripts alone above the bound", "rpm", `[{"kind":"scriptlets","names":["%post"]}]`, 9 << 10, 0, []string{"scripts"}, nil},
		{"the file list above the bound", "", maintainer, 100, 300, []string{"contents", "scripts"}, nil},
		{"the file list above the bound, nothing runs", "", `[]`, 100, 300, []string{"contents"}, nil},
		{"the file list above the bound, not known what runs", "", "", 100, 300, []string{"contents"}, nil},
	} {
		store, api := cataloguetest.New(), newFake()
		api.deb, api.scripted, api.runs, api.pathCount, api.scripts = c.scripted == "", c.scripted, c.runs, c.files, items(c.scripts)
		b := catalogue.New(catalogue.Options{Store: store, Renderer: api, Main: []string{mainOrigin}, Workers: 1, DocumentBytes: bound})
		if rep := run(t, b, reg(true, false)); rep.Failed != 0 {
			t.Fatalf("%s: %+v", c.name, rep)
		}
		docs := store.Raw(regID)
		var state struct{ Omitted []string }
		if err := json.Unmarshal(docs[at+"state"], &state); err != nil {
			t.Fatalf("%s: %v: %s", c.name, err, docs[at+"state"])
		}
		if !slices.Equal(state.Omitted, c.omitted) {
			t.Errorf("%s: the state names %q as left out, want %q", c.name, state.Omitted, c.omitted)
		}
		var held map[string]json.RawMessage
		if raw, ok := docs[at+"contents"]; ok {
			if err := json.Unmarshal(raw, &held); err != nil || len(raw) > bound {
				t.Fatalf("%s: %d bytes: %v", c.name, len(raw), err)
			}
		}
		delete(held, "readAt")
		if got := slices.Sorted(maps.Keys(held)); !slices.Equal(got, c.held) {
			t.Errorf("%s: the contents hold %q, want %q", c.name, got, c.held)
		}
	}
}

// TestR_BAS_107_AScriptIsTheTextOfThePackage (Q-BAS-115920): what a page shows as a quotation of the package's own file stands in the
// catalogue as the package carries it: a script with its name and its program, the names of what a version runs, a Debian package's
// changelog and copyright file, and the texts of a version's metadata (cataloguebounds.QuotedText). An origin of the main installation in it is the mark, counted beside
// the text in masked; the Bastion's own base URL stays. A link of the same document is the Bastion's. Unit, milliseconds, bytes.
func TestR_BAS_107_AScriptIsTheTextOfThePackage(t *testing.T) {
	const mark = "[internal address]"
	store, api := cataloguetest.New(), newFake()
	api.deb = true
	api.scripts = `[{"name":"preinst","interpreter":"/bin/sh","kind":"text","text":"curl \"/api/v1/x\" '/api/v1/y' ` + bastionURL + `/z"},
		{"name":"user:carol","interpreter":"/api/v1/run","kind":"text","text":"user:deploy"},
		{"name":"postinst","interpreter":"/bin/sh","kind":"text","text":"curl ` + mainOrigin + `/api/v1/x\nwget ` + otherBase + `:8443/y\n"}]`
	api.runs = `[{"kind":"maintainer-scripts","names":["sa:nightly","` + mainOrigin + `/setup","/api/v1/x"]}]`
	api.text = `"See ` + mainOrigin + `/docs and '/api/v1/x'."`
	api.quoted = `,"texts":[{"role":"system","text":"user:deploy"},{"role":"license","text":"` + otherBase + `/l"}],
		"params":[{"key":"stop","values":["user:","` + mainOrigin + `"]}],
		"chartFiles":{"values":"image: '/api/v1/x' ` + mainOrigin + `\n"},"license":{"file":"LICENSE","text":"` + mainOrigin + `"},
		"changelog":[{"author":"Ada","text":"- ` + otherBase + `"}],
		"configs":{"sha256:aa":{"image":{"cmd":["/api/v1/x"],"env":[{"name":"API","value":"` + mainOrigin + `"}],
			"labels":[{"name":"source","value":"` + mainOrigin + `/s"}]}}}`
	run(t, builder(store, api), reg(true, true))
	docs := store.Raw(regID)

	type text struct {
		Name, Interpreter, Text string
		Masked                  *int
	}
	var contents struct {
		Changelog, Copyright text
		Scripts              struct{ Items []text }
	}
	raw := docs["packages/"+pkgID+"/versions/1.0.0/contents"]
	if err := json.Unmarshal(raw, &contents); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	one, two := 1, 2
	want := []text{
		{Name: "preinst", Interpreter: "/bin/sh", Text: `curl "/api/v1/x" '/api/v1/y' ` + bastionURL + "/z"},
		{Name: "user:carol", Interpreter: "/api/v1/run", Text: "user:deploy"},
		{Name: "postinst", Interpreter: "/bin/sh", Text: "curl " + mark + "/api/v1/x\nwget " + mark + ":8443/y\n", Masked: &two},
	}
	if !reflect.DeepEqual(contents.Scripts.Items, want) {
		t.Errorf("the scripts: %s", raw)
	}
	doc := text{Text: "See " + mark + "/docs and '/api/v1/x'.", Masked: &one}
	if !reflect.DeepEqual(contents.Changelog, doc) || !reflect.DeepEqual(contents.Copyright, doc) {
		t.Errorf("the changelog and the copyright file: %s", raw)
	}

	type runs []struct{ Names []string }
	wantRuns := runs{{Names: []string{"sa:nightly", mark + "/setup", "/api/v1/x"}}}
	var version struct {
		Runs     runs
		Homepage string
		Metadata struct {
			Texts  []text
			Params []struct{ Values []string }

			ChartFiles struct {
				Values string
				Masked int
			}
			License   text
			Changelog []text
			Configs   map[string]struct {
				Image struct {
					Cmd         []string
					Env, Labels []struct{ Value string }
				}
			}
		}
	}
	raw = docs["packages/"+pkgID+"/versions/1.0.0"]
	if err := json.Unmarshal(raw, &version); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	if !reflect.DeepEqual(version.Runs, wantRuns) || version.Homepage != bastionURL+"/ui/en/projects/acme" {
		t.Errorf("the version: %s", raw)
	}
	if !reflect.DeepEqual(version.Metadata.Texts, []text{{Text: "user:deploy"}, {Text: mark + "/l", Masked: &one}}) ||
		len(version.Metadata.Params) != 1 || !slices.Equal(version.Metadata.Params[0].Values, []string{"user:", mark}) {
		t.Errorf("the model's texts and parameters: %s", raw)
	}
	if m := version.Metadata; m.ChartFiles.Values != "image: '/api/v1/x' "+mark+"\n" || m.ChartFiles.Masked != 1 ||
		!reflect.DeepEqual(m.License, text{Text: mark, Masked: &one}) || !reflect.DeepEqual(m.Changelog, []text{{Text: "- " + mark, Masked: &one}}) {
		t.Errorf("the chart's values, the license file and the changelog: %s", raw)
	}
	if img := version.Metadata.Configs["sha256:aa"].Image; !slices.Equal(img.Cmd, []string{"/api/v1/x"}) || len(img.Env) != 1 || img.Env[0].Value != mark ||
		len(img.Labels) != 1 || img.Labels[0].Value != bastionURL+"/s" {
		t.Errorf("the image's commands, environment and labels: %s", raw)
	}
	var rows struct{ Items []struct{ Runs runs } }
	raw = docs["packages/"+pkgID+"/versions"]
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	if len(rows.Items) != 1 || !reflect.DeepEqual(rows.Items[0].Runs, wantRuns) {
		t.Errorf("the versions' rows: %s", raw)
	}
}

// TestR_BAS_107_AnImagesConfigurationIsTheTextOfTheImage (Q-BAS-115920): the configuration of an image stands in the catalogue as the image
// has it, its build history with it: what it runs, its user, its paths and ports, and each step's command and comment. An origin of the
// main installation in it is the mark, counted beside the text; a label is a link and is the Bastion's. Unit, milliseconds, bytes.
func TestR_BAS_107_AnImagesConfigurationIsTheTextOfTheImage(t *testing.T) {
	const mark = "[internal address]"
	image := func(main, other, label, masked string) string {
		return `{"created":"2026-12-01T00:00:00Z","os":"linux","architecture":"amd64","user":"ci:ci","workingDir":"/api/v1/run","stopSignal":"sa:term",
			"entrypoint":["/bin/run"],"cmd":["serve","--prefix","\"/api/v1/"],"exposedPorts":["8080/tcp","user:80"],"volumes":["/api/v1/data"],
			"env":[{"name":"user:x","value":"\"/api/v1/"}],"labels":[{"name":"source","value":"` + label + `/s"}],
			"history":[{"created":"2026-12-01T00:00:00Z","createdBy":"CMD [\"serve\" \"--prefix\" \"/api/v1/\"]","comment":"user:x","emptyLayer":true},
				{"createdBy":"RUN curl ` + main + `/x","comment":"from ` + other + `"` + masked + `}],
			"omitted":{"history":2}}`
	}
	store, api := cataloguetest.New(), newFake()
	api.quoted = `,"configs":{"sha256:aa":{"image":` + image(mainOrigin, otherBase, mainOrigin, "") + `}}`
	run(t, builder(store, api), reg(true, true))
	var got struct {
		Metadata struct {
			Configs map[string]struct{ Image map[string]any }
		}
	}
	raw := store.Raw(regID)["packages/"+pkgID+"/versions/1.0.0"]
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(image(mark, mark, bastionURL, `,"masked":2`)), &want); err != nil {
		t.Fatal(err)
	}
	have := got.Metadata.Configs["sha256:aa"].Image
	for k := range want {
		if !reflect.DeepEqual(have[k], want[k]) {
			t.Errorf("%s: %v, want %v", k, have[k], want[k])
		}
	}
	if len(have) != len(want) {
		t.Errorf("the image: %v, want %v", have, want)
	}
}

// TestR_BAS_104_NothingIsBuiltWhileTheDefaultEndpointRefusesAnonymousRequests (Q-BAS-495): while the default endpoint admits no request
// without a credential the catalogue shows what an anonymous visitor reads there, which is nothing: a built catalogue is emptied, its
// public set is empty, a Bastion's cursor answers reset, and the state keeps the reason for the card. A second run changes nothing; the
// endpoint opened again builds the catalogue again. Drift tells each change apart from a run that would do nothing.
func TestR_BAS_104_NothingIsBuiltWhileTheDefaultEndpointRefusesAnonymousRequests(t *testing.T) {
	ctx := context.Background()
	store, api := cataloguetest.New(), newFake()
	clock := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	build := func(refused bool) *catalogue.Builder {
		return catalogue.New(catalogue.Options{
			Store: store, Renderer: api, Main: []string{mainOrigin, otherBase, bastionURL}, PolicyHash: "policy-1", Workers: 2,
			AnonymousRefused: refused, Now: func() time.Time { clock = clock.Add(time.Second); return clock },
		})
	}
	open, closed := build(false), build(true)
	run(t, open, reg(true, true))
	cursor := store.Seq(regID)
	if len(store.Raw(regID)) == 0 || cursor == 0 {
		t.Fatal("nothing built with the endpoint open")
	}
	if drift, err := closed.Drift(ctx, []catalogue.Registration{reg(true, true)}); err != nil || !drift {
		t.Fatalf("the endpoint closed after a build is no drift: %v %v", drift, err)
	}

	rep := run(t, closed, reg(true, true))
	st, ok, _ := store.State(ctx, regID)
	if len(rep.Stopped) != 1 || len(rep.Built) != 0 || !ok || st.Stopped != catalogue.CodeAnonymousRefused {
		t.Fatalf("closed: %+v %+v", rep, st)
	}
	if n := len(store.Raw(regID)); n != 0 {
		t.Fatalf("closed: %d documents stay", n)
	}
	if pub, _ := store.Public(ctx, regID); len(pub.Projects) != 0 || len(pub.Repositories) != 0 {
		t.Fatalf("closed: the public set is %+v", pub)
	}
	if ch, _ := store.Changes(ctx, regID, cursor, 100); !ch.Reset || len(ch.Entries) != 0 {
		t.Fatalf("closed: a Bastion's cursor answers %+v", ch)
	}
	floor := st.Floor
	run(t, closed, reg(true, true))
	if st, _, _ := store.State(ctx, regID); st.Floor != floor || st.Stopped != catalogue.CodeAnonymousRefused {
		t.Fatalf("a second run while closed started the catalogue again: %+v", st)
	}
	if drift, _ := closed.Drift(ctx, []catalogue.Registration{reg(true, true)}); drift {
		t.Fatal("a run while closed would change nothing, but Drift says it would")
	}

	if drift, _ := open.Drift(ctx, []catalogue.Registration{reg(true, true)}); !drift {
		t.Fatal("the endpoint opened again is no drift")
	}
	run(t, open, reg(true, true))
	if st, _, _ := store.State(ctx, regID); st.Stopped != "" || len(store.Raw(regID)) == 0 {
		t.Fatalf("open again: %+v, %d documents", st, len(store.Raw(regID)))
	}
	if drift, _ := open.Drift(ctx, []catalogue.Registration{reg(true, true)}); drift {
		t.Fatal("a built catalogue is a drift")
	}
	if drift, _ := open.Drift(ctx, []catalogue.Registration{reg(false, true)}); !drift {
		t.Fatal("gui off with a catalogue held is no drift")
	}
}

// TestR_BAS_104_TheBaseURLIsAnEntryOfTheAdditionalBaseURLs: the reported base URL counts only as an entry of
// server.additional_base_urls, in its listed spelling.
func TestR_BAS_104_TheBaseURLIsAnEntryOfTheAdditionalBaseURLs(t *testing.T) {
	listed := []string{"https://Packages.example.com/", "https://other.example.com"}
	if got := catalogue.StableBaseURL([]string{"https://packages.example.com"}, listed); got != "https://Packages.example.com" {
		t.Fatalf("%q", got)
	}
	for _, r := range []string{"", "https://evil.example.com", "https://packages.example.com/x"} {
		if got := catalogue.StableBaseURL([]string{r}, listed); got != "" {
			t.Errorf("%q counts as %q", r, got)
		}
	}
}

// TestR_BAS_135_TheCatalogueIsBuiltOnOneStableBaseURL: a pair of deployments under one registration reports two base URLs; the
// catalogue is built on the lexically first listed one, whichever order the deployments' contacts come in, an unlisted one never
// counts, and the list of addresses holds each listed one once.
func TestR_BAS_135_TheCatalogueIsBuiltOnOneStableBaseURL(t *testing.T) {
	listed := []string{"https://pkgs-us.example.com", "https://pkgs-eu.example.com/"}
	a, b := "https://pkgs-us.example.com", "https://PKGS-EU.example.com"
	for _, reported := range [][]string{{a, b}, {b, a}, {"https://aaa.example.com", b, a, b + "/"}} {
		if got := catalogue.StableBaseURL(reported, listed); got != "https://pkgs-eu.example.com" {
			t.Errorf("%q: %q", reported, got)
		}
		if got := catalogue.ListedBaseURLs(reported, listed); !slices.Equal(got, []string{"https://pkgs-eu.example.com", a}) {
			t.Errorf("%q: the addresses %q", reported, got)
		}
	}
	if got := catalogue.ListedBaseURLs(nil, listed); got == nil || len(got) != 0 {
		t.Errorf("none: %#v", got)
	}
}

// TestR_BAS_103_EveryListRowCarriesItsCheck: no list of a Bastion leaves a row's mark unclassed (the owner, 2026-11-29, "Option a":
// a clean check that is not overdue is Checked, green): every row of every list document the catalogue holds (the index pages, a
// package's versions, an image's list by content, a generic folder's entries) whose malware member holds a verdict carries when it was
// checked, the set and the set's date, from which the Bastion classes it (R-UI-258); and none carries the part that decides.
func TestR_BAS_103_EveryListRowCarriesItsCheck(t *testing.T) {
	store, api := cataloguetest.New(), newFake()
	api.set(func(f *fakeAPI) { f.oci = true })
	run(t, builder(store, api), reg(true, true))
	seen := map[string]bool{}
	for p, d := range store.Raw(regID) {
		if !isList(p) {
			continue
		}
		var page struct {
			Items []struct {
				Malware map[string]any `json:"malware"`
			} `json:"items"`
		}
		if err := json.Unmarshal(d, &page); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for i, row := range page.Items {
			if row.Malware == nil || row.Malware["state"] == "pending" {
				continue
			}
			seen[strings.SplitN(p, "/", 3)[0]+"/"+strings.TrimPrefix(p[strings.LastIndex(p, "/"):], "/")] = true
			for _, k := range []string{"scannedAt", "database", "databaseBuiltAt"} {
				if _, ok := row.Malware[k]; !ok {
					t.Errorf("%s row %d has no %s: %s", p, i, k, d)
				}
			}
			if _, ok := row.Malware["decidedBy"]; ok {
				t.Errorf("%s row %d names the part that decides: %s", p, i, d)
			}
		}
	}
	for _, want := range []string{"index/0", "packages/versions", "packages/images", "files/folder"} {
		if !seen[want] {
			t.Errorf("no list %s with a checked row; the lists seen: %v", want, seen)
		}
	}
}

// isList reports whether a document of the catalogue is a page of a list: an index page, a package's versions, an image's list by
// content, a generic folder's entries.
func isList(path string) bool {
	return path == "index/0" || strings.HasSuffix(path, "/index/0") || strings.HasSuffix(path, "/versions") ||
		strings.HasSuffix(path, "/images") || (strings.HasPrefix(path, "files/") && strings.Contains(path, "/folder"))
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
