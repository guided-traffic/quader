package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // the registered formats
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The two pages that say what each format can do (Q-ARCH-1405): the developer's, with every capability a page of the documentation lists
// by format, and the manual's, with the part a user looks for. Both read the registered formats' descriptors and
// [formats.CapabilitiesOf], so a format that lands or learns something changes them by itself.

// capabilitiesPage is the developer's page, relative to the repository's root.
const capabilitiesPage = "docs/developer/format-capabilities.md"

// uploadSource is the file of the UI that says which formats' pages have the upload; the code of the server does not know it.
const uploadSource = "web/src/app/features/repositories/content/repository-content.ts"

// no is the cell of a format without the thing the column names.
const no = "–"

var (
	uploadSet  = regexp.MustCompile(`(?s)const UPLOAD_FORMATS: ReadonlySet<string> = new Set\(\[(.*?)\]\)`)
	uploadItem = regexp.MustCompile(`'([a-z0-9-]+)'`)
)

// uploadFormats reads the formats whose page has the upload of a package from the UI's source.
func uploadFormats(src []byte) (map[string]bool, error) {
	m := uploadSet.FindSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("the set UPLOAD_FORMATS is not found")
	}
	out := map[string]bool{}
	for _, id := range uploadItem.FindAllSubmatch(m[1], -1) {
		out[string(id[1])] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the set UPLOAD_FORMATS is empty")
	}
	return out, nil
}

// formatFacts is one format with everything the two pages read of it.
type formatFacts struct {
	d formats.Descriptor
	c formats.Capabilities
	x *formats.ExposureDimensions
	s formats.SignatureDeclaration
	// links are what the clients compare the body of a download with that a signed link may answer (R-STOR-071).
	links []string
	// upload: the page of a repository has the upload of a package. The generic format's folders have an upload of their own.
	upload bool
}

// name is the format's name as the UI shows it.
func (f formatFacts) name() string { return cell(f.d.DisplayName) }

// remote reports whether the format has the class remote.
func (f formatFacts) remote() bool { return f.d.Supports(formats.Remote) }

// readFormats reads the facts of the formats, ordered by the name a reader looks for.
func readFormats(list []formats.Format, upload map[string]bool) ([]formatFacts, error) {
	if len(list) == 0 {
		return nil, fmt.Errorf("no format is registered")
	}
	out := make([]formatFacts, 0, len(list))
	known := map[string]bool{}
	for _, f := range list {
		d := f.Descriptor()
		id := string(d.ID)
		known[id] = true
		ff := formatFacts{d: d, c: formats.CapabilitiesOf(f), s: f.Signatures().Declaration(), upload: upload[id] || d.ServedAtFiles()}
		if x := f.Exposure(); x != nil {
			dims := x.Dimensions()
			ff.x = &dims
		}
		for _, r := range f.Routes() {
			if r.ClientDigest.Checks && !containsString(ff.links, r.ClientDigest.Against) {
				ff.links = append(ff.links, r.ClientDigest.Against)
			}
		}
		out = append(out, ff)
	}
	for id := range upload {
		if !known[id] {
			return nil, fmt.Errorf("UPLOAD_FORMATS names %q, which is no registered format", id)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].d.DisplayName) < strings.ToLower(out[j].d.DisplayName)
	})
	return out, nil
}

// yes is the cell of a yes or no.
func yes(b bool) string {
	if b {
		return "yes"
	}
	return no
}

// list joins texts in a cell; an empty list is no.
func list(texts []string) string {
	if len(texts) == 0 {
		return no
	}
	return strings.Join(texts, ", ")
}

// column is a column of a table of formats: its head and the cell of a format.
type column struct {
	head string
	cell func(formatFacts) string
}

// formatTable writes a table with one row per format, its name first.
func (d *doc) formatTable(all []formatFacts, first column, cols ...column) {
	head := []string{first.head}
	for _, c := range cols {
		head = append(head, c.head)
	}
	rows := make([][]string, 0, len(all))
	for _, f := range all {
		row := []string{first.cell(f)}
		for _, c := range cols {
			row = append(row, c.cell(f))
		}
		rows = append(rows, row)
	}
	d.table(head, rows)
}

