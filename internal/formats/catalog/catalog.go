// Package catalog is the one registry of what every layer may know of a package
// format (R-REPO-003, R-ARCH-008): its identity, the classes it supports, how
// its package names compare, and what endpoint exposure may narrow.
//
// It is a leaf. The repository model and the decision point are below
// internal/formats and cannot import the format contract, so the facts they need
// live here, declared once by the format and read by everyone: there is no
// mirror of a format's facts in another package. A format registers through
// formats.Register, which derives the [Entry] from the format and registers it in
// [Default]; nothing else registers in production. A package that reads the
// catalog takes a *[Registry] and treats nil as [Default] ([Or]), so a test builds
// its own registry and shares no state.
package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/qname"
)

// ID is the name of a format: "generic", "npm", "nuget". Its shape is qname.ValidFormat:
// the shape of a project key, and never ^v[0-9]+$, which is reserved for API versions
// (R-ARCH-005).
type ID string

// Class is a repository class (R-REPO-001), spelled as it is stored and served.
type Class string

// The classes.
const (
	Local   Class = "local"
	Remote  Class = "remote"
	Virtual Class = "virtual"
)

// Valid reports whether c is one of the three classes of R-REPO-001.
func (c Class) Valid() bool { return c == Local || c == Remote || c == Virtual }

// PatternSubject says what the include and exclude patterns of a format match
// (R-REPO-005).
type PatternSubject string

// The subjects.
const (
	// SubjectName: patterns match the normalized package name.
	SubjectName PatternSubject = "name"
	// SubjectPath: patterns match the canonical path.
	SubjectPath PatternSubject = "path"
)

// RequestKind is how a request behaves for authorization and in caches
// (R-REPO-003).
type RequestKind string

// The request kinds.
const (
	// KindArtifact is immutable binary content.
	KindArtifact RequestKind = "artifact"
	// KindMetadata is an upstream document that expires.
	KindMetadata RequestKind = "metadata"
	// KindSearch is a query, passed through and never cached.
	KindSearch RequestKind = "search"
	// KindWrite changes state: a deploy or a delete.
	KindWrite RequestKind = "write"
	// KindOther is everything else, such as a directory index that quader renders.
	KindOther RequestKind = "other"
)

// RegistryRootBasePath is the protocol base path of the format that declares [Facts.RegistryRoot].
const RegistryRootBasePath = "/v2/{project}/{key}/"

// FilesBasePath is the protocol base path of a format whose protocol is /files/ itself (the generic format, R-GENERIC-001): its
// routes, if it has any, serve its remote and virtual repositories at /files/ and no prefix /api/<id>/ exists (architecture.md
// Q-ARCH-1172).
const FilesBasePath = qname.FilesProtocol

