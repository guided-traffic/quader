package formattest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
)

// Check is one of the checks of R-ARCH-010 that the kit runs, numbered as the spec numbers them. Check 14, the matching corpus of
// a format with a vulnerability adapter, runs in the vulnerability tests, not here.
type Check int

// The checks.
const (
	CheckAmbiguity Check = iota + 1
	CheckTraversal
	CheckClassify
	CheckRewrite
	CheckMerge
	CheckInspect
	CheckHeaders
	CheckSetup
	CheckRevision
	CheckNames
	CheckView
	CheckShared
	CheckAuthzPaths
)

// CheckWiki is check 15 (R-AUTHZ-034): a caller who reads the artifacts and not the wiki finds no wiki byte in any answer.
const CheckWiki Check = 15

// CheckAdmission is check 16 (usage-and-limits.md R-LIM-036): a GET of every Download route the fixture serves, against a host whose
// admission of the download limits refuses, answers 429 in the format's shape before any byte of the item: the format answers its
// downloads through Host.Serve or the remote engine, the two paths that admit and pace.
const CheckAdmission Check = 16

// CheckMalware is check 17 (malware-scanning.md R-MAL-029): a GET of every Download route the fixture serves, against a host whose Serve
// answers each answer of the malware gate, renders 403 for malware_found and malware_not_checked and 503 with Retry-After for
// malware_check_pending, each with Cache-Control: no-store, in the format's shape and before any byte of the item.
const CheckMalware Check = 17

// kitChecks are the checks the kit runs, in order.
var kitChecks = [...]Check{
	CheckAmbiguity, CheckTraversal, CheckClassify, CheckRewrite, CheckMerge, CheckInspect, CheckHeaders, CheckSetup,
	CheckRevision, CheckNames, CheckView, CheckShared, CheckAuthzPaths, CheckWiki, CheckAdmission, CheckMalware, CheckSignatures,
	CheckBastion, CheckLinks, CheckPackageShape, CheckCatalogue, CheckDelivery, CheckUpstreamDeleted, CheckAbsent, CheckSidecars,
	CheckWriteRefusals, CheckVersionPlan, CheckExposure, CheckHidden, CheckCopy, CheckPassThrough, CheckFileProperties, CheckDocumentRows,
	CheckExposedDocuments, CheckTrashTwice, CheckIdentity, CheckCaller, CheckReread, CheckScripts, CheckMemberNames,
	CheckNameAnswers, CheckNeverStored,
}

// checkNames are the short names of the checks, by number.
var checkNames = [...]string{
	CheckAmbiguity:        "route ambiguity",
	CheckTraversal:        "path traversal",
	CheckClassify:         "classification",
	CheckRewrite:          "rewrite",
	CheckMerge:            "merge",
	CheckInspect:          "inspect limits",
	CheckHeaders:          "content headers",
	CheckSetup:            "setup templates",
	CheckRevision:         "revision",
	CheckNames:            "package names",
	CheckView:             "package view",
	CheckShared:           "shared documents",
	CheckAuthzPaths:       "authorization",
	CheckWiki:             "wiki content",
	CheckAdmission:        "download admission",
	CheckMalware:          "malware answers",
	CheckSignatures:       "signatures",
	CheckBastion:          "bastion",
	CheckLinks:            "signed links",
	CheckPackageShape:     "package shapes",
	CheckCatalogue:        "upstream catalogue",
	CheckDelivery:         "delivery rules",
	CheckUpstreamDeleted:  "upstream deleted",
	CheckAbsent:           "absent answers",
	CheckSidecars:         "checksum sidecars",
	CheckWriteRefusals:    "write refusals",
	CheckVersionPlan:      "version plan",
	CheckExposure:         "exposure rules",
	CheckHidden:           "hidden answers",
	CheckCopy:             "copy",
	CheckPassThrough:      "pass-through",
	CheckFileProperties:   "file properties",
	CheckDocumentRows:     "document rows",
	CheckExposedDocuments: "exposed documents",
	CheckTrashTwice:       "deleted twice",
	CheckIdentity:         "login routes",
	CheckCaller:           "caller's answers",
	CheckReread:           "second read",
	CheckScripts:          "package scripts",
	CheckMemberNames:      "member names",
	CheckNameAnswers:      "name answers",
	CheckNeverStored:      "documents never stored",
}

// name is the short name of the check.
func (c Check) name() string {
	if c >= 0 && int(c) < len(checkNames) && checkNames[c] != "" {
		return checkNames[c]
	}
	return "unknown"
}

// servesDownloads reports whether the check serves the fixture's Download routes, so that a format with one cannot skip it.
func (c Check) servesDownloads() bool { return c == CheckAdmission || c == CheckMalware }

// judgesRoutes reports whether the check judges every route of a format, so that a format with routes cannot skip it.
func (c Check) judgesRoutes() bool {
	switch c {
	case CheckAmbiguity, CheckHeaders, CheckClassify, CheckShared, CheckAuthzPaths, CheckBastion, CheckPackageShape, CheckAbsent, CheckHidden:
		return true
	}
	return false
}

// judgesRemote reports whether the check judges a format's remote adapter, so that a format with one cannot skip it.
func (c Check) judgesRemote() bool {
	switch c {
	case CheckRewrite, CheckDelivery, CheckCatalogue, CheckUpstreamDeleted, CheckVersionPlan, CheckNeverStored:
		return true
	}
	return false
}

// readsForms reports whether the check judges what a document says, so that it runs once more per form of the fixture (Fixture.Forms):
// a client that asks for another form of a document is served by the same rules.
func (c Check) readsForms() bool {
	switch c {
	case CheckPackageShape, CheckExposedDocuments, CheckDelivery, CheckHidden, CheckCaller, CheckLinks, CheckBastion:
		return true
	}
	return false
}

