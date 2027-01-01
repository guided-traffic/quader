package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// importBan forbids an import everywhere except in the listed packages.
type importBan struct {
	rule      string
	forbidden []string // import path prefixes (external modules or standard packages)
	allowedIn []string // module-relative package prefixes that may import them
	why       string
}

func importBans() []importBan {
	return []importBan{
		{
			rule:      "R-ARCH-002",
			forbidden: []string{"github.com/jackc/pgx", "github.com/jackc/pgconn", "github.com/jackc/pgtype", "github.com/jackc/puddle"},
			allowedIn: []string{"internal/meta/postgres", "internal/cluster", "internal/docssearch"},
			why:       "only internal/meta/postgres, internal/cluster and the docs search (its own index database, R-AGENT-016) import pgx",
		},
		{
			rule:      "R-ARCH-002",
			forbidden: []string{"github.com/valkey-io/valkey-go"},
			allowedIn: []string{"internal/cluster/kv"},
			why:       "only internal/cluster/kv imports the Valkey client (R-ARCH-031)",
		},
		{
			rule:      "R-ARCH-002",
			forbidden: []string{"github.com/aws/aws-sdk-go-v2", "github.com/aws/aws-sdk-go", "github.com/aws/smithy-go"},
			allowedIn: []string{"internal/blob/s3"},
			why:       "only internal/blob/s3 and its backup half s3target import the AWS SDK",
		},
		{
			rule:      "R-ARCH-026",
			forbidden: []string{"database/sql", "github.com/jackc/pgx/v5/stdlib"},
			allowedIn: nil,
			why:       "no package imports database/sql or the pgx stdlib adapter",
		},
	}
}

// pathForbids reports whether imp is one of the forbidden import paths or lies below one.
func pathForbids(imp string, forbidden []string) bool {
	return underAny(imp, forbidden)
}

// CheckImportBans implements the import bans of R-ARCH-002 and R-ARCH-026 for
// every package outside the unchecked trees.
func CheckImportBans(pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if underAny(p.Rel, unchecked()) {
			continue
		}
		for _, imp := range p.Imports {
			for _, ban := range importBans() {
				if pathForbids(imp, ban.forbidden) && !underAny(p.Rel, ban.allowedIn) {
					out = append(out, Violation{Rule: ban.rule, From: p.Rel, To: imp, Detail: ban.why})
				}
			}
		}
	}
	sortViolations(out)
	return out
}

// yamlModule is the one YAML module the repository's own code imports; the other stands in go.mod for the modules that need it.
const yamlModule = "go.yaml.in/yaml/v3"

// CheckYAMLModule finds a file below root, a test or a file behind a build tag included, that imports another build of the YAML module.
func CheckYAMLModule(root string) ([]Violation, error) {
	var out []Violation
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (name == "testdata" || name == "node_modules" || name == "third_party" || strings.HasPrefix(name, ".")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			if imp := strings.Trim(i.Path.Value, `"`); under(imp, "gopkg.in/yaml.v3") {
				r, _ := filepath.Rel(root, path)
				out = append(out, Violation{Rule: "R-ARCH-002", From: filepath.ToSlash(r), To: imp, Detail: "the repository's code imports " + yamlModule})
			}
		}
		return nil
	})
	sortViolations(out)
	return out, err
}

// moduleBan forbids an edge inside this module that the layer rule allows: the
// packages below from may not import the packages below forbidden. It names a
// boundary two neighbouring packages keep on purpose (R-ARCH-002), where the
// layers alone would let the import through.
type moduleBan struct {
	rule      string
	from      string   // module-relative package prefix
	forbidden []string // module-relative package prefixes
	// exact are module-relative packages forbidden by their exact path, not their subtree: a leaf below a forbidden
	// package stays importable.
	exact []string
	// transitive extends the ban from the direct imports of the packages below from to everything they depend on inside the
	// module, so an allowed import cannot bring a forbidden package along.
	transitive bool
	why        string
}