// Facts are the registration of R-REPO-003 that every layer may read;
// GET /api/v1/formats serves them.
type Facts struct {
	ID          ID
	DisplayName string
	// Classes is the single source of truth for the classes the implementation
	// accepts (R-ARCH-008): the repository model, the format list of the API and
	// the create form all read it.
	Classes []Class
	// Layout is the name of the format's one built-in layout (R-REPO-006).
	Layout string
	// ProtocolBasePath is the client address template, {project} and {key} the project and repository keys:
	// "/api/<id>/{project}/{key}/", "/v2/{project}/{key}/" for the format that declares [Facts.RegistryRoot], or [FilesBasePath]
	// for a format whose protocol is /files/ ([Facts.ServedAtFiles]).
	ProtocolBasePath string
	// RegistryRoot is true for the one format whose client address is the root of a host: its ProtocolBasePath is
	// "/v2/{project}/{key}/" and the three repository-less routes below "/v2/" belong to the core (R-OCI-001, R-OCI-003,
	// Q-OCI-4). At most one registered format declares it; the catalog refuses a second.
	RegistryRoot bool
	// BoundPaths are the literal paths, from the root of a host, that the format serves on a host host_roots binds to one of its
	// repositories (endpoints.md R-EP-006, Q-EP-101): Terraform's discovery document "/.well-known/terraform.json". A request for
	// one on such a host reaches the format's route whose template is the path, with the bound repository fixed; on an unbound
	// host and on a host bound to a repository of another format it answers 404 (Q-EP-102). Each lies below [WellKnownPrefix]
	// and is declared by one format; Register refuses a path of another shape, a path twice or one another format declares, and
	// bound paths on the format of the registry root, whose "/v2/" is derived; formats.Validate refuses a path that no GET route
	// of the format has as its template. [Facts.BoundPrefixes] lists them after "/v2/".
	BoundPaths []string
	// BoundRegistry is true for a format other than the registry root's whose clients call "/v2/" on the host of a repository
	// (endpoints.md R-EP-022, Q-EP-108): on a host host_roots binds to one of its repositories, a request below "/v2/" other than
	// the core routes reaches the format's route of "v2/<rest>" with the repository fixed, and the token service resolves the
	// scopes of its names in that repository (formats/oci.md R-OCI-043). Register refuses it on the format of the registry root,
	// whose "/v2/" is its own everywhere; formats.Validate refuses it on a format without a GET route below "v2/" of its protocol
	// base path. [Facts.BoundPrefixes] derives "/v2/" for it.
	BoundRegistry bool
	// UpstreamPresets are the well-known public registries of the format's ecosystem, in the format's order (R-REPO-062):
	// the one-click choices of a remote repository's upstream, and each a repository of the built-in project upstream keyed
	// by its id (R-REPO-066). Exactly one is the Default, the upstream an omitted url takes (R-REPO-024); a create whose url
	// is a preset's and that omits extraHosts stores that preset's hosts; and every preset's URL needs a bound for a mirror
	// (R-REPO-052). Empty for a format without a well-known upstream, which makes the url of a remote required. Register
	// refuses presets on a format without the remote class, no default or two, an id or a URL twice, an id another
	// registered format's preset has, an id that is no repository key or is one of [ReservedPresetIDs], settings the
	// format's schema refuses for a remote repository, and a host pattern twice within one preset; formats.Register also
	// refuses a URL that is not in the form R-REPO-024 normalizes to.
	UpstreamPresets []UpstreamPreset
	// ProbePath is the resource the upstream test of a remote repository requests
	// (R-REPO-024), relative to the upstream URL: "-/ping" for npm. A query after its
	// "?" is sent in place of the URL's: VS Code extensions' "api/-/search?size=1"
	// (formats/vsx.md Q-VSX-109). Empty: the upstream URL itself, which is the probe
	// for a format whose URL names the service index.
	ProbePath string
	// ProbeFallbackPath is the resource the probe asks when ProbePath answers 404 or 410, relative to the upstream URL as ProbePath: a
	// format whose clients read one of two documents, as R reads PACKAGES where PACKAGES.gz is missing (formats/cran.md Q-CRAN-18,
	// Q-ARCH-1462). Empty: none. A preset's own probe path has none.
	ProbeFallbackPath string
	// ProbeSignedFile is the name of the file beside the probe's file that carries its signature within, asked where that file or its
	// detached signature answers 404 or 410: Debian's "InRelease" beside "Release" (formats/debian.md Q-DEB-76160). Whatever named the file, the format's probe path, the
	// settings or a person, the stage Signature then asks no detached signature. Empty: none. It needs a VerifySignatureSuffix.
	ProbeSignedFile string
	// ProbeBelow is the file the upstream test asks at a place below the URL a person names, for a format whose URL may be the top of a tree
	// that holds no such file itself: a path with one place holder, RPM's "<folder>/repodata/repomd.xml" (formats/rpm.md Q-RPM-27630) and
	// Debian's "dists/<suite>/Release" (formats/debian.md Q-DEB-76160). The test's path is ProbePath or this file (Q-REPO-546). "" for
	// every other format; one without package names takes any file. Register refuses a template without exactly one place holder, one on a
	// format without package names and one that is not relative to the URL.
	ProbeBelow string
	// ProbeBelowValue is the anchored regular expression of what may stand for ProbeBelow's place holder, "" for any canonical path.
	ProbeBelowValue string
	// ProbeChallengeReachable is true for a format whose upstream authenticates with a token handshake: its probe resource
	// answers 401 with a Bearer challenge to a client that holds no token, and the upstream test's stage Credential follows the
	// challenge to its token service, which it names and asks once for a Basic credential that host receives (R-OCI-021, R-REPO-024, R-REPO-064).
	ProbeChallengeReachable bool
	// DefaultMetadataTTLSeconds and DefaultNotFoundTTLSeconds are the format's
	// cache periods of a remote repository (R-REPO-024). Nil: the period does not
	// exist for the format.
	DefaultMetadataTTLSeconds *int
	DefaultNotFoundTTLSeconds *int
	// DefaultMaxArtifactBytes is the artifact limit (remote.limits.maxArtifactBytes, R-REPO-040) that a remote repository of the
	// format stores when its request omits the member, as the cache periods are stored: the value in the field, not a rule
	// applied later, so that an explicit null still chooses the system value (Q-HF-11). Nil: the system value. Register refuses
	// it below one byte and on a format without the class remote.
	DefaultMaxArtifactBytes *int64
	// ChecksumRequireUnsupported is true for a format whose upstream announces no digest the
	// engine could verify an artifact against, so that `integrity.checksumPolicy: require` could
	// only ever refuse every artifact. A remote repository of the format cannot be created or
	// updated with that policy: 422 not_applicable (R-REPO-041, R-NUGET-015). False: the
	// policy is supported, which is what every format that announces digests holds.
	ChecksumRequireUnsupported bool
	// ChecksumFormatChecked is true for a format whose own fill check (its FillInspector) binds an
	// artifact to digests the format records from a source other than the upstream's answers: Go's
	// h1: hashes, which the checksum database announces (formats/go.md R-GO-012, Q-GO-32). Under
	// `integrity.checksumPolicy: require` the format refuses what its source does not announce, so the
	// engine does not refuse an artifact for want of an announced SHA-256 (R-REPO-041).
	ChecksumFormatChecked bool
	// ChecksumAlwaysVerified is true for a format that compares the digest its metadata announces
	// whatever integrity.checksumPolicy says (R-REPO-041: npm, R-NPM-025). The policies ignore and
	// pass-through would do nothing for it, so a remote repository of the format cannot be created
	// or updated with them: 422 not_applicable (Q-NPM-79). Register holds it equal to
	// formats.Descriptor.VerifyAnnouncedDigests.
	ChecksumAlwaysVerified bool
	// RedirectsHeldToHosts is true for a format whose remote follows a redirect only to the upstream's own host and an entry of
	// remote.extraHosts (R-REPO-039 "A format page MAY restrict redirect targets further"; formats/vsx.md Q-VSX-9661); any other target is
	// 502 foreign_host_denied and is not asked. False follows a redirect to every host the egress rules allow, without the credential.
	RedirectsHeldToHosts bool
	// LowerCasePaths is true for a format whose canonical package paths are lower case (NuGet's layout,
	// R-NUGET-005). The decision point compares the path dimension of a grant, a token scope, a CI inline grant
	// and an exposure rule in lower case for a repository of the format, pattern and path alike (Q-AUTHZ-254),
	// and the writers of those refuse a path pattern with an upper-case letter that covers one, as feedback to
	// whoever wrote it (Q-AUTHZ-253).
	LowerCasePaths bool
	// Wiki is true for a format with wiki content, the documentation of its packages that quader serves or shows apart from their
	// files (R-AUTHZ-034): a README (npm, NuGet, a Hugging Face model card), a collection's or a module's documentation (Ansible
	// Galaxy, Terraform). A repository of such a format has a wiki level worth setting; the kit holds the format to the wiki rules with
	// check 15 (R-ARCH-010), and a format without wiki content declares no Wiki route.
	Wiki bool
	// SourceAccess is true for a format whose remote fetches sources its upstream's documents name on other hosts, over SSH and from
	// the object stores S3 and Google Cloud Storage (Terraform's module locations, formats/terraform.md R-TF-017): the remote's
	// remote.sources holds the access to them. Every other format's remote has no such member (null).
	SourceAccess bool
	// Unlistable is true for a format whose clients fetch every file by its exact address and read no listing of the repository: the
	// generic format, whose protocol is the raw view /files/ (formats/generic.md R-GENERIC-018). A repository of such a format may be
	// unlisted, so that whoever reads it only by its visibility level fetches a file by its path and learns nothing else; the repository
	// model refuses `unlisted` on any other format with 422 not_applicable. A format whose clients read a listing (a packument, a tag
	// list, a Packages index, a collection index) declares false, because hiding it would break them.
	Unlistable bool
	// PassThrough is true for a format whose remote repository can pass an artifact through without storing it
	// (remote.cache.storeArtifacts false, repositories-and-proxy.md R-REPO-044): its routes answer an artifact from the remote engine's
	// answer and read no stored copy of it afterwards, which the kit's check 32 holds the format to. False, the default, refuses the
	// setting with 422 not_applicable. Register refuses it on a format without the class remote.
	PassThrough bool
	// NoPassThrough is why a remote of the format needs a stored copy of its artifacts: a clause in English that ends the save's sentence
	// ("…cannot pass artifacts through: " and the clause). It is empty for a format that declares PassThrough, with which Register refuses
	// it, and for one without the class remote; a remote format with neither fails the kit's check 32.
	NoPassThrough string
	// PrereleaseFlag names the fact of a version's data that makes it a pre-release beside its number, for a format whose data marks
	// one that the number does not (Open VSX's preRelease, formats/vsx.md Q-VSX-114); empty for a format whose number alone says it,
	// its view adapter's Prerelease (architecture.md Q-ARCH-1507). Such a format sets formats.NewVersion.Prerelease where its data
	// creates a version row, the flag "prerelease" of its catalogue's versions and discover.Item.Prerelease of its mirror plan; the host
	// stores the flag with the version row, and the lists, the version's page, the latest version and the cleanup read it there.
	// Register refuses it beside the exposure of versions: the decision point reads the number alone ([Versioning]), so a rule without
	// pre-releases would expose a flagged version (Q-VSX-116).
	PrereleaseFlag string
	// SystemOnly is true for a format whose only repository is one the product declares in the project upstream (ClamAV's
	// definitions, formats/clamav.md R-CLAMAV-001, ADR-225): no caller creates a repository of it (422 with the reason system_only at
	// /format), GET /api/v1/formats lists it with systemOnly true so that no creation form offers it, and the per-class enums of
	// the create schemas leave it out. Register refuses it with the class remote or virtual; formats.Validate refuses it with a
	// route of the kind Upload.
	SystemOnly bool
	// Namespaces is how the format's package names group into namespaces, the part of a name that has a page of its own (R-UI-220):
	// nil for a format whose names have no such part.
	Namespaces *NamespaceRule
	// PatternSubject is what include and exclude patterns match.
	PatternSubject PatternSubject
	// PackageNames is true for a format whose content has package names:
	// ownership, claims and name patterns act on them. It holds exactly when the
	// entry has a [Names].
	PackageNames bool
	// NoPackageDocument is the reason a format with package names has no document per package ("an APT archive has no
	// document per package"): its PackageDocumentPath reports ok false for every name, so the decision point decides a package
	// and its versions without a path (R-AUTHZ-005, Q-AUTHZ-250), and a path pattern cannot narrow its packages. The writers
	// of a grant, a token scope, a CI inline grant and an exposure rule refuse a path pattern that restricts on a repository
	// of the format (Q-AUTHZ-343), and the sentence of the refusal carries this reason. Empty: every package has a document.
	// Register refuses it on a format without package names; the kit's check 10 holds PackageDocumentPath to it.
	NoPackageDocument string
	// WholeIndex is true for a format whose clients install nothing without a signed index of the whole repository, which the format
	// does not filter by name (authorization.md Q-AUTHZ-457): Debian's dists/, RPM's repodata/, apk's APKINDEX. A caller whose read of
	// a repository of the format depends on the package reads no such index, so the policy API warns of a package pattern that narrows
	// the read of one (R-AUTHZ-045). False for a format whose clients read a document per package, or whose documents of many names
	// are filtered by name (formats.PathInfo.NameFiltered, Q-AUTHZ-456). Register refuses it on a format without package names.
	WholeIndex bool
	// PriorityMembers and PinsAndClaims say whether the format supports priority
	// members (R-REPO-022), pin rules and namespace claims (R-REPO-023).
	PriorityMembers bool
	PinsAndClaims   bool
	// VersionsFixed is true for a format in which a copy of an upstream's version under its name and number hides nothing of the upstream
	// (R-REPO-048, Q-REPO-233980). Three things hold then: the files of a published version never change under its number, a virtual
	// repository lists the versions of a name from all of its members, so the upstream's other versions stay beside the copy, and what it
	// says of the name as a whole (a tag, a mark of the package) is not taken from a copy. The shadowing check then leaves
	// out the remote a version is copied from, and a configuration change the names a local member holds only as such copies. False, the
	// default, has the remote asked: a format whose tags, branches or snapshots move (OCI, Composer, Maven), one whose virtual repository
	// takes a name whole from one member (Conda, CRAN, RubyGems), and one of which they are not shown. Register refuses it on a format
	// without claims, which the check does not run for.
	VersionsFixed bool
	// ChecksumSidecars is true for a format whose clients fetch and upload checksum files beside a file at its path plus .sha256,
	// .sha512, .sha1 or .md5 (storage.md R-STOR-010): the generic format, whose clients are curl and the build tools that deploy
	// raw files. Its protocol answers such a path, where no item has it, with the digest Quader computed of the file, and checks
	// an uploaded one against it (internal/sidecar); the kit's check 26 holds the format to it. A format whose clients read their
	// digests from its documents (npm, NuGet, OCI, Debian, Ansible) declares false, and a checksum file is then a path like any other.
	ChecksumSidecars bool
	// MatrixParameters is true for a format whose own address takes matrix parameters after the repository key, as /files/ does
	// (storage.md R-STOR-009): a PUT stores them as properties of what it stores, every other method ignores them, because the
	// format's build tools template a deploy URL with them and read the format's documents from the same URL during the deploy
	// (Maven, formats/maven.md Q-MVN-51). A format whose clients cannot put them there, or whose documents carry addresses built from
	// the request, declares false (storage.md R-STOR-009), and a key with ";" is then no key on its address.
	MatrixParameters bool
	// OwnershipDefault is the packageOwnership a local repository of the format
	// holds while its document does not set one (R-AUTHZ-018, Q-AUTHZ-2): enforce
	// or off. Empty for a format without package names, where ownership does not
	// apply (Q-AUTHZ-155).
	OwnershipDefault string
	// SettingsSchema is the JSON Schema 2020-12 of the format's settings member of the
	// repository document, the member named after the format (R-ARCH-008, R-REPO-004).
	// Nil for a format without settings. The root must be an object schema with
	// additionalProperties false; a property may name the classes it applies to in
	// x-quader-classes. [Entry.ValidateSettings] checks a document against it, and
	// GET /api/v1/formats serves it to the create form.
	SettingsSchema []byte
	// UpstreamEvidence are the members of the format's settings member that a remote's stored documents were checked with: the keys
	// its fill verifies the upstream's signatures by (Hex's hex.upstreamRootKeys, hex.upstreamPublicKey and hex.upstreamRepositoryName,
	// formats/hex.md Q-HEX-110). An update that changes one of them drops every metadata document of the remote and the rows its fill
	// wrote of them in the update's transaction, and invalidates its negative entries, so that the next request reads the upstream anew
	// and no answer checked with the old value is served, also not stale while the upstream cannot be reached
	// (repositories-and-proxy.md R-REPO-011, Q-REPO-720). The cached artifacts stay. Nil for a format whose remote checks nothing with
	// its settings, or that holds a stored document to the value now in force itself (Debian's, RPM's and apk's keys, Q-REPO-721).
	// Register refuses a name that is no member of SettingsSchema, and the list on a format without the class remote.
	UpstreamEvidence []string
	// NameScope are the members of the format's settings member from which its name server reads what a virtual repository serves of its
	// remote members (Debian's deb.suites, deb.components and deb.architectures, RPM's rpm.paths): each a list of strings, whose default in
	// SettingsSchema stands where a repository sets none. An update that adds an entry to one of them opens names of the remote members, so
	// the shadowing check asks about the names of the local members (repositories-and-proxy.md R-REPO-048, Q-REPO-205360). Nil for a format
	// whose virtual repositories serve a remote member whole. Register refuses a member the schema does not declare as a list of strings
	// with a default for the class virtual, one twice, and the list on a format without that class.
	NameScope []string
	// RefusedKeys are the repository keys the format's clients read as a part of its protocol, so that a repository of the format
	// cannot carry one: Conda's subdirs ("noarch", "linux-64"), which conda strips from the end of a channel URL (formats/conda.md
	// Q-CONDA-18). A repository of the format is not created with one: 422 reserved_name with RefusedKeysReason (R-REPO-002).
	// Register refuses an entry that is no repository key or one twice, keys without a reason or a reason without keys, and an
	// upstream preset whose id is one of them ([checkRefusedKeys]).
	RefusedKeys       []string
	RefusedKeysReason string
	// Bastion are the facts a Bastion reads of the format in the handshake's format table (bastion.md R-BAS-057,
	// R-BAS-058, ADR-238): the headers a cached answer replays besides the core's, and the status of a rate limit. The zero
	// value replays no header of the format's own and answers a rate limit 429. Register refuses facts that break the rules
	// of [BastionFacts].
	Bastion BastionFacts
}

