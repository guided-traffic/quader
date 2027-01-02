// Package testformat is the conformance kit's own test format: a small, complete
// package format (routes, hooks, a data port, a remote and a virtual adapter,
// setup templates) that passes the checks of R-ARCH-010 (it has no package screens, so check 11
// is skipped; the kit's own tests give it a view adapter), and a set of named defects, each of which breaks exactly the rule one check exists for. The kit's
// negative tests run the defective variants through formattest.Evaluate and assert
// that the check the spec names fails (the acceptance criteria of R-ARCH-010).
//
// A package is a name ("left-pad", "@scope/name"); a version is stored as
// "<name>/-/<base>-<version>.tgz", a gzip-compressed tar archive whose
// package/package.json holds the name and the version.
package testformat

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// ID is the format name.
const ID formats.ID = "testfmt"

// Defect names one way the test format breaks the contract.
type Defect string

// The defects, with the check each one is meant to fail.
const (
	// AmbiguousRoutes registers a second route for scoped names that the first
	// route's matcher accepts as well: check 1.
	AmbiguousRoutes Defect = "ambiguous-routes"
	// CleaningMatch makes Match clean the path itself instead of refusing a path
	// that is not clean: check 2.
	CleaningMatch Defect = "cleaning-match"
	// ContentMetadata classifies a package document as content: check 3.
	ContentMetadata Defect = "content-metadata"
	// NondeterministicRewrite lets Rewrite put a clock reading into the document:
	// check 4.
	NondeterministicRewrite Defect = "nondeterministic-rewrite"
	// UpstreamLeak lets Rewrite keep a link to the upstream: check 4.
	UpstreamLeak Defect = "upstream-leak"
	// MergeLastWins lets the highest (tier, position) part win a version: check 5.
	MergeLastWins Defect = "merge-last-wins"
	// MergeFailsWhole lets a remote member whose document cannot be read fail the whole merge: check 5.
	MergeFailsWhole Defect = "merge-fails-whole"
	// MergeIgnoresRestricted lets a part the caller may not fill supply every version it holds: check 5 (R-AUTHZ-008).
	MergeIgnoresRestricted Defect = "merge-ignores-restricted"
	// MergeDropsHeld drops what a remote member holds with the member a merge leaves out: check 5.
	MergeDropsHeld Defect = "merge-drops-held"
	// InspectAccepts makes Inspect accept every input: check 6.
	InspectAccepts Defect = "inspect-accepts"
	// InspectWrongKind makes Inspect answer 400 for what is a bound crossed: check 6.
	InspectWrongKind Defect = "inspect-wrong-kind"
	// InspectHeap makes Inspect hold 640 MiB before it refuses a .json upload: check 6. One kind of upload shows the bound; for every
	// crafted input the allocations stood beside each other, under the race detector with twice their size in its shadow memory.
	InspectHeap Defect = "inspect-heap"
	// TarballVolatile registers the tarball route with kind Volatile instead of
	// Download: check 7.
	TarballVolatile Defect = "tarball-volatile"
	// TemplateCredential puts a credential option into a setup template: check 8.
	TemplateCredential Defect = "template-credential" //nolint:gosec // G101: the name of a defect, not a credential
	// NoInstallTemplate leaves the client without an install template: check 8.
	NoInstallTemplate Defect = "no-install-template"
	// NoGuide leaves the remote class without guide sections: check 8.
	NoGuide Defect = "no-guide"
	// GuideCredential puts a credential option into a code block of the guide:
	// check 8.
	GuideCredential Defect = "guide-credential" //nolint:gosec // G101: the name of a defect, not a credential
	// TagWithoutRevision lets the tag route write the tag to the format's own table
	// and not raise the package's revision: check 9.
	TagWithoutRevision Defect = "tag-without-revision"
	// StaleLocalRevision lets VirtualAdapter.LocalDocument answer the revision 0 for every document it renders, so the merged-metadata
	// cache of a virtual repository never serves a hit for it: check 9 (R-ARCH-015).
	StaleLocalRevision Defect = "stale-local-revision"
	// RemovalNeedsARequest lets OnItemsRemoved claim the package for the removal, which a removal without a request (a cleanup rule,
	// the files API's job, a retention run) cannot: check 9 (R-STOR-018).
	RemovalNeedsARequest Defect = "removal-needs-a-request"
	// NamesCaseSensitive lets the name rule keep the case of a spelling: check 10.
	NamesCaseSensitive Defect = "names-case-sensitive"
	// FoldDropsSeparators lets the fold of names drop the hyphens and not say that it is exact: check 10.
	FoldDropsSeparators Defect = "fold-drops-separators"
	// WrongDocumentPath lets PackageDocumentPath answer a path no GET route
	// resolves: check 10.
	WrongDocumentPath Defect = "wrong-document-path"
	// ClaimsNoDocument lets the format say its packages have no document (catalog.Facts.NoPackageDocument) while
	// PackageDocumentPath answers one: check 10. The writers of grants would refuse every path pattern on its repositories
	// although its packages have a path (Q-AUTHZ-343).
	ClaimsNoDocument Defect = "claims-no-document"
	// RestsOnNothing lets the remote of a format with ClaimsNoDocument answer that it does not serve a name without the document it read, and
	// RenewsOffline lets it name the document of an offline remote: check 42 (R-REPO-048).
	RestsOnNothing Defect = "rests-on-nothing"
	RenewsOffline  Defect = "renews-offline"
	// QueuesForStoredRows lets that remote queue a fill for a question of stored rows alone, and QueuesNothing none for an ordinary one:
	// check 42.
	QueuesForStoredRows Defect = "queues-for-stored-rows"
	QueuesNothing       Defect = "queues-nothing"
	// MissesUnstored lets a remote's tarball that no row names answer 404 though the object store did not take its package's document, and
	// EmptiesUnstored the document itself list no version then: check 43 (repositories-and-proxy.md Q-REPO-15560).
	MissesUnstored  Defect = "misses-unstored"
	EmptiesUnstored Defect = "empties-unstored"
	// AdminReadsPackages lets the tag route, which is an Admin route, answer with the
	// bytes of a stored package: check 7. Only the kinds that serve content, and
	// Volatile, may return package-derived bytes.
	AdminReadsPackages Defect = "admin-reads-packages"
	// NotifiesUndeclared lets the tag route notify an area the descriptor did not
	// declare: the format fails the Host, not a check.
	NotifiesUndeclared Defect = "notifies-undeclared"
	// ReadsOtherRepository lets the document route read a package from a repository
	// that is neither the request's nor a member of it: the Host refuses it.
	ReadsOtherRepository Defect = "reads-other-repository"
	// VariesByCaller lets the package document name the caller in its bytes, as a document that lists
	// "your" groups or marks what the caller may publish does: a Metadata route must answer every caller
	// that may read everything alike, so check 12 fails it (R-BAS-013).
	VariesByCaller Defect = "varies-by-caller"
	// GrantsInDocument lets the package document link its file with the download grant of its reader: a Metadata route would hand one
	// reader's grant to the next, so check 12 fails it (R-BAS-013).
	GrantsInDocument Defect = "grants-in-document"
	// VariesByHeader lets the package document name the client's Npm-Session, a request header it does not name
	// in Vary: a shared copy keyed by what Vary names would serve one client's document to another, so check 12
	// fails it (R-BAS-013, Q-BAS-86).
	VariesByHeader Defect = "varies-by-header"
	// VariesByUnforwarded names User-Agent, a request header a Bastion does not forward, in the Vary of the package document:
	// check 19 fails it (R-BAS-021).
	VariesByUnforwarded Defect = "varies-by-unforwarded"
	// AuthorizesWithoutPath lets the document route and the tag route authorize the package without the path of its
	// document, so a grant's path patterns could not apply to them: check 13 (R-AUTHZ-005).
	AuthorizesWithoutPath Defect = "authorizes-without-path"
	// AuthorizesRepositoryLevel lets the document route authorize the repository instead of the package, which every
	// grant on the repository matches whatever its patterns say: check 13.
	AuthorizesRepositoryLevel Defect = "authorizes-repository-level"
	// AuthorizesDocumentForFile lets the tarball route authorize the path of the package document for the tarball it
	// serves, so a path pattern that excludes the file would not refuse it: check 13.
	AuthorizesDocumentForFile Defect = "authorizes-document-for-file"
	// AuthorizesWithoutPathOffLocal lets the document route authorize the package without a path in a remote and a
	// virtual repository only, as a handler of those classes that forgot the path would: check 13, through the documents
	// of the Remote fixture and the cases of the Merge fixture.
	AuthorizesWithoutPathOffLocal Defect = "authorizes-without-path-off-local"
	// AuthorizesRepositoryLevelOffLocal lets the document route authorize the repository instead of the package in a
	// remote and a virtual repository only: the leaking form, since every grant on the repository matches it whatever its
	// patterns say. Check 13, through the documents of the Remote fixture and the cases of the Merge fixture.
	AuthorizesRepositoryLevelOffLocal Defect = "authorizes-repository-level-off-local"
	// DecidesTagWithRead registers the tag route, an Admin route that writes, with the action read: the dispatcher's coarse check
	// lets every reader of the repository reach its handler, check 13 (R-AUTHZ-007).
	DecidesTagWithRead Defect = "decides-tag-with-read"
	// DeletesWithDeploy lets the tarball delete route decide the file with deploy instead of delete, so a caller who may deploy and
	// not delete removes it: check 13 (R-AUTHZ-007).
	DeletesWithDeploy Defect = "deletes-with-deploy"
	// ServesAfterRefusal lets the tarball route go on when Authorize refuses the file, so a path pattern that excludes it does not
	// keep it from a reader of the package: check 13 (R-AUTHZ-005).
	ServesAfterRefusal Defect = "serves-after-refusal"
	// WritesAfterRefusal lets the tag route go on when Authorize refuses the package document, so a caller whose deploy a path
	// pattern excludes moves the tag: check 13 (R-AUTHZ-005).
	WritesAfterRefusal Defect = "writes-after-refusal"
	// HidesRefusedDelete answers a refused delete of a tarball 404 instead of the decision point's 403, so a reader who may not
	// delete is told the file is missing while it is served to them: check 13 (R-AUTHZ-016).
	HidesRefusedDelete Defect = "hides-refused-delete"
	// RemovesDespiteRefusal lets the tarball delete route remove the file when Authorize refuses it and answer the refusal after: the
	// status is the decision point's and the file is gone. Check 13 holds a content case's request again on a fresh Host its seed
	// prepared, where the file is there to remove (R-AUTHZ-005).
	RemovesDespiteRefusal Defect = "removes-despite-refusal"
	// CommitsUnasked lets the tarball route store the file without asking Authorize: the Host refuses the commit, so the format's own
	// publish fails and every check that publishes with it (R-AUTHZ-015).
	CommitsUnasked Defect = "commits-unasked"
	// LeaksWiki lets the package document of a format with wiki content (WithWiki) hold the README for every caller, without asking
	// Host.WikiReadable, so a caller who reads the artifacts and not the wiki gets the wiki: check 15 (R-AUTHZ-034).
	LeaksWiki Defect = "leaks-wiki"
	// WritesOwnDownload answers the tarball by writing the item's bytes itself instead of through Host.Serve: the download
	// escapes the admission and the pacing of the download limits, check 16 (usage-and-limits.md R-LIM-036).
	WritesOwnDownload Defect = "writes-own-download"
	// RendersBareErrors renders an error as a status and a text alone, without the headers the core error carries: a refusal of the
	// malware gate reaches the client without Cache-Control: no-store and the pending answer without Retry-After, check 17
	// (malware-scanning.md R-MAL-029).
	RendersBareErrors Defect = "renders-bare-errors"
	// SignatureVersion lets a commit of a signature file beside a tarball create a version of its own, so that a signature becomes an
	// entry of the version list: check 18 (signatures.md R-SIG-022).
	SignatureVersion Defect = "signature-version"
	// NoSignatureDeclaration leaves Signatures() at Base's nil: the format declares neither its signatures nor why it has none, check 18
	// (and Register refuses it, so check 1 fails with it).
	NoSignatureDeclaration Defect = "no-signature-declaration"
	// GatesAttachment names a tarball's signature file an artifact, so that a gated repository would refuse the signature a client needs
	// to verify the tarball: check 18 (signatures.md R-SIG-063).
	GatesAttachment Defect = "gates-attachment"
	// PassesArtifact names a tarball GateNone, so that a gated repository would serve it unsigned: check 18 (signatures.md R-SIG-063).
	PassesArtifact Defect = "passes-artifact"
	// AttestsSignature names a tarball's signature file a subject of Quader's receipt attestation, so that Quader would attest a carrier
	// of a publisher's signature as an artifact: check 18 (signatures.md R-SIG-044).
	AttestsSignature Defect = "attests-signature"
	// DownloadWithoutContentAddress answers the tarball with a strong ETag that names a revision instead of the SHA-256 of its bytes,
	// so a Bastion can neither keep nor verify it and passes it through on every request: check 19 (bastion.md R-BAS-058).
	DownloadWithoutContentAddress Defect = "download-without-content-address"
	// UndeclaredReplayHeader puts a protocol header of the format's own on the package document without declaring it in
	// catalog.Facts.Bastion.ReplayHeaders, so a Bastion's cached answer would lack what its miss carried: check 19.
	UndeclaredReplayHeader Defect = "undeclared-replay-header"
	// DocumentIgnoresConditional answers the documents (the package document and -/all) 200 to If-None-Match with their own ETag,
	// so every revalidation of a Bastion's copy costs a whole transfer: check 19.
	DocumentIgnoresConditional Defect = "document-ignores-conditional"
	// KeysByConfigVersion puts config_version into the validator of the documents, so a changed description makes every client fetch them
	// whole: check 19 (architecture.md R-ARCH-012).
	KeysByConfigVersion Defect = "keys-by-config-version"
	// RateLimitedStatusDiffers declares the rate-limit status 503 while WriteError answers a rate limit 429, so a Bastion's own
	// refusals on the format's family would differ from the format's: check 19.
	RateLimitedStatusDiffers Defect = "rate-limited-status-differs"
	// CapsRetryAfterUndeclared tells a rate limit's client at most 30 s in WriteError without declaring the cap in
	// catalog.Facts.Bastion.RetryAfterMax, so a Bastion's own refusals would tell its clients the whole wait: check 19.
	CapsRetryAfterUndeclared Defect = "caps-retry-after-undeclared"
	// IgnoresTheForward renders its errors for a request without the context the request came with, so the answer to a forward of
	// a Bastion names the member repository of a remote's failure and has the management API's problem type (bastion.md
	// R-BAS-099): check 19.
	IgnoresTheForward Defect = "ignores-the-forward"
	// LogsEveryFailure logs a failure at error whoever still waits for the answer, instead of at the level of errs.FailureLevel: the end of
	// a request whose client left reads as an error, check 19 (architecture.md R-ARCH-023).
	LogsEveryFailure Defect = "logs-every-failure"
	// HidesTheRefusal renders a refusal so that the observer of its request does not learn why, and the request record names no reason
	// (operations-and-observability.md R-OPS-010): check 19.
	HidesTheRefusal Defect = "hides-the-refusal"
	// UndeclaredReadWithBody answers a search by POST, a read route that takes a body, without declaring it in
	// catalog.Facts.Bastion.ReadWithBody, so a Bastion would refuse it as a write: check 19 (bastion.md R-BAS-095).
	UndeclaredReadWithBody Defect = "undeclared-read-with-body"
	// StaleReadWithBody declares a read route that takes a body which no route of the format serves, so a Bastion would
	// forward a write's body: check 19.
	StaleReadWithBody Defect = "stale-read-with-body"
	// PutReadsWithBody answers a search by PUT and declares it, and the main installation takes a Bastion's PUT as a sign: check 19
	// (bastion.md R-BAS-9350).
	PutReadsWithBody Defect = "put-reads-with-body"
	// StalePairedDocuments declares a document paired with a signature no route of the format serves, so a Bastion would ask for the
	// signature with every read of the document: check 19 (bastion.md R-BAS-023).
	StalePairedDocuments Defect = "stale-paired-documents"
	// DeclaresRetryAfterCap declares a cap of 30 s that WriteError does not apply: check 19.
	DeclaresRetryAfterCap Defect = "declares-retry-after-cap"
	// DeclaresAnotherErrorShape declares npm's error shape while WriteError renders problem details, so the main installation's
	// backstop would refuse a write in another shape than the Bastion does: check 19 (bastion.md R-BAS-095).
	DeclaresAnotherErrorShape Defect = "declares-another-error-shape"
	// UndeclaredRefusalHeader puts a protocol header of the format's own on the refusal of a download's checks without declaring it in
	// catalog.Facts.Bastion.ReplayHeaders, so a Bastion would pass the refusal on without it: check 19 (bastion.md R-BAS-058).
	UndeclaredRefusalHeader Defect = "undeclared-refusal-header"
	// DeclaresUnservedBody declares on the tarball route that the format's client checks a digest (Route.ClientDigest) while a
	// local repository refuses the tarball 501, as a format whose downloads only its remote class serves: no case can show that
	// the route's downloads are the stored blob, check 20 (storage.md R-STOR-071). Its test lists the route in NoContent with
	// cases that expect the 501, as the fixture of such a format does, so that checks 7, 16 and 19 accept it (Q-STOR-296).
	DeclaresUnservedBody Defect = "declares-unserved-body"
	// DeclaresUnaddressedBody declares on the tarball route that the format's client checks a digest and answers the tarball with
	// a strong ETag that names a revision instead of the content address: check 20. Its test lists the route in NoBastion, the
	// exemption check 19 grants such an answer; check 20 grants none (Q-STOR-296).
	DeclaresUnaddressedBody Defect = "declares-unaddressed-body"
	// ListsAnotherPackage lets the package document list the other packages of the repository the caller may read (through the read
	// scope, as a listing does) while the route decides only the package it answers for: the main installation would name the answer
	// that package's, and a Bastion would share the repository reader's copy, which lists the others, with a reader of the package
	// alone. Check 21 (bastion.md R-BAS-081, R-BAS-086).
	ListsAnotherPackage Defect = "lists-another-package"
	// DecidesAfterItsStatusLine lets the package document route ask Host.WikiReadable after it wrote the document: the main
	// installation names the package of an answer from the decisions it holds at the status line, so a later decision would not
	// count. Check 21 (bastion.md R-BAS-081, R-BAS-086).
	DecidesAfterItsStatusLine Defect = "decides-after-its-status-line"
	// DecidesLateOffLocal is DecidesAfterItsStatusLine on the document a remote repository fetches from its upstream and the document
	// a virtual repository merges, and on neither of a local repository: check 21 finds it only by serving those classes.
	DecidesLateOffLocal Defect = "decides-late-off-local"
	// AbsentAfterAnotherLookup lets the package document route look up the optional package row "<name>-docs" before it renders, and
	// answer 404 for a package without versions all the same: the lookup notes something missing for every subject, so the main
	// installation marks the 404 absent on a row the request does not address. Check 25 (bastion.md R-BAS-013).
	AbsentAfterAnotherLookup Defect = "absent-after-another-lookup"
	// DropsChallenge renders a refusal without a credential as 401 without the WWW-Authenticate the error carries: a client is never told
	// to authenticate. Check 7 (identity-and-authentication.md R-AUTH-002).
	DropsChallenge Defect = "drops-challenge"
	// HidesPlaceholder renders every 404 with a fixed text: the sentence that names a member of the project upstream that is not in use,
	// and its state, never reaches the client. Check 7 (repositories-and-proxy.md R-REPO-072, ADR-819).
	HidesPlaceholder Defect = "hides-placeholder"
	// CatalogueRawVersions answers the catalogue's versions as the document spells them, with a "v" before each, instead of in the version
	// canon: a rule written on a version would never meet the catalogue's row. Check 22 (remote-curation.md R-CUR-006, R-CUR-007).
	CatalogueRawVersions Defect = "catalogue-raw-versions"
	// CatalogueFlagsPrereleases flags every version of the catalogue a pre-release, a rule of its own beside the one declaration of the
	// format's pre-release. Check 22 (architecture.md Q-ARCH-1507).
	CatalogueFlagsPrereleases Defect = "catalogue-flags-prereleases"
	// PlanFlagsPrereleases makes the remote mirror (Mirrors) and marks every item of its plan a pre-release, a rule of its own beside the
	// one declaration of the format's pre-release. Check 28 (architecture.md Q-ARCH-1509).
	PlanFlagsPrereleases Defect = "plan-flags-prereleases"
	// PlanFiltersByOwnRule makes the remote mirror (Mirrors) and its plan, which reads the engine's bounds, leave out a pre-release by a rule
	// of its own (a version with a hyphen) instead of by the bounds' answer. Check 28 (repositories-and-proxy.md Q-REPO-730).
	PlanFiltersByOwnRule Defect = "plan-filters-by-own-rule"
	// KeepsEmptiedVersions leaves a remote's version rows alone when its cache loses their files: the remote goes on listing a version it
	// holds no file of. Check 28 (api-and-ui.md R-API-081).
	KeepsEmptiedVersions Defect = "keeps-emptied-versions"
	// StoresDespiteRefusedClaim lets the tag route set the tag when PackageWriter.Claim refuses it: the write commits what the
	// ownership rule refused. Check 27 (authorization.md R-AUTHZ-018).
	StoresDespiteRefusedClaim Defect = "stores-despite-refused-claim"
	// AnswersRefusedClaimOK lets the tag route answer 200 when PackageWriter.Claim refuses it, and store nothing: the client is told
	// the tag was set. Check 27 (R-AUTHZ-018).
	AnswersRefusedClaimOK Defect = "answers-refused-claim-ok"
	// RendersClaimRefusalBare lets the tag route write a refused claim as bare text instead of the error shape the format declares:
	// the client cannot read why. Check 27 (R-AUTHZ-018, bastion.md R-BAS-095).
	RendersClaimRefusalBare Defect = "renders-claim-refusal-bare"
	// IgnoresShadowRefusal lets the tarball route store a first version the shadowing check refuses or cannot decide. Check 27
	// (repositories-and-proxy.md R-REPO-048). It implies ChecksShadowing.
	IgnoresShadowRefusal Defect = "ignores-shadow-refusal"
	// IgnoresShadowCheckError lets the tarball route store a first version when the shadowing check fails with an error: the check
	// fails open. Check 27 (R-REPO-048: a read of the state that fails fails the publish). It implies ChecksShadowing.
	IgnoresShadowCheckError Defect = "ignores-shadow-check-error"
	// ShadowWithoutRetryAfter lets the tarball route answer an undetermined shadowing check 503 without the wait: the client is not
	// told when to retry. Check 27 (R-REPO-048). It implies ChecksShadowing.
	ShadowWithoutRetryAfter Defect = "shadow-without-retry-after"
	// PlanNamesEveryVersion lets ProbeContent name the tarball of every version the upstream's document lists beside the probed one: a
	// download ahead of one version stores the others. Check 28 (remote-curation.md R-CUR-011).
	PlanNamesEveryVersion Defect = "plan-names-every-version"
	// PlanReadsAnotherVersion lets VersionProbe read the tarball of another version through the run's upstream, which stores what it
	// reads: the plan of one version stores another's file. Check 28 (R-CUR-011).
	PlanReadsAnotherVersion Defect = "plan-reads-another-version"
	// FillListsNoVersion lets the fill of a remote's tarball record no version: a version a download ahead stored is not listed. Check
	// 28 (repositories-and-proxy.md R-REPO-065, api-and-ui.md R-API-081).
	FillListsNoVersion Defect = "fill-lists-no-version"
	// GetIsAProbe lets a GET of a remote's tarball hand the host a probe: a client's fetch of a file starts a second download of it.
	// Check 28 (R-REPO-065).
	GetIsAProbe Defect = "get-is-a-probe"
	// GateAnnouncesOtherBytes lets BeforeArtifact announce for a remote's tarball the SHA-256 of other bytes than its upstream serves:
	// the engine holds every fill of it to that digest and stores nothing. Check 28 (repositories-and-proxy.md R-REPO-041).
	GateAnnouncesOtherBytes Defect = "gate-announces-other-bytes"
	// AdmitsRequireUnannounced drops ChecksumRequireUnsupported though the gate announces no digest: a remote with integrity.checksumPolicy
	// require refuses every tarball before a byte of it is fetched. Check 28 (R-REPO-041).
	AdmitsRequireUnannounced Defect = "admits-require-unannounced"
	// FillTakesOtherBytes drops the remote's fill check: a tarball or signature file the upstream changed under its name is stored.
	// Check 28 (R-REPO-041).
	FillTakesOtherBytes Defect = "fill-takes-other-bytes"
	// FillRefusesAsUpstream lets the remote's fill check refuse other bytes under a file's name with upstream_error, a code the download
	// queue reads as the upstream's failure, not as bytes that do not match: the tampered file is not integrity. Check 28
	// (remote-curation.md R-CUR-034).
	FillRefusesAsUpstream Defect = "fill-refuses-as-upstream"
	// BindsUnreadFill lets the remote say that its fill check holds a tarball to a digest announced for another file (formats.FillBinder),
	// and that the check runs only for a tarball no announced digest holds (formats.UnlistedFillInspector): a remote that passes through
	// calls no check. Check 28 (R-REPO-041).
	BindsUnreadFill Defect = "binds-unread-fill"
	// FileProbeTakesTheVersion lets the HEAD of a remote's tarball, declared a probe of one file (it implies ProbesAFile), hand the host
	// the version's signature file beside the tarball: a request of one file downloads the whole version. Check 28 (R-REPO-065, ADR-552).
	FileProbeTakesTheVersion Defect = "file-probe-takes-the-version"
	// VersionProbeTakesOneFile lets the HEAD of a remote's tarball, declared a probe of the version (it implies ProbesTheVersion), hand
	// the host the tarball alone: the download of the version leaves its signature file out. Check 28 (R-REPO-065, ADR-552).
	VersionProbeTakesOneFile Defect = "version-probe-takes-one-file"
	// MergeNeedsEveryMember lets Merge read a part's position as its index among the parts, as if every member brought one: a merge
	// whose remote member the core could not ask fails instead of serving the other members' versions. Check 5
	// (repositories-and-proxy.md R-REPO-020).
	MergeNeedsEveryMember Defect = "merge-needs-every-member"
	// DropsPartialMark answers a virtual repository's merged document without the Cache-Status the core's partial merge carries: a
	// client is not told that a member is missing. Check 5 (R-REPO-020).
	DropsPartialMark Defect = "drops-partial-mark"
	// AbandonsMerge lets a virtual repository's package document ask the core for the merge and then answer a failure of its own instead
	// of the merged document, as a handler that looks up the member a merged version comes from and finds none (a virtual repository
	// whose members the Host does not have): every merge case answers 500. Checks 5 and 21 fail it by the merge it asked for
	// (repositories-and-proxy.md R-REPO-020, bastion.md R-BAS-086); without that guard they compared nothing and passed.
	AbandonsMerge Defect = "abandons-merge"
	// HidesDeletedPackage answers a remote's package document 404 when the engine says the upstream deleted it (EntryState.GoneAt), as a
	// handler that takes the upstream's deletion for its own: a client loses what the cache keeps of a package its upstream removed.
	// Check 24 (repositories-and-proxy.md R-REPO-029, Q-REPO-494).
	HidesDeletedPackage Defect = "hides-deleted-package"
	// AsksUpstreamBeforeRules lets a GET of a remote's tarball ask the upstream about the file (a HEAD through Remote().Exchange)
	// before the delivery rules decide it: a file the rules refuse is still asked for. Check 23 (remote-curation.md R-CUR-003,
	// R-CUR-004).
	AsksUpstreamBeforeRules Defect = "asks-upstream-before-rules"
	// IgnoresOnlyAllowed lets the package document apply a remote's rules in mode allExceptBlocked alone, as a format that filters what
	// a rule blocks: in mode onlyAllowed it lists every version and answers a package no rule allows. Check 23 (remote-curation.md
	// R-CUR-001, R-CUR-003).
	IgnoresOnlyAllowed Defect = "ignores-only-allowed"
	// IgnoresExposure lets the package document filter by a remote's delivery rules and not by the endpoint's exposure view, and serves
	// a virtual repository's merged document as merged: on an endpoint whose rule hides a version it still lists it, on every class, as a
	// document handler that forgets the format's filter (H-295). Check 35 (endpoints.md R-EP-018).
	IgnoresExposure Defect = "ignores-exposure"
	// LostAsNotFound answers a tarball whose stored object Serve finds lost (content_unavailable) 404, as a file that does not exist: a
	// client stops asking for a file a restore or a fill brings back. Check 17 (storage.md R-STOR-012, repositories-and-proxy.md
	// R-REPO-025).
	LostAsNotFound Defect = "lost-as-not-found"
	// RewordsGateRefusals answers a tarball whose download Serve refuses with a sentence of its own, as a format that maps every refusal
	// of a download to one generic error: the client reads neither the gate's code nor why, for a blocked version neither the advisory
	// nor the link to the finding. Check 17 (vulnerability-scanning.md R-VULN-016).
	RewordsGateRefusals Defect = "rewords-gate-refusals"
	// HidesLostReason answers a tarball whose stored copies Serve cannot read with the status it was given and a sentence of its own,
	// as a format that renders every server error with one generic text: the client reads neither that Quader's storage holds no
	// readable copy nor the request ID to name. Check 17 (storage.md Q-STOR-847).
	HidesLostReason Defect = "hides-lost-reason"
	// ProceedsWithoutRefusal returns the shadowing check's Refusal as the publish's error, so an outcome that refuses without a refusal
	// of its own (Proceed false, Refusal nil) stores the first version. Check 27 (repositories-and-proxy.md R-REPO-048). It implies
	// ChecksShadowing.
	ProceedsWithoutRefusal Defect = "proceeds-without-refusal"
	// TellsEveryVersionFirst claims every published version with FirstVersion, also one of a package that holds versions: an unclaimed
	// name's later version passes any holder of the action. Check 27 (authorization.md R-AUTHZ-018 rules 1 and 3).
	TellsEveryVersionFirst Defect = "tells-every-version-first"
	// ClaimsWithoutAutoClaim claims a first version without the namespace auto claim. Check 27 (repositories-and-proxy.md R-REPO-023). It
	// implies ChecksShadowing, whose repositories take claims.
	ClaimsWithoutAutoClaim Defect = "claims-without-auto-claim"
	// IgnoresAutoClaimError stores a first version when the namespace auto claim fails. Check 27 (R-REPO-023). It implies
	// ChecksShadowing.
	IgnoresAutoClaimError Defect = "ignores-auto-claim-error"
	// CountsCopiesAsOwn counts an upstream's versions among the package's own: the first own version beside a copy is neither checked for
	// shadowing nor claimed. Check 27 (R-REPO-023, R-REPO-048). It implies ChecksShadowing.
	CountsCopiesAsOwn Defect = "counts-copies-as-own"
	// JoinsWithoutClaim publishes a further version of a package without asking PackageWriter.Claim: the owners of the name are asked for
	// its first version alone. Check 27 (authorization.md R-AUTHZ-018).
	JoinsWithoutClaim Defect = "joins-without-claim"
	// NamesEveryPathByDocument lets the remote adapter name every path an artifact named by its package's document, the package's
	// document included: the engine would fill a document to find the address of that same document, and answer it 404. Check 3
	// (repositories-and-proxy.md Q-REPO-552).
	NamesEveryPathByDocument Defect = "names-every-path-by-document"
	// SaysWhyMissing answers a tarball the repository does not hold with a sentence of its own, while a tarball the caller may not read
	// answers the one not found: the answer tells which names the rules hide. Check 30 (authorization.md R-AUTHZ-016).
	SaysWhyMissing Defect = "says-why-missing"
	// ReadsStoredCopy declares pass-through (catalog.Facts.PassThrough) and serves a remote's tarball only from what the repository
	// stores, as the test format's remote class does without PassesThrough: a file the engine passed through without storing it answers
	// 404. Check 32 (repositories-and-proxy.md R-REPO-044).
	ReadsStoredCopy Defect = "reads-stored-copy"
	// ChecksStoredCopy declares pass-through and answers a remote's tarball as PassesThrough does, while its fill check holds the tarball
	// to the signature file beside it, which its gate has the engine fetch and which the check reads from what the remote stores: a remote
	// that stores no artifact refuses every tarball. Check 32 (repositories-and-proxy.md R-REPO-044).
	ChecksStoredCopy Defect = "checks-stored-copy"
	// SilentAboutPassThrough neither declares pass-through nor says why its remote needs a stored copy (catalog.Facts.NoPassThrough).
	// Check 32 (repositories-and-proxy.md R-REPO-044).
	SilentAboutPassThrough Defect = "silent-about-pass-through"
	// FileKeyOutsideNamespace declares "os", a key outside the test format's property namespace "tf.", as a key that describes one file
	// of a version (Descriptor.FileProperties): the writer of package rows would refuse it. Check 33 (storage.md R-STOR-020); check 1 fails
	// with it, as Register refuses such a declaration.
	FileKeyOutsideNamespace Defect = "file-key-outside-namespace"
	// KeepsDocumentRows states that the remote fill writes rows of a document (Descriptor.DocumentRows) and has no hook that drops them
	// (formats.DocumentRowsDropper): the cache cleanup would remove a document and leave its rows. Check 34 (storage.md R-STOR-045).
	KeepsDocumentRows Defect = "keeps-document-rows"
	// DropsUndeclaredRows has the hook that drops the rows of removed documents without stating Descriptor.DocumentRows: the statement the
	// kit holds a format's hook to says nothing. Check 34 (R-STOR-045).
	DropsUndeclaredRows Defect = "drops-undeclared-rows"
)

