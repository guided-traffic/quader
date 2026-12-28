package discover

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"
)

// The upstream catalogue's view of an upstream (remote-curation.md R-CUR-007, Q-CUR-12, Q-CUR-109): what a person sees of a remote's
// upstream through the management API. It lives in this leaf beside [Lister], for the reason [Lister] does (ADR-152): the catalogue's
// engine (internal/remotecuration/catalogue) and the expansion of a bulk download (internal/remotecuration/queue) are domain packages
// that call a format's catalogue without importing the format contract. The contract adds the one call that names a format's probe,
// formats.Catalogue.VersionProbe, and declares what a format answers (formats.Descriptor.Catalogue).
//
// Every call reads through the [Upstream] it is handed: the catalogue lends one that answers [Upstream.Document] from the repository's
// stored copy when it holds one and otherwise fetches without storing, and refuses [Upstream.Artifact] (R-CUR-008), so browsing never
// fills a cache. Names in the answers are normalized by the format's name rule, versions canonical (R-CUR-006), every text from the
// upstream plain text.

// SearchKind says how a repository's upstream answers a text query (R-CUR-007).
type SearchKind string

// The kinds of search.
const (
	// SearchUpstream: the upstream answers the query (npm's -/v1/search, NuGet's search resource, the Galaxy's keyword search, a
	// preset's registry API).
	SearchUpstream SearchKind = "upstream"
	// SearchIndex: Quader answers the query over an index it holds of the upstream (Debian's Packages and Translation-en).
	SearchIndex SearchKind = "index"
	// SearchNone: no text search; CatalogueCaps.SearchHint says why and what to enter instead.
	SearchNone SearchKind = "none"
)

// SearchHint is the code of the sentence the screen shows under the search field (R-CUR-007, Q-CUR-166): what a person can type and
// find, or why there is no search and what to enter instead. The screen writes the sentence in its own language; the server sends no
// sentence. A format names the codes of its upstreams here, and the screen a sentence for each.
type SearchHint string