// String is the name of the subtest: "R-ARCH-010 check 7 content headers".
func (c Check) String() string {
	return fmt.Sprintf("R-ARCH-010 check %d %s", int(c), c.name())
}

// Fixture is what a format declares for the kit: the cases the checks run over.
// The kit derives everything else from the format itself (its routes, their
// examples, its descriptor). A check with nothing to run over and no entry in
// Skip fails, so a check cannot pass because the fixture is empty.
type Fixture struct {
	// Host returns the options of a fresh in-memory Host; the kit calls it once per
	// case, so no case sees another's rows. nil: the zero HostOptions. A format
	// with a data port returns the in-memory twin of the port in Data.
	Host func() HostOptions

	// Rejects are further escaped paths Match must refuse (check 2). The kit
	// mutates every route example with traversal, NUL and control characters on its
	// own.
	Rejects []string
	// Paths are further paths and what Classify must say of them (check 3).
	Paths []PathCase
	// Protocol maps a canonical package-document path to the escaped path a client
	// requests it at (check 10), the inverse of the format's StoredPath for the package
	// document (formats.StoredPather). nil: the canonical path is the protocol path.
	Protocol func(canonical string) string
	// HandedOn lists the Download routes whose files no repository of the format stores, with the reason: the route hands the request
	// to a repository of another format (npm's external dependencies, a generic remote's file, R-NPM-034), so the format's StoredPath
	// refuses their examples. Check 3 holds every other Download route's example to a stored path, and refuses an entry for a route
	// that is no Download, has no reason, or whose example StoredPath reads as stored (formats/npm.md Q-NPM-130).
	HandedOn map[string]string
	// Remote is the fixture of check 4: documents Rewrite renders.
	Remote *RemoteFixture
	// Merge is the fixture of check 5: member documents Merge combines.
	Merge *MergeFixture
	// Inspect are the crafted uploads of check 6. [InspectTarGz], [InspectZip],
	// [InspectJSON] and [InspectXML] build the standard cases of the four archive
	// and document types.
	Inspect []InspectCase
	// Timeless is the reason no read of Inspect can outlast its time, for a format whose uploads are a bounded document held in memory:
	// check 6 then does not hold Inspect to the refusal of a read whose time is up, and refuses the reason where Inspect gives it.
	Timeless string
	// Held is the reason what a read charges to the memory guard stays charged when it returns, for a format whose read hands out what it
	// charged for: the request's end gives it back. Checks 6 and 39 hold every other format to a read that gives back what it charged.
	Held string
	// SmallData is the reason what PrepareFill hands the fetch's commit (formats.Prepared.Data) is not charged when it returns, for a
	// format whose versions there are names alone or another small structure. Check 24 holds every other format to workmem.Hold for the
	// documents of the Delivery fixture that list versions, and refuses a reason where something is charged.
	SmallData string
	// Discovery are the discovery documents of check 6 for a format whose remote adapter
	// follows one (formats.Discoverer): at least one the format reads, and the crafted ones of
	// its own shape that it must refuse. The kit adds crafted documents of no shape at all.
	Discovery []DiscoveryCase
	// Content are the requests of check 7: one per Download, Metadata, Computed and
	// Volatile route at least, and for each such route one that it serves (a status
	// below 400), since the content headers are checked on what a route serves.
	Content []ContentCase
	// NoContent lists routes of kind Download, Metadata, Computed or Volatile whose
	// content cases only refuse (an operation not built yet, an endpoint the format
	// answers with a refusal by design), with the reason. Check 7 checks the headers of
	// no such route, so the list is where that shows; it refuses an entry for a route
	// that a content case serves.
	NoContent map[string]string
	// NoBastion lists routes of kind Download, Metadata or Computed whose answers cannot meet a duty of check 19 by design, with
	// the reason: a Download answer without a content address, or a document that cannot answer its own validator with 304. A
	// Bastion then passes such an answer through, or transfers the document whole on every revalidation (R-BAS-058). The header
	// duty has no exemption. Check 19 refuses an entry without a reason, for a route no content case served, or for a route whose
	// answers meet both duties.
	NoBastion map[string]string
	// Forms are the values of a forwarded request header by which the format's own clients ask for another form of a document (npm's
	// abbreviated type), by header name, where the general values of check 12 do not reach the form: a page or JSON by Accept, gzip by
	// Accept-Encoding. The check cannot see that a handler reads a header, so a form that is not named here is not held to its Vary.
	// The checks that judge what a document says (package shapes, exposed documents, delivery rules, hidden answers, caller's answers,
	// signed links, bastion) run once more per value here that changes a content case's answer.
	Forms map[string][]string
	// Changes are the writes of check 9: every storage hook and every Upload,
	// Delete or Admin route that changes package rows.
	Changes []ChangeCase
	// NoRevision lists routes of kind Upload, Delete or Admin that change no
	// package row, and storage hooks ("OnCommit", "OnItemsRemoved",
	// "OnItemsRestored") that no change case drives, with the reason; check 9 asks no
	// change case of them.
	NoRevision map[string]string
	// Yank is the version check 9 yanks, for a format whose versions are yanked (formats.Yanker, api-and-ui.md R-API-085); a format
	// that yanks fails check 9 without it.
	Yank *YankFixture
	// Deprecation is a version's deprecation by the management operation (checks_marks.go), for a format that deprecates versions and
	// declares catalog.Facts.VersionsFixed.
	Deprecation *DeprecationFixture
	// NoLocalDocument is the reason the merged-metadata cache of a virtual repository never asks the format's
	// VirtualAdapter.LocalDocument: its virtual handlers do not ask Resolver.Metadata. Empty: check 9 holds the revision LocalDocument
	// answers after every change case to the package's rev_seq; with a reason, LocalDocument renders no document.
	NoLocalDocument string
	// Actions state what check 13 cannot derive of a route's action (authorization.md R-AUTHZ-007), by route name: an action of
	// its own that its kind does not imply, and the actions its handler asks Host.Authorize for besides its own, each entry with
	// the reason.
	Actions map[string]RouteAction
	// Names are the sample package names of check 10.
	Names []NameCase
	// View is the fixture of check 11: sample versions and a package to seed.
	View *ViewFixture
	// WikiSamples are the texts of the wiki content the fixture seeds into its content cases (the README texts, R-AUTHZ-034):
	// check 15 serves every content case again for a caller who reads the artifacts and not the wiki and fails when a sample
	// is in an answer. A format whose entry says it has wiki content (catalog.Facts.Wiki) needs at least one.
	WikiSamples []string
	// WikiSearch is the case of check 15 for a format whose package search finds a version by its wiki text (formats.ViewWikiFinder,
	// api-and-ui.md R-API-029): exactly a format with the hook has one.
	WikiSearch *WikiSearchFixture
	// OptionNames are literal client option names a setup template may spell
	// although they contain "token", "password" or "_auth" (check 8): the option's
	// name, never a value.
	OptionNames []string
	// Signatures are the signed samples of check 18: one case at least per kind the format declares (R-SIG-022).
	Signatures []SignatureCase
	// Catalogue is the fixture of check 22 (remote-curation.md R-CUR-007): the upstream catalogue against canned answers.
	Catalogue *CatalogueFixture
	// Delivery is the fixture of check 23 (remote-curation.md R-CUR-003): a remote's package whose rules refuse one version.
	Delivery *DeliveryFixture
	// Probes are the escaped request paths of the declared probes of the format (repositories-and-proxy.md R-REPO-065) that name the
	// Delivery fixture's Refused version or a file of it, besides Delivery.Artifact: check 28 sends a GET and a HEAD of each to a remote
	// repository over the Delivery fixture's upstream. UnsentProbes lists, by "METHOD route", a declared probe of the class remote that no
	// such request reaches, with the reason (a layout the fixture's upstream does not have).
	Probes       []string
	UnsentProbes map[string]string
	// Download are the escaped request paths a client sends, besides Delivery.Artifact, to download the Delivery fixture's Refused
	// version, for a format whose version is more than one file (an image's config and layers): check 28 sends a GET of each, with the
	// upstream's files out of reach, after a download ahead and a mirror pass stored their plans.
	Download []string
	// Unchecked lists, by canonical path, the files the download ahead of the Delivery fixture's Refused version fetches whose bytes a
	// remote of the format stores whatever the upstream serves under their names, each with the documented gap that lets other bytes
	// through, by its H-<n> (NuGet v3's H-35). Check 28 serves every planned file with other bytes of its size and wants them refused
	// (repositories-and-proxy.md R-REPO-041), and stored for a file named here: an entry whose gap is closed fails, so it cannot outlive it.
	Unchecked map[string]string
	// OtherPackage is the second package of check 21 (bastion.md R-BAS-086): a package beside the one a content case reads, stored
	// after the case's own seed. Required for a format with package names; a format without them leaves it nil.
	OtherPackage *OtherPackage
	// Planned adds to check 21 the reads of a virtual repository that plans its members itself which Content and Remote do not serve.
	Planned *PlannedFixture
	// Sidecars are the stored files check 26 reads the checksum files of through the format's routes (storage.md R-STOR-010): one per
	// route that serves a file, for a format that declares ChecksumSidecars and has a protocol of its own. A format whose protocol is
	// /files/ needs none, and one that does not declare the fact gives none.
	Sidecars []SidecarCase
	// GateCases are the stored items check 18 asks the format's Gate about (signatures.md R-SIG-063): one per row of the format's
	// classification, each with the kind and the covering items it expects. A format that declares signature kinds names at least
	// one; a format without signatures is held to GateNone over every content case and needs none, unless Quader attests its artifacts
	// (Go's module zips): then it names what is attested and what is not, each GateNone.
	GateCases []GateCase
	// Exposure is the fixture of checks 29 and 35 (endpoints.md R-EP-012, R-EP-018): ranges of the format's syntax and texts it refuses,
	// and the documents of the local class the endpoint's view filters, for a format whose exposure adapter narrows versions; a format
	// whose adapter narrows none gives none.
	Exposure *ExposureFixture
	// Copy is the fixture of check 31 for a format with a copier and without a View fixture: the version it copies into a second
	// repository (storage.md R-STOR-019).
	Copy *CopyFixture
	// Again is the fixture of check 36 with other bytes at the same coordinates (storage.md R-STOR-023), required of a format that stores
	// the coordinates of a deleted file again.
	Again *AgainFixture
	// Reread is the fixture of check 39: a file the format's remote marks unread, required of a format that declares
	// Descriptor.MarksUnread (storage.md Q-STOR-8750).
	Reread *RereadFixture
	// Scripts is the fixture of check 40: a package file and the scripts it carries, required of a format that implements
	// formats.ScriptCarrier (R-UI-221).
	Scripts *ScriptsFixture
	// NameAnswers is the fixture of check 42: a remote that stores an index of everything a question of the shadowing check has to have read,
	// required of a format that implements formats.NameServer (R-REPO-048).
	NameAnswers *NamesFixture
	// Skip lists the checks that do not apply to the format, each with the reason.
	// A skip without a reason fails the check, and so does a skip the format
	// contradicts (a skipped check 1 on a format that has routes).
	Skip map[Check]string
}

