package archtest

// bastionRoot is the tree of the quader Bastion's own code (R-BAS-001, Q-BAS-22).
const bastionRoot = "internal/bastion"

// bastionAllowed is what the Bastion's packages may import from this module besides their own tree
// (R-BAS-001, Q-BAS-51). The role runs none of the main installation's subsystems: no PostgreSQL, no object
// store of the main installation's blobs, no authorization engine, no formats, no sessions, no login, no jobs,
// no remote repositories. The list is the platform the role shares with the others:
//
//   - internal/errs, internal/config, internal/buildinfo: error kinds, the configuration trees (the Bastion's
//     is config.BastionConfig) and the version;
//   - internal/qname: the address of a repository (project and key) and the one parser of the protocol paths, standard
//     library only (Q-REPO-212, R-BAS-018);
//   - internal/observability and its health package: logs, metrics, traces and the probes;
//   - internal/tlsfiles and internal/httpserver (with its content wrapper): the TLS reloader, the listeners,
//     the client address and the problem rendering the role shares with the others;
//   - internal/outbound: the HTTP client factory, the one place an outbound dial is made (R-ARCH-022);
//   - internal/cluster: the Valkey client and its degradation (R-ARCH-031, R-BAS-034), for the shared state
//     only. cluster also holds the coordination of the main installation, which the Bastion does not use; only
//     its Valkey part is the Bastion's, and the Bastion's packages that import it are internal/bastion/shared
//     and below (a scoped allowance, bastionScoped);
//   - internal/blob/s3: the S3 client for the bucket backend of the cache (R-BAS-030), for internal/bastion/cache
//     and below (scoped);
//   - internal/blob/blobcrypt: the stored format of encrypted content, which seals the cache once its chart gives it
//     a key (R-BAS-061), for internal/bastion/cache and below, and which opens an encrypted copy the main installation
//     handed over with its data key (R-BAS-074, Q-BAS-234), for internal/bastion/handover and below (scoped). It is a
//     leaf of the standard library (its own test holds that), so it brings nothing of the main installation into the
//     role.
//   - internal/syncwrite: the write of a large local file flushed every 32 MiB (storage.md Q-STOR-486), which the cache's
//     fills use as the main installation's spool does; a leaf of the standard library.
//   - internal/packages/readme and internal/legaltext: the README renderer's sanitizer and the choice of a legal page's
//     language, which render the Bastion's own imprint and privacy notice at start (R-BAS-100, Q-BAS-341), for
//     internal/bastion/legal only (scoped). Neither imports a package of this module (the renderer is goldmark, bluemonday and
//     x/net/html; legaltext the standard library), so they bring nothing of the main installation into the role.
//   - internal/webui: the handler of an embedded Angular build (the locales, the hashed files, the nonce of a page's policy), for
//     internal/bastion/gui only (scoped), which serves the Bastion's own bundle with it (R-BAS-116). It imports the standard
//     library only; the main installation's bundle is the package internal/webui/dist, which is not allowed, so its bytes never
//     enter the role's binary through this edge.
//
// The match is the exact package, so a package that did not exist when the rule was written is refused by
// default. A new entry names the requirement that justifies it.
//
// The rule is transitive (Q-BAS-129): what the allowed packages import in turn is held to the same list plus
// bastionTransitive, so the Bastion's dependency closure is these lists and nothing else.
func bastionAllowed() []string {
	return []string{
		"internal/errs", "internal/config", "internal/buildinfo", "internal/qname",
		"internal/observability", "internal/observability/health",
		"internal/tlsfiles", "internal/outbound",
		"internal/httpserver", "internal/httpserver/content",
		"internal/syncwrite",
		// The one case fold of text: the catalogue's search folds as the main installation's does (ha-and-helm.md Q-HA-511).
		"internal/textfold",
		// The one way to start a goroutine in the request path, the standard library only: a panic in a fill or a refresh
		// of the engine is logged and contained, not the end of the role (architecture.md R-ARCH-028).
		"internal/panics",
	}
}