// UndeclaredHeader is the protocol header the defect UndeclaredReplayHeader puts on the package document.
const UndeclaredHeader = "Tf-Origin"

// Option adjusts the format; it is not a defect.
type Option string

// StripHeaders makes every content handler delete the content headers before and
// after it writes, as a careless handler would. The core puts them back
// (R-ARCH-007), so the variant passes check 7.
const StripHeaders Option = "strip-headers"

// SearchReadsPackages makes the search route, a Volatile route, answer with the bytes
// of a stored package, as a search that returns titles and descriptions does. The core
// puts the headers of Metadata on it (Q-ARCH-258), so the variant passes check 7.
const SearchReadsPackages Option = "search-reads-packages"

// VaryNpmSession names Npm-Session in the Vary of the package document. With VariesByHeader the variant passes
// check 12: a document may vary by a request header it names in Vary and a Bastion forwards.
const VaryNpmSession Option = "vary-npm-session"

// WithWiki gives the test format wiki content (R-AUTHZ-034): its facts say so and its package document holds the member "readme",
// which it puts in only for a caller whose Host.WikiReadable says it may read the wiki.
const WithWiki Option = "with-wiki"

// DeclaresWikiRoute declares the package document's route Wiki (formats.Route.Wiki), as a route that serves only wiki content is, beside
// WithWiki. Its handler asks Host.WikiReadable, so the variant passes check 15; with LeaksWiki it is a Wiki route that does not ask and
// relies on the dispatcher's coarse check, which names no package (authorization.md Q-AUTHZ-473), and check 15 fails it.
const DeclaresWikiRoute Option = "declares-wiki-route"