// UpstreamPreset is one well-known public registry of a format's ecosystem (R-REPO-062, Q-REPO-320, Q-REPO-321).
type UpstreamPreset struct {
	// ID is stable and names the preset in the API: lower-case letters and digits with single hyphens between them
	// ("docker-hub", "ghcr").
	ID string
	// DisplayName is a product name, shown as it is and not translated ("Docker Hub", "GitHub (ghcr.io)").
	DisplayName string
	// URL is the upstream URL, written as R-REPO-024 normalizes it ("https://registry-1.docker.io/").
	URL string
	// ExtraHosts are the further hosts a repository of this upstream needs (R-REPO-024 extraHosts), with whether each
	// receives the repository's credential: a host of the registry's token service does (R-OCI-021, R-REPO-033).
	ExtraHosts []PresetHost
	// Default marks the format's default upstream; exactly one preset of a format has it.
	Default bool
	// Settings is the value of the format's settings member (the member of the repository document named after the format)
	// that a repository of this upstream needs, nil for none: the Debian and Ubuntu presets carry deb.upstreamKeys, the
	// archive keys of their archive (Q-REPO-379). Register validates it against the format's settings schema for a remote
	// repository. A create from the preset's URL that omits those members stores them, as it stores the preset's hosts, and
	// the well-known repository holds them as part of the product's address (R-REPO-062, R-REPO-069).
	Settings json.RawMessage
	// SettingDefaults are members of the format's settings member that are in effect for a remote of this upstream while it sets none of
	// its own, and that nothing stores: the directories of an apk tree (formats/alpine.md Q-APK-108070). They stand before the default the
	// settings schema declares ([Facts.DefaultList]). Register validates them as Settings and refuses a member both name.
	SettingDefaults json.RawMessage
	// CatalogueHosts are the hosts besides the upstream's that the upstream catalogue of a repository of this upstream reaches for a
	// search or a listing (remote-curation.md R-CUR-008, Q-CUR-15: Docker Hub's hub.docker.com, GitLab's gitlab.com API), with whether
	// each receives the repository's credential. A person never types such a host; a repository whose URL is no preset's has none.
	CatalogueHosts []PresetHost
	// AccountRaisesLimit marks an upstream whose vendor documents a higher request limit for a caller with an account: the
	// sentence of its limit offers an account where the repository sends none (Q-UI-1160). The number is not kept here; it has
	// changed before, and the upstream's own limit headers are in the limit's technical details.
	AccountRaisesLimit bool
	// ProbePath is the resource the upstream test of a repository whose URL is this preset's asks in place of the format's
	// [Facts.ProbePath], "" for the format's: a registry of the format that does not hold the format's probe resource (Google's Maven
	// repository holds no artifact of Maven Central, formats/maven.md Q-MVN-33), or does not answer it (registry.ollama.ai's /v2/,
	// Q-REPO-629; an Ubuntu archive's root, where the format has none, Q-REPO-630). Relative to the URL, as the format's.
	ProbePath string
	// DeliverOnly are the sections a remote on this preset delivers, nil for every path: patterns of the format's section rules
	// (remote-curation.md R-CUR-001). A create whose URL is the preset's and that names neither remote.delivery.mode nor
	// remote.delivery.allowSections stores the mode onlyAllowed and a rule `section <pattern> allow` for each, and the preset's
	// well-known repository is created with them; from then on they are an administrator's (R-REPO-062, R-REPO-069).
	// [formats.Register] refuses a pattern the matcher refuses, one whose first segment holds a wildcard, one twice, more than a
	// repository holds, and a preset whose connection test asks a path none of them delivers.
	DeliverOnly []string
	// Terms are the terms the provider attaches to the use of the registry, nil for none (R-REPO-062, formats/conda.md Q-CONDA-13):
	// a remote whose URL is on the preset's host is switched on, created or moved there only with the person's confirmation of them.
	Terms *PresetTerms
	// UpstreamRequestsPerMinute is the pace a remote on this preset's host starts with (limits.maxUpstreamRequestsPerMinute,
	// R-REPO-3270), 0 for none: a create or a replace whose URL is on the host and that omits the member stores it, and the well-known
	// repository holds it as part of the product's address. The presets of one host name the same one, since they share its turns.
	UpstreamRequestsPerMinute int
	// AnonymousRequestsPerHour is the ceiling of all anonymous callers together, upstreamRequestsPerHour, that a remote on this
	// preset's host starts with while it sends no credential (usage-and-limits.md R-LIM-015, Q-LIM-17251), 0 for none: the share of the
	// registry's allowance for an address without an account that callers without a sign-in may spend. The presets of one host name
	// the same one.
	AnonymousRequestsPerHour int
	// AsksContact marks a registry whose provider asks every client to name a contact address in its User-Agent, as Packagist does
	// (formats/composer.md R-COMPOSER-018): a remote on the preset's host sends it the installation's, once an administrator set one
	// (R-REPO-11280). It is set only for a provider whose documentation asks, since the address goes to whoever runs the registry. Its
	// URL is https, and the presets of one host all ask or none does.
	AsksContact bool
}

// MaxUpstreamRequestsPerMinute is the largest pace of a remote (R-REPO-3270); the smallest is 1.
const MaxUpstreamRequestsPerMinute = 60000

// PresetTerms are a provider's terms of a registry (R-REPO-062): where they are, what the note beside the preset says of them, and the
// version a confirmation names (termsAccepted).
type PresetTerms struct {
	// URL is the address of the provider's terms, an https URL.
	URL string
	// Note is the kind of note that says what the terms ask, one of the TermsNote constants: the UI words it, the API names it.
	Note string
	// Version names the terms a confirmation accepts: the date the provider published them, YYYY-MM-DD. A new version asks again.
	Version string
}

// TermsNoteAnaconda is the note of Anaconda's terms of service (formats/conda.md Q-CONDA-13): a paid plan for an organisation of more
// than 200 employees, and Anaconda's authorization for a mirror or a proxy.
const TermsNoteAnaconda = "anaconda"

// TermsNoteChocolatey is the note of Chocolatey's terms of use (formats/nuget.md Q-NUGET-225): from 1 January 2027 an organisation uses
// the community repository only through a repository that caches its packages, and its rate limits count against the installation's
// outgoing address.
const TermsNoteChocolatey = "chocolatey"

// TermsNoteOllama is the note of Ollama's terms of service (formats/ollama.md Q-OLL-65): Quader reads a model's tags from a page of
// ollama.com when a person looks the model up, and section 4 of the terms does not allow automated access without permission.
const TermsNoteOllama = "ollama"

// termsNotes are the kinds of note a preset's terms may name; each is worded by the UI (R-REPO-062).
var termsNotes = []string{TermsNoteAnaconda, TermsNoteChocolatey, TermsNoteOllama}

// BelowPath reports whether path is ProbeBelow with a value its place holder takes.
func (f Facts) BelowPath(path string) bool {
	before, after, ok := belowOf(f.ProbeBelow)
	value, ok1 := strings.CutPrefix(path, before)
	value, ok2 := strings.CutSuffix(value, after)
	if !ok || !ok1 || !ok2 || value == "" {
		return false
	}
	return f.ProbeBelowValue == "" || regexp.MustCompile(f.ProbeBelowValue).MatchString(value)
}

// belowOf splits a template of a probe below the URL at its one place holder, a word in angle brackets that stands for whole segments.
func belowOf(template string) (before, after string, ok bool) {
	at := belowHolder.FindAllStringIndex(template, 2)
	if len(at) != 1 {
		return "", "", false
	}
	before, after = template[:at[0][0]], template[at[0][1]:]
	return before, after, (before == "" || strings.HasSuffix(before, "/")) && strings.HasPrefix(after, "/") &&
		!strings.HasPrefix(before, "/") && !strings.ContainsAny(before+after, "<>")
}

// belowHolder is the place holder of ProbeBelow.
var belowHolder = regexp.MustCompile(`<[a-z]+>`)

// ProbePathOf is the resource the upstream test asks where the person names none (R-REPO-024): the one the format reads in its member of
// the settings, else ProbePathFor.
func (e Entry) ProbePathOf(normalizedURL string, settings json.RawMessage) string {
	if e.SettingsProbePath != nil {
		if p := e.SettingsProbePath(settings); p != "" {
			return p
		}
	}
	return e.ProbePathFor(normalizedURL)
}