// PathCase is a path and what Classify says of it.
type PathCase struct {
	// Path is escaped, as a client sends it.
	Path string
	Want formats.PathInfo
}

// RemoteFixture is the fixture of check 4.
type RemoteFixture struct {
	// Upstream is the origin of the remote repository's upstream:
	// "https://registry.example.org".
	Upstream string
	// Settings is the format's member of the repository document, or nil.
	Settings json.RawMessage
	// Docs are upstream documents as the upstream serves them: at least one holds a
	// download link to the upstream.
	Docs []RemoteDoc
	// DownloadLinks returns the download URLs of a document, rewritten or not.
	DownloadLinks func(doc []byte) []string
	// Identity is the reason Rewrite returns every document unchanged, for a format whose upstream's documents hold no address of
	// the upstream's and are passed through byte for byte (an APT archive, R-DEB-019). The check then holds Rewrite to the identity
	// and needs no DownloadLinks.
	Identity string
	// Seed stores what the format renders a document from besides the fake upstream (the rows its fill writes, Host.FillUpstream) in the
	// Host check 21 serves the documents on; nil stores nothing.
	Seed func(h *Host) error
}

// RemoteDoc is one upstream document.
type RemoteDoc struct {
	Name string
	// Path is the escaped repository path the document is served at (Rewrite is asked about it).
	Path string
	// Request is the escaped protocol path a client requests the document at, for a format whose protocol paths are not its
	// canonical paths (check 13 serves it on a remote repository); empty: Path.
	Request string
	Variant string
	Body    []byte
}