// The hints.
const (
	// SearchHintDockerHub: an image name, an official image under library/<name> (OCI, Docker Hub).
	SearchHintDockerHub SearchHint = "dockerHub"
	// SearchHintDockerHubUnavailable: Docker Hub's search did not answer as expected and is off for the cache period (R-CUR-008).
	SearchHintDockerHubUnavailable SearchHint = "dockerHubUnavailable"
	// SearchHintQuay: an image name or a word of its description (OCI, Quay).
	SearchHintQuay SearchHint = "quay"
	// SearchHintGHCR: no search; an image's full name (OCI, ghcr.io).
	SearchHintGHCR SearchHint = "ghcr"
	// SearchHintGitLab: no search; a project's images or an image's full name (OCI, GitLab).
	SearchHintGitLab SearchHint = "gitlab"
	// SearchHintOCIRegistry: no search; an image's full name (OCI, a registry without a preset).
	SearchHintOCIRegistry SearchHint = "ociRegistry"
	// SearchHintNpmRegistry: a package name, a keyword or a maintainer, 2 to 64 characters (npm).
	SearchHintNpmRegistry SearchHint = "npmRegistry"
	// SearchHintNpmNoSearch: the registry does not answer the search route (npm).
	SearchHintNpmNoSearch SearchHint = "npmNoSearch"
	// SearchHintNuGetSearch: a package ID or a word of its description; id:, owner: and tags: narrow it (NuGet).
	SearchHintNuGetSearch SearchHint = "nugetSearch"
	// SearchHintNuGetNoSearch: the service index names no search resource; a package's exact ID (NuGet).
	SearchHintNuGetNoSearch SearchHint = "nugetNoSearch"
	// SearchHintNuGetV2Search: a package ID or a word of its description, through the Search() of a v2 feed (NuGet).
	SearchHintNuGetV2Search SearchHint = "nugetV2Search"
	// SearchHintGalaxy: a namespace, a collection name, a tag or a word of the description (Ansible Galaxy).
	SearchHintGalaxy SearchHint = "galaxy"
	// SearchHintGalaxyNoSearch: the Galaxy does not answer the keyword search (Ansible Galaxy).
	SearchHintGalaxyNoSearch SearchHint = "galaxyNoSearch"
	// SearchHintAptIndex: words of a package's name or short description, over the suites whose index Quader read (Debian).
	SearchHintAptIndex SearchHint = "aptIndex"
	// SearchHintHuggingFace: a word of a model's ID, its organization or its name (Hugging Face).
	SearchHintHuggingFace SearchHint = "huggingFace"
	// SearchHintHelmIndex: words of a chart's name, description or keywords, over the index Quader read (Helm).
	SearchHintHelmIndex SearchHint = "helmIndex"
	// SearchHintCondaIndex: words of a package's name, over the indexes Quader read (Conda).
	SearchHintCondaIndex SearchHint = "condaIndex"
	// SearchHintApkIndex: words of a package's name, over the directories whose index Quader read (apk).
	SearchHintApkIndex SearchHint = "apkIndex"
	// SearchHintCargoSearch: a crate's name or a word of its description, through the web API the registry's config.json names (Cargo).
	SearchHintCargoSearch SearchHint = "cargoSearch"
	// SearchHintComposerSearch: a package's name or a word of its description, through the search the repository's packages.json names
	// (Composer: Packagist, Drupal's repository).
	SearchHintComposerSearch SearchHint = "composerSearch"
	// SearchHintRubyGemsSearch: a gem's name or a word of its summary, through the source's search API, a gem's exact name first
	// (RubyGems: rubygems.org).
	SearchHintRubyGemsSearch SearchHint = "rubygemsSearch"
	// SearchHintRpmIndex: words of a package's name, over the roots whose repomd.xml Quader read (RPM).
	SearchHintRpmIndex SearchHint = "rpmIndex"
	// SearchHintPubSearch: a package's name or a word of its description, through the repository's api/search, a package's exact name
	// first (pub).
	SearchHintPubSearch SearchHint = "pubSearch"
	// SearchHintConanSearch: a part of a package's name, through the remote's recipe search, a package's exact name first (Conan).
	SearchHintConanSearch SearchHint = "conanSearch"
	// SearchHintCranIndex: a part of a package's name, over the source index Quader read (CRAN).
	SearchHintCranIndex SearchHint = "cranIndex"
	// SearchHintVSXSearch: words of an extension's ID, name or description, through the registry's api/-/search, an extension the text
	// names by its exact ID first (VS Code extensions: Open VSX).
	SearchHintVSXSearch SearchHint = "vsxSearch"
	// SearchHintHexNames: a part of a package's name, over the list of the upstream's packages Quader read, a package's exact name first
	// (Hex).
	SearchHintHexNames SearchHint = "hexNames"

	// SearchHintNoSearch: no search; a package's exact name. The hint of a format without one of its own.
	SearchHintNoSearch SearchHint = "noSearch"
)

// SearchHints returns every hint, in the order of the API's enum.
func SearchHints() []SearchHint {
	return []SearchHint{
		SearchHintDockerHub, SearchHintDockerHubUnavailable, SearchHintQuay, SearchHintGHCR, SearchHintGitLab, SearchHintOCIRegistry,
		SearchHintNpmRegistry, SearchHintNpmNoSearch, SearchHintNuGetSearch, SearchHintNuGetNoSearch, SearchHintNuGetV2Search, SearchHintGalaxy,
		SearchHintGalaxyNoSearch, SearchHintAptIndex, SearchHintHuggingFace, SearchHintHelmIndex, SearchHintCondaIndex, SearchHintApkIndex,
		SearchHintCargoSearch, SearchHintComposerSearch, SearchHintRubyGemsSearch, SearchHintRpmIndex, SearchHintPubSearch, SearchHintConanSearch,
		SearchHintCranIndex, SearchHintVSXSearch, SearchHintHexNames, SearchHintNoSearch,
	}
}