// reasons writes the reasons the formats declare for something they do not do, in a closed block.
func (d *doc) reasons(all []formatFacts, summary string, reason func(formatFacts) string) {
	var rows [][]string
	for _, f := range all {
		if r := reason(f); r != "" {
			rows = append(rows, []string{code(string(f.d.ID)), inline(strings.Join(strings.Fields(r), " "))})
		}
	}
	if len(rows) == 0 {
		return
	}
	d.open(summary)
	d.table([]string{"Format", "Reason the code gives"}, rows)
	d.close()
}

// classes are the repository classes of the format.
func classes(f formatFacts) string {
	out := make([]string, 0, len(f.d.Classes))
	for _, c := range f.d.Classes {
		out = append(out, string(c))
	}
	return list(out)
}

// levels are the levels above a package the upstream is browsed by.
func levels(f formatFacts) string { return list(f.d.Catalogue.Levels) }

// moves says whether a version is copied and moved between repositories.
func moves(f formatFacts) string {
	if f.c.ItemsCopier != nil && f.d.CopyRenames {
		return "yes, under another name too"
	}
	return yes(f.c.ItemsCopier != nil)
}

// deprecates names what a deprecation marks.
func deprecates(f formatFacts) string {
	if f.c.Deprecator == nil {
		return no
	}
	return string(f.c.Deprecator.DeprecationSubject())
}

// ecosystems are what the format's versions are matched by.
func ecosystems(f formatFacts) []string {
	switch {
	case f.c.RepositoryEcosystems != nil:
		return f.c.RepositoryEcosystems.Ecosystems()
	case f.c.Vulnerability != nil:
		return []string{f.c.Vulnerability.Ecosystem()}
	}
	return nil
}

// mirrorReach is what the lines of a mirror's scope reach (discover.Lister.MirrorReach), a dash for a format that does not mirror.
func mirrorReach(f formatFacts) string {
	if m := f.c.Remote.Mirror; m != nil {
		return code(string(m.MirrorReach()))
	}
	return no
}

// shadowing says what answers whether a remote member serves a name, for the shadowing check of a virtual repository.
func shadowing(f formatFacts) string {
	r := f.c.Remote
	switch {
	case !f.remote() || !f.d.PackageNames:
		return no
	case r.NameIndexes != nil:
		return "the rows of the remote's indexes; a directory the format names of which none is stored is fetched from the upstream first (`NameIndexer`), and " +
			"an index past its period is renewed before a name counts as not served"
	case r.NameRenewals != nil:
		return "the rows of the remote's indexes; an index past its period is renewed first at a configuration change, and a publish queues the renewal"
	case r.Names != nil:
		return "the rows of the remote's indexes; an index past its period is renewed before a name counts as not served"
	}
	out := "the status of the package document"
	if r.ShadowProbe != nil {
		out = "a probe document of its own (`ShadowProber`)"
	}
	if r.Folder != nil {
		out += "; the document is a folder"
	}
	if r.Spellings != nil {
		out += "; each spelling of the name"
	}
	return out
}

// checksums says what integrity.checksumPolicy can choose for a remote of the format.
func checksums(f formatFacts) string {
	switch {
	case !f.remote():
		return no
	case f.d.ChecksumAlwaysVerified && f.d.ChecksumRequireUnsupported:
		return "always verified; `require` refused"
	case f.d.ChecksumAlwaysVerified:
		return "always verified"
	case f.d.ChecksumRequireUnsupported:
		return "by policy; `require` refused"
	case f.d.ChecksumFormatChecked:
		return "by policy; the format's own hashes count"
	}
	return "by policy"
}