// bastionScoped are the allowances that hold for a subtree of the Bastion only.
func bastionScoped() map[string][]string {
	return map[string][]string{
		"internal/cluster":         {"internal/bastion/shared"},
		"internal/blob/s3":         {"internal/bastion/cache"},
		"internal/blob/blobcrypt":  {"internal/bastion/cache", "internal/bastion/handover"},
		"internal/packages/readme": {"internal/bastion/legal"},
		"internal/legaltext":       {"internal/bastion/legal"},
		"internal/webui":           {"internal/bastion/gui"},
		"internal/statusbadge":     {"internal/bastion/gui"},
	}
}

// guiRoot is the Bastion's web interface, guiForbidden what it must never reach, directly or through another package of the
// Bastion's tree (R-BAS-116, W-35's B.7): the client of the main installation, the handover's link client and the engine, which
// forwards and fills. A page view is answered from the catalogue alone, so no request of the web interface can ever become a
// request to the main installation.
const guiRoot = "internal/bastion/gui"

func guiForbidden() []string {
	return []string{"internal/bastion/mainclient", "internal/bastion/handover", "internal/bastion/engine"}
}

// CheckBastionGUIImports implements the rule of R-BAS-116: the dependency closure of internal/bastion/gui holds none of
// guiForbidden. A violation names the chain.
func CheckBastionGUIImports(module string, pkgs []Package) []Violation {
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	var out []Violation
	type step struct{ pkg, via string }
	seen := map[string]bool{}
	var queue []step
	for _, p := range pkgs {
		if under(p.Rel, guiRoot) && !seen[p.Rel] {
			seen[p.Rel] = true
			queue = append(queue, step{p.Rel, p.Rel})
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur.pkg].Imports {
			target := rel(module, imp)
			if target == imp {
				continue
			}
			if underAny(target, guiForbidden()) {
				out = append(out, Violation{
					Rule: "R-BAS-116", From: cur.pkg, To: target,
					Detail: "the Bastion's web interface answers from the public catalogue alone and never reaches the main installation: " +
						cur.via + " -> " + target,
				})
				continue
			}
			if !seen[target] {
				seen[target] = true
				queue = append(queue, step{target, cur.via + " -> " + target})
			}
		}
	}
	sortViolations(out)
	return out
}

// bastionTransitive are the packages that enter the Bastion's dependency closure only because an allowed
// platform package imports them (Q-BAS-129). They are compiled into the role's binary; the role does not use or
// enable them: it opens no PostgreSQL pool, no object store of the main installation and builds no
// authorization engine (R-BAS-001; proven at runtime by TestR_BAS_001_TheRoleOpensNoConnectionToPostgreSQL in
// internal/bastion/server). A package that is neither here nor allowed above and enters the closure is a
// violation that names the chain. Narrowing them means splitting the importing platform package (H-473).
func bastionTransitive() map[string]transitiveEntry {
	cluster := []string{"internal/cluster"}
	httpserver := []string{"internal/httpserver"}
	const viaCluster = "internal/cluster holds the Valkey client the Bastion's shared state uses and, in the same package, the change log, the advisory locks and the replica registry of the main installation, which import "
	const viaHTTP = "internal/httpserver (the listeners and the request context the role shares) carries "
	return map[string]transitiveEntry{
		"internal/meta":            {cluster, viaCluster + "the metadata interfaces (changelog_notify.go, locks.go, signal_coalescer.go)"},
		"internal/meta/postgres":   {cluster, viaCluster + "the PostgreSQL store of the change log and the locks (changelog.go, locks.go); the role opens no pool"},
		"internal/meta/postgres/q": {cluster, viaCluster + "the generated queries of the change log and the replica registry"},
		"internal/backup/tables":   {cluster, viaCluster + "the table registry of the change log (changelog_tables.go, replica_tables.go)"},
		"internal/formats/catalog": {cluster, viaCluster + "the list of format areas of the change log (areas.go)"},
		"internal/audit":           {httpserver, viaHTTP + "SourceFrom, which builds the source of an audit event (audit.go); the role records no audit event of its own, its download reports go to the main installation (R-BAS-039)"},
		"internal/auth/scope":      {httpserver, viaHTTP + "the scope type of the request's Principal (principal.go)"},
		"internal/ci/claims":       {httpserver, viaHTTP + "the frozen CI claims of the request's Principal (principal.go)"},
		"internal/ci/reason":       {httpserver, viaHTTP + "the reasons of the claims package, which the Principal's type reaches"},
		"internal/backup/target":   {[]string{"internal/blob/s3"}, "internal/blob/s3 implements the backup target port (target.go, target_writer.go, target_copy.go) in the package that owns the AWS SDK; the Bastion's cache uses the S3 client only, never the target"},
		"internal/backup/format":   {[]string{"internal/blob/s3"}, "internal/blob/s3 names the digest type of the restore's blob sink (blobsink.go) in the package that owns the AWS SDK; the Bastion's cache uses the S3 client only, never the sink"},
		"internal/blob":            {[]string{"internal/blob/s3"}, "internal/blob/s3 implements the blob store interface of the main installation; the Bastion's cache uses the S3 client only, never the interface"},
		"internal/blob/blobcrypt":  {[]string{"internal/blob/s3"}, "internal/blob, which internal/blob/s3 brings in, names the stored format's keys (blob.Store.CopyDataKey returns a blobcrypt.DataKey, storage.md R-STOR-083); a leaf of the standard library, which the Bastion's cache imports directly anyway (R-BAS-061)"},
		"internal/workmem":         {httpserver, viaHTTP + "the request's ticket of the memory guard as the context's charger of work memory (memory.go, Q-ARCH-1080); a leaf of the standard library, and nothing of the role charges work"},
		"internal/hopmark":         {[]string{"internal/httpserver", "internal/outbound"}, "the loop mark of a remote's upstream requests, which the chain's RefuseLoops reads and the factory's remote clients send and refuse (repositories-and-proxy.md R-REPO-025); a leaf of errs and the standard library, and the Bastion sets no mark and reads none, so neither half runs in the role"},
	}
}