// DeclaresClientDigest declares on the tarball route that the format's client checks a digest (Route.ClientDigest, storage.md
// R-STOR-071). The tarball is served through Host.Items().Serve under its content address, so the variant passes check 20.
const DeclaresClientDigest Option = "declares-client-digest"

// ClientDigest is the declaration the tarball route carries with DeclaresClientDigest, DeclaresUnservedBody or DeclaresUnaddressedBody.
var ClientDigest = formats.ClientDigest{
	Checks: true, Against: "the integrity of the version in the package document",
	Evidence: "the kit's test format: its client tf is a model, and the kit's own tests are its evidence",
}

// TagReadsToo makes the tag route ask Authorize for read of the package document before it asks deploy, as a handler that reads
// what it changes does. Check 13 fails it unless the fixture states read as an extra action of the route (Fixture.Actions).
const TagReadsToo Option = "tag-reads-too"

// ChecksShadowing makes the local repositories of the test format take claims (catalog.Facts.PinsAndClaims) and its tarball route
// ask Resolver.ShadowCheck before it stores the first version of a name, returning a refusal as it is (repositories-and-proxy.md
// R-REPO-048), so the variant passes check 27. Its fixture's resolver lets every write proceed.
const ChecksShadowing Option = "checks-shadowing"

// NamesFilesByDocument lets the remote adapter name a tarball as an artifact whose upstream address only its package's document gives
// (formats.DocumentNamedArtifacts, repositories-and-proxy.md Q-REPO-552), as PyPI's are. A tarball is content of a package with a
// document, so the variant passes check 3.
const NamesFilesByDocument Option = "names-files-by-document"

// NamesFilesByIndex lets the remote adapter name a tarball as an artifact whose upstream address only the repository's one document `-/all`
// gives (formats.DocumentNamedArtifacts, repositories-and-proxy.md Q-REPO-570), as a Helm chart repository's index.yaml gives its
// archives'. `-/all` belongs to no package and is no content, so the variant passes check 3.
const NamesFilesByIndex Option = "names-files-by-index"

// PassesThrough declares pass-through (catalog.Facts.PassThrough, repositories-and-proxy.md R-REPO-044) and serves a remote's tarball
// that the repository does not store from the remote engine's answer, which a remote with cache.storeArtifacts false never stores, so the
// variant passes check 32. The test format's remote class otherwise serves its files from the rows its seed stored.
const PassesThrough Option = "passes-through"

// DeclaresFileKey declares "tf.os", a key below the test format's property namespace, as a key that describes one file of a version
// (Descriptor.FileProperties, storage.md R-STOR-020), so the variant passes check 33 instead of skipping it.
const DeclaresFileKey Option = "declares-file-key"

// DropsDocumentRows states Descriptor.DocumentRows and gives the remote adapter the hook that drops the rows of removed documents
// (formats.DocumentRowsDropper, storage.md R-STOR-045), so the variant passes check 34 instead of skipping it. The test format's fill
// writes no row, so its hook drops none.
const DropsDocumentRows Option = "drops-document-rows"

// ProbesAFile declares a HEAD of a remote's tarball a probe of one file (formats.ProbeRoute.File, repositories-and-proxy.md R-REPO-065,
// ADR-552): the handler hands the host the tarball alone, while the plan of a version names its tarball and its signature file (SigPath),
// so the variant passes check 28 over a fixture whose upstream holds both.
const ProbesAFile Option = "probes-a-file"

// ProbesTheVersion declares a HEAD of a remote's tarball a probe of the version (R-REPO-065, ADR-552): the handler hands the host the
// version's tarball and its signature file, the version's plan, so the variant passes check 28 over a fixture whose upstream holds both.
const ProbesTheVersion Option = "probes-the-version"

// Mirrors gives the remote adapter a mirror's discovery (formats.MirrorLister, mirror.go): its plan names each version's tarball, newest
// first, and leaves out what the engine's bounds drop (discover.Bounds.LeavesOut). The variant passes check 28.
const Mirrors Option = "mirrors"

// NamesRequestedPath names the requested path in the header RequestedHeader of a 404: the package document's own 404 from the escaped
// path the dispatcher holds (formats.Request.Escaped), WriteError's for a 404 that names none (a hidden name) from the request's URL, as
// Hugging Face's error writer types such a 404 by matching the URL again. On a scoped name whose "/" the client encoded (@scope%2Fname)
// the two agree only while the request's URL keeps the path as sent, so the variant passes check 30 (authorization.md R-AUTHZ-016).
const NamesRequestedPath Option = "names-requested-path"

// RequestedHeader is the header of a 404 that names the requested path under NamesRequestedPath.
const RequestedHeader = "Tf-Requested"

// SigPath is the signature file of a version's tarball, which a version's plan names beside the tarball under ProbesAFile and
// ProbesTheVersion.
func SigPath(tarball string) string { return tarball + ".sig" }

// ReadmeSample is the README text the format of WithWiki puts into the package document; its fixture lists it as a wiki sample.
const ReadmeSample = "tf wiki sample: the README of this package"

// Format is the test format.
type Format struct {
	formats.Base
	flags map[string]bool
}