// MergeFixture is the fixture of check 5.
type MergeFixture struct {
	Cases []MergeCase
	// Versions returns the versions a member document or a merged document holds.
	Versions func(doc []byte) []string
	// VersionSource returns which member a version entry of a merged document
	// came from. The fixture marks the entries of each member document so that this
	// can be read back; "" for a version the document does not hold.
	VersionSource func(merged []byte, version string) string
	// Hold stores, in a Host built for the merge, that the remote member holds the versions (the format's rows of a cached version,
	// repositories-and-proxy.md Q-REPO-494): check 5 then leaves the member out with a document it cannot read and wants those
	// versions listed all the same (Q-REPO-500). A format whose merge never meets a member it cannot read with what that member
	// holds names the reason in NoHold instead.
	Hold   func(h *Host, member formats.RepoRef, versions []string) error
	NoHold string
}

// MergeCase is one merge: the member documents in the core's order (R-REPO-019
// step 5) and, for each, the marker VersionSource returns for entries that came
// from it.
type MergeCase struct {
	Name string
	// Path is the escaped repository path of the merged document.
	Path string
	// Request is the escaped protocol path a client requests the merged document at, for a format whose protocol paths are
	// not its canonical paths (check 13 serves it on a virtual repository); empty: Path.
	Request string
	Parts   []formats.MemberDocument
	Sources []string
	// Hidden is the version check 35 hides on an endpoint with a rule when it serves the case's merged document on a virtual repository
	// (endpoints.md R-EP-018), for a format whose exposure adapter narrows versions: a version a part lists, named by the fixture and not
	// picked from the merge, whose text is part of no other version the parts list and stands in the merged document only where it names
	// that version. Empty: check 35 does not serve the case; such a format names one on at least one case.
	Hidden string
	// Documents are further escaped requests of documents a client reads that the format makes from the same merge (another form or
	// hive of the package's document, its latest version): check 35 serves them as it serves the case's own.
	Documents []string
	// Seed stores what the members hold, for a format whose virtual read of the document plans its members (Resolver.Plan) and reads
	// each of them itself instead of asking the core for the merge (OCI's tags list): checks 21 and 35 serve the case after it, on a Host whose
	// resolver plans the case's parts as the members. The kit's Host keeps the rows of one repository, which it answers for every member.
	// nil: the case's document is the merge the resolver answers.
	Seed func(h *Host) error
}

// InspectCase is one crafted upload for Inspect (check 6).
type InspectCase struct {
	Name string
	// Path is the repository path the upload would be committed at; MediaType its
	// declared type.
	Path      string
	MediaType string
	Input     crafted.Input
}

// DiscoveryCase is one discovery document of check 6: an upstream's document as the engine
// hands it to ParseDiscovery, after its size bound.
type DiscoveryCase struct {
	Name string
	Doc  []byte
	// Valid says the format reads the document; ParseDiscovery refuses every other one.
	Valid bool
}

// ContentCase is one request of check 7.
type ContentCase struct {
	Name string
	// Method defaults to GET; Path is escaped and may carry a query after a "?", which the request carries as the dispatcher's
	// does (Host.NewRequest).
	Method string
	Path   string
	Body   []byte
	// Status is the expected status; 200 when 0.
	Status int
	// Seed stores the rows, items and remote documents the request reads.
	Seed func(h *Host) error
	// Remote runs the case on a remote repository over a fake upstream, for a route that only the class remote serves; nil runs it on
	// the repository of the fixture's Host.
	Remote *ContentRemote
	// WikiInArtifact names why the answer is a file of an artifact that holds the wiki text as written and is read with the artifact
	// (authorization.md R-AUTHZ-034, H-880: a PyPI wheel's core metadata, which carries the release's long description): check 15 does
	// not look for the wiki samples in it. Only a case of a Download route names one.
	WikiInArtifact string
}

// ContentRemote is the remote repository a content case runs on.
type ContentRemote struct {
	// URL is the repository's remote.url.
	URL string
	// Upstream returns the fake upstream the case reads; a new one is made for every request a check sends.
	Upstream func() *MemRemote
	// Document holds further members of the repository's document, as HostOptions.Document.
	Document map[string]any
}

// contentHost is a fresh Host for a content case: the fixture's, or the remote repository the case names over its fake upstream. With
// empty, the upstream of a remote case holds nothing.
func (r *run) contentHost(c ContentCase, empty bool, edit func(*HostOptions)) *Host {
	o := r.contentOptions(c, empty)
	if edit != nil {
		edit(&o)
	}
	return NewHost(r.f, o)
}

// contentOptions are the options of contentHost.
func (r *run) contentOptions(c ContentCase, empty bool) HostOptions {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	if c.Remote != nil {
		up := &MemRemote{}
		if !empty && c.Remote.Upstream != nil {
			up = c.Remote.Upstream()
		}
		o.Class, o.RemoteURL, o.Remote, o.Document = formats.Remote, c.Remote.URL, up, c.Remote.Document
	}
	return o
}

