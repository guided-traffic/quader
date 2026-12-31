package archtest

// bastionRoot is the tree of the quader Bastion's own code, bastionCmd the Bastion's own binary (R-BAS-001, Q-BAS-22).
const (
	bastionRoot = "internal/bastion"
	bastionCmd  = "cmd/quader-bastion"
)

// bastionAllowed is what the Bastion's binary and packages may import from this module besides their own tree, and what
// the packages they import may import in turn (R-BAS-001, Q-BAS-51, Q-BAS-129). The role runs none of the main
// installation's subsystems: no PostgreSQL, no object store of the main installation's blobs, no authorization engine, no
// formats, no sessions, no login, no jobs, no remote repositories, no backups. The list is the platform the role shares
// with the others, and each entry is standard library or third-party code only, holds no state of the main installation
// and runs no subsystem:
//
//   - internal/errs, internal/config, internal/buildinfo: error kinds, the configuration trees (the Bastion's
//     is config.BastionConfig) and the version. internal/config is shared whole (D1 of #99, decided by the development
//     agent): it holds the main installation's sections and their validation beside the Bastion's tree, standard library and
//     yaml only, read once at start from the chart's file and reached by no request; the remainder is H-2585 in
//     docs/spec/bastion.md;
//   - internal/qname: the address of a repository (project and key) and the one parser of the protocol paths, standard
//     library only (Q-REPO-212, R-BAS-018);
//   - internal/observability and its health package: logs, metrics, traces and the probes;
//   - internal/tlsfiles and internal/httpserver (with its content wrapper): the TLS reloader, the listeners,
//     the client address and the problem rendering the role shares with the others. The caller of a request, its
//     principal and the authentication stage are internal/httpserver/caller, which the core does not import and the
//     Bastion does not reach;
//   - internal/hostpattern: the spelling of a host pattern, which the shared TLS block's client_dns_names are checked and matched
//     with (R-ARCH-035); a leaf of the standard library;
//   - internal/outbound: the HTTP client factory, the one place an outbound dial is made (R-ARCH-022);
//   - internal/hopmark: the loop mark of a remote's upstream requests, which the chain's RefuseLoops reads and the factory's
//     remote clients send and refuse (repositories-and-proxy.md R-REPO-025); a leaf of errs and the standard library, and the
//     Bastion sets no mark and reads none;
//   - internal/workmem: the context's charger of work memory, which the chain's memory guard puts there (Q-ARCH-1080); a leaf
//     of the standard library, and nothing of the role charges work;
//   - internal/blob/object: the object-store port internal/blob/s3 implements (its interface, values and error kinds), the
//     standard library only; the blob store itself is internal/blob, which is not allowed;
//   - internal/syncwrite: the write of a large local file flushed every 32 MiB (storage.md Q-STOR-486), which the cache's
//     fills use as the main installation's spool does; a leaf of the standard library.
//
// The scoped allowances of bastionScoped hold for a subtree of the Bastion only.
//
// The match is the exact package, so a package that did not exist when the rule was written is refused by
// default. A new entry names the requirement that justifies it.
func bastionAllowed() []string {
	return []string{
		"internal/errs", "internal/config", "internal/buildinfo", "internal/qname",
		"internal/observability", "internal/observability/health",
		"internal/tlsfiles", "internal/hostpattern", "internal/outbound", "internal/hopmark",
		"internal/httpserver", "internal/httpserver/content", "internal/workmem",
		"internal/blob/object",
		"internal/syncwrite",
		// The one case fold of text: the catalogue's search folds as the main installation's does (ha-and-helm.md Q-HA-511).
		"internal/textfold",
		// The set of the bidirectional controls, which the README renderer removes from code; it imports nothing (R-UI-008).
		"internal/bidi",
		// The network a client address counts as, which the guard's keys name (R-BAS-019); the standard library only.
		"internal/clientnet",
		// The one way to start a goroutine in the request path, the standard library only: a panic in a fill or a refresh
		// of the engine is logged and contained, not the end of the role (architecture.md R-ARCH-028).
		"internal/panics",
	}
}