// ProbePathFor is the resource the upstream test of a remote with the normalized URL asks (R-REPO-024): the probe path of the preset
// whose URL it is, where that preset names one, else the format's.
func (f Facts) ProbePathFor(normalizedURL string) string {
	if p, ok := f.PresetFor(normalizedURL); ok && p.ProbePath != "" {
		return p.ProbePath
	}
	return f.ProbePath
}

// PresetHost is one entry of a preset's ExtraHosts: a host pattern of R-REPO-024 and whether the repository's credential
// is sent to the hosts it matches.
type PresetHost struct {
	Pattern         string
	SendCredentials bool
}

// DefaultPreset returns the format's default upstream preset; ok is false for a format without presets.
func (f Facts) DefaultPreset() (UpstreamPreset, bool) {
	for _, p := range f.UpstreamPresets {
		if p.Default {
			return p, true
		}
	}
	return UpstreamPreset{}, false
}

// PresetFor returns the preset whose URL is url, which the caller passes normalized as R-REPO-024 stores it; ok is false
// when no preset of the format has that URL.
func (f Facts) PresetFor(url string) (UpstreamPreset, bool) {
	for _, p := range f.UpstreamPresets {
		if p.URL == url {
			return p, true
		}
	}
	return UpstreamPreset{}, false
}

// DefaultList is the list of strings in effect at a top-level member of the format's settings member for a remote that sets none there: the
// one of the preset whose URL same reports ([UpstreamPreset.SettingDefaults]), else the default SettingsSchema declares, nil without one.
func (f Facts) DefaultList(member string, same func(presetURL string) bool) []string {
	for _, p := range f.UpstreamPresets {
		var defaults map[string]json.RawMessage
		var list []string
		if len(p.SettingDefaults) > 0 && same(p.URL) && json.Unmarshal(p.SettingDefaults, &defaults) == nil &&
			json.Unmarshal(defaults[member], &list) == nil && len(list) > 0 {
			return list
		}
	}
	var schema struct {
		Properties map[string]struct {
			Default json.RawMessage `json:"default"`
		} `json:"properties"`
	}
	var list []string
	if json.Unmarshal(f.SettingsSchema, &schema) != nil || json.Unmarshal(schema.Properties[member].Default, &list) != nil {
		return nil
	}
	return list
}

// PresetPace is the pace of the format's presets on the host of url (UpstreamPreset.UpstreamRequestsPerMinute), 0 for a host without one.
func (f Facts) PresetPace(url string) int { return f.presetOnHost(url).UpstreamRequestsPerMinute }

// PresetAnonymousCeiling is the ceiling the format's presets on the host of url start a remote without a credential with
// (UpstreamPreset.AnonymousRequestsPerHour), 0 for a host without one.
func (f Facts) PresetAnonymousCeiling(url string) int {
	return f.presetOnHost(url).AnonymousRequestsPerHour
}

// PresetAsksContact reports whether url is an https URL on the host of a preset whose provider asks every client for a contact address
// (UpstreamPreset.AsksContact).
func (f Facts) PresetAsksContact(url string) bool {
	u, err := neturl.Parse(url)
	return err == nil && strings.EqualFold(u.Scheme, "https") && f.presetOnHost(url).AsksContact
}

// presetOnHost is the format's first preset on the host of url, the zero value for a host of none.
func (f Facts) presetOnHost(url string) UpstreamPreset {
	host := hostOf(url)
	for _, p := range f.UpstreamPresets {
		if host != "" && hostOf(p.URL) == host {
			return p
		}
	}
	return UpstreamPreset{}
}

// The values of OwnershipDefault (R-AUTHZ-018 packageOwnership).
const (
	OwnershipEnforce = "enforce"
	OwnershipOff     = "off"
)

// ServedAtFiles reports whether the format's protocol is /files/ itself ([FilesBasePath]): the raw handler hands a file's read of its
// remote and virtual repositories to the format's routes, and the dispatcher mounts no prefix for it (architecture.md Q-ARCH-1172).
func (f Facts) ServedAtFiles() bool { return f.ProtocolBasePath == FilesBasePath }

// Supports reports whether the format accepts the class.
func (f Facts) Supports(c Class) bool {
	for _, k := range f.Classes {
		if k == c {
			return true
		}
	}
	return false
}

// Names is the one package-name rule of a format (R-REPO-003 "its package-name
// normalization", R-AUTHZ-005). Grants, token scopes, exposure rules, claims and
// repository patterns fold a name and a pattern with the same function, so what
// a name is compared as never differs between two features.
type Names interface {
	// Normalize returns the normalized name; ok is false for a string that is no
	// name of the format. It implements the widest rule the format accepts anywhere
	// (a remote repository may serve names a local one would refuse), so that !ok
	// means "no repository of the format holds or may be asked for this string":
	// routing then refuses the name instead of looking up its spelling as written,
	// which would miss a claim or a pin rule on the folded form and fail open. A
	// rule only local repositories apply is checked in Inspect. It is idempotent and
	// leaves the pattern characters * ? [ ] { } , ! and \ unchanged, so a pattern is
	// folded with the function that folds a name.
	Normalize(name string) (norm string, ok bool)
}

// NameFold is the key under which a local repository of a format holds one spelling of a name, for a format whose [Names] tells apart
// spellings its local repositories do not hold beside each other (R-AUTHZ-018 rule 1): Rack and rack of RubyGems. Package ownership decides
// by it who starts a name. Routing, grants and rules compare names with [Names] alone.
type NameFold struct {
	// Key returns the key of a normalized name. It is idempotent, leaves * unchanged and, unless Exact is set, folds a name character by
	// character, so that the key of a prefix is the prefix of the key.
	Key func(name string) string
	// Exact says that the key drops characters (npm's separators): a pattern with * is compared as written, since its key would cover names
	// it does not mean.
	Exact bool
}

// VersionCanon is the canonical form of a version of a format (remote-curation.md R-CUR-006): the form a delivery rule stores and the
// form the rules' decision folds what it is asked into, so that two spellings of one version meet (NuGet's 1.0 and 1.0.0). Every format
// with the class remote declares one beside its [Names].
type VersionCanon interface {
	// Canonical returns the canonical form of version; ok is false for a string that is no version of the format (422
	// invalid_version). It is idempotent.
	Canonical(version string) (canonical string, ok bool)
}

// VersionOrder is a format's order of versions (api-and-ui.md R-API-029): the part of its view adapter that orders, which
// formats.CatalogEntry hands over. The range of a package's allow is compared by it (remote-curation.md R-CUR-026, Q-CUR-221), in the
// rules' store, the replica's compiled rule set and the replay of a restore, none of which may import the format registry.
type VersionOrder interface {
	// Compare orders two versions by the format's precedence: negative when a is older than b.
	Compare(a, b string) int
	// SortKey is the stored sort key of a version; its first byte is the class of internal/formats/versionkey.
	SortKey(version string) []byte
}

// Versioning is what the decision point compiles a format's rules with (R-EP-012,
// R-EP-018): the format's range syntax, from its exposure adapter, and its notion of
// a pre-release, from its view adapter beside its order of versions (api-and-ui.md
// Q-API-433), so the screens and the rules never disagree on a version.
type Versioning interface {
	// ValidateRange checks one range in the format's native syntax.
	ValidateRange(expr string) error
	// Prerelease reports whether a normalized version is a pre-release; ok is
	// false for a string that is not a version of the format.
	Prerelease(version string) (pre, ok bool)
	// InRange reports whether a normalized version lies in a validated range.
	InRange(version, expr string) bool
}

// Exposure says what exposure rules may narrow for the repositories of one
// format (R-EP-012, R-EP-018). The zero value is a format without exposure
// support: an endpoint with exposure rules exposes nothing of it and a rule for
// one of its repositories is refused (fail closed).
type Exposure struct {
	Exposable bool
	// Packages, Versions and Tags say whether the format has package names,
	// versions and tags; a rule that narrows a dimension the format lacks is
	// refused with 422 and the reason not_for_kind.
	Packages, Versions, Tags bool
	// Versioning parses versions and ranges; required when Versions is true.
	Versioning Versioning
	// Whole names the classes whose repositories an endpoint exposes whole, each
	// with the reason: a rule on one may not narrow packages, versions, tags or
	// paths (endpoints.md Q-EP-115).
	Whole map[Class]string
	// Documents says that the format cuts every document without a package to the
	// endpoint's view: the ceiling decides a path without a package on the
	// repository, exposed when an enabled rule of it is (endpoints.md Q-EP-115).
	Documents bool
	// RepositoryPaths reports whether a path without a package is an answer for
	// the repository as a whole that names nothing it holds (Go's relayed
	// checksum database): the ceiling decides it on the repository, as it decides
	// a cut document (endpoints.md Q-EP-118), and a grant, a token scope and a CI
	// mapping's grant match it as the repository-level coordinate
	// (authorization.md Q-AUTHZ-460). Nil: no such path.
	RepositoryPaths func(path string) bool
	// VersionCanon is the form of a version the format asks the rules about, where
	// it is not [Entry.VersionCanon] ([Entry.RuleVersions]).
	VersionCanon VersionCanon
}

// RuleVersions is the form in which an exposure rule names a version of the format (endpoints.md Q-EP-69): the exposure's own, else the
// format's canonical form; nil for a format without either.
func (e Entry) RuleVersions() VersionCanon {
	if e.Exposure.VersionCanon != nil {
		return e.Exposure.VersionCanon
	}
	return e.VersionCanon
}

// narrows reports whether the exposure declares a dimension a rule narrows or a
// path the ceiling decides on the repository.
func (x Exposure) narrows() bool {
	return x.Packages || x.Versions || x.Tags || len(x.Whole) > 0 || x.Documents || x.RepositoryPaths != nil || x.VersionCanon != nil
}

// Rewrite is one rule of a rewrite of a name: Pattern is a regular expression anchored at both ends that Go's regexp and PostgreSQL
// read alike (repository.Regexp), Replacement the text that replaces the match, with \1 to \9 for the pattern's groups as
// PostgreSQL's regexp_replace takes them.
type Rewrite struct {
	Pattern, Replacement string
}