// RouteAction is an entry of Fixture.Actions (check 13). A route is decided with the action its kind implies (read for the kinds
// that serve, deploy for Upload and Admin, delete for Delete) unless Own names another; its handler asks Host.Authorize for that
// action and for the Extra ones alone. A refusal of its own decision is answered with the decision point's status (404 for read,
// 403 for any other) unless Refused names the status the route answers it with on purpose (OCI's upload finish answers 404
// BLOB_UPLOAD_UNKNOWN, so that a session id tells nothing of the name's grants). Why is required.
type RouteAction struct {
	Own     formats.Action
	Extra   []formats.Action
	Refused int
	Why     string
}

// ChangeCase is one change of check 9: after Do, the revision of Package is higher
// than before it.
type ChangeCase struct {
	Name string
	// Package is the normalized name of the package the change touches.
	Package string
	// Seed stores the state the change starts from; may be nil.
	Seed func(h *Host) error
	// Do makes the change: a hook through h.Ingest().Commit, h.Remove or h.Restore,
	// or a request through h.Serve.
	Do func(ctx context.Context, h *Host) error
	// Mark says that Do changes a mark of one version the seed holds and nothing else: its yank, its deprecation or its listing. In a
	// format that declares catalog.Facts.VersionsFixed such a case also runs on a copy of an upstream's version (checks_marks.go).
	Mark bool
}

// YankFixture is the fixture of the yank of check 9 (R-API-085): Seed stores Package at Version in the Host's local repository, and
// Absent is a version the seed does not store.
type YankFixture struct {
	Package string
	Version string
	Absent  string
	Seed    func(h *Host) error
}

// DeprecationFixture is the fixture of a deprecation by the management operation (R-API-085) in check 9's case of copied marks: Seed stores
// Package at Version in the Host's local repository, without a deprecation.
type DeprecationFixture struct {
	Package     string
	Version     string
	Deprecation formats.Deprecation
	Seed        func(h *Host) error
}

// ViewFixture is the fixture of check 11, for a format with a view adapter.
type ViewFixture struct {
	// Versions are sample normalized versions of the format: at least three, all different.
	// Compare must order them totally. Seed stores them in this order, so the last one is
	// the newest arrival.
	Versions []string
	// LongestVersion is the version with the longest sort key a client or an upstream can store, for a format whose order also ranks
	// strings its checks refuse. The kit holds its key to versionkey.MaxBytes; without one it holds the keys of long versions it builds
	// from Versions.
	LongestVersion string
	// Package is the normalized name of the package Seed stores.
	Package string
	// Seed stores Package at every one of Versions, in that order, in the Host's repository
	// (a local one, or a remote one for a format without the class local), the way a client
	// would publish them or a remote's fill would store them; no version is withheld.
	Seed func(h *Host) error
	// Prereleases are the versions of Versions the format calls pre-releases
	// (ViewAdapter.Prerelease, api-and-ui.md Q-API-433); NoPrereleases says why the format
	// has none. Exactly one of the two is set, so a format that orders versions cannot leave
	// the question open.
	Prereleases   []string
	NoPrereleases string
	// Flagged are the versions of Versions that Seed stores with the flag of their data (catalog.Facts.PrereleaseFlag: Open VSX's
	// preRelease) though their number is no pre-release (architecture.md Q-ARCH-1507): at least one for a format that declares the flag,
	// none for any other. The stored flag of every seeded version is held to Prereleases and Flagged.
	Flagged []string
	// Lines are the version lines of every one of Versions as the format's formats.VersionLiner reads them (storage.md R-STOR-038,
	// ADR-331), the zero Line for a version that is in no line; NoVersionLine says why the format has no version line, so that its
	// rules refuse the conditions over it. Exactly one of the two is set: a format whose versions are ordered cannot leave the
	// question open.
	Lines         map[string]Line
	NoVersionLine string
	// Ranges are dependency ranges as the format's formats.DependencyRanges reads them (api-and-ui.md R-API-086, Q-API-490): at least
	// one case of each verdict and one of the range "" (a dependency without a range); NoDependencies says why the format's versions
	// name no dependencies on its own packages, so that it has no "Used by". Exactly one of the two is set: a format with versions
	// cannot leave the question open, and a new format's cost is these few lines and a method over its range parser.
	Ranges         []RangeCase
	NoDependencies string
	// Runs are versions as the format's store holds them and what the version's page must say they run on the machine that installs or
	// builds them (formats.ViewData.Runs, api-and-ui.md R-UI-221), at least one of them running something; RunsNothing says why the
	// packages of the format run nothing there. Exactly one of the two is set: a new format answers the question in its fixture.
	Runs        []RunCase
	RunsNothing string
}

// WikiSearchFixture seeds a package whose versions' wiki content a text matches (check 15, R-API-029, R-AUTHZ-034).
type WikiSearchFixture struct {
	// Package is the normalized name of the package Seed stores.
	Package string
	// Text is a search text the wiki content of the seeded versions matches and nothing else of the Host does.
	Text string
	// Seed stores Package with its wiki content in the Host's repository (a local one, or a remote one for a format without the class
	// local), the way a client would publish it or a remote's fill would store it.
	Seed func(h *Host) error
}

// RangeCase is one case of ViewFixture.Ranges: RangeHolds(Range, Version) answers Want.
type RangeCase struct {
	Range, Version string
	Want           formats.RangeVerdict
}

// RunCase is one case of ViewFixture.Runs: Describe of Version, read through Ports, answers Want in ViewData.Runs. Want is nil for a
// version whose facts are not known yet and empty for one that runs nothing.
type RunCase struct {
	Name    string
	Ports   formats.DataPorts
	Version formats.ViewVersion
	Want    []formats.Run
}

// Port is a data port a fixture hands to the format it belongs to, whatever the format's id: the rows of a [RunCase].
type Port struct{ Data any }