var (
	_ formats.Format      = Format{}
	_ formats.ItemsCopier = Format{}
)

// WriteError implements [formats.Format]: the core's problem+json, or with RendersBareErrors the status and the text alone.
func (f Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	if f.has(string(HidesPlaceholder)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			err = errs.E(e.Kind, e.Code, "Not found.")
		}
	}
	if f.has(string(DropsChallenge)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.Unauthenticated {
			c := *e
			c.Challenge = ""
			f.Base.WriteError(w, r, &c)
			return
		}
	}
	if f.has(string(CapsRetryAfterUndeclared)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.RateLimited {
			err = errs.E(e.Kind, e.Code, e.Detail, errs.WithRetryAfter(min(e.RetryAfter, 30*time.Second)))
		}
	}
	if f.has(string(UndeclaredRefusalHeader)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden {
			w.Header().Set(UndeclaredHeader, "refused")
		}
	}
	if f.has(string(HidesTheRefusal)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden {
			r = r.WithContext(errs.WithRefusalObserver(r.Context(), nil))
		}
	}
	if f.has(string(IgnoresTheForward)) {
		// The request's context, which names the forward, is not the one the problem is rendered for.
		f.Base.WriteError(w, r.WithContext(context.Background()), err)
		return
	}
	if f.has(string(NamesRequestedPath)) {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound && e.Headers[RequestedHeader] == "" {
			w.Header().Set(RequestedHeader, requestedPath(r.URL.EscapedPath()))
		}
	}
	if f.has(string(LogsEveryFailure)) {
		p, e := errs.PrepareAnswer(w, r, err, "")
		w.WriteHeader(p.Status)
		observability.LoggerFrom(r.Context()).Error("testfmt request failed", "cause", e.Err)
		return
	}
	if !f.has(string(RendersBareErrors)) {
		f.Base.WriteError(w, r, err)
		return
	}
	e, ok := errs.As(err)
	if !ok {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.Error(w, e.Detail, e.Status())
	errs.LogAnswer(observability.LoggerFrom(r.Context()), r, "", errs.Problem{Status: e.Status(), Code: e.Code}, e)
}

// requestedPath is an escaped request path below /api/testfmt/<project>/<key>/; a path of another shape is returned as it is.
func requestedPath(escaped string) string {
	seg := strings.SplitN(strings.TrimPrefix(escaped, "/"), "/", 5)
	if len(seg) == 5 && seg[0] == "api" && seg[1] == "testfmt" {
		return seg[4]
	}
	return escaped
}

// New returns the test format with the given defects and options.
func New(flags ...string) Format {
	f := Format{flags: map[string]bool{}}
	for _, x := range flags {
		f.flags[x] = true
	}
	return f
}

// With returns New with Defect or Option values.
func With[T ~string](flags ...T) Format {
	s := make([]string, len(flags))
	for i, x := range flags {
		s[i] = string(x)
	}
	return New(s...)
}

func (f Format) has(x string) bool { return f.flags[x] }

// passesThrough reports whether a remote's tarball is answered from the engine's answer (PassesThrough, or the defect that implies it).
func (f Format) passesThrough() bool {
	return f.has(string(PassesThrough)) || f.has(string(ChecksStoredCopy))
}

// declaresPassThrough reports whether the format declares catalog.Facts.PassThrough: what passes a tarball through, and the defect that
// says so and does not.
func (f *Format) declaresPassThrough() bool {
	return f.passesThrough() || f.has(string(ReadsStoredCopy))
}

// Store is the data port of the format: the tags it keeps beside the generic rows.
type Store interface {
	SetTag(pkg, tag, version string)
	Tags(pkg string) map[string]string
	// Names are the packages that hold a tag, sorted; only the defect ListsAnotherPackage reads them.
	Names() []string
	// Hold records that the remote repository member holds a version of pkg (repositories-and-proxy.md Q-REPO-494); Held reads
	// them back, sorted.
	Hold(member int64, pkg, version string)
	Held(member int64, pkg string) []string
	// SetYank yanks a version with y's reason, or unyanks it when y is nil (formats.Yanker); it returns the yank the version holds
	// afterwards and whether that changed. Yanked reads it.
	SetYank(pkg, version string, y *formats.Yank) (held *formats.Yank, changed bool)
	Yanked(pkg, version string) *formats.Yank
	// KeepFile records that the remote stores the file at path; KeepsFile reads it (ChecksStoredCopy).
	KeepFile(path string)
	KeepsFile(path string) bool
	// NoteWiki records the wiki text of a stored version of the repository repo (a qualified name), which the publish of a format with
	// wiki content writes; FindWiki reads back at most limit ids of the versions of repos (of every repository with everyRepo) whose wiki text
	// holds text.
	NoteWiki(repo string, id formats.VersionID, text string)
	FindWiki(repos []string, everyRepo bool, text string, limit int) []formats.VersionID
}

// MemStore is the in-memory twin of the port.
type MemStore struct {
	mu     sync.Mutex
	tags   map[string]map[string]string
	held   map[int64]map[string][]string
	yanked map[[2]string]string
	files  map[string]bool
	wiki   []wikiNote
}

// KeepFile implements Store.
func (m *MemStore) KeepFile(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files == nil {
		m.files = map[string]bool{}
	}
	m.files[path] = true
}

// KeepsFile implements Store.
func (m *MemStore) KeepsFile(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files[path]
}

// SetYank implements Store.
func (m *MemStore) SetYank(pkg, version string, y *formats.Yank) (*formats.Yank, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := [2]string{pkg, version}
	was, had := m.yanked[k]
	if y == nil {
		delete(m.yanked, k)
		return nil, had
	}
	if m.yanked == nil {
		m.yanked = map[[2]string]string{}
	}
	m.yanked[k] = y.Reason
	return &formats.Yank{Reason: y.Reason}, !had || was != y.Reason
}

// Yanked implements Store.
func (m *MemStore) Yanked(pkg, version string) *formats.Yank {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.yanked[[2]string{pkg, version}]; ok {
		return &formats.Yank{Reason: r}
	}
	return nil
}

// Hold implements Store.
func (m *MemStore) Hold(member int64, pkg, version string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.held == nil {
		m.held = map[int64]map[string][]string{}
	}
	if m.held[member] == nil {
		m.held[member] = map[string][]string{}
	}
	m.held[member][pkg] = append(m.held[member][pkg], version)
}

// Held implements Store.
func (m *MemStore) Held(member int64, pkg string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.Clone(m.held[member][pkg])
	slices.Sort(out)
	return out
}

var _ Store = (*MemStore)(nil)

// SetTag implements Store.
func (m *MemStore) SetTag(pkg, tag, version string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tags == nil {
		m.tags = map[string]map[string]string{}
	}
	if m.tags[pkg] == nil {
		m.tags[pkg] = map[string]string{}
	}
	m.tags[pkg][tag] = version
}

// Names implements Store.
func (m *MemStore) Names() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.tags))
	for k := range m.tags {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Tags implements Store.
func (m *MemStore) Tags(pkg string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for k, v := range m.tags[pkg] {
		out[k] = v
	}
	return out
}

var nameRule = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)

type names struct{ caseSensitive bool }

func (n names) Normalize(name string) (string, bool) {
	if !n.caseSensitive {
		name = strings.ToLower(name)
	}
	return name, strings.ContainsAny(name, `*?[]{},!\`) || nameRule.MatchString(strings.ToLower(name))
}

// versionCanon takes a version of the test format as given: one to 64 characters of the name rule's alphabet.
type versionCanon struct{}

var versionRule = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$`)

func (versionCanon) Canonical(v string) (string, bool) { return v, versionRule.MatchString(v) }

// Descriptor implements formats.Format.
func (f Format) Descriptor() formats.Descriptor {
	ttl := 300
	bastion := catalog.BastionFacts{ErrorShape: catalog.ShapeProblem}
	if f.has(string(StaleReadWithBody)) {
		bastion.ReadWithBody = []catalog.BodyRoute{{Method: http.MethodPost, Template: "/-/search"}}
	}
	if f.has(string(PutReadsWithBody)) {
		bastion.ReadWithBody = []catalog.BodyRoute{{Method: http.MethodPut, Template: "/-/search"}}
	}
	if f.has(string(StalePairedDocuments)) {
		bastion.PairedDocuments = []catalog.DocumentPair{{Document: "index.json", Signature: "index.json.asc"}}
	}
	if f.has(string(RateLimitedStatusDiffers)) {
		bastion.RateLimitedStatus = http.StatusServiceUnavailable
	}
	if f.has(string(DeclaresRetryAfterCap)) {
		bastion.RetryAfterMax = 30 * time.Second
	}
	if f.has(string(DeclaresAnotherErrorShape)) {
		bastion.ErrorShape = catalog.ShapeNPM
	}
	var fileKeys []string
	switch {
	case f.has(string(FileKeyOutsideNamespace)):
		fileKeys = []string{"os"}
	case f.has(string(DeclaresFileKey)):
		fileKeys = []string{"tf.os"}
	}
	noDocument := ""
	if f.has(string(ClaimsNoDocument)) {
		noDocument = "the test format claims its packages have no document"
	}
	storedOnly := "its tarballs are served from the rows of its store"
	if f.declaresPassThrough() || f.has(string(SilentAboutPassThrough)) {
		storedOnly = ""
	}
	noProbe := "the kit's test format answers no request of its remote class without fetching it; check 28 holds the probes of the formats that declare them"
	var probes []formats.ProbeRoute
	if f.probesAFile() || f.probesTheVersion() {
		noProbe = ""
		probes = []formats.ProbeRoute{{Route: "tf.tarball.get", Method: http.MethodHead, What: "a HEAD of a tarball", File: f.probesAFile()}}
	}
	var fold *catalog.NameFold
	if f.has(string(FoldDropsSeparators)) {
		fold = &catalog.NameFold{Key: func(n string) string { return strings.ReplaceAll(n, "-", "") }}
	}
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: ID, DisplayName: "Test format", Classes: []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout: "testfmt", ProtocolBasePath: "/api/testfmt/{project}/{key}/", PatternSubject: formats.SubjectName, PackageNames: true,
			DefaultMetadataTTLSeconds: &ttl, OwnershipDefault: catalog.OwnershipEnforce, Wiki: f.has(string(WithWiki)),
			Bastion: bastion, NoPackageDocument: noDocument, PinsAndClaims: f.checksShadowing(), VersionsFixed: f.fixesVersions(),
			PassThrough: f.declaresPassThrough(), NoPassThrough: storedOnly,
			// The test format's documents announce no digest of a tarball, so require would refuse every one.
			ChecksumRequireUnsupported: !f.has(string(AdmitsRequireUnannounced)),
		},
		ContractVersion: formats.ContractVersion,
		NoProbe:         noProbe,
		Probes:          probes,
		// The kit's test format declares the floor of the upstream catalogue (R-CUR-007); its remote adapter browses nothing.
		Catalogue: formats.CatalogueDeclaration{
			Lookup:   true,
			NoSearch: "the kit's test format has no upstream to search",
			NoLevels: "the kit's test format has no levels",
		},
		VersionCanon:     versionCanon{},
		VersionFetch:     formats.FetchLeadFile,
		DownloadUnit:     formats.DownloadUnitVersion,
		Names:            names{caseSensitive: f.has(string(NamesCaseSensitive))},
		Fold:             fold,
		Clients:          []formats.Client{{ID: "tf", DisplayName: "tf", Versions: []string{"1"}}},
		PropertyPrefix:   "tf.",
		FileProperties:   fileKeys,
		MaxDocumentBytes: 4 << 20,
		DataPort:         reflect.TypeFor[Store](),
		NotifyAreas:      []string{catalog.MetadataChangedArea},
		DocumentRows:     f.has(string(DropsDocumentRows)) || f.has(string(KeepsDocumentRows)),
		MarksUnread:      f.marksUnread() && !f.has(string(MarkUndeclared)),
	}
}

// splitName splits an escaped path into the package name and the rest. A scoped
// name is "@scope/name" in two segments or in one with an encoded slash.
func splitName(escaped string) (pkg string, rest []string, ok bool) {
	var segs []string
	for s := range strings.SplitSeq(strings.Trim(escaped, "/"), "/") {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" {
			return "", nil, false
		}
		segs = append(segs, d)
	}
	if len(segs) == 0 || segs[0] == "-" {
		return "", nil, false
	}
	if strings.HasPrefix(segs[0], "@") {
		if strings.Contains(segs[0], "/") {
			pkg, rest = segs[0], segs[1:]
		} else if len(segs) >= 2 {
			pkg, rest = segs[0]+"/"+segs[1], segs[2:]
		} else {
			return "", nil, false
		}
	} else {
		pkg, rest = segs[0], segs[1:]
	}
	if !nameRule.MatchString(strings.ToLower(pkg)) {
		return "", nil, false
	}
	return pkg, rest, true
}

// matcher builds a route matcher over splitName: the rest of the path must be the
// given literal segments, then (when param is not empty) one more segment.
func matcher(lit []string, param string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		pkg, rest, ok := splitName(escaped)
		if !ok || len(rest) != len(lit)+btoi(param != "") {
			return nil, false
		}
		for i, l := range lit {
			if rest[i] != l {
				return nil, false
			}
		}
		p := formats.Params{"package": pkg}
		if param != "" {
			p[param] = rest[len(lit)]
		}
		return p, true
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func exact(want ...string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		segs := strings.Split(strings.Trim(escaped, "/"), "/")
		if len(segs) != len(want) {
			return nil, false
		}
		for i := range want {
			if d, err := url.PathUnescape(segs[i]); err != nil || d != want[i] {
				return nil, false
			}
		}
		return formats.Params{}, true
	}
}