// bastionScoped are the allowances that hold for a subtree of the Bastion only:
//
//   - internal/cluster/kv: the Valkey client and its degradation (R-ARCH-031, R-BAS-034), for the shared state, in
//     internal/bastion/shared and below. Its parent internal/cluster, the change log, the leases and the replica registry of
//     the main installation over PostgreSQL, is not allowed;
//   - internal/blob/s3: the S3 client for the bucket backend of the cache (R-BAS-030), for internal/bastion/cache and below.
//     The backup target and the restore's blob sink are internal/blob/s3/s3target, which is not allowed;
//   - internal/blob/blobcrypt: the stored format of encrypted content, which seals the cache once its chart gives it a key
//     (R-BAS-061), for internal/bastion/cache and below, and which opens an encrypted copy the main installation handed over
//     with its data key (R-BAS-074, Q-BAS-234), for internal/bastion/handover and below. It is a leaf of the standard library
//     (its own test holds that);
//   - internal/packages/readme and internal/legaltext: the README renderer's sanitizer and the choice of a legal page's
//     language, which render the Bastion's own imprint and privacy notice at start (R-BAS-100, Q-BAS-341), for
//     internal/bastion/legal only. Neither imports a package of this module but internal/panics and internal/bidi (the renderer is goldmark,
//     bluemonday and x/net/html; legaltext the standard library);
//   - internal/webui and internal/statusbadge: the handler of an embedded Angular build (the locales, the hashed files, the
//     nonce of a page's policy) and the badge renderer, for internal/bastion/gui only, which serves the Bastion's own bundle
//     with it (R-BAS-116). Both import the standard library only; the main installation's bundle is the package
//     internal/webui/dist, which is not allowed, so its bytes never enter the role's binary through this edge.
//   - internal/formats/huggingface/xet: the Xet codec of the Hugging Face format, whose synthesis of a xorb from a stored file
//     (xet.WriteSynthXorb) a Bastion runs on the file it keeps (formats/huggingface.md R-HF-034, bastion.md Q-BAS-570), for
//     internal/bastion/engine only. It holds no state, runs no subsystem and imports the standard library and lz4 only; the
//     format package itself, internal/formats/huggingface, is not allowed.
func bastionScoped() map[string][]string {
	return map[string][]string{
		"internal/cluster/kv":      {"internal/bastion/shared"},
		"internal/blob/s3":         {"internal/bastion/cache"},
		"internal/blob/blobcrypt":  {"internal/bastion/cache", "internal/bastion/handover"},
		"internal/packages/readme": {"internal/bastion/legal"},
		"internal/legaltext":       {"internal/bastion/legal"},
		"internal/webui":           {"internal/bastion/gui"},
		"internal/statusbadge":     {"internal/bastion/gui"},
		// The synthesis of a Xet xorb from the file a Bastion keeps (Q-BAS-570).
		"internal/formats/huggingface/xet": {"internal/bastion/engine"},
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

// CheckBastionBinary implements the import rule of R-BAS-001 as an allowlist, transitively, from the Bastion's binary
// (cmd/quader-bastion) and every package of its tree (Q-BAS-129). Such a package imports from this module only the packages
// of bastionAllowed, the Bastion's tree and the scoped allowances; any other edge, including the PostgreSQL stores, the blob
// store, the authorization engine, the formats, the sessions and the jobs, is a violation that names the edge. What the
// allowed packages import in turn must be in bastionAllowed too: there is no list of exceptions, so nothing is compiled into
// the role that the role does not run, and a package that enters the closure otherwise is a violation that names the chain
// from the binary or the Bastion's package. The match is exact, so a package written later, a format's among them, is
// refused until it is listed with its reason.
func CheckBastionBinary(module string, pkgs []Package) []Violation {
	var out []Violation
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	type step struct{ pkg, via string }
	var queue []step
	seen := map[string]bool{}
	for _, p := range pkgs {
		if p.Rel != bastionCmd && !under(p.Rel, bastionRoot) {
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
				Detail: "the Bastion links none of the main installation's subsystems; its binary and its packages import the platform packages of bastionAllowed (internal/archtest/bastion.go) and its own tree, and nothing else",
			})
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur.pkg].Imports {
			target := rel(module, imp)
			if target == imp || under(target, bastionRoot) {
				continue
			}
			if !inList(target, bastionAllowed()) {
				if !seen[cur.pkg+" -> "+target] {
					seen[cur.pkg+" -> "+target] = true
					out = append(out, Violation{
						Rule: "R-BAS-001", From: cur.pkg, To: target,
						Detail: "enters the dependency closure of the Bastion's binary through " + cur.via + " -> " + target + "; a platform package the Bastion links imports only bastionAllowed (internal/archtest/bastion.go): split the platform package or add the target with its reason",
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

// bastionModuleBan is a third-party library a read-only, token-only Bastion never contains, matched by its import path: the path
// itself or a path below it.
type bastionModuleBan struct{ prefix, why string }

// bastionModuleBans are the libraries of the main installation's subsystems that a Bastion must never link (R-BAS-001, the owner's
// Bastion principles of 2026-11-26: read-only by construction, token, PAT or certificate only, the smallest footprint). They hold
// for a shared platform package that gains such an import later, which the module allowlist of CheckBastionBinary does not see
// because the import is third-party. Not a positive list of modules: that would turn every update of a dependency into a red test.
func bastionModuleBans() []bastionModuleBan {
	const signing = "the signing and the verification of signatures are the main installation's"
	const api = "the management API: the Bastion serves none (R-BAS-018)"
	return []bastionModuleBan{
		{"github.com/jackc", "PostgreSQL: the Bastion has no database (R-BAS-001)"},
		{"filippo.io/age", "the backups' encryption: the Bastion makes and restores no backup"},
		{"github.com/ProtonMail/go-crypto", signing},
		{"github.com/sigstore", signing},
		{"github.com/notaryproject", signing},
		{"github.com/theupdateframework", signing},
		{"github.com/veraison/go-cose", signing},
		{"github.com/digitorus", signing},
		{"github.com/getkin/kin-openapi", api},
		{"github.com/oapi-codegen", api},
		{"go.etcd.io/bbolt", "a local database file: the Bastion keeps nothing of its own but caches"},
	}
}

// bastionBanOf returns the ban that matches an import path.
func bastionBanOf(path string) (bastionModuleBan, bool) {
	for _, b := range bastionModuleBans() {
		if under(path, b.prefix) {
			return b, true
		}
	}
	return bastionModuleBan{}, false
}

// CheckBastionModules implements the module ban of R-BAS-001: the dependency closure of the Bastion's binary, third-party code
// included, holds no package of bastionModuleBans. A violation names the chain from the binary to the first banned package;
// what a banned library imports of its own is not named again.
func CheckBastionModules(module string, graph Graph) []Violation {
	root := module + "/" + bastionCmd
	if _, ok := graph[root]; !ok {
		return []Violation{{Rule: "R-BAS-001", From: bastionCmd, Detail: "the Bastion's binary is missing from the package graph; the module ban is rooted at it"}}
	}
	var out []Violation
	via := map[string]string{root: bastionCmd}
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		_, curBanned := bastionBanOf(cur)
		for _, imp := range graph[cur] {
			chain := via[cur] + " -> " + rel(module, imp)
			if b, banned := bastionBanOf(imp); banned && !curBanned {
				out = append(out, Violation{
					Rule: "R-BAS-001", From: rel(module, cur), To: imp,
					Detail: "a library the Bastion never contains (" + b.why + "; bastionModuleBans, internal/archtest/bastion.go): " + chain,
				})
				continue
			}
			if _, seen := via[imp]; !seen {
				via[imp] = chain
				queue = append(queue, imp)
			}
		}
	}
	sortViolations(out)
	return out
}

// productCmd is the product's binary.
const productCmd = "cmd/quader"

// productBastionAllowed are the packages of the Bastion's tree the product's binary may link: the wire contract the main
// installation's side speaks (internal/bastion/iface), what a Bastion forwards, which both sides judge by one function
// (internal/bastion/forwardable, R-BAS-014), and the figures of the public catalogue's transfer both sides read
// (internal/bastion/cataloguebounds). All three are leaves (layers.go).
func productBastionAllowed() []string {
	return []string{"internal/bastion/iface", "internal/bastion/forwardable", "internal/bastion/cataloguebounds"}
}

// CheckProductHoldsNoBastion implements the reverse rule of R-BAS-001: the dependency closure of the product's binary holds of the
// Bastion's tree only productBastionAllowed, and no package of this module outside the Bastion's tree and its binary imports the
// Bastion's server. The Bastion runs only from its own image (guidedtraffic/quader-bastion); the product's binary has no path to it.
// A violation names the chain from cmd/quader or the import.
func CheckProductHoldsNoBastion(module string, pkgs []Package) []Violation {
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	var out []Violation
	for _, p := range pkgs {
		if p.Rel == bastionCmd || under(p.Rel, bastionRoot) {
			continue
		}
		for _, imp := range p.Imports {
			if target := rel(module, imp); target == "internal/bastion/server" {
				out = append(out, Violation{
					Rule: "R-BAS-001", From: p.Rel, To: target,
					Detail: "the Bastion's server is the binary quader-bastion's alone; the product's packages never link it",
				})
			}
		}
	}
	via := map[string]string{productCmd: productCmd}
	queue := []string{productCmd}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur].Imports {
			target := rel(module, imp)
			if target == imp {
				continue
			}
			if _, seen := via[target]; seen {
				continue
			}
			chain := via[cur] + " -> " + target
			via[target] = chain
			if under(target, bastionRoot) && !inList(target, productBastionAllowed()) {
				out = append(out, Violation{
					Rule: "R-BAS-001", From: cur, To: target,
					Detail: "the product's binary links of the Bastion's tree only its wire contract (productBastionAllowed, internal/archtest/bastion.go): " + chain,
				})
				continue
			}
			queue = append(queue, target)
		}
	}
	sortViolations(out)
	return out
}