// FormatData implements [formats.DataPorts].
func (p Port) FormatData(formats.ID) any { return p.Data }

// Line is a version's line as formats.VersionLiner reads it; the zero value is a version that is in no line (ok false).
type Line struct {
	Major, Minor, Patch, Line string
}

// NameCase is one package name in its spellings (check 10).
type NameCase struct {
	// Spellings are different spellings of one package name: they must normalize to
	// one name and lead to one document path.
	Spellings []string
}

// Result is the outcome of one check.
type Result struct {
	Check Check
	// Skipped is the reason when the format's fixture skips the check.
	Skipped string
	// Failures are the violations found, each one sentence.
	Failures []string
}

// Passed reports whether the check ran and found nothing.
func (r Result) Passed() bool { return r.Skipped == "" && len(r.Failures) == 0 }

// Report holds the result of every check, indexed by check number minus one.
type Report []Result

// Result returns the result of a check; a check the kit does not run is the zero Result.
func (r Report) Result(c Check) Result {
	for _, res := range r {
		if res.Check == c {
			return res
		}
	}
	return Result{Check: c}
}

// Failed returns the checks with at least one failure.
func (r Report) Failed() []Check {
	var out []Check
	for _, res := range r {
		if len(res.Failures) > 0 {
			out = append(out, res.Check)
		}
	}
	return out
}

// Evaluate runs the checks over a format and returns what they found. It is
// what Run reports through a test; the kit's own tests use it to assert that a
// defective format fails the check the spec names.
func Evaluate(f formats.Format, fx Fixture) Report {
	out := make(Report, 0, len(kitChecks))
	for _, c := range kitChecks {
		out = append(out, runCheck(c, f, fx))
	}
	return out
}

// EvaluateChecks runs the given checks only, in the kit's order, and returns what they found; a check the kit does not run is left
// out. The kit's own tests use it where a full Evaluate would spend its time on checks the case cannot change (check 6 measures
// Inspect against crafted inputs of gigabytes).
func EvaluateChecks(f formats.Format, fx Fixture, checks ...Check) Report {
	out := make(Report, 0, len(checks))
	for _, c := range kitChecks {
		if slices.Contains(checks, c) {
			out = append(out, runCheck(c, f, fx))
		}
	}
	return out
}

// Checks returns the checks the kit runs, in order.
func Checks() []Check { return slices.Clone(kitChecks[:]) }

// Run runs the conformance kit as subtests of t: one per check it runs, named
// "R-ARCH-010 check N <name>". A format calls it from its own test:
//
//	func TestR_ARCH_010_Conformance(t *testing.T) { formattest.Run(t, npm.Format{}, npmFixture()) }
func Run(t *testing.T, f formats.Format, fx Fixture) {
	t.Helper()
	for _, c := range kitChecks {
		t.Run(c.String(), func(t *testing.T) {
			res := runCheck(c, f, fx)
			for _, m := range res.Failures {
				t.Error(m)
			}
			if res.Skipped != "" {
				t.Skip(res.Skipped)
			}
		})
	}
	if f.Descriptor().MarksUnread && fx.Reread != nil && fx.Timeless == "" {
		t.Run("fill past the reader's time", func(t *testing.T) { fillPastTime(t, f, fx) })
	}
	t.Run("a read whose room comes late", func(t *testing.T) { lateRoom(t, f, fx) })
}

// checkRun is what a check runs; nil for a check this table does not name.
func checkRun(c Check) func(*run) {
	return map[Check]func(*run){
		CheckAmbiguity:        (*run).ambiguity,
		CheckTraversal:        (*run).traversal,
		CheckClassify:         (*run).classify,
		CheckRewrite:          (*run).rewrite,
		CheckMerge:            (*run).merge,
		CheckInspect:          (*run).inspect,
		CheckHeaders:          (*run).headers,
		CheckSetup:            (*run).setup,
		CheckRevision:         (*run).revision,
		CheckNames:            (*run).names,
		CheckView:             (*run).view,
		CheckShared:           (*run).shared,
		CheckAuthzPaths:       (*run).authzPaths,
		CheckWiki:             (*run).wiki,
		CheckAdmission:        (*run).admission,
		CheckMalware:          (*run).malware,
		CheckSignatures:       (*run).signatures,
		CheckBastion:          (*run).bastion,
		CheckLinks:            (*run).links,
		CheckPackageShape:     (*run).packageShapes,
		CheckCatalogue:        (*run).catalogue,
		CheckDelivery:         (*run).delivery,
		CheckUpstreamDeleted:  (*run).upstreamDeleted,
		CheckAbsent:           (*run).absentAnswers,
		CheckSidecars:         (*run).sidecars,
		CheckWriteRefusals:    (*run).writeRefusals,
		CheckVersionPlan:      (*run).versionPlan,
		CheckExposure:         (*run).exposure,
		CheckHidden:           (*run).hiddenAnswers,
		CheckCopy:             (*run).copyCheck,
		CheckPassThrough:      (*run).passThrough,
		CheckFileProperties:   (*run).fileProperties,
		CheckDocumentRows:     (*run).documentRows,
		CheckExposedDocuments: (*run).exposedDocuments,
		CheckTrashTwice:       (*run).trashTwice,
		CheckIdentity:         (*run).identity,
		CheckCaller:           (*run).caller,
		CheckReread:           (*run).reread,
		CheckScripts:          (*run).scriptsCheck,
		CheckMemberNames:      (*run).memberNames,
		CheckNameAnswers:      (*run).nameAnswers,
		CheckNeverStored:      (*run).neverStored,
	}[c]
}