// transitiveEntry is an exception of bastionTransitive: the allowed platform packages that may import it (an
// exception is not a free pass for any platform package; the packages below an exception import one another
// freely, they are the exception's own tree) and why it is there.
type transitiveEntry struct {
	importers []string
	reason    string
}

// CheckBastionImports implements the import rule of R-BAS-001 as an allowlist, transitively. A package of the
// Bastion's tree imports from this module only the packages of bastionAllowed, its own tree and the scoped
// allowances; any other edge, including the PostgreSQL stores, the blob store, the authorization engine, the
// formats, the sessions and the jobs, is a violation that names the edge. What the allowed platform packages
// import in turn must be allowed or listed in bastionTransitive with its reason; a package that enters the
// closure otherwise is a violation that names the chain from the Bastion's package.
func CheckBastionImports(module string, pkgs []Package) []Violation {
	var out []Violation
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	type step struct{ pkg, via string }
	var queue []step
	seen := map[string]bool{}
	for _, p := range pkgs {
		if !under(p.Rel, bastionRoot) {
			continue
		}
		for _, imp := range p.Imports {
			target := rel(module, imp)
			if target == imp || under(target, bastionRoot) { // not a package of this module, or the Bastion's own
				continue
			}
			if inList(target, bastionAllowed()) || underAny(p.Rel, bastionScoped()[target]) {
				if !seen[target] {
					seen[target] = true
					queue = append(queue, step{target, p.Rel + " -> " + target})
				}
				continue
			}
			out = append(out, Violation{
				Rule: "R-BAS-001", From: p.Rel, To: target,
				Detail: "the role bastion enables none of the main installation's subsystems; its packages import the platform packages of bastionAllowed (internal/archtest/bastion.go) and their own tree, and nothing else",
			})
		}
	}
	exceptions := bastionTransitive()
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur.pkg].Imports {
			target := rel(module, imp)
			if target == imp || under(target, bastionRoot) {
				continue
			}
			e, listed := exceptions[target]
			_, fromException := exceptions[cur.pkg]
			ok := inList(target, bastionAllowed()) || (listed && (fromException || inList(cur.pkg, e.importers)))
			if !ok {
				if !seen[cur.pkg+" -> "+target] {
					seen[cur.pkg+" -> "+target] = true
					out = append(out, Violation{
						Rule: "R-BAS-001", From: cur.pkg, To: target,
						Detail: "enters the dependency closure of the role bastion through " + cur.via + " -> " + target + "; list the edge in bastionTransitive with its reason (internal/archtest/bastion.go) or stop the platform package importing it",
					})
				}
				continue
			}
			if !seen[target] {
				seen[target] = true
				queue = append(queue, step{target, cur.via + " -> " + target})
			}
		}
	}
	sortViolations(out)
	return out
}