// Entry is one format in the catalog.
type Entry struct {
	Facts
	// Names is nil exactly when the format has no package names.
	Names Names
	// Fold is the key of a name's spellings in a local repository; nil for a format whose local repositories hold each name Names tells
	// apart.
	Fold *NameFold
	// VersionCanon is the format's canonical form of a version (R-CUR-006); nil for a format without the class remote.
	VersionCanon VersionCanon
	// VersionOrder is the format's order of versions, its view adapter's (R-API-029); nil for a format without one, whose package's
	// allow takes no range of versions (R-CUR-026, Q-CUR-221). formats.CatalogEntry derives it.
	VersionOrder VersionOrder
	// DocumentPath returns the canonical path of the package document of a normalized name, the format's
	// PackageDocumentPath (R-REPO-029); ok is false for a string the format takes for no name. formats.Register
	// derives it for a format with package names. The decision point decides a question about a package as a whole
	// (a listing row, the ownership of a name, a check of the caller) on that path, so that path patterns apply to
	// it as they apply to the protocol's package document (R-AUTHZ-005, Q-AUTHZ-250). Nil: such a question carries
	// no path, and a grant with path patterns does not match it (fail closed).
	DocumentPath func(name string) (path string, ok bool)
	// DocumentRewrite is DocumentPath as data a statement of the database applies (api-and-ui.md Q-API-165): the first rule whose
	// pattern matches a normalized name gives its document's path; no rule matching is no path. formats.Register derives it from the
	// format's optional formats.DocumentRewriter, and the conformance kit holds it to PackageDocumentPath on the sample names. Nil:
	// a listing whose readers have path patterns decides the rows of the format's repositories in Go.
	DocumentRewrite []Rewrite
	// InPackage reports whether a path pattern names only paths inside a package - npm's "<name>/-/…", NuGet's
	// "<id>/<version>/…", OCI's "<name>/_tags/…" - and the package of the first such path; formats.Register derives it
	// for a format with package names from the format's Classify and PackageDocumentPath. Path patterns name packages
	// and folders, never a version or a file of one (R-AUTHZ-005, Q-AUTHZ-255): the writers of grants, token scopes, CI
	// inline grants and exposure rules refuse such a pattern where it covers a repository of the format. Nil: the format
	// has no packages, and every pattern names folders.
	InPackage func(pattern string) (pkg string, inside bool)
	// Spellings returns the canonical spelling of a package name in a remote repository whose upstream is upstreamURL and the other
	// spelling of the same package, "" when the name has one: OCI on Docker Hub without a namespace prefix, where `nginx` and
	// `library/nginx` are one image whose name is `library/nginx` (formats/oci.md Q-OCI-279). formats.Register derives it from the
	// format's SourceSpeller. The repository model folds a delivery rule into the canonical spelling and matches the mirror's scope and
	// a claim on both; the decision point matches a pattern of a grant, a token scope or an exposure rule on both. A rule of a
	// virtual repository is read in the names of the member it decides (Q-OCI-29060). Nil: every name has one spelling.
	Spellings func(upstreamURL, name string) (canonical, other string)
	// SpellingRewrite is the other spelling of Spellings as data a statement of the database applies (Q-API-165): the first rule
	// whose pattern matches a name gives its other spelling, no rule matching is none. formats.Register derives it from the format's
	// NameSpeller. Nil where Spellings is nil.
	SpellingRewrite func(upstreamURL string) []Rewrite
	Exposure        Exposure
	// Ecosystem is the OSV ecosystem name of the format's vulnerability adapter (R-VULN-009), "" for a format without
	// one. formats.Register derives it; the repository model reads it to refuse the member `vulnerabilities` where it
	// does not apply (R-VULN-002), and the scanning derives the ecosystems it syncs from the entries that have one
	// (R-VULN-003).
	Ecosystem string
	// Ecosystems are every OSV ecosystem a repository of the format can be matched in, Ecosystem first; nil for a format without the
	// adapter. formats.Register derives it; the scanning imports each with the format's adapter (R-VULN-003, ADR-714).
	Ecosystems []string
	// RepositoryEcosystem names the ecosystem of one repository of the format, by its class, a remote's upstream URL and its stored
	// document, "" for none, and whether its settings name it: the format's optional formats.RepositoryEcosystems (RPM's repositories of
	// Rocky Linux, AlmaLinux and openSUSE, formats/rpm.md R-RPM-027). Nil: every repository that stores packages is matched in Ecosystem.
	// Read it through EcosystemOf.
	RepositoryEcosystem func(class Class, upstreamURL string, document []byte) (ecosystem string, named bool)
	// ImageEcosystem is the ecosystem of a format whose content the image scanning reads (R-VULN-033), "" for any other: its repositories
	// have the scanning, and nothing matches them by name.
	ImageEcosystem string
	// PropertyPrefix is the format's property namespace, the descriptor's PropertyPrefix ("npm."), "" for a format without one.
	// formats.Register derives it; the properties of items read it to refuse a client's key below it (storage.md R-STOR-020, ADR-335):
	// the format replaces its keys there on its next write of the item, and a client must not state a fact the format states.
	PropertyPrefix string
	// FileProperties are the descriptor's keys below PropertyPrefix that describe one file of a version and not the version; a version's
	// properties, its lead file's, leave them out in the UI (storage.md R-STOR-020, api-and-ui.md Q-UI-2065).
	FileProperties []string
	// Mirror is true for a format whose remote adapter can discover the packages of its upstream (the optional mirror
	// interface, repositories-and-proxy.md R-REPO-050, ADR-152). formats.Register derives it; the repository model reads
	// it to refuse remote.mode mirror where it is false.
	Mirror bool
	// ClientDigest is true for a format with at least one route whose clients check a digest themselves (Route.ClientDigest.Checks,
	// storage.md R-STOR-071): the only formats whose downloads a signed link of the object store can serve. formats.Register
	// derives it; the repository model reads it to refuse storage.downloadLinks where it is false (R-STOR-014).
	ClientDigest bool
	// Hint reads the answer the upstream test of a remote repository received for its probe and names what it says of the address,
	// where the format's clients have a documented root that is often mistyped (R-REPO-024, ADR-329): a website or a page where the
	// API should answer. formats.Register derives it from the remote adapter's optional formats.ProbeHinter. Nil: the format adds
	// nothing to the test.
	Hint func(ProbeAnswer) (ProbeHint, bool)
	// ProbeFacts names what an answer of 2xx that Hint passed says of the upstream, facts of the stage Format (R-UI-288): Composer's
	// packages.json, where it puts the packages' documents and the search. formats.Register derives it from the adapter's optional
	// formats.ProbeNamer. Nil: the stage names no more than the answer.
	ProbeFacts func(ProbeAnswer) []ProbeFact
	// SettingsProbePath is the resource the format's member of the remote's settings names for the probe, "" for none: the release of the
	// first suite a Debian mirror keeps (formats/debian.md Q-DEB-76160). It goes before a preset's and the format's ProbePath.
	// formats.Register derives it from the remote adapter's optional formats.ProbePather. Nil: the settings name none.
	SettingsProbePath func(settings json.RawMessage) string
	// ProbePaths are the resources the probe asks one after the other, for a format whose upstream names no one place that every remote of
	// it has: the indexes of the directories an apk remote's settings name (formats/alpine.md Q-APK-108080). They stand in place of
	// ProbePathOf and ProbeFallbackPath. An answer of 404 or 410 and a refusal of the path go on to the next one; the first other answer is
	// the probe's, and where there is none the first one's is. formats.Register derives it from the remote adapter's optional
	// formats.ProbeCandidates. Nil, and an empty list: the one probe path.
	ProbePaths func(normalizedURL string, settings json.RawMessage) []string
	// Verify judges the whole answer of the upstream test's probe with the format's member of the remote's settings, after the stage
	// Format: a stage Signature of the test (R-REPO-024, Q-ARCH-1335), where the format's remote verifies what it fetches with keys of
	// its settings (Alpine's signed index, formats/alpine.md R-APK-017). formats.Register derives it from the remote adapter's optional
	// formats.ProbeVerifier; VerifyBodyBytes bounds the body it reads. Nil: the test has no such stage.
	Verify          func(a ProbeAnswer, settings json.RawMessage) ProbeVerdict
	VerifyBodyBytes int64
	// VerifySignatureSuffix names the detached signature the upstream signs the probe's file with, beside it: the stage Signature also
	// asks the probe's address with this suffix and hands Verify the answer as ProbeAnswer.Signature (RPM's ".asc" of repomd.xml,
	// formats/rpm.md R-RPM-018, Q-ARCH-1339). formats.Register derives it from the verifier's optional formats.ProbeSignatureFile; ""
	// asks nothing more.
	VerifySignatureSuffix string
	// VerifyKeySuffix names the key file the upstream publishes beside the probe's file, which the stage Signature asks after the
	// signature where VerifyWantsKey says so, and hands Verify as ProbeAnswer.Key (RPM's ".key" of repomd.xml, formats/rpm.md R-RPM-018,
	// repositories-and-proxy.md Q-REPO-678). formats.Register derives both from the verifier's optional formats.ProbeKeyFile; "" asks
	// nothing.
	VerifyKeySuffix string
	VerifyWantsKey  func(a ProbeAnswer, settings json.RawMessage) bool
	// Stages are the format's own stages of the upstream test, after Format and Signature, where the probe's answer alone does not show
	// that a remote of the address works (api-and-ui.md R-UI-288; CRAN's index read whole and counted, then one package file fetched and
	// held to its entry's sum, architecture.md Q-ARCH-1462). Each runs with Stage once the stages before it passed; StageBodyBytes bounds
	// the probe's body they are handed, beyond the 64 KiB of the stage Format; 0 hands them those 64 KiB, however long the answer is.
	// formats.Register derives them from the remote adapter's optional formats.ProbeStager. Nil: the test has none.
	Stages         []string
	StageBodyBytes int64
	Stage          func(ctx context.Context, name string, r ProbeRun) ProbeVerdict

	// settings is the compiled SettingsSchema, filled by Register.
	settings *settingsSchema
	// scope holds the default of each member of NameScope, filled by Register.
	scope Scope
}