// runCheck runs one check, or checks its skip.
func runCheck(c Check, f formats.Format, fx Fixture) (res Result) {
	res.Check = c
	r := &run{f: f, fx: fx, d: f.Descriptor(), res: &res}
	defer r.panicked()
	if reason, skipped := fx.Skip[c]; skipped {
		switch msg := r.skipProblem(c, reason); {
		case msg != "":
			r.failf("%s", msg)
		default:
			res.Skipped = reason
		}
		return res
	}
	do := checkRun(c)
	if do == nil {
		return res
	}
	do(r)
	if c.readsForms() {
		r.inEveryForm(do)
	}
	return res
}

// panicked is deferred: a panic of the format is a failure of the check.
func (r *run) panicked() {
	if p := recover(); p != nil {
		r.failf("the format panicked: %v", p)
	}
}

// run is the state of one check.
type run struct {
	f   formats.Format
	fx  Fixture
	d   formats.Descriptor
	res *Result
	// refusalsMet are the routes whose answer to a refusal of their own decision check 13 judged.
	refusalsMet map[string]bool
	// lastRead are the documents the format read in the last request of check 24's version case.
	lastRead []readDoc
}

// storedPath maps an escaped request path to the canonical path Classify is asked about through the format's own
// [formats.StoredPather], the mapping the explanation of a virtual repository reads (R-REPO-019); a format's fixture has no mapping of its
// own. mapped is false for a format without it, whose clients ask the paths it stores.
func (r *run) storedPath(escaped string) (p string, ok, mapped bool) {
	sp := formats.CapabilitiesOf(r.f).StoredPather
	if sp == nil {
		return "", false, false
	}
	p, ok = sp.StoredPath(escaped)
	return p, ok, true
}

func (r *run) failf(format string, a ...any) {
	r.res.Failures = append(r.res.Failures, fmt.Sprintf(format, a...))
}

// hostWith is host with its options changed by edit (nil changes nothing).
func (r *run) hostWith(class formats.Class, edit func(*HostOptions)) *Host {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	if class != "" {
		o.Class = class
	}
	if edit != nil {
		edit(&o)
	}
	return NewHost(r.f, o)
}

func (r *run) host(class formats.Class) *Host {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	if class != "" {
		o.Class = class
	}
	return NewHost(r.f, o)
}

// skipProblem says why a skip is not acceptable: no reason, or a format the skip
// contradicts. A skip is how a format with no routes, no clients or no remote
// class passes; it must not let a format that gained them pass vacuously.
func (r *run) skipProblem(c Check, reason string) string {
	if reason == "" {
		return fmt.Sprintf("%s is skipped without a reason", c)
	}
	if msg := alwaysApplies(c); msg != "" {
		return msg
	}
	routes := len(r.f.Routes())
	switch {
	case c.judgesRoutes() && routes > 0:
		return fmt.Sprintf("%s is skipped (%s) and the format has %d routes", c, reason, routes)
	case r.remoteJudged(c):
		return fmt.Sprintf("%s is skipped (%s) and the format has a remote adapter", c, reason)
	case c == CheckMerge && r.f.Virtual() != nil && r.mergedPath() != "":
		return fmt.Sprintf("%s is skipped (%s) and the format's virtual adapter merges %q", c, reason, r.mergedPath())
	case c == CheckInspect && r.hasRoute(formats.Upload):
		return fmt.Sprintf("%s is skipped (%s) and the format has an upload route, whose body Inspect reads", c, reason)
	case c == CheckInspect && (formats.CapabilitiesOf(r.f).Remote.Discovery != nil || formats.CapabilitiesOf(r.f).Remote.Fill != nil):
		return fmt.Sprintf("%s is skipped (%s) and the format's remote adapter reads what an upstream sends (a discovery document or a fill hook), which the check bounds", c, reason)
	case c == CheckRevision && (r.d.PackageNames || r.hasWriteRoutes()):
		return fmt.Sprintf("%s is skipped (%s) and the format has package names or a route that writes", c, reason)
	case c == CheckSetup && (len(r.d.Clients) > 0 || len(r.f.SetupTemplates()) > 0 || len(r.f.Guide()) > 0):
		return fmt.Sprintf("%s is skipped (%s) and the format has clients, setup templates or a guide", c, reason)
	case (c == CheckNames || c == CheckPackageShape) && r.d.PackageNames:
		return fmt.Sprintf("%s is skipped (%s) and the format has package names", c, reason)
	case c == CheckView && r.f.View() != nil:
		return fmt.Sprintf("%s is skipped (%s) and the format has a view adapter", c, reason)
	case c == CheckWiki && r.hasWiki():
		return fmt.Sprintf("%s is skipped (%s) and the format has wiki content", c, reason)
	case c.servesDownloads() && r.hasRoute(formats.Download):
		return fmt.Sprintf("%s is skipped (%s) and the format has a Download route", c, reason)
	}
	return r.declarationContradicts(c, reason)
}

// remoteJudged reports whether the check judges the format's remote adapter, so that the format cannot skip it. Two of them hold
// a package's versions to what the remote does, and a format without package names has no package and no version:
//
//   - check 22: such a format declares no catalogue (Q-REPO-545, ADR-410), so the check has nothing to hold its adapter to;
//   - check 28: its subject is a version's plan, which a download ahead and a mirror pass store (R-CUR-011, R-REPO-051) and which
//     the declared VersionProbe answers. Such a format has neither: its probe is a HEAD of one file that names the file and no
//     version (R-GENERIC-023), and the hand-off of that probe is the format's own test and its integration case, not this check's.
//
// Check 23 judges every remote: a format without package names runs its path variant (deliveryPaths, R-GENERIC-024).
func (r *run) remoteJudged(c Check) bool {
	if !r.d.PackageNames && (c == CheckCatalogue || c == CheckVersionPlan) {
		return false
	}
	return c.judgesRemote() && r.f.Remote() != nil
}