func moduleBans() []moduleBan {
	return []moduleBan{
		{
			rule: "R-ARCH-002", from: "internal/items", forbidden: []string{"internal/authz"},
			why: "the item store makes no decision and calls no decision point: whoever commits or removes decided before, and hands the store its checks as callbacks (Q-ARCH-207)",
		},
		{
			rule: "R-ARCH-002", from: "internal/files", forbidden: []string{"internal/blob", "internal/meta/postgres"},
			why: "the generic layer reaches the object store and the items tables only through internal/items (Q-ARCH-206)",
		},
		{
			rule: "R-ARCH-002", from: "internal/api/rawfiles", forbidden: []string{"internal/api/v1"},
			why: "the raw /files/ routes share their conversions and content responses through internal/api/edge, not through the management API (Q-ARCH-206)",
		},
		{
			rule: "R-ARCH-002", from: "internal/api/edge", forbidden: []string{"internal/api/v1"},
			why: "internal/api/edge is what the entry points share; it imports none of them (Q-ARCH-205)",
		},
		{
			rule: "R-ARCH-002", from: "internal/api/login", forbidden: []string{"internal/api/v1"},
			why: "the browser login routes are an entry point of their own; they share conversions through internal/api/edge and never import the management API (Q-AUTH-175)",
		},
		{
			rule: "R-ARCH-002", from: "internal/api/dispatch", forbidden: []string{"internal/api/v1"},
			why: "the format dispatcher is an entry point of its own; it shares conversions through internal/api/edge and never imports the management API (Q-ARCH-205)",
		},
		{
			rule: "R-ARCH-002", from: "internal/formathost", forbidden: []string{"internal/api/v1"},
			why: "the host of the format contract bridges to the domain and shares conversions through internal/api/edge; it never imports the management API (Q-ARCH-205)",
		},
		{
			rule: "R-ARCH-002", from: "internal/mirror", forbidden: []string{"internal/proxy"},
			why: "the mirror engine reaches the remote engine only through mirror.Host and takes the background share from its options; the composition root binds proxy.BackgroundShare (Q-ARCH-322)",
		},
		{
			rule: "R-ARCH-002", from: "internal/proxy", forbidden: []string{"internal/fills"},
			why: "the remote engine reports its downloads through the port proxy.DownloadTracker; the composition root binds the tracker of internal/fills (R-OPS-049)",
		},
		{
			rule: "R-ARCH-002", from: "internal/formathost", forbidden: []string{"internal/formatdata"},
			why: "the data port of a format is bound by the composition root; the host reaches it only through Host.FormatData (Q-ARCH-193)",
		},
		{
			rule: "R-ARCH-002", from: "internal/api/dispatch", transitive: true,
			exact:     []string{"internal/auth", "internal/api/registry"},
			forbidden: []string{"internal/auth/session", "internal/auth/registrytoken", "internal/auth/oidc"},
			why: "the dispatcher's match below /v2/ is shared with the registry's enforcement point through the leaf internal/api/registry/route; " +
				"the dispatcher depends on neither the registry root nor the authentication stage, so the registry root may import it without a cycle (Q-OCI-56)",
		},
	}
}

// CheckModuleBans implements the boundaries of moduleBans over the package graph. A transitive ban follows the module's
// imports of the given packages; a package outside the given set ends the walk.
func CheckModuleBans(module string, pkgs []Package) []Violation {
	imports := map[string][]string{}
	for _, p := range pkgs {
		for _, imp := range p.Imports {
			if target := rel(module, imp); target != imp {
				imports[p.Rel] = append(imports[p.Rel], target)
			}
		}
	}
	var out []Violation
	for _, p := range pkgs {
		for _, ban := range moduleBans() {
			if !under(p.Rel, ban.from) {
				continue
			}
			for _, target := range reached(imports, p.Rel, ban.transitive) {
				if underAny(target, ban.forbidden) || slices.Contains(ban.exact, target) {
					out = append(out, Violation{Rule: ban.rule, From: p.Rel, To: target, Detail: ban.why})
				}
			}
		}
	}
	sortViolations(out)
	return out
}