// ProbeAnswer is the answer the upstream test received for its probe (R-REPO-024): any status, the registry's Bearer challenge
// included.
type ProbeAnswer struct {
	// Address is the address the probe asked, without its query and user information (the fact request of the test's stage HTTP).
	Address     string
	Status      int
	ContentType string
	// Header is the answer's header, as the upstream sent it (a Conan remote names its capabilities in X-Conan-Server-Capabilities,
	// formats/conan.md R-CONAN-020, architecture.md Q-ARCH-1406); nil where the test has none to hand. A hint reads it and never
	// repeats it.
	Header http.Header
	// Body is the start of the answer's body, at most 64 KiB, the bound of every answer the test reads; Cut is true when the
	// answer held more.
	Body []byte
	Cut  bool
	// Signature is the answer for the detached signature beside the probe's file (the entry's VerifySignatureSuffix), any status, for a
	// Verify whose entry names one; nil otherwise.
	Signature *ProbeAnswer
	// Key is the answer for the key file beside the probe's file (the entry's VerifyKeySuffix), any status, for a Verify whose entry
	// names one and wants it for this answer; nil otherwise.
	Key *ProbeAnswer
	// MayReach says whether the repository tested may fetch from an address: the upstream's own host or one of its extra hosts, and never
	// plain http from an https upstream, the rule every fetch of the remote keeps (R-REPO-024 extraHosts). The stage Format and a format's own
	// stages get it, so a format whose answer names where the remote fetches its files beyond the upstream's URL (a pub listing's archive_url,
	// formats/pub.md R-PUB-017) fails the stage for a host the repository cannot reach (architecture.md Q-ARCH-1384); nil where no
	// repository's rule is known, which checks nothing.
	MayReach func(*neturl.URL) bool
	// Charge charges n bytes a Verify is about to hold of the Body, what it inflates and decodes, to the replica's memory guard; the test
	// gives them back once Verify returned. Verify stops at its error, which fails the stage in place of the verdict (ADR-939). Nil
	// charges nobody. The Body itself is charged by the test.
	Charge func(n int64) error
	// Reached is the address the answer came from after the redirects the client followed, as Address names one; "" where no redirect
	// was followed. A format's stage names the host a file is served from by it (architecture.md Q-ARCH-1462).
	Reached string
}

// ProbeRun is what a format's own stage of the upstream test is handed (Entry.Stages): the probe's answer, its Body up to the entry's
// StageBodyBytes, or its first 64 KiB and Cut beyond where that is 0; what the format's stage before it handed on (ProbeVerdict.Carry),
// nil for the first; the settings; Fetch and Ask.
type ProbeRun struct {
	Answer ProbeAnswer
	Carry  any
	// Settings is the format's member of the repository document the test is of, as the form holds it before it is saved, nil without
	// one: a stage that verifies what its upstream signed reads the keys here, as Entry.Verify does (architecture.md Q-ARCH-1492).
	Settings json.RawMessage
	// Upstream is the upstream URL tested, normalized, as the entry's ProbePaths gets it.
	Upstream string
	// Tried are the resources of the entry's ProbePaths the probe asked, in order, the last the one whose Answer this is; nil for a format
	// without them and for a test of a file a person named.
	Tried []ProbeTry
	// Fetch sends GET <upstream URL><rel> through the test's client, as every request of the test, with the query after rel's "?" where it
	// has one, as a probe path's (ProbePath): the repository's credential, the egress, TLS and redirect rules. The whole body streams to body (nil reads it to its end), bounded by the test's time and by the
	// stage's bytes; the answer keeps its first 64 KiB. The stage names the request and its status, and a failure of the stage shows the
	// exchange. A request that fails, or whose body is not read to its end, is the error.
	Fetch func(ctx context.Context, rel string, body io.Writer) (ProbeAnswer, error)
	// Ask sends GET <u> to an address the remote reads on a host beside its upstream URL's (RubyGems' compact index, formats/rubygems.md
	// R-GEMS-018, architecture.md Q-ARCH-33800), through the test's client as Fetch does, and reads the first 64 KiB of the answer alone;
	// Cut says there was more. The host is held to the rule every fetch of the remote keeps (ProbeAnswer.MayReach) before anything is
	// sent: a host the repository may not reach is the error. The stage names the request and its status, and a failure of the stage shows
	// the exchange.
	Ask func(ctx context.Context, u *neturl.URL) (ProbeAnswer, error)
}

// ProbeTry is one resource a probe asked before it had its answer (Entry.ProbePaths), relative to the upstream URL. Refused says that the
// answer refused the path (errs.ForbidsPath).
type ProbeTry struct {
	Path    string
	Status  int
	Refused bool
}

// WebPage reports whether the answer is a page for a browser: its media type is text/html or application/xhtml+xml, or, without a
// media type, its body sniffs as HTML. No API of a format answers its clients with one.
func (a ProbeAnswer) WebPage() bool {
	if a.ContentType == "" {
		return strings.HasPrefix(http.DetectContentType(a.Body), "text/html")
	}
	t, _, err := mime.ParseMediaType(a.ContentType)
	return err == nil && (t == "text/html" || t == "application/xhtml+xml")
}

// ProbeHint is what a format says of a probe's answer: a stable code that a screen says in its language, and the English sentence,
// which names the address. It never repeats the answer's body.
type ProbeHint struct {
	Code    string
	Message string
}

// ProbeVerdict is what a format's Verify says of a probe's answer: the facts it learned and, for a failure, a stable code and the
// English sentence. Code "" passes the stage.
type ProbeVerdict struct {
	Facts   []ProbeFact
	Code    string
	Message string
	// Offer is a value the test offers for a setting of the format's member, nil for none (Q-REPO-678): the key the upstream publishes
	// beside its signature or the keys Quader ships, for a remote without keys or with expired ones, or the keys a remote has with the one its upstream signs with (Q-VSX-9663).
	Offer *ProbeOffer
	// Carry is what a format's own stage hands the next one (Entry.Stages): what it read, so that the next does not read it again.
	Carry any
	// Err is the failure of a request a format's own stage sent through ProbeRun.Fetch, which fails the stage as the test words a failed
	// request of its own (a timeout, a refused redirect); nil for none.
	Err error
}

// ProbeOffer is a value the upstream test offers for a setting the form holds empty, or one the test found wanting: Setting is its JSON pointer in the repository
// document, inside the format's member (/rpm/upstreamKeys); Value the value to put there; Facts what a person compares before taking it
// (a key's user ID, its fingerprint, its creation date). Only a person's act puts the value in the field (Q-RPM-95).
//
// For a setting that is a list, Values holds the entries and Value is "".
type ProbeOffer struct {
	Setting string
	Value   string
	Values  []string
	Facts   []ProbeFact
}

// ProbeFact is a fact of a stage: a name and a value that is data.
type ProbeFact struct {
	Name  string
	Value string
}

// Registry holds the formats of one process or one test. It is safe for
// concurrent use.
type Registry struct {
	mu     sync.RWMutex
	by     map[ID]Entry
	frozen bool
}

// EcosystemOf is the OSV ecosystem a repository of the format is matched in (vulnerability-scanning.md R-VULN-009, ADR-714): "" for a
// virtual repository, for a format without the adapter and for a repository RepositoryEcosystem matches in none. upstreamURL is a
// remote's upstream, "" for another class, document the repository's stored document. named says that the repository's settings name it.
func (e Entry) EcosystemOf(class Class, upstreamURL string, document []byte) (ecosystem string, named bool) {
	switch {
	case class == Virtual || e.Ecosystem == "":
		return "", false
	case e.RepositoryEcosystem != nil:
		return e.RepositoryEcosystem(class, upstreamURL, document)
	}
	return e.Ecosystem, false
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{by: map[ID]Entry{}} }

var process = NewRegistry()

// Default returns the registry of the process: formats.Register fills it at
// start-up (internal/formats/all).
func Default() *Registry { return process }

// Or returns r, or [Default] for nil: the rule every consumer of a registry
// applies to an option it was not given.
func Or(r *Registry) *Registry {
	if r == nil {
		return process
	}
	return r
}

// Register adds a format. It panics on a programming error: an invalid or
// reserved ID, a duplicate, no class or a class twice, no layout, a pattern
// subject that is neither name nor path, package names without a [Names] (or a
// [Names] without package names), exposure of versions without [Versioning],
// exposure dimensions of a format that is not exposable, upstream presets that
// break the rules of [Facts.UpstreamPresets], Bastion facts that break the rules of
// [BastionFacts], a settings schema that does not compile or is no object schema
// that refuses unknown members, or a registration after [Registry.Freeze].
func (r *Registry) Register(e Entry) {
	if err := check(e); err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	var compiled *settingsSchema
	if len(e.SettingsSchema) > 0 {
		var err error
		if compiled, err = compileSettings(e.ID, e.SettingsSchema); err != nil {
			panic(fmt.Sprintf("catalog: %v", err))
		}
	}
	if err := checkPresetSettings(Entry{Facts: e.Facts, settings: compiled}); err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	if err := checkUpstreamEvidence(e.Facts); err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	scope, err := nameScopeDefaults(e.Facts)
	if err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		panic(fmt.Sprintf("catalog: %q is registered after the registry was frozen", e.ID))
	}
	if _, dup := r.by[e.ID]; dup {
		panic(fmt.Sprintf("catalog: %q is registered twice", e.ID))
	}
	if err := r.checkPresetIDsFree(e.Facts); err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	if e.RegistryRoot {
		for id, other := range r.by {
			if other.RegistryRoot {
				panic(fmt.Sprintf("catalog: %q declares the registry root, which %q already holds (R-OCI-001)", e.ID, id))
			}
		}
	}
	for _, p := range e.BoundPaths {
		for id, other := range r.by {
			if slices.Contains(other.BoundPaths, p) {
				panic(fmt.Sprintf("catalog: %q declares the bound path %q, which %q already declares: a path serves one format (Q-EP-102)", e.ID, p, id))
			}
		}
	}
	e.Classes = append([]Class(nil), e.Classes...)
	e.BoundPaths = slices.Clone(e.BoundPaths)
	e.RefusedKeys = slices.Clone(e.RefusedKeys)
	e.UpstreamEvidence = slices.Clone(e.UpstreamEvidence)
	e.NameScope = slices.Clone(e.NameScope)
	e.UpstreamPresets = clonePresets(e.UpstreamPresets)
	e.Bastion.ReplayHeaders = slices.Clone(e.Bastion.ReplayHeaders)
	e.Bastion.ReadWithBody = slices.Clone(e.Bastion.ReadWithBody)
	e.Bastion.PairedDocuments = slices.Clone(e.Bastion.PairedDocuments)
	e.settings, e.scope = compiled, scope
	r.by[e.ID] = e
}