// held says how the fill of a hooked artifact is held (R-STOR-118).
func held(f formatFacts) string {
	r := f.c.Remote
	switch {
	case !f.remote() || r.Fill == nil:
		return no
	case r.FillStaged != nil && r.FillStreams != nil:
		return "read before it is stored; streams to the first client; a large one whose bytes are not read is staged"
	case r.FillStaged != nil:
		return "read before it is stored; a large one is staged"
	case r.FillUnlisted != nil:
		return "read before it is stored unless the metadata list it; streams to the first client"
	case r.FillStreams != nil:
		return "read before it is stored; streams to the first client"
	}
	return "read before it is stored; held back until then"
}

// exposes names the dimensions an endpoint's exposure rules narrow.
func exposes(f formatFacts) string {
	if f.x == nil {
		return no
	}
	var out []string
	for _, d := range []struct {
		has  bool
		name string
	}{{f.x.Packages, "packages"}, {f.x.Versions, "versions"}, {f.x.Tags, "tags"}} {
		if d.has {
			out = append(out, d.name)
		}
	}
	if len(out) == 0 {
		out = []string{"the repository or paths"}
	}
	if f.x.Documents {
		out = append(out, "documents cut to the view")
	}
	if f.x.RepositoryPaths != nil {
		out = append(out, "paths of the whole repository")
	}
	return list(out)
}

// wholeClasses are the classes an endpoint exposes whole.
func wholeClasses(f formatFacts) string {
	if f.x == nil {
		return no
	}
	var out []string
	for c := range f.x.Whole {
		out = append(out, string(c))
	}
	sort.Strings(out)
	return list(out)
}

// signatureKinds are the kinds of signature the format reads, each with its role.
func signatureKinds(f formatFacts) string {
	var out []string
	for _, k := range f.s.Kinds {
		out = append(out, cell(k.Name)+" ("+k.Role+")")
	}
	return list(out)
}

// signs is how Quader signs the format's indexes, and whether its remotes have keys too (ADR-835).
func signs(f formatFacts) string {
	sk := f.d.SigningKeys
	if sk == nil {
		return no
	}
	out := string(sk.Kind) + ", " + string(sk.Rotation)
	if sk.Remotes {
		out += ", remotes too"
	}
	return out
}