// Routes implements formats.Format.
func (f Format) Routes() []formats.Route {
	tarballKind := formats.Download
	if f.has(string(TarballVolatile)) {
		tarballKind = formats.Volatile
	}
	rs := []formats.Route{
		{
			Name: "tf.doc.get", Method: http.MethodGet, Template: "/{package}", Examples: []string{"left-pad", "@scope/name", "@scope%2Fname"},
			Action: formats.ActionRead, Kind: formats.Metadata, Match: matcher(nil, ""), Handler: f.docGet,
			Wiki: f.has(string(DeclaresWikiRoute)),
		},
		{
			Name: "tf.tarball.get", Method: http.MethodGet, Template: "/{package}/-/{file}",
			Examples: []string{"left-pad/-/left-pad-1.0.0.tgz", "@scope/name/-/name-1.0.0.tgz"},
			Action:   formats.ActionRead, Kind: tarballKind, Match: matcher([]string{"-"}, "file"), Handler: f.tarballGet,
			ClientDigest: f.tarballDigest(),
		},
		{
			Name: "tf.tarball.put", Method: http.MethodPut, Template: "/{package}/-/{file}",
			Examples: []string{"left-pad/-/left-pad-1.0.0.tgz", "@scope/name/-/name-1.0.0.tgz"},
			Action:   formats.ActionDeploy, Kind: formats.Upload, Match: matcher([]string{"-"}, "file"), Handler: f.tarballPut,
		},
		{
			Name: "tf.tarball.delete", Method: http.MethodDelete, Template: "/{package}/-/{file}",
			Examples: []string{"left-pad/-/left-pad-1.0.0.tgz"},
			Action:   formats.ActionDelete, Kind: formats.Delete, Match: matcher([]string{"-"}, "file"), Handler: f.tarballDelete,
		},
		{
			Name: "tf.tag.put", Method: http.MethodPut, Template: "/{package}/tags/{tag}", Examples: []string{"left-pad/tags/latest"},
			Action: f.tagAction(), Kind: formats.Admin, Match: matcher([]string{"tags"}, "tag"), Handler: f.tagPut,
		},
		{
			Name: "tf.search.get", Method: http.MethodGet, Template: "/-/search", Examples: []string{"-/search"},
			Action: formats.ActionRead, Kind: formats.Volatile, Match: exact("-", "search"), Handler: f.search,
		},
		{
			Name: "tf.all.get", Method: http.MethodGet, Template: "/-/all", Examples: []string{"-/all"},
			Action: formats.ActionRead, Kind: formats.Computed, Match: exact("-", "all"), Handler: f.all,
		},
	}
	if f.has(string(LogsIn)) {
		rs = append(rs, f.loginRoute())
	}
	if f.has(string(NamesCaller)) {
		rs = append(rs, f.whoamiRoute())
	}
	if f.has(string(UndeclaredReadWithBody)) || f.has(string(PutReadsWithBody)) {
		method := http.MethodPost
		if f.has(string(PutReadsWithBody)) {
			method = http.MethodPut
		}
		rs = append(rs, formats.Route{
			Name: "tf.search.post", Method: method, Template: "/-/search", Examples: []string{"-/search"},
			Action: formats.ActionRead, Kind: formats.Volatile, Match: exact("-", "search"), Handler: f.search,
		})
	}
	if f.has(string(AmbiguousRoutes)) {
		rs = append(rs, formats.Route{
			Name: "tf.scoped.get", Method: http.MethodGet, Template: "/{scope}/{name}", Examples: []string{"@scope/name"},
			Action: formats.ActionRead, Kind: formats.Metadata, Handler: f.docGet,
		})
	}
	return rs
}

// tagAction is the action of the tag route: deploy, or read with DecidesTagWithRead.
func (f Format) tagAction() formats.Action {
	if f.has(string(DecidesTagWithRead)) {
		return formats.ActionRead
	}
	return formats.ActionDeploy
}

// tarballDigest is the tarball route's declaration that the client checks a digest: ClientDigest with DeclaresClientDigest or one of
// the two defects of check 20, else none.
func (f Format) tarballDigest() formats.ClientDigest {
	if f.has(string(DeclaresClientDigest)) || f.has(string(DeclaresUnservedBody)) || f.has(string(DeclaresUnaddressedBody)) {
		return ClientDigest
	}
	return formats.ClientDigest{}
}

// Match implements formats.Format.
func (f Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	if f.has(string(CleaningMatch)) {
		escapedPath = path.Clean("/" + escapedPath)
	}
	return formats.MatchRoutes(f.Routes(), method, escapedPath)
}

// Classify implements formats.Format.
func (f Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder || p.Path == "" {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	switch p.Path {
	case "-/search":
		return formats.PathInfo{Kind: formats.PathVolatile}
	case "-/all":
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	pkg, rest, ok := splitName(p.Path)
	if !ok {
		return formats.PathInfo{Kind: formats.Content}
	}
	norm, _ := f.Descriptor().Names.Normalize(pkg)
	switch {
	case len(rest) == 0 && f.has(string(ContentMetadata)):
		return formats.PathInfo{Kind: formats.Content, Package: norm}
	case len(rest) == 0:
		return formats.PathInfo{Kind: formats.PathMetadata, Package: norm}
	case len(rest) == 2 && rest[0] == "-":
		return formats.PathInfo{Kind: formats.Content, Package: norm, Version: versionOf(norm, rest[1])}
	}
	return formats.PathInfo{Kind: formats.PathComputed, Package: norm}
}

// versionOf reads the version out of "<base>-<version>.tgz".
func versionOf(pkg, file string) string {
	base := pkg[strings.LastIndex(pkg, "/")+1:]
	v, ok := strings.CutPrefix(strings.TrimSuffix(file, ".tgz"), base+"-")
	if !ok || !strings.HasSuffix(file, ".tgz") {
		return ""
	}
	return v
}

// PackageDocumentPath implements formats.Format.
func (f Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if f.has(string(WrongDocumentPath)) {
		return formats.Path{Path: name + "/index.json"}, true
	}
	return formats.Path{Path: name}, true
}

// SetupTemplates implements formats.Format.
func (f Format) SetupTemplates() []formats.SetupTemplate {
	configure := "registry={{.RegistryURL}}\n"
	if f.has(string(TemplateCredential)) {
		configure += "//{{.Repository}}/:_authToken=changeme\n"
	}
	ts := []formats.SetupTemplate{
		{ID: "tf.rc.configure", Client: "tf", Section: "configure", Lang: "ini", File: ".tfrc", FileIs: formats.FileWhole, Template: configure},
		{ID: "tf.publish", Client: "tf", Section: "publish", Lang: "shell", Template: "tf publish --registry {{.RegistryURL}}\n"},
	}
	if !f.has(string(NoInstallTemplate)) {
		ts = append(ts, formats.SetupTemplate{ID: "tf.install", Client: "tf", Section: "install", Lang: "shell", Template: "tf install {{.Variant}}/name\n"})
	}
	return ts
}

// Guide implements formats.Format: one section per required topic for every class,
// a publish section for the classes that take one, and the endpoint note.
func (f Format) Guide() []formats.GuideSection {
	configure := "Point tf at {{if .Repository}}`{{.Repository}}`{{else}}the repository{{end}}:\n"
	if f.has(string(GuideCredential)) {
		configure += "\n```ini\n//{{.Repository}}/:_authToken=changeme\n```\n"
	}
	all := []formats.Class{formats.Local, formats.Remote, formats.Virtual}
	if f.has(string(NoGuide)) {
		all = []formats.Class{formats.Local, formats.Virtual}
	}
	return []formats.GuideSection{
		{ID: "tf.what", Topic: formats.GuideWhat, Title: "What it is", Classes: all, Markdown: "A {{.Class}} repository of the test format.\n"},
		{ID: "tf.configure", Topic: formats.GuideConfigure, Title: "Configure", Classes: all, Markdown: configure},
		{ID: "tf.authenticate", Topic: formats.GuideAuthenticate, Title: "Authenticate", Classes: all, Markdown: "{{if .Anonymous}}No credential is needed.{{else}}Keep the token in `{{.TokenEnvVar}}`.{{end}}\n"},
		{ID: "tf.install", Topic: formats.GuideInstall, Title: "Install", Classes: all, Markdown: "Install a package:\n"},
		{ID: "tf.publish", Topic: formats.GuidePublish, Title: "Publish", Classes: []formats.Class{formats.Local, formats.Virtual}, Markdown: "{{if not .Anonymous}}Publish with tf.{{end}}\n"},
		{ID: "tf.endpoint", Topic: formats.GuideEndpoint, Title: "Endpoint", Markdown: "{{if .ExposureRules}}Hidden versions answer 404.{{end}}\n"},
		{ID: "tf.troubleshooting", Topic: formats.GuideTroubleshooting, Title: "Troubleshooting", Classes: all, Markdown: "| Status | Code |\n|---|---|\n| 404 | `not_found` |\n"},
	}
}

// manifest is package/package.json of an upload.
type manifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Inspect implements formats.Format: the defects of the Inspect check, then the
// inspection of the PUT route.
func (f Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	switch {
	case f.has(string(InspectAccepts)):
		return &formats.Inspection{Package: "x", Version: "1"}, nil
	case f.has(string(InspectWrongKind)):
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The upload is refused.")
	case f.has(string(InspectHeap)) && path.Ext(in.Path.Path) == ".json":
		// Allocated and not written: the check counts the heap's objects, and a written page would only cost the machine memory.
		hold := make([]byte, 640<<20)
		time.Sleep(100 * time.Millisecond)
		runtime.KeepAlive(hold)
		return nil, untrusted.TooLarge("The upload is too large.")
	}
	return f.inspect(ctx, in)
}

// inspect reads the manifest of the upload with the readers of
// internal/formats/untrusted, by the extension of the path: .tgz is a tar.gz
// archive, .zip a zip archive, .json and .xml a document.
func (f Format) inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	ctx, cancel := in.Limits.Context(ctx)
	defer cancel()
	var m manifest
	switch path.Ext(in.Path.Path) {
	case ".tgz":
		body, err := in.Body.Open()
		if err != nil {
			return nil, err
		}
		defer body.Close()
		tr := untrusted.NewTarGz(ctx, body, in.Limits)
		defer tr.Close()
		found := false
		for {
			e, err := tr.Next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, err
			}
			if e.Name == "package/package.json" {
				data, err := tr.ReadEntry(0)
				if err != nil {
					return nil, err
				}
				if err := untrusted.UnmarshalJSON(data, in.Limits, &m); err != nil {
					return nil, err
				}
				found = true
			}
		}
		if !found {
			return nil, untrusted.Refused("The archive has no package/package.json.")
		}
	case ".zip":
		ra, err := in.Body.ReaderAt()
		if err != nil {
			return nil, err
		}
		z, err := untrusted.NewZip(ctx, ra, in.Body.Size(), in.Limits)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		for _, e := range z.Entries() {
			if e.Name != "package.json" {
				continue
			}
			data, err := z.ReadEntry(e, 0)
			if err != nil {
				return nil, err
			}
			if err := untrusted.UnmarshalJSON(data, in.Limits, &m); err != nil {
				return nil, err
			}
		}
	case ".json":
		body, err := in.Body.Open()
		if err != nil {
			return nil, err
		}
		defer body.Close()
		if err := untrusted.DecodeJSON(body, in.Limits, &m); err != nil {
			return nil, err
		}
	case ".xml":
		body, err := in.Body.Open()
		if err != nil {
			return nil, err
		}
		defer body.Close()
		var x struct {
			Name    string `xml:"metadata>id"`
			Version string `xml:"metadata>version"`
		}
		if err := untrusted.DecodeXML(body, in.Limits, &x); err != nil {
			return nil, err
		}
		m = manifest{Name: x.Name, Version: x.Version}
	default:
		return nil, untrusted.Refused("The file is not a package of this format.")
	}
	norm, ok := f.Descriptor().Names.Normalize(m.Name)
	if !ok || m.Version == "" {
		return nil, untrusted.Refused("The manifest names no package and version.")
	}
	return &formats.Inspection{Package: norm, Version: m.Version, Properties: map[string]string{"tf.name": m.Name}, Payload: m}, nil
}

// OnCommit implements formats.Format: the rows of a published version.
func (f Format) OnCommit(ctx context.Context, _ formats.Tx, c formats.CommitEvent) error {
	if strings.HasSuffix(c.Path.Path, SignatureSuffix) && f.has(string(SignatureVersion)) {
		name, _, _ := splitName(c.Path.Path)
		pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, name, name)
		if err != nil {
			return err
		}
		_, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: "signature", LeadItem: &c.Item})
		return err
	}
	if c.Inspection == nil {
		return f.fillCommitted(ctx, c)
	}
	if c.Origin == formats.OriginFill && f.marksUnread() {
		return f.commitMarked(ctx, c)
	}
	pkg, created, err := c.Packages.EnsureLocked(ctx, c.Repo, c.Inspection.Package, c.Inspection.Package)
	if err != nil {
		return err
	}
	if err := f.claimPublish(ctx, c, pkg); err != nil {
		return err
	}
	vid, err := c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: c.Inspection.Version, LeadItem: &c.Item})
	if err != nil {
		return err
	}
	if f.has(string(WithWiki)) {
		c.Data.(Store).NoteWiki(c.Repo.Name.String(), vid, ReadmeSample)
	}
	if err := c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties); err != nil {
		return err
	}
	if err := f.setScripts(ctx, c); err != nil {
		return err
	}
	if created {
		c.Data.(Store).SetTag(pkg.Name, "latest", c.Inspection.Version)
	}
	return nil
}