// Valid reports whether h is one of the hints.
func (h SearchHint) Valid() bool { return slices.Contains(SearchHints(), h) }

// NameGuide is the code of the guide the screen shows under the lookup, "How to find a package's name" (R-CUR-029, Q-CUR-274): where
// the provider's own site shows a package's name and the shapes the lookup takes, with an example of each. The screen writes the guide
// in its own language; the server sends no sentence. A format names the guides of its upstreams here, and the screen the text of each.
type NameGuide string

// The guides.
const (
	// NameGuideTerraform: a provider's <namespace>/<type> or its origin address, a module's <namespace>/<name>/<system> (Terraform).
	NameGuideTerraform NameGuide = "terraform"
	// NameGuideGoModule: a module path (Go).
	NameGuideGoModule NameGuide = "goModule"
	// NameGuideMaven: groupId:artifactId (Maven Central, Google's Maven repository, a Maven repository without a preset).
	NameGuideMaven NameGuide = "maven"
	// NameGuideGradlePlugin: a plugin ID or groupId:artifactId (the Gradle Plugin Portal).
	NameGuideGradlePlugin NameGuide = "gradlePlugin"
	// NameGuidePyPI: a project's name (PyPI and every simple index).
	NameGuidePyPI NameGuide = "pypi"
	// NameGuideOllama: a model's name, with its namespace where it is not the library's, and a tag (Ollama).
	NameGuideOllama NameGuide = "ollama"
	// NameGuideDockerHub: an image's name, an official image under library/<name> (OCI, Docker Hub).
	NameGuideDockerHub NameGuide = "dockerHub"
	// NameGuideGHCR: an image's <owner>/<name> (OCI, ghcr.io).
	NameGuideGHCR NameGuide = "ghcr"
	// NameGuideGitLab: an image's <group>/<project>[/<name>] (OCI, GitLab).
	NameGuideGitLab NameGuide = "gitlab"
	// NameGuideOCIImage: an image's full name (OCI, Quay and a registry without a preset).
	NameGuideOCIImage NameGuide = "ociImage"
	// NameGuideNpm: a package's name, with its scope (npm).
	NameGuideNpm NameGuide = "npm"
	// NameGuideNuGet: a package's ID (NuGet).
	NameGuideNuGet NameGuide = "nuget"
	// NameGuideGalaxy: a collection's <namespace>.<name> (Ansible Galaxy).
	NameGuideGalaxy NameGuide = "galaxy"
	// NameGuideCargo: a crate's name (crates.io and every sparse index).
	NameGuideCargo NameGuide = "cargo"
	// NameGuideComposer: a package's <vendor>/<package> (Packagist and every Composer repository).
	NameGuideComposer NameGuide = "composer"
	// NameGuideRubyGems: a gem's name as it is written (rubygems.org and every gem source).
	NameGuideRubyGems NameGuide = "rubygems"
	// NameGuidePub: a package's name (pub.dev and every hosted pub repository).
	NameGuidePub NameGuide = "pub"
	// NameGuideConan: a package's name in lower case (ConanCenter and every Conan remote).
	NameGuideConan NameGuide = "conan"
	// NameGuideVSX: a VS Code extension's ID, its namespace and its name with a dot between them (open-vsx.org and every Open VSX registry).
	NameGuideVSX NameGuide = "vsx"
	// NameGuideHex: a package's name, in lower case with underscores (hex.pm and every Hex repository).
	NameGuideHex NameGuide = "hex"
)

// NameGuides returns every guide, in the order of the API's enum.
func NameGuides() []NameGuide {
	return []NameGuide{
		NameGuideTerraform, NameGuideGoModule, NameGuideMaven, NameGuideGradlePlugin, NameGuidePyPI, NameGuideOllama, NameGuideDockerHub,
		NameGuideGHCR, NameGuideGitLab, NameGuideOCIImage, NameGuideNpm, NameGuideNuGet, NameGuideGalaxy, NameGuideCargo,
		NameGuideComposer, NameGuideRubyGems, NameGuidePub, NameGuideConan, NameGuideVSX, NameGuideHex,
	}
}