// ReservedPresetIDs are the ids no upstream preset may take, because a preset's id is the key of a repository of the project
// upstream (R-REPO-062, R-REPO-066, Q-REPO-387): the reserved repository keys of R-REPO-002 (repository.ReservedKeys), the
// literal sub-paths of /api/v1/upstream-repositories and the keys of the product's system repositories (wellknown.ReservedKeys).
// The catalog is a leaf and imports neither; the test of internal/wellknown holds the three lists together.
func ReservedPresetIDs() []string {
	return []string{
		"batch-create", "batch-update", "batch-get", "batch-delete", "quick-setup", // R-REPO-002
		"switch-on-all", "set-visibility", // R-REPO-073
		"scanner-trivy", // R-REPO-070
		"scanner-grype", // R-REPO-070, R-VULN-057
		"clamav",        // R-REPO-075
	}
}

// checkPresetIDsFree refuses a preset whose id another registered format's preset has (Q-REPO-387): in the project upstream
// both would be one repository key. The caller holds the lock.
func (r *Registry) checkPresetIDsFree(f Facts) error {
	for _, p := range f.UpstreamPresets {
		for id, other := range r.by {
			if slices.ContainsFunc(other.UpstreamPresets, func(o UpstreamPreset) bool { return o.ID == p.ID }) {
				return fmt.Errorf("%q has the upstream preset %q, which %q has: a preset's id is a repository key of the project upstream (Q-REPO-387)", f.ID, p.ID, id)
			}
		}
	}
	return nil
}

// checkPresetSettings refuses a preset whose settings the format's schema refuses for a remote repository (R-REPO-062).
func checkPresetSettings(e Entry) error {
	for _, p := range e.UpstreamPresets {
		var members [2]map[string]json.RawMessage
		for i, raw := range []json.RawMessage{p.Settings, p.SettingDefaults} {
			if len(raw) == 0 {
				continue
			}
			if v := e.ValidateSettings(Remote, raw); len(v) > 0 {
				return fmt.Errorf("%q: the settings of the upstream preset %q do not validate: %s %s", e.ID, p.ID, v[0].Pointer, v[0].Detail)
			}
			if err := json.Unmarshal(raw, &members[i]); err != nil {
				return fmt.Errorf("%q: the settings of the upstream preset %q are no object: %w", e.ID, p.ID, err)
			}
		}
		for name := range members[0] {
			if _, both := members[1][name]; both {
				return fmt.Errorf("%q: the upstream preset %q stores the setting %q and names a default of it", e.ID, p.ID, name)
			}
		}
	}
	return nil
}

// clonePresets copies the presets, so that the registry holds what was registered whatever the caller does with its slices.
func clonePresets(in []UpstreamPreset) []UpstreamPreset {
	if in == nil {
		return nil
	}
	out := make([]UpstreamPreset, len(in))
	for i, p := range in {
		p.ExtraHosts = slices.Clone(p.ExtraHosts)
		p.CatalogueHosts = slices.Clone(p.CatalogueHosts)
		p.Settings = slices.Clone(p.Settings)
		p.SettingDefaults = slices.Clone(p.SettingDefaults)
		p.DeliverOnly = slices.Clone(p.DeliverOnly)
		out[i] = p
	}
	return out
}

func check(e Entry) error {
	switch {
	case !qname.ValidFormat(string(e.ID)):
		return fmt.Errorf("invalid or reserved format ID %q", e.ID)
	case len(e.Classes) == 0:
		return fmt.Errorf("%q supports no class", e.ID)
	case e.Layout == "":
		return fmt.Errorf("%q has no layout", e.ID)
	case e.PatternSubject != SubjectName && e.PatternSubject != SubjectPath:
		return fmt.Errorf("%q has pattern subject %q", e.ID, e.PatternSubject)
	case e.OwnershipDefault != "" && e.OwnershipDefault != OwnershipEnforce && e.OwnershipDefault != OwnershipOff:
		return fmt.Errorf("%q has the ownership default %q", e.ID, e.OwnershipDefault)
	case e.OwnershipDefault != "" && !e.PackageNames:
		return fmt.Errorf("%q has an ownership default and no package names", e.ID)
	case e.RegistryRoot && e.ProtocolBasePath != RegistryRootBasePath:
		return fmt.Errorf("%q declares the registry root and has protocol base path %q, not %q", e.ID, e.ProtocolBasePath, RegistryRootBasePath)
	case e.Exposure.Versions && e.Exposure.Versioning == nil:
		return fmt.Errorf("%q exposes versions and has no versioning", e.ID)
	case e.Exposure.Versions && e.PrereleaseFlag != "":
		return fmt.Errorf("%q exposes versions and flags pre-releases by its data, which the exposure rules cannot read (Q-VSX-116)", e.ID)
	case !e.Exposure.Exposable && e.Exposure.narrows():
		return fmt.Errorf("%q narrows exposure dimensions and is not exposable", e.ID)
	case e.SystemOnly && (e.Supports(Remote) || e.Supports(Virtual)):
		return fmt.Errorf("%q is system only and declares the class remote or virtual: only the product writes its repository (R-CLAMAV-001)", e.ID)
	}
	names := func(Facts) error { return checkNames(e) }
	signature := func(Facts) error { return checkSignatureSuffix(e) }
	stages := func(Facts) error { return checkStages(e) }
	for _, checkFacts := range []func(Facts) error{names, checkRemoteFacts, checkPresets, checkBastion, checkBoundPaths, checkRefusedKeys, checkVersionsFixed, signature, stages} {
		if err := checkFacts(e.Facts); err != nil {
			return err
		}
	}
	seen := map[Class]bool{}
	for _, c := range e.Classes {
		if !c.Valid() || seen[c] {
			return fmt.Errorf("%q lists class %q invalidly", e.ID, c)
		}
		seen[c] = true
	}
	return nil
}

// checkNames refuses a format whose name rule does not fit its package names, and a fold of names without what it folds by.
func checkNames(e Entry) error {
	switch {
	case e.PackageNames && e.Names == nil:
		return fmt.Errorf("%q has package names and no name rule", e.ID)
	case !e.PackageNames && e.Names != nil:
		return fmt.Errorf("%q has a name rule and no package names", e.ID)
	case e.Fold != nil && (e.Fold.Key == nil || e.Names == nil || !e.Supports(Local)):
		return fmt.Errorf("%q has a name fold without a key, a name rule or the class local", e.ID)
	}
	return nil
}

// checkVersionsFixed refuses fixed versions of a format without package names and claims, which the shadowing check does not run for.
func checkVersionsFixed(f Facts) error {
	if f.VersionsFixed && (!f.PackageNames || !f.PinsAndClaims) {
		return fmt.Errorf("%q declares fixed versions and has no package names with claims, which the shadowing check needs (R-REPO-048)", f.ID)
	}
	return nil
}

// testStages are the stages of the upstream test that are not a format's own: the connection's and the engine's.
var testStages = []string{"address", "dns", "tcp", "tls", "http", "credential", "format", "signature"}

// checkStages refuses a format's own stages of the upstream test without the function that runs them, a name twice or one of the test's
// own, a fallback probe path that is not relative to the upstream URL (Q-ARCH-1462), and a probe below the URL that is no template (ProbeBelow).
func checkStages(e Entry) error {
	if (len(e.Stages) > 0) != (e.Stage != nil) {
		return fmt.Errorf("%q names its own stages of the upstream test without the function that runs them, or the reverse", e.ID)
	}
	for i, n := range e.Stages {
		if n == "" || slices.Contains(testStages, n) || slices.Contains(e.Stages[:i], n) {
			return fmt.Errorf("%q names the stage %q of the upstream test, which is empty, the test's own or named twice", e.ID, n)
		}
	}
	if strings.HasPrefix(e.ProbeFallbackPath, "/") || e.ProbeFallbackPath != "" && e.ProbePath == "" {
		return fmt.Errorf("%q names the fallback probe path %q, which needs a probe path and is relative to the upstream URL", e.ID, e.ProbeFallbackPath)
	}
	return checkProbeBelow(e.Facts)
}

// checkProbeBelow refuses a probe below the URL that is no relative path with exactly one place holder, one on a format without package
// names, which tries any file (Q-REPO-546), and a rule of its value that is no anchored expression or has no template.
func checkProbeBelow(f Facts) error {
	if f.ProbeBelow == "" && f.ProbeBelowValue == "" {
		return nil
	}
	if _, _, ok := belowOf(f.ProbeBelow); !ok || !f.PackageNames {
		return fmt.Errorf("%q names the probe %q below the URL, which needs package names and is a relative path with one place holder", f.ID, f.ProbeBelow)
	}
	if v := f.ProbeBelowValue; v != "" {
		if _, err := regexp.Compile(v); err != nil || !strings.HasPrefix(v, "^") || !strings.HasSuffix(v, "$") {
			return fmt.Errorf("%q names the rule %q of its probe below the URL, which is no anchored expression", f.ID, v)
		}
	}
	return nil
}