// claimPublish decides the ownership of a published version in the commit (authorization.md R-AUTHZ-018): a publish, the first
// version when the package held no live version; a repository that takes claims claims the first own version's namespace as well
// (repositories-and-proxy.md R-REPO-023).
func (f Format) claimPublish(ctx context.Context, c formats.CommitEvent, pkg formats.PackageRef) error {
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	first := len(live) == 0
	if !first && f.has(string(JoinsWithoutClaim)) {
		return nil
	}
	target := formats.Target{Package: pkg.Name, Version: c.Inspection.Version, Path: c.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := c.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first || f.has(string(TellsEveryVersionFirst))}); err != nil {
		return err
	}
	if f.own(live) > 0 || !f.checksShadowing() || f.has(string(ClaimsWithoutAutoClaim)) {
		return nil
	}
	if _, err := c.Packages.AutoClaim(ctx, pkg.Name); err != nil && !f.has(string(IgnoresAutoClaimError)) {
		return err
	}
	return nil
}

// fillCommitted records the version of a tarball a remote repository fetched, which carries no inspection: the file is the version
// (api-and-ui.md R-API-081), as a client's fetch lists it.
func (f Format) fillCommitted(ctx context.Context, c formats.CommitEvent) error {
	info := f.Classify(c.Path)
	if c.Origin != formats.OriginFill || info.Package == "" || info.Version == "" || f.has(string(FillListsNoVersion)) {
		return nil
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, info.Package, info.Package)
	if err != nil {
		return err
	}
	_, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: info.Version, LeadItem: &c.Item})
	return err
}

// OnItemsCopied implements formats.ItemsCopier (storage.md R-STOR-019, Q-STOR-741): the target's rows of a copied version, written from
// the source's as its publish writes them: the package under the source's display name, the version with its display version and
// attributes, led by the copy of the source's lead, every other copied item of the version linked to it, the package claimed for the
// copy's caller. A version the target holds
// already is the same copy again when every item was unchanged, and a refusal (409 already_exists) otherwise, as a publish of other
// bytes under that version is.
func (f Format) OnItemsCopied(ctx context.Context, _ formats.Tx, e formats.CopyEvent) error {
	if e.Version == "" {
		return nil
	}
	pkg, _, err := e.Packages.EnsureLocked(ctx, e.Target, e.TargetPackage, e.SourcePackage.DisplayName)
	if err != nil {
		return err
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.Version != e.TargetVersion {
			continue
		}
		for _, it := range e.Items {
			if !it.Unchanged {
				return errs.E(errs.Conflict, errs.CodeAlreadyExists, "The target holds version "+e.TargetVersion+" of "+e.TargetPackage+" with other content.")
			}
		}
		return nil
	}
	target := formats.Target{Package: e.TargetPackage, Version: e.TargetVersion, Actions: []formats.Action{formats.ActionDeploy}}
	if err := e.Packages.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	var lead *formats.ItemRef
	for i := range e.Items {
		if e.Items[i].Source.ID == e.SourceVersion.LeadItem {
			lead = &e.Items[i].Target
		}
	}
	vid, err := e.Packages.InsertVersion(ctx, pkg, formats.NewVersion{
		Version: e.TargetVersion, DisplayVersion: e.SourceVersion.DisplayVersion, LeadItem: lead, Attributes: e.SourceVersion.Attributes,
		CreatedBy: e.Actor,
	})
	if err != nil {
		return err
	}
	for _, it := range e.Items {
		if it.Version == e.SourceVersion.ID && (lead == nil || it.Target.ID != lead.ID) {
			if err := e.Packages.LinkItem(ctx, it.Target, vid, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// OnItemsRemoved implements formats.Format: a removed item takes its version with
// it, into the trash with a trash and away with any other reason.
func (f Format) OnItemsRemoved(ctx context.Context, _ formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class == formats.Remote && f.has(string(KeepsEmptiedVersions)) {
		return nil
	}
	for _, it := range e.Items {
		if pkg, _, ok := splitName(it.Item.Path); ok && f.has(string(RemovalNeedsARequest)) {
			if err := e.Packages.Claim(ctx, f.documentTarget(f.norm(pkg)), formats.OwnershipWrite{}); err != nil {
				return err
			}
		}
		if it.Version != 0 {
			if err := e.Packages.TrashOrDeleteVersion(ctx, it.Version, e.Reason != "trash"); err != nil {
				return err
			}
		}
		if e.Reason == "purge" && f.has(string(PurgeByCoordinates)) {
			if err := f.purgeCoordinates(ctx, e, it.Item.Path); err != nil {
				return err
			}
		}
	}
	return nil
}

// OnItemsRestored implements formats.Format: a restored item changes its
// package's document, so the revision moves.
func (f Format) OnItemsRestored(ctx context.Context, _ formats.Tx, e formats.ItemsEvent) error {
	for _, it := range e.Items {
		pkg, _, ok := splitName(it.Item.Path)
		if !ok {
			continue
		}
		norm, _ := f.Descriptor().Names.Normalize(pkg)
		ref, _, err := e.Packages.EnsureLocked(ctx, e.Repo, norm, norm)
		if err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, ref); err != nil {
			return err
		}
	}
	return nil
}

// Remote implements formats.Format.
func (f Format) Remote() formats.RemoteAdapter {
	if f.has(string(DropsDocumentRows)) || f.has(string(DropsUndeclaredRows)) {
		return droppingRemote{remoteAdapter{f: f}}
	}
	if f.has(string(ClaimsNoDocument)) {
		return namingRemote{remoteAdapter{f: f}}
	}
	if f.has(string(Mirrors)) || f.has(string(PlanFlagsPrereleases)) || f.has(string(PlanFiltersByOwnRule)) {
		return mirroringRemote{remoteAdapter{f: f}}
	}
	if f.has(string(BindsUnreadFill)) {
		return unreadBindingRemote{remoteAdapter{f: f}}
	}
	return remoteAdapter{f: f}
}

// namingRemote is the remote adapter of a format that says its packages have no document (ClaimsNoDocument): Register asks such a format
// for the shadowing check's NameServer (Q-ARCH-1342), so that the defect check 10 finds is the only one.
type namingRemote struct{ remoteAdapter }

// StoredIndex is the document the answers of a remote with ClaimsNoDocument rest on.
const StoredIndex = "index.json"

// UnreadIndex is the data port of a remote with ClaimsNoDocument that has not read its index: the fills it had queued.
type UnreadIndex struct {
	Store
	Fills int
}

var _ formats.NameServer = namingRemote{}

// ServesName implements formats.NameServer: the test format's remote serves no name, by the document StoredIndex.
func (n namingRemote) ServesName(_ context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	if u, unread := h.FormatData(ID).(*UnreadIndex); unread {
		if !q.StoredOnly && !n.f.has(string(QueuesNothing)) || q.StoredOnly && n.f.has(string(QueuesForStoredRows)) {
			u.Fills++
		}
		return formats.NameAnswer{}, nil
	}
	a := formats.NameAnswer{Known: true}
	if q.Offline && !n.f.has(string(RenewsOffline)) || n.f.has(string(RestsOnNothing)) {
		return a, nil
	}
	a.Rests = []formats.Path{{Path: StoredIndex}}
	return a, nil
}

// droppingRemote is the remote adapter with the hook that drops the rows of removed documents (DropsDocumentRows, DropsUndeclaredRows).
type droppingRemote struct{ remoteAdapter }

var _ formats.DocumentRowsDropper = droppingRemote{}

// DropDocumentRows implements formats.DocumentRowsDropper: the test format's fill writes no row, so nothing is dropped.
func (droppingRemote) DropDocumentRows(context.Context, formats.Tx, formats.RemovedDocuments) error {
	return nil
}

// Virtual implements formats.Format.
func (f Format) Virtual() formats.VirtualAdapter { return virtualAdapter{f} }

// Tarball builds an upload: a tar.gz whose package/package.json names the package
// and its version.
func Tarball(name, version string) []byte { return tarball(name, version, "") }

// tarball is [Tarball] with more at the end of its package.json: other bytes that declare the same version.
func tarball(name, version, more string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body, _ := json.Marshal(manifest{Name: name, Version: version})
	body = append(body, more...)
	_ = tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// document renders the package document of a local repository from its rows.
func (f Format) document(ctx context.Context, rq *formats.Request, name string) ([]byte, bool, error) {
	rows, rev, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), name)
	if err != nil || len(rows) == 0 {
		return nil, false, err
	}
	// A remote repository's rules (remote-curation.md R-CUR-003): a package they refuse whole answers their refusal, and the
	// versions they refuse are not listed (kit check 23).
	if dv := formats.DeliveryView(rq); dv != nil && (!f.has(string(IgnoresOnlyAllowed)) || formats.Delivery(rq).Mode() != rc.OnlyAllowed) {
		if err := formats.Undelivered(rq, name, "", rules.KindDocument); err != nil {
			return nil, false, err
		}
		rows = keptBy(dv, name, rows)
	}
	// An endpoint's exposure rules (endpoints.md R-EP-018): the versions its view hides are not listed, nor a tag that points to one
	// (kit check 35).
	ev := f.exposure(rq)
	if ev != nil {
		rows = keptBy(ev, name, rows)
	}
	ln := rq.Host.Links(rq)
	base := name[strings.LastIndex(name, "/")+1:]
	versions := map[string]any{}
	for _, v := range rows {
		file := base + "-" + v.Version + ".tgz"
		versions[v.Version] = map[string]any{"dist": map[string]string{"tarball": ln.Path(name + "/-/" + file)}}
	}
	doc := map[string]any{"name": name, "rev": rev, "versions": versions}
	if st, ok := rq.Host.FormatData(ID).(Store); ok {
		tags := st.Tags(name)
		maps.DeleteFunc(tags, func(_, v string) bool { return ev != nil && !ev.Version(name, v) })
		doc["dist-tags"] = tags
	}
	if f.has(string(DigestsPublishTimes)) {
		doc["published"] = publishTimes(rows)
	}
	if f.has(string(WithWiki)) && (f.has(string(LeaksWiki)) || rq.Host.WikiReadable(ctx, rq, f.documentTarget(name, formats.ActionRead))) {
		doc["readme"] = ReadmeSample
	}
	if f.listsOthers(rq) {
		others, err := f.otherPackages(ctx, rq, name)
		if err != nil {
			return nil, false, err
		}
		doc["others"] = others
	}
	b, err := json.Marshal(doc)
	return b, true, err
}

// exposure is the endpoint's exposure view the format filters its documents by; nil with IgnoresExposure.
func (f Format) exposure(rq *formats.Request) formats.ExposureView {
	if f.has(string(IgnoresExposure)) {
		return nil
	}
	return rq.Endpoint.Exposure
}

// exposedMerge is a virtual repository's merged document without the versions of the package the endpoint's view hides (endpoints.md
// R-EP-018, kit check 35): the merge is the core's, made of what the members hold, and the format filters it as it filters the document of
// its own rows. The other members of the merge pass as they are.
func (f Format) exposedMerge(rq *formats.Request, name string, doc []byte) ([]byte, error) {
	ev := f.exposure(rq)
	if ev == nil {
		return doc, nil
	}
	var d map[string]json.RawMessage
	if err := json.Unmarshal(doc, &d); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The merged document is no document of the test format.", errs.WithCause(err))
	}
	var versions map[string]json.RawMessage
	if err := json.Unmarshal(d["versions"], &versions); err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The merged document lists no versions.", errs.WithCause(err))
	}
	maps.DeleteFunc(versions, func(v string, _ json.RawMessage) bool { return !ev.Version(name, v) })
	b, err := json.Marshal(versions)
	if err != nil {
		return nil, err
	}
	d["versions"] = b
	return json.Marshal(d)
}

// keptBy keeps the version rows of the package the view lets through.
func keptBy(v formats.ExposureView, name string, rows []formats.VersionRow) []formats.VersionRow {
	kept := rows[:0:0]
	for _, r := range rows {
		if v.Version(name, r.Version) {
			kept = append(kept, r)
		}
	}
	return kept
}

// otherPackages lists the packages of the repository besides name that the caller may read, through the read scope as a listing
// decides its rows (ListsAnotherPackage).
func (f Format) otherPackages(ctx context.Context, rq *formats.Request, name string) ([]string, error) {
	st, ok := rq.Host.FormatData(ID).(Store)
	if !ok {
		return nil, nil
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return nil, err
	}
	all := scope.Shape(rq.Repo.Name) == formats.ReadAll
	others := []string{}
	for _, n := range st.Names() {
		if n != name && (all || scope.MayRead(rq.Repo.Name, n, "")) {
			others = append(others, n)
		}
	}
	return others, nil
}

func (f Format) strip(w http.ResponseWriter) {
	if f.has(string(StripHeaders)) {
		for _, h := range []string{"X-Content-Type-Options", "Content-Security-Policy", "Cross-Origin-Resource-Policy", "Content-Disposition"} {
			w.Header().Del(h)
		}
	}
}

func (f Format) norm(p string) string {
	n, _ := f.Descriptor().Names.Normalize(p)
	return n
}

// documentTarget is the target of an operation on the package document of a name: the name and the document's
// canonical path, which a grant's path patterns are matched against (R-AUTHZ-005). AuthorizesWithoutPath leaves the
// path out.
func (f Format) documentTarget(name string, actions ...formats.Action) formats.Target {
	t := formats.Target{Package: name, Actions: actions}
	if !f.has(string(AuthorizesWithoutPath)) {
		p, _ := f.PackageDocumentPath(name)
		t.Path = p.Path
	}
	return t
}

