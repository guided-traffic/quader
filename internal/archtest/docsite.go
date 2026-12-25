package archtest

// docsSiteCmd is the command of the public documentation site, docsSiteRoot its package (R-ARCH-039, Q-ARCH-1078).
const (
	docsSiteCmd  = "cmd/quader-docs"
	docsSiteRoot = "internal/docsite"
)

// docsSiteAllowed is the whole of this module that the public documentation site's binary may hold: the site and its renderer
// (internal/manual with the embedded sources docs/manual and the build internal/manual/dist), the README renderer's sanitizer for
// the operator's legal texts (internal/packages/readme, with internal/panics, standard library only, which contains a panic of its
// renderings, R-ARCH-028, and internal/bidi, which imports nothing), the hashed-name rule of internal/webui (standard library only; the UI's bundle, internal/webui/dist, is not
// allowed), the TLS reloader and the version. No configuration of the product, no listener
// stage of it, no database, no object store, no outbound client: an internet-facing pod of text holds nothing else.
func docsSiteAllowed() []string {
	return []string{
		docsSiteCmd, docsSiteRoot, "internal/manual", "internal/manual/dist", "docs/manual", "internal/packages/readme",
		"internal/panics", "internal/bidi", "internal/webui", "internal/tlsfiles", "internal/buildinfo",
	}
}

// CheckDocsSiteImports implements the rule of R-ARCH-039: the dependency closure of cmd/quader-docs within this module is
// docsSiteAllowed, transitively, and no other package of this module (the product's binary among them) imports internal/docsite.
// A violation names the chain or the edge.
func CheckDocsSiteImports(module string, pkgs []Package) []Violation {
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	var out []Violation
	for _, p := range pkgs {
		if p.Rel == docsSiteCmd || under(p.Rel, docsSiteRoot) {
			continue
		}
		for _, imp := range p.Imports {
			if target := rel(module, imp); target != imp && under(target, docsSiteRoot) {
				out = append(out, Violation{
					Rule: "R-ARCH-039", From: p.Rel, To: target,
					Detail: "the public documentation site is the image quader-docs alone; the product's packages never link it",
				})
			}
		}
	}
	type step struct{ pkg, via string }
	seen := map[string]bool{}
	var queue []step
	for _, p := range pkgs {
		if p.Rel == docsSiteCmd {
			seen[p.Rel] = true
			queue = append(queue, step{p.Rel, p.Rel})
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur.pkg].Imports {
			target := rel(module, imp)
			if target == imp || seen[target] {
				continue
			}
			seen[target] = true
			chain := cur.via + " -> " + target
			if !inList(target, docsSiteAllowed()) && !under(target, docsSiteRoot) {
				out = append(out, Violation{
					Rule: "R-ARCH-039", From: cur.pkg, To: target,
					Detail: "the internet-facing documentation server holds the site, its renderer, the TLS reloader and the version only (docsSiteAllowed, internal/archtest/docsite.go): " + chain,
				})
				continue
			}
			queue = append(queue, step{target, chain})
		}
	}
	sortViolations(out)
	return out
}