// Valid reports whether g is one of the guides.
func (g NameGuide) Valid() bool { return slices.Contains(NameGuides(), g) }

// SiteKind says what a search on the provider's site finds, where the upstream's site has more than one search (R-CUR-029).
type SiteKind string

// The kinds of a site's search.
const (
	// SitePackages: the site's one search, of whatever the upstream serves.
	SitePackages SiteKind = "packages"
	// SiteProviders and SiteModules: the Terraform and OpenTofu registries' two searches.
	SiteProviders SiteKind = "providers"
	SiteModules   SiteKind = "modules"
)

// SiteSearch is the search on the provider's own site (R-CUR-029, Q-CUR-273): a format names it for a well-known upstream whose
// protocol offers no search, and the screen opens it in a new tab with the text of the lookup field as the query where the site takes
// one. An upstream without a known site (a registry without a preset, a private index) names none.
type SiteSearch struct {
	Kind SiteKind
	// URL is the address of the site's search page: https, without a fragment; it may hold fixed query parameters.
	URL string
	// Query is the parameter of URL that carries the lookup field's text; "" where the site's address takes none.
	Query string
}

// ValidSiteSearch reports whether s is a search the screen may open: a kind of the list, an https address with a host and without a
// user or a fragment, and a parameter of letters only or none.
func ValidSiteSearch(s SiteSearch) bool {
	switch s.Kind {
	case SitePackages, SiteProviders, SiteModules:
	default:
		return false
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	for _, c := range s.Query {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return len(s.Query) <= 32
}

// CatalogueCaps are a repository's catalogue capabilities, read per repository because one format's upstreams differ (R-CUR-007).
type CatalogueCaps struct {
	Search SearchKind
	// SearchWindow is the deepest hit the upstream's search reaches; 0 when it says nothing.
	SearchWindow int
	// SearchHint names the sentence under the search field: what a query finds, or why there is none (Q-CUR-166).
	SearchHint SearchHint
	// Levels are the kinds of the levels above a package, outermost first ("scope"; "namespace"; "suite", "component",
	// "architecture"); empty with LevelsReason.
	Levels       []string
	LevelsReason string
	// Sizes is "known", "perVersion" or "unknown": whether the upstream tells a version's size without a download.
	Sizes string
	// Hosts are the hosts besides the upstream's that the calls reach, from the preset's catalogueHosts (R-CUR-008).
	Hosts []string
	// Guide names the guide under the lookup, "How to find a package's name" (R-CUR-029); every format whose upstream may answer no
	// search names one.
	Guide NameGuide
	// Sites are the searches of the provider's own site where the upstream's protocol offers none (R-CUR-029); none for an upstream
	// without a known site.
	Sites []SiteSearch
	// ListedAtLookup says that a package's versions are listed by a page the catalogue reads only at a person's lookup
	// (VersionsRequest.Lookup): a run finds new ones after the next lookup (formats/ollama.md Q-OLL-75).
	ListedAtLookup bool
}

// SearchQuery asks for one page of a text query.
type SearchQuery struct {
	// Text is 1 to 128 characters after trimming.
	Text string
	// NamesOnly matches names only (Debian: apt-cache --names-only).
	NamesOnly bool
	// Level restricts the query to a level where the upstream can.
	Level  LevelRef
	Cursor Cursor
	// Limit is at most 50.
	Limit int
}

// Hit is one package of a search or of a level.
type Hit struct {
	Name, Description, Latest string
	Updated                   time.Time
	// Flags: deprecated, unlisted, official, verified, unsigned-index (Debian).
	Flags []string
	// Popularity is what the upstream's answer tells beside the name, for every format that has it (formats/ansible.md R-ANS-047,
	// Q-ANS-129); the zero value tells nothing.
	Popularity
}

// Popularity is what an upstream tells of a package beyond its name and description, optional for every format (R-ANS-047): its tags or
// keywords, the downloads it counts (the upstream's, never Quader's) and its own word that the package is signed. Ansible Galaxy fills
// them; npm and NuGet fill them in another package.
type Popularity struct {
	// Keywords are the upstream's tags or keywords; nil where its answer has none.
	Keywords []string
	// Downloads is the upstream's count of the package's downloads, all versions; nil where its answer does not carry it.
	Downloads *int64
	// Signed is the upstream's word that the package's highest version is signed; nil where it says nothing.
	Signed *bool
}

// MaxKeywords bounds the keywords a hit or a package carries, and MaxKeywordRunes each keyword (R-CUR-008: every text from the upstream
// is bounded plain text).
const (
	MaxKeywords     = 32
	MaxKeywordRunes = 64
)

// CutKeywords bounds keywords: at most [MaxKeywords], each cut to [MaxKeywordRunes] as plain text, empty ones dropped.
func CutKeywords(in []string) []string {
	var out []string
	for _, k := range in {
		if len(out) == MaxKeywords {
			break
		}
		k = CutText(k)
		if r := []rune(k); len(r) > MaxKeywordRunes {
			k = string(r[:MaxKeywordRunes])
		}
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

// SearchPage is one page of a text query.
type SearchPage struct {
	Hits []Hit
	// Total is -1 when the upstream does not say.
	Total  int
	Cursor Cursor
	Done   bool
	// Truncated says that the upstream's window ends before its total (CatalogueCaps.SearchWindow).
	Truncated bool
}

// LevelRef names a level by its path, outermost first (["trixie", "main", "amd64"]); empty for the root.
type LevelRef struct{ Path []string }

// LevelRequest asks for one page of a level.
type LevelRequest struct {
	Level  LevelRef
	Cursor Cursor
	// Limit is at most 200.
	Limit int
}

// LevelPage is one page of a level: the levels below it and the packages directly in it.
type LevelPage struct {
	Levels   []string
	Packages []Hit
	Total    int
	Cursor   Cursor
	Done     bool
	// Unknown says that the upstream does not have the level, told apart from a level it has that lists nothing (R-CUR-007,
	// Q-CUR-165); nil where the level lists something or where the upstream does not tell the two apart. A page with it lists nothing.
	Unknown *UnknownLevel
	// Unread names the levels of this page that the upstream has and whose index Quader has not read yet, where the format answers
	// from the indexes it read (Debian, Q-CUR-272); each is one of Levels. A page with them changes as soon as an index is read.
	Unread []string
}

// UnknownLevel is why a level lists nothing: the upstream does not have it. A format sets it where its upstream tells an unknown level
// from an empty one at a constant cost (one or two requests besides the listing), or where the level's name breaks the format's naming
// rule, which is certain, so that no request asks for it.
type UnknownLevel struct {
	// Rule is the naming rule the level's name breaks, "" when it keeps the format's rule; Forbidden holds the characters of the name
	// the rule does not allow, each once, in the order the name has them.
	Rule      NameRule
	Forbidden string
	// Suggestion is a level of the upstream the name may have meant: the name made to keep the rule as the format's rule makes it,
	// asked for once and found; "" when there is none.
	Suggestion string
}

// NameRule names a rule of a format's level names that the screen says in words (R-CUR-018): a closed set across the formats.
type NameRule string

// The naming rules.
const (
	// NameRuleLowercaseDigits: lowercase letters and digits only (a Docker Hub namespace).
	NameRuleLowercaseDigits NameRule = "lowercaseDigits"
	// NameRuleLowercaseDigitsUnderscore: lowercase letters, digits and underscores only (an Ansible Galaxy namespace).
	NameRuleLowercaseDigitsUnderscore NameRule = "lowercaseDigitsUnderscore"
)

// Forbidden returns the characters of name that allowed rejects, each once, in the order name has them; "" when it keeps the rule.
func Forbidden(name string, allowed func(rune) bool) string {
	var out []rune
	for _, r := range name {
		if !allowed(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return string(out)
}

// Exists asks with a HEAD (no body, [Head]) whether a resource of the upstream is there, for a format that tells an unknown level from
// an empty one: exists for a 2xx or a 3xx answer (a redirect names where it is), not for a 404 or a 410; for any other answer known is
// false, and the format makes no claim.
func Exists(ctx context.Context, u Upstream, target *url.URL) (exists, known bool, err error) {
	res, err := Head(ctx, u, target, "application/json")
	if err != nil {
		return false, false, err
	}
	switch {
	case res.Status >= 200 && res.Status < 400:
		return true, true, nil
	case res.Status == http.StatusNotFound || res.Status == http.StatusGone:
		return false, true, nil
	}
	return false, false, nil
}

// EmptyOrUnknown is the page of a level that lists nothing, after asking the upstream's accounts of its name in turn ([Exists]): unknown
// when every account answers that the upstream does not have it, empty as soon as one has it or answers something else (no claim). A
// format whose upstream keeps users and organizations apart names both (Quay).
func EmptyOrUnknown(ctx context.Context, u Upstream, accounts ...*url.URL) (LevelPage, error) {
	empty := LevelPage{Done: true}
	for _, a := range accounts {
		exists, known, err := Exists(ctx, u, a)
		if err != nil {
			return LevelPage{}, err
		}
		if exists || !known {
			return empty, nil
		}
	}
	empty.Unknown = &UnknownLevel{}
	return empty, nil
}

// VersionsRequest asks for one page of a package's versions.
type VersionsRequest struct {
	Cursor Cursor
	// Limit is at most 100.
	Limit int
	// Filter is a substring of the version, applied by Quader; a format with tags also finds a version by a tag's name
	// ([PageTaggedVersions], Q-CUR-182).
	Filter string
	// Lookup says that a person looks the package up now: the lookup of the tab Upstream, or the preview of a download or a sync. A
	// format reads a list its upstream answers only a person's lookup at it alone (ollama.com's tags page, formats/ollama.md Q-OLL-75):
	// never a planner's run, a check of a request or a screen's read of the same lookup again.
	Lookup bool
}

// Build is one of the builds a version holds (VersionFacts.Builds).
type Build struct {
	// Format names it: gguf, mlx or safetensors of an Ollama model; "" where nothing told.
	Format string
	// Size is the exact size of its download, 0 when unknown.
	Size int64
}

// VersionFacts is what the upstream tells of one version without a download.
type VersionFacts struct {
	// Version is canonical (R-CUR-006).
	Version   string
	Published time.Time
	// Size is the size of the version's download as the upstream announces it, 0 when unknown.
	Size int64
	// SizeApprox is the size the upstream's page shows rounded ("19GB"), in bytes, where nothing exact was read; 0 otherwise. It is what
	// one client pulls, is never added to a sum of exact sizes, and a screen says "about" before it (formats/ollama.md Q-OLL-73).
	SizeApprox int64
	// Builds are what one version holds for different programs, each a whole download of its own for the client it fits: an Ollama tag of a
	// GGUF and an MLX model. A version of one kind has one, a version whose kind nothing told none; Size is then the sum of all of them,
	// which is what a download into the cache stores.
	Builds []Build
	// ContextWindow and Inputs are what the upstream's page says of a model: the context window as it writes it ("128K"), and what the
	// model takes, in lower case ("text", "image").
	ContextWindow string
	Inputs        []string
	// UnpackedSize is the size of the unpacked files where the upstream tells only that (npm's dist.unpackedSize), 0 otherwise; it is
	// never counted as a download's size.
	UnpackedSize int64
	// Flags: deprecated, yanked, unlisted, prerelease, vulnerable, cloud of an Ollama model that runs at its provider
	// (formats/ollama.md Q-OLL-66), and commit of an image's tag that is a hash (formats/oci.md Q-OCI-356). A catalogue sets
	// [FlagPrerelease] only where the upstream's data marks a pre-release its number does not (catalog.Facts.PrereleaseFlag, Open VSX's
	// flag); the catalogue's engine and a download's planner read it by the format's [PrereleaseRule], which adds the number's and drops
	// the flag of a format that declares none (architecture.md Q-ARCH-1507, Q-ARCH-1508).
	Flags     []string
	Platforms []string
	Digest    string
	// Refused says why Quader takes no such version: what the format's reader refuses of the document the upstream answered, in English
	// (an Ollama manifest, formats/ollama.md Q-OLL-72); "" for a version whose document was read or was not asked for.
	Refused string
}

// FlagPrerelease is the flag of a version that is a pre-release ([VersionFacts.Flags]).
const FlagPrerelease = "prerelease"

// Flagged reports whether the version carries the flag f.
func (v VersionFacts) Flagged(f string) bool { return slices.Contains(v.Flags, f) }

// StoredApprox is about what a download into the cache stores of a version of which only a rounded size is known: the rounded size is one
// client's, and the download stores every build.
func (v VersionFacts) StoredApprox() int64 { return v.SizeApprox * int64(max(1, len(v.Builds))) }

// PackageInfo is a package looked up by its exact name and one page of its versions, newest first by the format's order.
type PackageInfo struct {
	Found             bool
	Name, Description string
	// DisplayName is the name a person knows the package by where it differs from Name, the one the repository stores and the rules
	// see: an Ansible role's <owner>.<name> for its package role/<id> (formats/ansible.md Q-ANS-169); "" where Name is that name.
	DisplayName string
	// Tags are npm's dist-tags; none for OCI.
	Tags map[string]string
	// Popularity is what the upstream tells of the package beside it (R-ANS-047): its tags, its downloads at the upstream, its signed
	// state.
	Popularity
	Versions []VersionFacts
	Total    int
	Cursor   Cursor
	Done     bool
	// Partial says that Versions and Total are those of the part of the upstream's list read so far (Q-CUR-299): the catalogue's budget,
	// the upstream's rate limit or the call's time stopped the read, the part is kept, and the next call reads on from where it stopped.
	Partial bool
	// HeldPart says that Versions and Total are those of the part of the upstream's list the repository holds: the call is withheld from
	// the upstream ([ErrWithheld]), so the rest is not read, by this call or the next (formats/nuget.md Q-NUGET-42900).
	HeldPart bool
	// CommitTags counts the versions of the filtered list whose tag is a hash (formats/oci.md Q-OCI-356): flagged commit and listed after
	// every other version, so that the screen shows them as a detail of the list; 0 for a format without them.
	CommitTags int
	// About is what the answers the lookup read tell of the newest version besides the versions (R-CUR-028); the zero value tells
	// nothing.
	About About
	// Readme is the README of About.Version where the answers the lookup read carry it already (npm's package document): the engine
	// keeps it for the README call, which then costs no request, and never answers it with the package. nil where it costs a request.
	Readme *Readme
	// Indexed says that the answer is what the indexes Quader holds of the upstream list, not the upstream's own answer (Debian, RPM, apk,
	// whose upstreams look no name up, Q-CUR-287): a name they do not list may still be the upstream's. IndexesRead says whether Quader
	// holds any index of the upstream yet.
	Indexed     bool
	IndexesRead bool
	// UnreadIndexes are, with Indexed and not Found, the levels whose index Quader has not read, in the order the remote names its
	// levels (remote-curation.md Q-CUR-297, Q-CUR-301): each its path as the levels API names it, the subject of a queue row the format's
	// IndexReader reads. A lookup reads the first whose read did not fail lately (Q-CUR-9860). nil once every level the remote names is
	// read, and where the format knows no level of this upstream to read.
	UnreadIndexes [][]string
	// Unlisted says that the versions are only those Quader knows without the list a format reads at a person's lookup alone
	// (VersionsRequest.Lookup): nobody has looked the package up yet, so a run that plans from the answer is not complete
	// (formats/ollama.md Q-OLL-75).
	Unlisted bool
}

// Catalogue is the part of a format's upstream catalogue that browses (R-CUR-007): a remote adapter that has a catalogue implements it
// as part of formats.Catalogue. Every call reads through u, which stores nothing in the repository's cache (R-CUR-008).
type Catalogue interface {
	CatalogueCaps(ctx context.Context, u Upstream) (CatalogueCaps, error)
	// Search answers one page of a text query; a repository whose caps say search none answers [ErrNotOffered].
	Search(ctx context.Context, u Upstream, q SearchQuery) (SearchPage, error)
	// Children lists one page of a level: the levels below it and the packages directly in it; [ErrNotOffered] without levels.
	Children(ctx context.Context, u Upstream, rq LevelRequest) (LevelPage, error)
	// Package looks a package up by its exact name and answers one page of its versions, newest first by the format's order. A
	// package the upstream does not have is PackageInfo{Found: false} and no error.
	Package(ctx context.Context, u Upstream, name string, rq VersionsRequest) (PackageInfo, error)
}

// ErrNotOffered answers a catalogue call the repository's upstream does not answer (a search where its caps say none, a level where
// it has none); the API answers 400 catalogue_not_offered (R-CUR-009).
var ErrNotOffered = errors.New("discover: the upstream does not offer this catalogue call")

// ErrWithheld is the answer of a withheld call's upstream to every request it would send to the network (remote-curation.md R-CUR-008,
// Q-CUR-280): the search guard keeps the call from the upstream, and the format answers from what the repository holds. A format that
// read a part of a list from the store before it needed a request answers that part, marked ([PackageInfo.HeldPart]); any other call
// returns the error, and the engine answers it as nothing held.
var ErrWithheld = errors.New("discover: the call is withheld from the upstream")

// ErrDocumentRefused is wrapped by the error of a catalogue's Document whose upstream answered 401 or 403: the repository's account may
// not read it (a gated model's refs, Q-CUR-294). A format that can answer without the document tests it with errors.Is.
var ErrDocumentRefused = errors.New("discover: the upstream refused the document to the repository's account")

// UnavailableError is a format's answer that the repository's upstream does not answer a catalogue call as the format expects (R-CUR-008):
// an npm registry without the search route (404, 405, 501), a Galaxy without the keyword search (404), or an undocumented endpoint whose
// answer is not a page of the expected shape (Docker Hub's repository search). The engine turns the capability off for its cache
// period, answers the call with 400 catalogue_not_offered and Reason, and names Hint in the capabilities until the period ends.
type UnavailableError struct {
	// Reason is the sentence of the API's refusal and of the log, one sentence, no URL and no credential.
	Reason string
	// Hint is the search's hint while the engine has the capability off (Q-CUR-166); SearchHintNoSearch where it is empty.
	Hint SearchHint
	// Shape says that the answer was not of the expected shape (counted as outcome shape), not that the route is absent.
	Shape bool
}

func (e *UnavailableError) Error() string {
	return "discover: the upstream does not answer the call: " + e.Reason
}

// Is makes errors.Is(err, ErrNotOffered) true for an UnavailableError: whoever only asks whether the call is offered reads it so.
func (e *UnavailableError) Is(target error) bool { return target == ErrNotOffered }

// RepositoryIDer is implemented by every [Upstream] the product lends (a pass's, a background run's, the catalogue's): the repository
// the call is for. A format whose catalogue or plan reads rows of its own (Debian's parsed indexes) needs it, and the upstream is all
// it is given.
type RepositoryIDer interface{ RepositoryID() int64 }

// The bounds of a catalogue page (R-CUR-008): what one call answers at most. The engine clamps a request's Limit to them; a format
// honours the Limit it is handed.
const (
	MaxSearchHits     = 50
	MaxLevelEntries   = 200
	MaxVersionsOnPage = 100
	// MaxTextRunes cuts a text of the upstream (a description) before it reaches a person.
	MaxTextRunes = 1000
)