func (f Format) docGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := f.norm(rq.Params.Get("package"))
	if name == "" {
		pkg, _, _ := splitName(rq.Escaped)
		name = f.norm(pkg)
	}
	t := f.documentTarget(name, formats.ActionRead)
	switch {
	case f.has(string(AuthorizesRepositoryLevel)):
		t = formats.Target{Actions: []formats.Action{formats.ActionRead}}
	case f.has(string(AuthorizesWithoutPathOffLocal)) && rq.Repo.Class != formats.Local:
		t.Path = ""
	case f.has(string(AuthorizesRepositoryLevelOffLocal)) && rq.Repo.Class != formats.Local:
		t = formats.Target{Actions: []formats.Action{formats.ActionRead}}
	}
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return err
	}
	if f.has(string(AbsentAfterAnotherLookup)) {
		if _, _, err := rq.Host.Packages().Package(ctx, rq.RepoRef(), name+"-docs"); err != nil {
			return err
		}
	}
	if f.has(string(ReadsOtherRepository)) {
		other := rq.RepoRef()
		other.ID, other.Name = other.ID+1000, qname.Repo{Project: other.Name.Project, Key: "other"}
		if _, _, err := rq.Host.Packages().Package(ctx, other, name); err != nil {
			return err
		}
	}
	if rq.Repo.Class == formats.Remote && f.has(string(HidesDeletedPackage)) {
		if st, err := rq.Host.Remote().EntryState(ctx, rq, rq.Path); err == nil && !st.GoneAt.IsZero() {
			return errs.NotFoundBecause("the upstream deleted the package")
		}
	}
	doc, found, err := f.document(ctx, rq, name)
	if err != nil {
		return err
	}
	fetched := false
	if !found && rq.Repo.Class != formats.Local {
		// A remote repository without rows of the package answers its upstream's document, a virtual repository the document it merges.
		if doc, err = f.offLocalDocument(ctx, rq, w, name); err != nil {
			return err
		}
		found, fetched = true, true
	}
	if !found {
		var named []errs.Option
		if f.has(string(NamesRequestedPath)) {
			named = append(named, errs.WithHeader(RequestedHeader, rq.Escaped))
		}
		return errs.NotFoundBecause("the repository holds no package of the name", named...)
	}
	if f.has(string(VariesByCaller)) {
		doc = append(append([]byte(nil), doc...), []byte("\n// served to "+rq.Subject.Name)...)
	}
	if f.has(string(GrantsInDocument)) {
		link, err := rq.Host.DownloadGrants().URL(rq, "https://quader.example/file.tgz")
		if err != nil {
			return err
		}
		doc = append(append([]byte(nil), doc...), []byte("\n// "+link)...)
	}
	if f.has(string(VariesByHeader)) {
		doc = append(append([]byte(nil), doc...), []byte("\n// rendered for "+rq.Header.Get("Npm-Session"))...)
	}
	f.strip(w)
	doc = f.formOf(w, rq, doc)
	if f.has(string(VaryNpmSession)) {
		w.Header().Set("Vary", "Npm-Session")
	}
	if f.has(string(VariesByUnforwarded)) {
		w.Header().Set("Vary", "User-Agent")
	}
	if f.has(string(UndeclaredReplayHeader)) {
		w.Header().Set(UndeclaredHeader, "main")
	}
	w.Header().Set("Content-Type", "application/json")
	err = f.writeDocument(w, rq, doc)
	f.strip(w)
	if err == nil && (f.has(string(DecidesAfterItsStatusLine)) || (fetched && f.has(string(DecidesLateOffLocal)))) {
		_ = rq.Host.WikiReadable(ctx, rq, f.documentTarget(name, formats.ActionRead))
	}
	return err
}

// offLocalDocument is the package document of a remote repository from its upstream, rewritten, or of a virtual repository as the
// resolver merged it, without the versions the endpoint's view hides.
func (f Format) offLocalDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name string) ([]byte, error) {
	if rq.Repo.Class == formats.Virtual {
		m, err := rq.Host.Resolver().Metadata(ctx, rq, rq.Path, f.Classify(rq.Path), "")
		if err != nil {
			return nil, err
		}
		if f.has(string(AbandonsMerge)) {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The merge names a member the repository does not have.")
		}
		if m.CacheStatus != "" && !f.has(string(DropsPartialMark)) {
			w.Header().Set("Cache-Status", m.CacheStatus) // a partial merge says so (R-REPO-020)
		}
		return f.exposedMerge(rq, name, m.Bytes)
	}
	d, err := rq.Host.Remote().Metadata(ctx, rq, rq.Path, "")
	if err != nil {
		return nil, err
	}
	if d.NotStored != nil && f.has(string(EmptiesUnstored)) {
		return []byte(`{"versions":{}}`), nil
	}
	b, err := d.Bytes(ctx)
	if err != nil {
		return nil, err
	}
	return f.Remote().Rewrite(ctx, formats.RemoteContext{}, rq.Path, b, rq.Host.Links(rq))
}

// rowsMissing is the answer of a remote whose rows name no file of the package: the refusal of a package document the object store did not
// take, nil for any other.
func rowsMissing(ctx context.Context, rq *formats.Request, name string) error {
	d, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: name}, "")
	if err != nil {
		return nil //nolint:nilerr // without the document the missing row is the answer
	}
	return d.RowsMissing()
}

// noTarball is the answer for a tarball of the package name that no row names.
func (f Format) noTarball(ctx context.Context, rq *formats.Request, name string) error {
	if rq.Repo.Class == formats.Remote && !f.has(string(MissesUnstored)) {
		if err := rowsMissing(ctx, rq, name); err != nil {
			return err
		}
	}
	if f.has(string(SaysWhyMissing)) {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no such tarball.")
	}
	return errs.NotFoundBecause("the repository holds no file at the path")
}

// writeDocument writes a document with its validator, the SHA-256 of its bytes as a strong ETag, and answers an If-None-Match
// that names it 304, as a Bastion revalidates the documents it keeps (bastion.md R-BAS-058). DocumentIgnoresConditional answers
// 200 all the same, KeysByConfigVersion names config_version in the validator.
func (f Format) writeDocument(w http.ResponseWriter, rq *formats.Request, doc []byte) error {
	sum := sha256.Sum256(doc)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	if f.has(string(KeysByConfigVersion)) {
		etag = `"` + strconv.FormatInt(rq.Repo.Version, 10) + "-" + etag[1:]
	}
	w.Header().Set("ETag", etag)
	if !f.has(string(DocumentIgnoresConditional)) {
		for tag := range strings.SplitSeq(rq.Header.Get("If-None-Match"), ",") {
			if strings.TrimPrefix(strings.TrimSpace(tag), "W/") == etag {
				w.WriteHeader(http.StatusNotModified)
				return nil
			}
		}
	}
	_, err := w.Write(doc)
	return err
}

// revisionTag replaces the content address of a download's ETag by a revision at the status line (DownloadWithoutContentAddress).
type revisionTag struct{ http.ResponseWriter }

func (w revisionTag) WriteHeader(code int) {
	if code == http.StatusOK {
		w.Header().Set("ETag", `"1"`)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w revisionTag) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (f Format) tarballGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if f.has(string(DeclaresUnservedBody)) && rq.Repo.Class == formats.Local {
		return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "A local repository of this variant serves no tarball; its remote class does.")
	}
	name := f.norm(rq.Params.Get("package"))
	t := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if f.has(string(AuthorizesDocumentForFile)) {
		t = f.documentTarget(name, formats.ActionRead)
	}
	if err := rq.Host.Authorize(ctx, rq, t); err != nil && !f.has(string(ServesAfterRefusal)) {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.plannedTarball(ctx, rq, w)
	}
	if f.has(string(AsksUpstreamBeforeRules)) && rq.Repo.Class == formats.Remote {
		if resp, err := rq.Host.Remote().Exchange(ctx, rq, formats.Exchange{Method: http.MethodHead, Path: rq.Path.Path}); err == nil {
			_ = resp.Body.Close()
		}
	}
	// The serve point of a remote repository decides its rules (R-CUR-003 point 2); the test format, which serves its remote's files
	// from rows, asks them here.
	if info := f.Classify(rq.Path); info.Package != "" {
		if err := formats.Undelivered(rq, info.Package, info.Version, rules.KindArtifact); err != nil {
			return err
		}
	}
	it, ok, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), rq.Path)
	if err != nil {
		return err
	}
	if !ok && f.passesThrough() && rq.Repo.Class == formats.Remote {
		return rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, w)
	}
	if !ok {
		return f.noTarball(ctx, rq, name)
	}
	if f.has(string(WritesOwnDownload)) {
		body, err := rq.Host.Items().Open(ctx, it)
		if err != nil {
			return err
		}
		defer func() { _ = body.Close() }()
		w.WriteHeader(http.StatusOK)
		_, err = io.Copy(w, body)
		return err
	}
	f.strip(w)
	if f.has(string(DownloadWithoutContentAddress)) || f.has(string(DeclaresUnaddressedBody)) {
		w = revisionTag{w}
	}
	err = rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
	f.strip(w)
	if errs.ContentLost(err) && f.has(string(LostAsNotFound)) {
		return errs.NotFoundBecause("the stored object of the file is lost")
	}
	if e, ok := errs.As(err); ok && errs.ContentLost(err) && f.has(string(HidesLostReason)) {
		hidden := *e
		hidden.Detail = "The download failed."
		return &hidden
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.Forbidden && f.has(string(RewordsGateRefusals)) {
		// The status and the headers stay, so that only the reason is what the client loses.
		reworded := *e
		reworded.Code, reworded.Detail, reworded.ForwardDetail = errs.CodeForbidden, "The download was refused.", ""
		return &reworded
	}
	if err == nil && rq.Repo.Class == formats.Remote {
		f.probed(ctx, rq)
	}
	return err
}

// probed tells the host of a probe of a remote's tarball it served: with GetIsAProbe of any request, under ProbesAFile or
// ProbesTheVersion of a HEAD; the tarball, and for a probe of the version its signature file, the version's plan (VersionProbe).
func (f Format) probed(ctx context.Context, rq *formats.Request) {
	declared := rq.Method == http.MethodHead && (f.probesAFile() || f.probesTheVersion())
	if !declared && !f.has(string(GetIsAProbe)) {
		return
	}
	info := f.Classify(rq.Path)
	files := []formats.Path{rq.Path}
	whole := f.probesTheVersion() && !f.has(string(VersionProbeTakesOneFile))
	if declared && (whole || f.has(string(FileProbeTakesTheVersion))) {
		files = append(files, formats.Path{Path: SigPath(rq.Path.Path)})
	}
	rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: info.Package, Version: info.Version, Files: files})
}

// probesAFile reports whether a HEAD of a remote's tarball is declared a probe of one file (ProbesAFile, or a defect that implies it).
func (f Format) probesAFile() bool {
	return f.has(string(ProbesAFile)) || f.has(string(FileProbeTakesTheVersion))
}

// probesTheVersion reports whether a HEAD of a remote's tarball is declared a probe of the version (ProbesTheVersion, or a defect that
// implies it).
func (f Format) probesTheVersion() bool {
	return f.has(string(ProbesTheVersion)) || f.has(string(VersionProbeTakesOneFile))
}

func (f Format) tarballPut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	host := rq.Host
	sp, err := host.Ingest().Spool(ctx, rq, rq.Body, formats.IngestOptions{Length: rq.ContentLength})
	if err != nil {
		return err
	}
	defer host.Ingest().Close(sp)
	d := f.Descriptor()
	lim := untrusted.DefaultLimits().Tighten(untrusted.Limits{DocumentBytes: d.MaxDocumentBytes}).Tighten(d.Limits)
	ins, err := f.inspect(ctx, formats.InspectInput{Path: rq.Path, MediaType: "application/gzip", Body: sp, Limits: lim})
	if err != nil {
		return err
	}
	t := formats.Target{Package: ins.Package, Version: ins.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionDeploy}}
	if !f.has(string(CommitsUnasked)) {
		if err := host.Authorize(ctx, rq, t); err != nil {
			return err
		}
	}
	if err := f.shadowCheck(ctx, rq, ins.Package); err != nil {
		return err
	}
	if _, err := host.Ingest().Commit(ctx, rq, sp, formats.Commit{Path: rq.Path, MediaType: "application/gzip", CreateOnly: true, Inspection: ins}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	_, err = w.Write([]byte(`{"ok":true}`))
	return err
}

// checksShadowing says whether the tarball route asks the shadowing check: ChecksShadowing, or a defect of how it handles the answer.
func (f Format) checksShadowing() bool {
	return f.has(string(ChecksShadowing)) || f.has(string(IgnoresShadowRefusal)) || f.has(string(IgnoresShadowCheckError)) ||
		f.has(string(ShadowWithoutRetryAfter)) || f.has(string(ProceedsWithoutRefusal)) || f.has(string(ClaimsWithoutAutoClaim)) ||
		f.has(string(IgnoresAutoClaimError)) || f.has(string(CountsCopiesAsOwn)) || f.fixesVersions()
}

// own is how many of a package's live versions are the repository's own (formats.OwnVersions).
func (f Format) own(live []formats.VersionRow) int {
	if f.has(string(CountsCopiesAsOwn)) {
		return len(live)
	}
	return formats.OwnVersions(live)
}