// reached returns the module packages from imports directly, or, with transitive, every one it depends on, sorted.
func reached(imports map[string][]string, from string, transitive bool) []string {
	if !transitive {
		return imports[from]
	}
	seen := map[string]bool{}
	queue := append([]string(nil), imports[from]...)
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if seen[next] || next == from {
			continue
		}
		seen[next] = true
		queue = append(queue, imports[next]...)
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// formatAllowed is what a format package may import from this module (R-ARCH-008,
// R-ARCH-009): the format contract (internal/formats itself), its own tree, the
// format catalog (the name rule and the exposure versioning it declares), the
// untrusted-content limits and readers (R-ARCH-028), the leaf types of the
// vulnerability scanning (ADR-150) and of the mirror's discovery (ADR-152), the error kinds, the
// configuration types it reads, the observability primitives and the repository name (internal/qname,
// the leaf that spells project and key and builds the address of a repository). Everything else
// a format needs comes through Host. The match is the exact package, so a sibling
// format, the object store, the job queue, the cache registry, the SQL
// transaction type and the infrastructure are all refused.
//
// A format that needs a table registered for backup (internal/backup/tables) or a
// revision column (internal/meta) gets that row added here, with the requirement
// that justifies it.
func formatAllowed() []string {
	return []string{
		"internal/formats", "internal/formats/catalog", "internal/formats/untrusted",
		"internal/vuln/advisory", "internal/vuln/match", "internal/mirror/discover",
		"internal/errs", "internal/config", "internal/observability", "internal/qname",
		// The OpenPGP library of the Debian format, a leaf: the remote class verifies the signatures of its upstream's release
		// documents (R-DEB-020, Q-ARCH-383).
		"internal/openpgp",
		// The vocabulary of the curation of a remote and its compiled delivery rules, leaves: a format filters its documents by the rules
		// of the request's repository and refuses a package they do not deliver (remote-curation.md R-CUR-003, Q-CUR-41).
		"internal/remotecuration", "internal/remotecuration/rules",
		// The encoding of a version's stored sort key, a leaf: a format's view adapter gives the key of its order of versions
		// (api-and-ui.md R-API-029, Q-API-429).
		"internal/formats/versionkey",
		// The one case fold of text, a leaf: a format folds the words of its search and the question it hands the data port
		// (ha-and-helm.md R-HA-013, Q-HA-511).
		"internal/textfold",
		// The one rule for foreign text the database takes, a leaf: a format cleans what a package or an upstream says before it hands it
		// to its data port (architecture.md Q-ARCH-1564).
		"internal/storedtext",
		// The one builder of an upstream address, a leaf: a format's remote adapter appends its segments through it, as the engine
		// does (repositories-and-proxy.md R-REPO-025).
		"internal/upstreamurl",
		// The one way to start a goroutine in a format, a leaf: a panic there is the request's 500, not the end of the process
		// (R-ARCH-028).
		"internal/panics",
		// The bidirectional controls, a leaf: a name a format looks up holds none, as no client's path does (R-ARCH-005).
		"internal/bidi",
		// The rule of a path that names a pickle, a leaf: a format that serves one content under several names asks the checks of a
		// download for the names whose verdict can differ (formats/huggingface.md R-HF-034).
		"internal/malware/picklename",
		// The charge of a request's work memory, a leaf: a format charges the parse of a document to the replica's memory guard before
		// it starts (R-ARCH-005, Q-ARCH-1080).
		"internal/workmem",
		// A listing's row decision compiled into data, a leaf: a format hands the caller's compiled read and its repositories' patterns
		// to its data port's search, whose statement applies them (api-and-ui.md Q-API-489).
		"internal/rowfilter",
		// The checksum files beside a stored file, a leaf: a format that declares catalog.Facts.ChecksumSidecars answers and checks
		// them from its route with the generic layer's functions (storage.md R-STOR-010).
		"internal/sidecar",
		// The readers of a Helm chart, a leaf: the OCI format reads a chart's README and values with it and the Helm format its
		// Chart.yaml, image list and provenance, each one reader of one untrusted form (architecture.md Q-ARCH-1195, Q-ARCH-1210).
		"internal/formats/chartarchive",
		// Helm's reading of a version and a constraint, a leaf: the OCI format holds the `version` of a chart's dependency against the tags
		// with the rule the Helm format uses (formats/oci.md Q-OCI-13060).
		"internal/formats/helm/version",
		// The rules of the Maven 2 layout, leaves: the Maven format reads its paths and versions with them, and a generic repository
		// whose generic.moduleLayout is maven its modules (formats/generic.md R-GENERIC-012, ADR-523).
		"internal/formats/maven2/version", "internal/formats/maven2/layout",
		// The rules every format that builds its index shares, a leaf: a format's index renderer dates and retains its generations
		// with them (repositories-and-proxy.md R-REPO-081).
		"internal/formats/indexbuild",
		// The tag that stands for a member of a virtual repository in an answer, a leaf: the job that merges an index writes it, which
		// imports no contract, and a format reads it (endpoints.md R-EP-018).
		"internal/formats/membertag",
		// The answer of an index a job builds while it is withheld after a restore, over the contract alone: every such format refuses it
		// with one check and one text (repositories-and-proxy.md R-REPO-081, Q-ARCH-1534).
		"internal/formats/indexhold",
		// The name a document made at the request is dated under, and the port that dates it for every replica, over the contract alone
		// (formats/alpine.md Q-APK-45390, formats/composer.md Q-COMPOSER-15390).
		"internal/formats/docstamp",
		// The versions of a remote's cache whose files left it, over the contract alone: a format whose version is its stored files settles
		// its rows with one rule (api-and-ui.md R-API-081).
		"internal/formats/cachedversions",
		// The search guard's reading of a free text, over the contract alone: every format that forwards one asks about its words with it
		// (remote-curation.md R-CUR-002).
		"internal/formats/searchguard",
		// The scan that bounds a YAML document's node tree before it is built, a leaf: a format's reader of YAML refuses and charges by
		// its count (formats/rubygems.md Q-GEMS-34).
		"internal/formats/yamlscan",
		// The rules for the scripts a package file carries, a leaf: every format that reads them keeps their text alike
		// (api-and-ui.md R-UI-221).
		"internal/formats/scripttext",
	}
}

// contractAllowed is what the contract package itself (internal/formats) may
// import: a format's list plus the core types it spells for the formats as
// aliases (the decision point's subject, index and actions, the repository model
// and its canonical path, the opaque transaction) and the content-header wrapper
// that ServeRoute runs every content route through (Q-ARCH-189). A format
// package sees none of them: it names core types through the contract's aliases.
func contractAllowed() []string {
	return append(formatAllowed(), "internal/authz", "internal/repository", "internal/meta", "internal/httpserver/content", "internal/servefacts")
}

// kitAllowed is what the conformance kit (internal/formats/formattest) may
// import: what the contract imports, so that check 7 runs the real ServeRoute and
// the in-memory Host can hold a transaction and a subject (Q-ARCH-216). It still
// refuses the storage implementation, the object store and the rest of the
// infrastructure: the kit runs against an in-memory Host.
func kitAllowed() []string { return contractAllowed() }

// allowedFor returns the allowlist of a package of the formats tree.
func allowedFor(rel string) []string {
	switch {
	case rel == formatRoot:
		return contractAllowed()
	case under(rel, formatKit):
		return kitAllowed()
	}
	return formatAllowed()
}

// formatRoot is the tree of the format plug-ins and their contract.
const formatRoot = "internal/formats"

// formatKit is the conformance kit and its test format.
const formatKit = formatRoot + "/formattest"

// formatAll is the package that registers every format at compile time
// (R-ARCH-010).
const formatAll = formatRoot + "/all"

// formatSelf returns the tree of the format package rel ("internal/formats/npm"
// for "internal/formats/npm/parse"), or the contract itself.
func formatSelf(rel string) string {
	rest := strings.TrimPrefix(rel, formatRoot+"/")
	if rest == rel {
		return formatRoot
	}
	id, _, _ := strings.Cut(rest, "/")
	return formatRoot + "/" + id
}

// CheckModuleImportBans implements the format import rule of R-ARCH-008 as an
// allowlist: a package of the formats tree imports from this module only the
// packages of formatAllowed and its own subpackages. Any other edge, including a
// package that did not exist when the rule was written, is a violation that names
// the edge.
func CheckModuleImportBans(module string, pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if !under(p.Rel, formatRoot) {
			continue
		}
		self := formatSelf(p.Rel)
		allowed := allowedFor(p.Rel)
		for _, imp := range p.Imports {
			target := rel(module, imp)
			if target == imp { // not a package of this module
				continue
			}
			// The registration package imports every format (R-ARCH-010), and only
			// formats: its one job is to call formats.Register for each of them.
			if p.Rel == formatAll && under(target, formatRoot) {
				continue
			}
			// The contract package has no tree of its own to import from.
			own := under(target, self) && (self != formatRoot || target == formatRoot)
			if inList(target, allowed) || own {
				continue
			}
			out = append(out, Violation{
				Rule: "R-ARCH-008", From: p.Rel, To: target,
				Detail: "a format reaches the core only through Host; it may import the format contract, the catalog, the untrusted-content limits, the leaf types of the vulnerability scanning, errs, config types and observability primitives, and nothing else",
			})
		}
	}
	sortViolations(out)
	return out
}

func inList(s string, list []string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}

// CheckStorageValkey implements the import half of R-STOR-046: nothing below
// internal/blob imports the Valkey client. (CheckImportBans already keeps the
// client inside internal/cluster; this check names R-STOR-046 for the blob
// tree so that its failure message points at the storage requirement.)
func CheckStorageValkey(pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if !under(p.Rel, "internal/blob") {
			continue
		}
		for _, imp := range p.Imports {
			if under(imp, "github.com/valkey-io/valkey-go") {
				out = append(out, Violation{
					Rule: "R-STOR-046", From: p.Rel, To: imp,
					Detail: "storage uses Valkey only through the cluster package's callers, never directly",
				})
			}
		}
	}
	sortViolations(out)
	return out
}