// clients are the client programs the format's setup covers.
func clients(f formatFacts) string {
	var out []string
	for _, c := range f.d.Clients {
		t := cell(c.DisplayName)
		if len(c.Versions) > 0 {
			t += " " + strings.Join(c.Versions, ", ")
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return no
	}
	return strings.Join(out, "; ")
}

// namespaces is the kind of namespace the names of the format have.
func namespaces(f formatFacts) string {
	if f.d.Namespaces == nil {
		return no
	}
	return string(f.d.Namespaces.Kind)
}

// deploys says where a package is published beside the client's own command.
func deploys(f formatFacts) string {
	switch {
	case f.d.ServedAtFiles():
		return "its own protocol"
	case f.c.RawDeployer != nil:
		return "yes"
	}
	return no
}

// vulnerabilities says how the format's content is checked for vulnerabilities.
func vulnerabilities(f formatFacts) string {
	if f.c.ImageScanned != nil {
		return "by image contents (" + f.c.ImageScanned.ImageEcosystem() + ")"
	}
	e := ecosystems(f)
	switch {
	case len(e) == 0:
		return no
	case f.c.RepositoryEcosystems != nil:
		return list(e) + ", by the repository's upstream"
	}
	return list(e)
}

// capabilityReference is the developer's page.
func capabilityReference(all []formatFacts) ([]byte, error) {
	id := column{"Format", func(f formatFacts) string { return code(string(f.d.ID)) }}
	caps := func(head string, has func(formatFacts) bool) column {
		return column{head, func(f formatFacts) string { return yes(has(f)) }}
	}
	d := newDoc("What each format can do", "One row per registered format and one column per thing a format may have, read from the code.")
	d.para("The source of a column is the format's `Descriptor`, its `Facts`, the optional interfaces `formats.CapabilitiesOf` finds and the " +
		"declarations of its adapters. What a mechanism does is in its own page; how a format declares it is in [formats.md](formats.md). " +
		"A dash means that the format does not have it. The manual's page for a user is " +
		"[What works with which format](../manual/reference/formats.md).")

	d.heading("Repositories and clients")
	d.formatTable(all, id,
		column{"Name", formatFacts.name},
		column{"Classes", classes},
		column{"Client address", func(f formatFacts) string { return code(f.d.ProtocolBasePath) }},
		column{"Property prefix", func(f formatFacts) string {
			if f.d.PropertyPrefix == "" {
				return no
			}
			return code(f.d.PropertyPrefix)
		}},
		column{"Clients and tested majors", clients},
		caps("Settings of its own", func(f formatFacts) bool { return len(f.d.SettingsSchema) > 0 }),
		column{"Ownership default", func(f formatFacts) string {
			if f.d.OwnershipDefault == "" {
				return no
			}
			return code(f.d.OwnershipDefault)
		}},
		column{"Namespaces", namespaces},
		caps("System repository only", func(f formatFacts) bool { return f.d.SystemOnly }))
	d.para("Settings: `SettingsSchema`, the member of the repository document named after the format.")

	d.heading("The upstream of a remote")
	d.formatTable(all, id,
		column{"Presets", func(f formatFacts) string { return list(presetNames(f)) }},
		column{"Probe", func(f formatFacts) string {
			if f.d.ProbePath == "" {
				if f.d.ProbeBelow != "" {
					return no + ", or " + code(f.d.ProbeBelow)
				}
				return no
			}
			if f.d.ProbeFallbackPath != "" {
				return code(f.d.ProbePath) + ", else " + code(f.d.ProbeFallbackPath)
			}
			if f.d.ProbeBelow != "" {
				return code(f.d.ProbePath) + ", or " + code(f.d.ProbeBelow)
			}
			return code(f.d.ProbePath)
		}},
		caps("Token handshake", func(f formatFacts) bool { return f.c.Remote.Auth != nil }),
		caps("Hint", func(f formatFacts) bool { return f.c.Remote.Hint != nil }),
		caps("Stage Signature", func(f formatFacts) bool { return f.c.Remote.Verify != nil }),
		column{"Own stages", func(f formatFacts) string {
			if f.c.Remote.Stages == nil {
				return no
			}
			return list(f.c.Remote.Stages.ProbeStages())
		}},
		caps("Look up a name", func(f formatFacts) bool { return f.d.Catalogue.Lookup }),
		caps("Search", func(f formatFacts) bool { return f.d.Catalogue.Search }),
		column{"Levels to browse", levels},
		caps("README in the lookup", func(f formatFacts) bool {
			_, ok := f.c.Remote.Catalogue.(discover.Documented)
			return ok
		}))
	d.para("Probe: what the connection test asks below the upstream's address; a dash asks the address itself, and a preset or the remote's settings " +
		"may name another; a place holder stands for what a person names in the test. Hint: `formats.ProbeHinter` reads the answer. Stage Signature: `formats.ProbeVerifier` judges it. " +
		"Own stages: `formats.ProbeStager`'s stages after it.")
	d.reasons(all, "Why an upstream is not searched", func(f formatFacts) string { return f.d.Catalogue.NoSearch })

	d.heading("Mirror, versions and the stored copy")
	d.formatTable(all, id,
		column{"Names for a mirror", mirrorReach},
		caps("Versions the upstream offers", func(f formatFacts) bool { return f.c.Remote.Versions != nil }),
		caps("Renewed when a screen reads", func(f formatFacts) bool { return f.c.Remote.Refresh != nil }),
		caps("Pass-through", func(f formatFacts) bool { return f.d.PassThrough }),
		caps("Sources on other hosts", func(f formatFacts) bool { return f.d.SourceAccess }),
		column{"Announced digest", checksums},
		column{"Hook on a fill", held})
	d.para("Names for a mirror: `discover.Lister.MirrorReach`, what the lines of its scope reach: `list` the upstream's list or feed, `search` " +
		"a wildcard by the upstream's search, `names` whole names only, `upstream` a list or names by the upstream " +
		"([mirror.md](mirror.md)). Versions: `formats.VersionLister` (removed upstream). Renewed: `formats.ViewRefresher`. Pass-through: " +
		"`cache.storeArtifacts: false`; a format without it says why in `catalog.Facts.NoPassThrough`. A large staged fill: `formats.StagedFillInspector`.")

	d.heading("The shadowing check")
	d.formatTable(all, id, column{"What says that a remote member serves a name", shadowing})

	d.heading("Packages and versions")
	d.formatTable(all, id,
		column{"Copy and move", moves},
		column{"Deprecate marks", deprecates},
		caps("Deprecated versions are found", func(f formatFacts) bool { return f.c.Deprecations != nil }),
		caps("Yank", func(f formatFacts) bool { return f.c.Yanker != nil }),
		caps("Version line", func(f formatFacts) bool { return f.c.VersionLine != nil }),
		caps("Protects versions from cleanup", func(f formatFacts) bool { return f.c.CleanupProtector != nil }),
		caps("Versions named in lists", func(f formatFacts) bool { return f.c.VersionNamer != nil }),
		caps("Dependency ranges", func(f formatFacts) bool { return f.c.DependencyRanges != nil }),
		caps("Scripts shown", func(f formatFacts) bool { return f.c.Scripts != nil }),
		caps("Stored files journaled", func(f formatFacts) bool { return f.d.StoredJournal }),
		caps("Pre-release by its data", func(f formatFacts) bool { return f.d.PrereleaseFlag != "" }),
		caps("Versions fixed", func(f formatFacts) bool { return f.d.VersionsFixed }))
	d.para("Versions fixed: a copy out of a remote is not checked against that remote. Version line: major and minor for the cleanup conditions over them. Versions named in lists: `formats.VersionNamer` says what a " +
		"person knows a version by that is a hash. Dependency ranges: **Used by** and the dependents. " +
		"Scripts shown: a version's page shows the scripts its package files carry (`ScriptCarrier`). " +
		"Stored files journaled: `StoredJournal`, the platform's journal names each published, copied or moved file too. Pre-release by its data: `PrereleaseFlag`, a flag of the version " +
		"beside the number's rule, read by the lists, the latest and a download's bounds.")
	d.reasons(all, "Why a format takes no copy", func(f formatFacts) string { return f.d.NoCopy })

	d.heading("Publishing without the client")
	d.formatTable(all, id,
		caps("Upload on its page", func(f formatFacts) bool { return f.upload }),
		caps("Upload token", func(f formatFacts) bool { return f.c.ScreenPublisher != nil }),
		column{"Deploy through `/files/`", deploys},
		caps("Checksum files", func(f formatFacts) bool { return f.d.ChecksumSidecars }),
		caps("Matrix parameters", func(f formatFacts) bool { return f.d.MatrixParameters }))
	d.para("Upload on its page: the set `UPLOAD_FORMATS` of the UI, which names the formats with an upload token and no other (a unit " +
		"test of refdocs holds it), and the generic format's folders. Upload token: `formats.ScreenPublisher`, the operation " +
		"`createUploadToken`.")

	d.heading("Access")
	d.formatTable(all, id,
		column{"Exposure rules narrow", exposes},
		column{"Exposed whole", wholeClasses},
		caps("Wiki content", func(f formatFacts) bool { return f.d.Wiki }),
		caps("Path patterns", func(f formatFacts) bool { return f.d.NoPackageDocument == "" }),
		caps("Index of the whole repository", func(f formatFacts) bool { return f.d.WholeIndex }),
		caps("Unlisted", func(f formatFacts) bool { return f.d.Unlistable }),
		caps("Lower-case paths", func(f formatFacts) bool { return f.d.LowerCasePaths }),
		caps("Priority members", func(f formatFacts) bool { return f.d.PriorityMembers }),
		caps("Pins and claims", func(f formatFacts) bool { return f.d.PinsAndClaims }),
		column{"Signed link, checked against", func(f formatFacts) string {
			var out []string
			for _, l := range f.links {
				out = append(out, cell(l))
			}
			if len(out) == 0 {
				return no
			}
			return strings.Join(out, "; ")
		}})
	d.para("Exposure rules: a dash refuses a rule on the format, and an endpoint with `exposure: rules` shows none of it. Wiki content: the README or the " +
		"documentation has a visibility level of its own. Path patterns: a dash takes only `**` in a grant, a token scope or a rule.")
	d.reasons(all, "Why a package has no document, so that a path pattern cannot narrow it", func(f formatFacts) string { return f.d.NoPackageDocument })
	d.reasons(all, "Why a class is exposed whole", func(f formatFacts) string {
		if f.x == nil {
			return ""
		}
		var out []string
		for c, r := range f.x.Whole {
			out = append(out, string(c)+": "+r)
		}
		sort.Strings(out)
		return strings.Join(out, "; ")
	})

	d.heading("Signatures")
	d.formatTable(all, id,
		column{"Kinds read, with their role", signatureKinds},
		column{"Quader attests", func(f formatFacts) string {
			if f.s.Attests == "" {
				return no
			}
			return cell(f.s.Attests)
		}},
		column{"Quader signs the index", signs},
		caps("Fetched in the background", func(f formatFacts) bool { return f.c.Remote.Signatures != nil }))
	d.reasons(all, "Why a format has no signature", func(f formatFacts) string { return f.s.None })

	d.heading("Vulnerabilities")
	d.formatTable(all, id,
		column{"Advisories of the ecosystem", vulnerabilities})

	d.heading("Upstream presets")
	var rows [][]string
	for _, f := range all {
		for _, p := range f.d.UpstreamPresets {
			var hosts []string
			for _, h := range p.ExtraHosts {
				hosts = append(hosts, code(h.Pattern))
			}
			var delivers []string
			for _, section := range p.DeliverOnly {
				delivers = append(delivers, code(section))
			}
			rows = append(rows, []string{code(string(f.d.ID)), code(p.ID), cell(p.DisplayName), code(p.URL), list(hosts), list(delivers), yes(p.Default), yes(p.Terms != nil)})
		}
	}
	d.table([]string{"Format", "Id and repository key in `upstream`", "Name", "Address", "Further hosts", "Delivers only", "Default", "Terms to confirm"}, rows)
	return d.done("the registered formats (`internal/formats/all`)"), nil
}

// presetNames are the public registries the format offers, its default first.
func presetNames(f formatFacts) []string {
	var first, rest []string
	for _, p := range f.d.UpstreamPresets {
		if p.Default {
			first = append(first, cell(p.DisplayName))
		} else {
			rest = append(rest, cell(p.DisplayName))
		}
	}
	return append(first, rest...)
}

// overviewPage is the manual's page: the part of the facts a user or an administrator looks for, in the words of the screens. A format
// whose one repository is the product's own is left out, because nobody creates or uses one.
func overviewPage(facts []formatFacts) ([]byte, error) {
	var all []formatFacts
	for _, f := range facts {
		if !f.d.SystemOnly {
			all = append(all, f)
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no format a person can create")
	}
	name := column{"Format", formatFacts.name}
	has := func(head string, is func(formatFacts) bool) column {
		return column{head, func(f formatFacts) string { return yes(is(f)) }}
	}
	d := newDoc("What works with which format", "Which format can be mirrored, searched, copied, deprecated and checked for vulnerabilities, in this version.")
	d.para("A dash means that the format does not have it. How each format is set up and used: [Formats](../formats/client-setup.md).")

	d.heading("Repositories")
	d.para("The classes are explained in [Repositories](../use/repositories.md). **Upload** is the button on the repository's page; every format also " +
		"takes what its own client publishes.")
	d.formatTable(all, name,
		column{"Classes", classes},
		has("Upload on the page", func(f formatFacts) bool { return f.upload }),
		has("Own settings", func(f formatFacts) bool { return len(f.d.SettingsSchema) > 0 }))

	d.heading("Remote repositories")
	d.para("What a remote repository can do with its upstream: offer packages it has not stored yet ([the tab Upstream](../security/remote-curation.md#the-tab-upstream)), " +
		"keep a [mirror](../administer/remote-repositories.md#mirror), or pass files through [without a copy](../administer/remote-without-a-copy.md).")
	var remotes []formatFacts
	for _, f := range all {
		if f.remote() {
			remotes = append(remotes, f)
		}
	}
	d.formatTable(remotes, name,
		column{"Offered upstreams", func(f formatFacts) string { return list(presetNames(f)) }},
		has("Look up a name", func(f formatFacts) bool { return f.d.Catalogue.Lookup }),
		has("Search", func(f formatFacts) bool { return f.d.Catalogue.Search }),
		has("Mirror", func(f formatFacts) bool { return f.c.Remote.Mirror != nil }),
		has("Without a copy", func(f formatFacts) bool { return f.d.PassThrough }))

	d.heading("Packages and versions")
	d.para("The actions of a package's page ([Packages](../use/packages.md)), and whether a [cleanup rule](../administer/cleanup-rules.md) can " +
		"count by major or minor version. Copy out of the remote beside: the right you need on the local repository to copy a version " +
		"its neighbour in a virtual repository fetched; to manage, where the copied version would stand in front of the remote's own. " +
		"Where it says to upload, a priority member and a name that another remote beside it holds still take the right to manage.")
	d.formatTable(all, name,
		has("Copy and move", func(f formatFacts) bool { return f.c.ItemsCopier != nil }),
		column{"Copy out of the remote beside", func(f formatFacts) string {
			switch {
			case f.c.ItemsCopier == nil || !f.d.Supports(formats.Remote):
				return no
			case !f.d.PinsAndClaims || f.d.VersionsFixed:
				return "to upload"
			}
			return "to manage"
		}},
		column{"Deprecate", func(f formatFacts) string {
			switch deprecates(f) {
			case string(formats.DeprecatePackage):
				return "the whole package"
			case string(formats.DeprecateVersion):
				return "a version"
			}
			return no
		}},
		has("Yank", func(f formatFacts) bool { return f.c.Yanker != nil }),
		has("Used by", func(f formatFacts) bool { return f.c.DependencyRanges != nil }),
		has("Cleanup by major or minor", func(f formatFacts) bool { return f.c.VersionLine != nil }))

	d.heading("Security and access")
	d.para("[Vulnerabilities](../security/vulnerabilities.md) and [signatures](../security/signatures.md) of what is stored, the rules of an " +
		"[endpoint](../operate/endpoints.md) that shows only a part of a repository, and whether the documentation of a package has a visibility " +
		"level of its own ([Permissions](../administer/permissions.md#visibility-levels)).")
	d.formatTable(all, name,
		column{"Checked for vulnerabilities", checkedText},
		has("Signatures read", func(f formatFacts) bool { return f.s.None == "" }),
		has("Index signed by Quader", func(f formatFacts) bool { return f.d.SigningKeys != nil }),
		has("Endpoint rules", func(f formatFacts) bool { return f.x != nil }),
		has("Visibility of the documentation", func(f formatFacts) bool { return f.d.Wiki }))
	return d.done("the code of the formats"), nil
}

// checkedText says in a user's words how the format's content is checked for vulnerabilities.
func checkedText(f formatFacts) string {
	switch {
	case f.c.ImageScanned != nil:
		return "by the image's contents"
	case f.c.RepositoryEcosystems != nil:
		return "by name and version, in repositories of some upstreams"
	case f.c.Vulnerability != nil:
		return "by name and version"
	}
	return no
}