// checkSignatureSuffix refuses a signature suffix without a verifier to hand the signature to, and one that is more than the end of a
// file name (Q-ARCH-1339), and a file with its signature within that stands beside no detached one or is a path (Q-DEB-76160).
func checkSignatureSuffix(e Entry) error {
	if e.VerifySignatureSuffix != "" && (e.Verify == nil || strings.ContainsAny(e.VerifySignatureSuffix, "/?#")) {
		return fmt.Errorf("%q names the signature suffix %q, which needs a verifier and is the end of a file name (Q-ARCH-1339)", e.ID, e.VerifySignatureSuffix)
	}
	if e.ProbeSignedFile != "" && (e.VerifySignatureSuffix == "" || strings.ContainsAny(e.ProbeSignedFile, "/?#")) {
		return fmt.Errorf("%q names the probe's file %q with its signature within, which needs a signature suffix and is a file name (Q-DEB-76160)", e.ID, e.ProbeSignedFile)
	}
	if (e.VerifyKeySuffix != "") != (e.VerifyWantsKey != nil) || e.VerifyKeySuffix != "" && (e.VerifySignatureSuffix == "" || strings.ContainsAny(e.VerifyKeySuffix, "/?#")) {
		return fmt.Errorf("%q names the key suffix %q, which needs its wish, a signature suffix and is the end of a file name (Q-REPO-678)", e.ID, e.VerifyKeySuffix)
	}
	return nil
}

// checkRemoteFacts refuses the facts that only a remote repository reads on a format without the class remote: a default artifact
// limit, also one below one byte, which a repository without a limits section cannot store (Q-HF-11), and pass-through or the reason
// against it, which only the class that fetches an artifact can have, and never both (repositories-and-proxy.md R-REPO-044).
func checkRemoteFacts(f Facts) error {
	if l := f.DefaultMaxArtifactBytes; l != nil && (*l < 1 || !f.Supports(Remote)) {
		return fmt.Errorf("%q declares the default artifact limit %d, which needs the class remote and at least one byte (Q-HF-11)", f.ID, *l)
	}
	if (f.PassThrough || f.NoPassThrough != "") && !f.Supports(Remote) {
		return fmt.Errorf("%q declares pass-through, or a reason against it, and has no class remote, the only class that fetches an artifact (R-REPO-044)", f.ID)
	}
	if f.PassThrough && f.NoPassThrough != "" {
		return fmt.Errorf("%q declares pass-through and a reason why it cannot (R-REPO-044)", f.ID)
	}
	return nil
}

// presetID is the shape of an UpstreamPreset's ID.
var presetID = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// checkPresets applies the registration rules of R-REPO-062 to a format's upstream presets.
func checkPresets(f Facts) error {
	if len(f.UpstreamPresets) == 0 {
		return nil
	}
	if !f.Supports(Remote) {
		return fmt.Errorf("%q has upstream presets and no remote class", f.ID)
	}
	defaults := 0
	ids, urls := map[string]bool{}, map[string]bool{}
	for _, p := range f.UpstreamPresets {
		switch {
		case !presetID.MatchString(p.ID) || !qname.ValidKey(p.ID):
			return fmt.Errorf("%q has an upstream preset with the id %q, which is not a repository key of that shape", f.ID, p.ID)
		case slices.Contains(ReservedPresetIDs(), p.ID):
			return fmt.Errorf("%q has an upstream preset with the reserved id %q (Q-REPO-387)", f.ID, p.ID)
		case p.DisplayName == "" || p.URL == "":
			return fmt.Errorf("%q: the upstream preset %q needs a display name and a URL", f.ID, p.ID)
		case ids[p.ID]:
			return fmt.Errorf("%q has the upstream preset %q twice", f.ID, p.ID)
		case urls[p.URL]:
			return fmt.Errorf("%q has two upstream presets with the URL %q", f.ID, p.URL)
		case strings.HasPrefix(p.ProbePath, "/"):
			return fmt.Errorf("%q: the upstream preset %q names a probe path that is not relative to its URL", f.ID, p.ID)
		}
		if err := checkTerms(f, p); err != nil {
			return err
		}
		if n := p.UpstreamRequestsPerMinute; n < 0 || n > MaxUpstreamRequestsPerMinute {
			return fmt.Errorf("%q: the upstream preset %q names a pace of %d requests a minute", f.ID, p.ID, n)
		} else if n != f.PresetPace(p.URL) {
			return fmt.Errorf("%q: the upstream presets of the host of %q differ in their pace", f.ID, p.ID)
		}
		if n := p.AnonymousRequestsPerHour; n < 0 || n != f.PresetAnonymousCeiling(p.URL) {
			return fmt.Errorf("%q: the upstream preset %q names an anonymous ceiling below none or another than its host's", f.ID, p.ID)
		}
		if p.AsksContact != f.PresetAsksContact(p.URL) {
			return fmt.Errorf("%q: the upstream preset %q asks for a contact address without an https URL, or differs in it from another of its host", f.ID, p.ID)
		}
		ids[p.ID], urls[p.URL] = true, true
		if p.Default {
			defaults++
		}
		for _, hosts := range [][]PresetHost{p.ExtraHosts, p.CatalogueHosts} {
			patterns := map[string]bool{}
			for _, h := range hosts {
				if h.Pattern == "" || patterns[h.Pattern] {
					return fmt.Errorf("%q: the upstream preset %q names the host pattern %q twice or empty", f.ID, p.ID, h.Pattern)
				}
				patterns[h.Pattern] = true
			}
		}
	}
	if defaults != 1 {
		return fmt.Errorf("%q has %d default upstream presets, not exactly one", f.ID, defaults)
	}
	return nil
}

// checkTerms holds a preset's terms to their shape (R-REPO-062) and to the terms of every other preset of its host: a URL typed on that
// host is bound by one set of terms, or by none (Q-REPO-651).
func checkTerms(f Facts, p UpstreamPreset) error {
	if t := p.Terms; t != nil {
		u, err := neturl.Parse(t.URL)
		switch {
		case err != nil || u.Scheme != "https" || u.Host == "":
			return fmt.Errorf("%q: the terms of the upstream preset %q name no https URL", f.ID, p.ID)
		case !slices.Contains(termsNotes, t.Note):
			return fmt.Errorf("%q: the terms of the upstream preset %q name the note %q, which the UI does not word", f.ID, p.ID, t.Note)
		case !termsVersion.MatchString(t.Version):
			return fmt.Errorf("%q: the terms of the upstream preset %q name the version %q, which is no date YYYY-MM-DD", f.ID, p.ID, t.Version)
		}
	}
	host := hostOf(p.URL)
	for _, o := range f.UpstreamPresets {
		if o.ID == p.ID || hostOf(o.URL) != host {
			continue
		}
		if (o.Terms == nil) != (p.Terms == nil) || o.Terms != nil && *o.Terms != *p.Terms {
			return fmt.Errorf("%q: the upstream presets %q and %q share a host and differ in their terms", f.ID, p.ID, o.ID)
		}
	}
	return nil
}

// hostOf is the host of a URL in lower case, without its port; "" for no URL.
func hostOf(raw string) string {
	u, err := neturl.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// termsVersion is the shape of a preset's terms version: a date.
var termsVersion = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// Freeze ends registration: a later Register panics. It makes the registry
// read-only once the formats are registered, before requests run.
func (r *Registry) Freeze() {
	r.mu.Lock()
	r.frozen = true
	r.mu.Unlock()
}

// Lookup returns the entry of a format name; blanks around the name are ignored.
func (r *Registry) Lookup(name string) (Entry, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.by[ID(strings.TrimSpace(name))]
	return e, ok
}

// List returns the entries sorted by ID, which is the body of
// GET /api/v1/formats (R-REPO-003).
func (r *Registry) List() []Entry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Entry, 0, len(r.by))
	for _, e := range r.by {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// NormalizeName normalizes a package name or a name pattern with the rule of
// the format. A format without a name rule, and a format the registry does not
// know, leave the string unchanged: nothing is folded that no format declared.
func (r *Registry) NormalizeName(format, name string) (string, bool) {
	e, ok := r.Lookup(format)
	if !ok || e.Names == nil {
		return name, true
	}
	return e.Names.Normalize(name)
}

// FoldOf returns the key of a name's spellings in a local repository of the format; nil for a format without one and for one the registry
// does not know.
func (r *Registry) FoldOf(format string) *NameFold {
	e, _ := r.Lookup(format)
	return e.Fold
}

// VersionOrderOf returns the format's order of versions; ok is false for a format the registry does not know and for one without an
// order, whose package's allow takes no range (R-CUR-026).
func (r *Registry) VersionOrderOf(format string) (VersionOrder, bool) {
	e, ok := r.Lookup(format)
	if !ok || e.VersionOrder == nil {
		return nil, false
	}
	return e.VersionOrder, true
}

// CanonicalVersion returns the canonical form of a version by the format's [VersionCanon] (R-CUR-006); ok is false for a string that
// is no version of the format and for a format without a canon, which has no delivery rules to compare it with.
func (r *Registry) CanonicalVersion(format, version string) (string, bool) {
	e, ok := r.Lookup(format)
	if !ok || e.VersionCanon == nil {
		return "", false
	}
	return e.VersionCanon.Canonical(version)
}

// FileProperties returns the keys of every format that describe one file of a version and not the version, in byte order
// (storage.md R-STOR-020, api-and-ui.md Q-UI-2065).
func (r *Registry) FileProperties() []string {
	out := []string{}
	for _, e := range r.List() {
		out = append(out, e.FileProperties...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// PropertyPrefixes returns the property namespace of every format that has one, by the format's ID (storage.md R-STOR-020): the
// namespaces besides quader. that no client writes.
func (r *Registry) PropertyPrefixes() map[string]string {
	out := map[string]string{}
	for _, e := range r.List() {
		if e.PropertyPrefix != "" {
			out[string(e.ID)] = e.PropertyPrefix
		}
	}
	return out
}
