package archtest

// docsSearchCmd is the docs search's binary, docsSearchRoot its packages (R-AGENT-017).
const (
	docsSearchCmd  = "cmd/quader-docs-search"
	docsSearchRoot = "internal/docssearch"
)

// docsSearchAllowed is the whole of this module that the docs search's binary may hold: the search and its model, the manual it
// indexes (internal/manual with the embedded sources docs/manual, its README sanitizer, internal/panics and internal/bidi), the TLS reloader, the
// version and the fold of a client address its limiter counts by (internal/clientnet, R-AGENT-022). No configuration of the product, no store of it, no outbound client.
func docsSearchAllowed() []string {
	return []string{
		docsSearchCmd, "internal/manual", "docs/manual", "internal/packages/readme", "internal/panics", "internal/bidi",
		"internal/tlsfiles", "internal/buildinfo", "internal/clientnet",
	}
}

// docsSearchImporters may import internal/docssearch besides the binary and the tree itself: the measurement under hack/, the
// integration area under test/, and the image build's writer of the model's SPDX document.
func docsSearchImporters() []string { return []string{"hack", "test", "tools/model-spdx"} }

// CheckDocsSearchImports implements the rule of R-AGENT-017 that the model runs in the docs search's binary alone: no package of this
// module but the binary, the tree itself, hack/, test/ and tools/model-spdx imports internal/docssearch, and the closure of cmd/quader-docs-search
// within this module is internal/docssearch and docsSearchAllowed, transitively. A violation names the edge or the chain.
func CheckDocsSearchImports(module string, pkgs []Package) []Violation {
	byRel := make(map[string]Package, len(pkgs))
	var out []Violation
	for _, p := range pkgs {
		byRel[p.Rel] = p
		if p.Rel == docsSearchCmd || under(p.Rel, docsSearchRoot) || underAny(p.Rel, docsSearchImporters()) {
			continue
		}
		for _, imp := range p.Imports {
			if target := rel(module, imp); target != imp && under(target, docsSearchRoot) {
				out = append(out, Violation{
					Rule: "R-AGENT-017", From: p.Rel, To: target,
					Detail: "the docs search and its model run in quader-docs-search alone; no other binary links them",
				})
			}
		}
	}
	via := map[string]string{docsSearchCmd: docsSearchCmd}
	queue := []string{docsSearchCmd}
	if _, ok := byRel[docsSearchCmd]; !ok {
		queue = nil
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur].Imports {
			target := rel(module, imp)
			if _, seen := via[target]; target == imp || seen {
				continue
			}
			chain := via[cur] + " -> " + target
			via[target] = chain
			if !inList(target, docsSearchAllowed()) && !under(target, docsSearchRoot) {
				out = append(out, Violation{
					Rule: "R-AGENT-017", From: cur, To: target,
					Detail: "quader-docs-search holds the search, its model, the manual, the TLS reloader and the version only (docsSearchAllowed, internal/archtest/docssearch.go): " + chain,
				})
				continue
			}
			queue = append(queue, target)
		}
	}
	sortViolations(out)
	return out
}

// docsSearchBanned are the packages that make quader-docs-search a binary linked against the C library, which the image's distroless
// base does not have: the package hugot itself (it links the CUDA backend; the binary uses hugot's backends and pipelines), the CUDA
// backend, and the loaders of native libraries.
func docsSearchBanned() []string {
	return []string{
		"github.com/knights-analytics/hugot", "github.com/gomlx/compute-cuda", "github.com/ebitengine/purego",
		"github.com/yalue/onnxruntime_go", "github.com/knights-analytics/ortgenai",
	}
}

// CheckDocsSearchStatic implements the rule of R-AGENT-017 that quader-docs-search is a static binary: its closure, third-party code
// included, holds no package of docsSearchBanned (hugot's own path exactly, the others with every package below). A violation names
// the chain.
func CheckDocsSearchStatic(module string, graph Graph) []Violation {
	root := module + "/" + docsSearchCmd
	if _, ok := graph[root]; !ok {
		return []Violation{{Rule: "R-AGENT-017", From: docsSearchCmd, Detail: "the docs search's binary is missing from the package graph"}}
	}
	banned := func(p string) bool {
		bans := docsSearchBanned()
		return p == bans[0] || underAny(p, bans[1:])
	}
	var out []Violation
	via := map[string]string{root: docsSearchCmd}
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range graph[cur] {
			chain := via[cur] + " -> " + rel(module, imp)
			if banned(imp) {
				out = append(out, Violation{
					Rule: "R-AGENT-017", From: rel(module, cur), To: imp,
					Detail: "a package that links the C library, which the distroless base has not (docsSearchBanned, internal/archtest/docssearch.go): " + chain,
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