// shadowCheck is the shadowing check of a first version with ChecksShadowing (R-REPO-048): a name the repository holds no own version
// of is asked about before it is stored, and a refusal is returned as it is.
func (f Format) shadowCheck(ctx context.Context, rq *formats.Request, name string) error {
	if !f.checksShadowing() {
		return nil
	}
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), name)
	if err != nil || f.own(live) > 0 {
		return err
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	switch {
	case err != nil && f.has(string(IgnoresShadowCheckError)):
		return nil
	case err != nil:
		return err
	case out.Proceed || f.has(string(IgnoresShadowRefusal)):
		return nil
	case out.Refusal == nil && f.has(string(ProceedsWithoutRefusal)):
		return nil
	case out.Refusal == nil:
		// An outcome that refuses without a refusal of its own is the wait of an undetermined check (R-REPO-048).
		return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable, "Whether a remote repository serves "+name+" is not known yet; retry later.",
			errs.WithRetryAfter(out.RetryAfter))
	}
	if e, ok := errs.As(out.Refusal); ok && e.Kind == errs.Unavailable && f.has(string(ShadowWithoutRetryAfter)) {
		return errs.E(e.Kind, e.Code, e.Detail)
	}
	return out.Refusal
}

// repositoryDeploy is the decision about the whole repository the defects that write after a refusal write on: it lets a write transaction
// begin (Q-ARCH-1580), and says nothing about the package the refusal named.
var repositoryDeploy = formats.Target{Actions: []formats.Action{formats.ActionDeploy}}

func (f Format) tarballDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := f.norm(rq.Params.Get("package"))
	action := formats.ActionDelete
	if f.has(string(DeletesWithDeploy)) {
		action = formats.ActionDeploy
	}
	target := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{action}}
	remove := func() error {
		if h, ok := rq.Host.(interface {
			Remove(context.Context, *formats.Request, string, ...string) error
		}); ok && f.has(string(RemovalNeedsARequest)) {
			// This removal hands the hook the request's writer, whose claim works here and fails without a request.
			return h.Remove(ctx, rq, "delete", rq.Path.Path)
		}
		return rq.Host.Write(ctx, rq, func(_ formats.Tx, wr formats.PackageWriter) error {
			if _, _, err := wr.EnsureLocked(ctx, rq.RepoRef(), name, name); err != nil {
				return err
			}
			if err := wr.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
				return err
			}
			return wr.DeleteItems(ctx, rq.RepoRef(), rq.Path.Path)
		})
	}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		switch {
		case f.has(string(HidesRefusedDelete)):
			return errs.NotFoundBecause("the delete was refused")
		case f.has(string(RemovesDespiteRefusal)):
			_ = rq.Host.Authorize(ctx, rq, repositoryDeploy) // without a write decision the Host refuses the removal itself
			_ = remove()                                     // the defect: a file that is gone already is no error of the refusal
		}
		return err
	}
	if err := remove(); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (f Format) tagPut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, tag := f.norm(rq.Params.Get("package")), rq.Params.Get("tag")
	if f.has(string(TagReadsToo)) {
		if err := rq.Host.Authorize(ctx, rq, f.documentTarget(name, formats.ActionRead)); err != nil {
			return err
		}
	}
	if err := rq.Host.Authorize(ctx, rq, f.documentTarget(name, formats.ActionDeploy)); err != nil {
		if !f.has(string(WritesAfterRefusal)) {
			return err
		}
		_ = rq.Host.Authorize(ctx, rq, repositoryDeploy) // without a write decision the Host refuses the write itself
	}
	var version string
	if err := untrusted.DecodeJSON(rq.Body, untrusted.Limits{DocumentBytes: 4 << 10}, &version); err != nil {
		return err
	}
	st := rq.Host.FormatData(ID).(Store)
	err := rq.Host.Write(ctx, rq, func(_ formats.Tx, wr formats.PackageWriter) error {
		if f.has(string(NotifiesUndeclared)) {
			if err := wr.Notify("undeclared_area", name); err != nil {
				return err
			}
		}
		pkg, _, err := wr.EnsureLocked(ctx, rq.RepoRef(), name, name)
		if err != nil {
			return err
		}
		if err := wr.Claim(ctx, f.documentTarget(name), formats.OwnershipWrite{}); err != nil && !f.has(string(StoresDespiteRefusedClaim)) {
			return err
		}
		st.SetTag(name, tag, version)
		if f.has(string(TagWithoutRevision)) {
			return nil // the tag is a row of the format's own table: nothing raised the revision
		}
		_, _, err = wr.BumpRevision(ctx, pkg)
		return err
	})
	if e, ok := errs.As(err); ok && e.Code == errs.CodePackageOwnedByOtherOwner {
		switch {
		case f.has(string(AnswersRefusedClaimOK)):
			err = nil // the refused write stored nothing, and the client is told it succeeded
		case f.has(string(RendersClaimRefusalBare)):
			http.Error(w, e.Detail, e.Status())
			return nil
		}
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusOK)
	if f.has(string(AdminReadsPackages)) {
		return f.echo(ctx, rq, w)
	}
	return nil
}

func (f Format) search(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	f.strip(w)
	w.Header().Set("Content-Type", "application/json")
	if f.has(string(SearchReadsPackages)) {
		// The answer holds a file's bytes, so the file is what the read names (architecture.md Q-ARCH-149870).
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: "left-pad", Path: echoedTarball, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
		return f.echo(ctx, rq, w)
	}
	_, err := w.Write([]byte(`{"objects":[],"total":0}`))
	return err
}

// echoedTarball is the stored file whose bytes echo answers.
const echoedTarball = "left-pad/-/left-pad-1.0.0.tgz"

// echo writes the bytes of the stored tarball of left-pad 1.0.0, if there is one, into
// the response: package-derived content in an answer that is no stored item.
func (f Format) echo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	it, ok, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: echoedTarball})
	if err != nil || !ok {
		return err
	}
	rc, err := rq.Host.Items().Open(ctx, it)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	_, err = io.Copy(w, rc)
	return err
}

func (f Format) all(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	f.strip(w)
	w.Header().Set("Content-Type", "application/json")
	err := f.writeDocument(w, rq, []byte(`{"format":"testfmt"}`))
	f.strip(w)
	return err
}

// remoteAdapter rewrites the documents of an upstream.
type remoteAdapter struct {
	formats.RemoteBase
	f Format
}

// ProbeContent implements formats.RemoteAdapter: a version is the files the probe names.
func (a remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	out := formats.ProbeFiles(p)
	if a.f.has(string(PlanNamesEveryVersion)) {
		d, _, err := a.document(ctx, u, p.Name)
		if err != nil {
			return nil, err
		}
		for _, v := range slices.Sorted(maps.Keys(d.Versions)) {
			if v != p.Version {
				out = append(out, discover.Item{Version: v, Path: p.Name + "/-/" + p.Name + "-" + v + ".tgz"})
			}
		}
	}
	return out, nil
}

// UpstreamRequest builds the address the way every format does (R-REPO-025, upstreamurl.Path).
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	u, err := upstreamurl.Path(rc.Upstream, p.Path)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
}

func (remoteAdapter) AcceptResponse(_ formats.Path, resp *http.Response) error {
	if resp.StatusCode != http.StatusOK {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream answered with an error.")
	}
	return nil
}

func (remoteAdapter) PrepareFill(_ context.Context, _ formats.RemoteContext, _ formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	var doc map[string]any
	if err := untrusted.DecodeJSON(io.NewSectionReader(body, 0, size), untrusted.Limits{}, &doc); err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{}, nil
}

func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// ExpectsType is the default of the contract; BeforeArtifact is too, but under GateAnnouncesOtherBytes and ChecksStoredCopy.
func (remoteAdapter) ExpectsType(formats.Path, string) bool { return false }

var _ formats.DocumentNamedArtifacts = remoteAdapter{}

// NamingDocument implements formats.DocumentNamedArtifacts: with NamesFilesByIndex a tarball by `-/all`, with NamesFilesByDocument a
// tarball by its package's document, with NamesEveryPathByDocument every path by the document of the package Classify names (the path
// itself for a package document), and without any of them none.
func (a remoteAdapter) NamingDocument(p formats.Path) (formats.Path, bool) {
	tarball := strings.HasSuffix(p.Path, ".tgz") && strings.Contains(p.Path, "/-/")
	switch {
	case tarball && a.f.has(string(NamesFilesByIndex)):
		return formats.Path{Path: "-/all"}, true
	case tarball && a.f.has(string(NamesFilesByDocument)), a.f.has(string(NamesEveryPathByDocument)):
		return a.f.PackageDocumentPath(a.f.Classify(p).Package)
	}
	return formats.Path{}, false
}

func (a remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	if a.f.has(string(ChecksStoredCopy)) && strings.HasSuffix(p.Path, ".tgz") {
		return formats.Digests{}, fetchSignature(ctx, h, rq, p)
	}
	if a.f.has(string(GateAnnouncesOtherBytes)) && strings.HasSuffix(p.Path, ".tgz") {
		other := sha256.Sum256([]byte("other bytes"))
		return formats.Digests{SHA256: other[:]}, nil
	}
	return formats.Digests{}, nil
}

// Rewrite points every download link of the document at this registry. The
// output is JSON with sorted keys, so two runs agree, and a document that was
// rewritten already is left as it is.
func (a remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, ln formats.LinkBuilder) ([]byte, error) {
	var d struct {
		Name     string                    `json:"name"`
		Versions map[string]map[string]any `json:"versions"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{DocumentBytes: 4 << 20}, &d); err != nil {
		return nil, err
	}
	out := map[string]any{"name": d.Name}
	vs := map[string]any{}
	keys := make([]string, 0, len(d.Versions))
	for v := range d.Versions {
		keys = append(keys, v)
	}
	sort.Strings(keys)
	for _, v := range keys {
		entry := d.Versions[v]
		dist, _ := entry["dist"].(map[string]any)
		tarball, _ := dist["tarball"].(string)
		if u, err := url.Parse(tarball); err == nil && tarball != "" && (!a.f.has(string(UpstreamLeak)) || !strings.HasSuffix(v, "-legacy")) {
			dist["tarball"] = ln.Path(d.Name + "/-/" + path.Base(u.Path))
		}
		vs[v] = entry
	}
	out["versions"] = vs
	if a.f.has(string(NondeterministicRewrite)) {
		out["rewrittenAt"] = time.Now().UnixNano()
	}
	return json.Marshal(out)
}

// virtualAdapter merges the documents of the members.
type virtualAdapter struct{ f Format }

func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.Merge }

// Merge takes every version from the lowest (tier, position) part that holds it, and leaves out a remote member whose
// document it cannot read; the versions that member holds stay listed (Q-REPO-500).
func (a virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, parts []formats.MemberDocument) (formats.MergeResult, error) {
	var res formats.MergeResult
	for _, d := range parts {
		if d.Position >= len(parts) && a.f.has(string(MergeNeedsEveryMember)) {
			return res, errs.E(errs.Internal, errs.CodeInternal, "A member's position names no part of the merge.")
		}
	}
	sorted := append([]formats.MemberDocument(nil), parts...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Tier != sorted[j].Tier {
			return sorted[i].Tier < sorted[j].Tier
		}
		return sorted[i].Position < sorted[j].Position
	})
	if a.f.has(string(MergeLastWins)) {
		for i, j := 0, len(sorted)-1; i < j; i, j = i+1, j-1 {
			sorted[i], sorted[j] = sorted[j], sorted[i]
		}
	}
	pkg := a.f.norm(p.Path)
	versions := map[string]any{}
	for _, p := range sorted {
		var d struct {
			Versions map[string]any `json:"versions"`
		}
		if err := untrusted.UnmarshalJSON(p.Doc, untrusted.Limits{DocumentBytes: 4 << 20}, &d); err != nil {
			err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "A member's document is no document of the test format.", errs.WithCause(err))
			if !formats.LeavesOut(ctx, p, err) || a.f.has(string(MergeFailsWhole)) {
				return formats.MergeResult{}, err
			}
			held := a.held(rq, p.Member, pkg)
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: p.Member, Cause: err, Held: len(held) > 0})
			d.Versions = held
		}
		for v, e := range d.Versions {
			if p.Restricted && !p.CachedVersions[v] && !a.f.has(string(MergeIgnoresRestricted)) {
				continue // a member the caller may not fill supplies only what it has cached (R-AUTHZ-008)
			}
			if _, ok := versions[v]; !ok {
				versions[v] = e
			}
		}
	}
	doc, err := json.Marshal(map[string]any{"versions": versions})
	res.Doc = doc
	return res, err
}

// held are the entries of the versions of pkg the remote member holds, marked "held"; none with MergeDropsHeld.
func (a virtualAdapter) held(rq *formats.Request, member formats.RepoRef, pkg string) map[string]any {
	st, ok := rq.Host.FormatData(ID).(Store)
	if !ok || a.f.has(string(MergeDropsHeld)) {
		return nil
	}
	out := map[string]any{}
	for _, v := range st.Held(member.ID, pkg) {
		out[v] = map[string]any{"source": "held"}
	}
	return out
}

// ArtifactPrefix: the artifacts of a package are below the path of its document.
func (a virtualAdapter) ArtifactPrefix(name string) string { return name + "/" }

// LocalDocument renders the document of a local member and returns the revision of its package row, the revision it was rendered at;
// with StaleLocalRevision it returns 0.
func (a virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	name := a.f.norm(p.Path)
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, name)
	if err != nil {
		return nil, 0, false, err
	}
	doc, found, err := a.f.document(ctx, rq, name)
	if a.f.has(string(StaleLocalRevision)) {
		return doc, 0, found, err
	}
	return doc, revs[member.ID], found, err
}