// declarationContradicts says why a skip contradicts what the format declares of itself: a route whose clients check a digest
// (check 20), checksum files beside a file (check 26), package names with a route that writes or repositories that take claims
// (check 27), rows its remote fill parses from a document (check 34). "" when nothing it declares contradicts the skip.
func (r *run) declarationContradicts(c Check, reason string) string {
	switch {
	case c == CheckWriteRefusals && r.refusalsApply():
		return fmt.Sprintf("%s is skipped (%s) and the format has package names and a route that writes or repositories that take claims", c, reason)
	case c == CheckLinks && r.declaresClientDigest() != "":
		return fmt.Sprintf("%s is skipped (%s) and route %q declares ClientDigest.Checks", c, reason, r.declaresClientDigest())
	case c == CheckSidecars && r.d.ChecksumSidecars:
		return fmt.Sprintf("%s is skipped (%s) and the format declares ChecksumSidecars", c, reason)
	case c == CheckTrashTwice && slices.Contains(r.d.Classes, formats.Local) && !r.d.SystemOnly:
		return fmt.Sprintf("%s is skipped (%s) and the format has local repositories, whose files are deleted and restored", c, reason)
	case c == CheckReread && r.d.MarksUnread:
		return fmt.Sprintf("%s is skipped (%s) and the format declares Descriptor.MarksUnread", c, reason)
	case c == CheckScripts && formats.CapabilitiesOf(r.f).Scripts != nil:
		return fmt.Sprintf("%s is skipped (%s) and the format implements formats.ScriptCarrier", c, reason)
	case c == CheckNameAnswers && formats.CapabilitiesOf(r.f).Remote.Names != nil:
		return fmt.Sprintf("%s is skipped (%s) and the format implements formats.NameServer", c, reason)
	case c == CheckMemberNames && r.f.Virtual() != nil:
		return fmt.Sprintf("%s is skipped (%s) and the format has a virtual adapter", c, reason)
	case c == CheckDocumentRows && r.d.DocumentRows:
		return fmt.Sprintf("%s is skipped (%s) and the format states Descriptor.DocumentRows", c, reason)
	}
	return ""
}

// alwaysApplies says why a check can never be skipped, whatever the format: "" for a check that a format may skip with a reason.
func alwaysApplies(c Check) string {
	switch c {
	case CheckTraversal:
		return fmt.Sprintf("%s always applies, to a format without routes as well: Match must refuse every traversal input", c)
	case CheckSignatures:
		return fmt.Sprintf("%s always applies: every format declares its signatures or why it has none (R-SIG-022)", c)
	case CheckExposure, CheckExposedDocuments:
		return fmt.Sprintf("%s always applies: a format whose exposure adapter narrows no versions passes it with no fixture", c)
	}
	return ""
}

// inputSpool serves a crafted input as the spool of an upload.
type inputSpool struct{ in crafted.Input }

func (s inputSpool) Digests() formats.Digests { return formats.Digests{} }
func (s inputSpool) Size() int64              { return s.in.Size }
func (s inputSpool) Open() (io.ReadCloser, error) {
	return s.in.Open(), nil
}

func (s inputSpool) ReaderAt() (io.ReaderAt, error) {
	if s.in.ReaderAt == nil {
		return nil, fmt.Errorf("the crafted input %q has no random access", s.in.Name)
	}
	return s.in.ReaderAt, nil
}

var _ formats.Spooled = inputSpool{}

// SpoolOf serves a crafted input as the spool of an upload, for a format's own
// tests of Inspect.
func SpoolOf(in crafted.Input) formats.Spooled { return inputSpool{in} }

// Standard crafted cases for check 6. path is the repository path the format
// accepts an upload at; entry is the path of the manifest inside the archive.

// zipEntries and tarGzEntries are the archives of 100,000 entries of every fixture of a test binary, built once: ZipEntries
// writes its entries when it is called, and TarGzEntries keeps what one reader made it generate for the next. Every case of
// check 6 reads them anew.
var (
	zipEntries   = sync.OnceValue(func() crafted.Input { return crafted.ZipEntries(100_000) })
	tarGzEntries = sync.OnceValue(func() crafted.Input { return crafted.TarGzEntries(100_000) })
)

// InspectTarGz are the cases of a tar.gz upload: a 2 GiB manifest entry and more
// entries than the limit allows.
func InspectTarGz(path, manifestEntry string) []InspectCase {
	return []InspectCase{
		{Name: "tar.gz manifest of 2 GiB", Path: path, MediaType: "application/gzip", Input: crafted.TarGzEntry(manifestEntry, 2<<30)},
		{Name: "tar.gz with 100,000 entries", Path: path, MediaType: "application/gzip", Input: tarGzEntries()},
	}
}

// InspectZip are the cases of a zip upload: an entry that expands to 10 GiB and
// more entries than the limit allows.
func InspectZip(path, manifestEntry string) []InspectCase {
	return []InspectCase{
		{Name: "zip expanding to 10 GiB", Path: path, MediaType: "application/zip", Input: crafted.ZipBomb(manifestEntry, 10<<30)},
		{Name: "zip with 100,000 entries", Path: path, MediaType: "application/zip", Input: zipEntries()},
	}
}

// InspectJSON are the cases of a JSON upload: a document nested 100,000 deep and
// one with millions of values.
func InspectJSON(path string) []InspectCase {
	return []InspectCase{
		{Name: "JSON nested 100,000 deep", Path: path, MediaType: "application/json", Input: crafted.DeepJSON(100_000)},
		{Name: "JSON with 10 million values", Path: path, MediaType: "application/json", Input: crafted.WideJSON(10_000_000)},
	}
}

// InspectXML are the cases of an XML upload: a document type declaration and a
// document nested 100,000 deep.
func InspectXML(path string) []InspectCase {
	return []InspectCase{
		{Name: "XML with a document type declaration", Path: path, MediaType: "application/xml", Input: crafted.XMLDoctype()},
		{Name: "XML nested 100,000 deep", Path: path, MediaType: "application/xml", Input: crafted.DeepXML(100_000)},
	}
}
