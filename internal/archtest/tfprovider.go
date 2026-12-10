package archtest

// The Terraform provider's tree and binary (terraform-provider.md R-TFP-001, Q-TFP-2).
const (
	tfproviderRoot = "internal/tfprovider"
	tfproviderCmd  = "cmd/terraform-provider-quader"
)

// tfproviderAllowed is what the provider's binary and packages import from this module besides their own tree: the build's
// version, a leaf of the standard library, which the binary hands to the provider as its version (Q-TFP-3). The provider is a
// client of the management API: it reaches the server through the generated client of internal/tfprovider/gen only, so an
// import of a server package, the API's own models among them, is a violation. The match is exact.
func tfproviderAllowed() []string {
	return []string{"internal/buildinfo"}
}

// CheckTerraformProvider implements both directions of R-TFP-001. The provider's binary and every package of its tree import
// from this module only their own tree and tfproviderAllowed, and what those import is in tfproviderAllowed too; and the
// dependency closure of the server's binary (cmd/quader) reaches no package of the provider's tree. A violation names the
// edge, or the chain from cmd/quader.
func CheckTerraformProvider(module string, pkgs []Package) []Violation {
	byRel := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byRel[p.Rel] = p
	}
	var out []Violation
	seen := map[string]bool{}
	var queue []string
	for _, p := range pkgs {
		if p.Rel != tfproviderCmd && !under(p.Rel, tfproviderRoot) {
			continue
		}
		for _, imp := range p.Imports {
			target := rel(module, imp)
			if target == imp || under(target, tfproviderRoot) {
				continue
			}
			if !inList(target, tfproviderAllowed()) {
				out = append(out, Violation{
					Rule: "R-TFP-001", From: p.Rel, To: target,
					Detail: "the Terraform provider is a client of the management API and links no package of the server; it imports its own tree and tfproviderAllowed (internal/archtest/tfprovider.go)",
				})
				continue
			}
			if !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, imp := range byRel[cur].Imports {
			if target := rel(module, imp); target != imp && !inList(target, tfproviderAllowed()) {
				out = append(out, Violation{
					Rule: "R-TFP-001", From: cur, To: target,
					Detail: "enters the Terraform provider's binary through " + cur + "; a package the provider links imports only tfproviderAllowed (internal/archtest/tfprovider.go)",
				})
			}
		}
	}
	via := map[string]string{productCmd: productCmd}
	reach := []string{productCmd}
	for len(reach) > 0 {
		cur := reach[0]
		reach = reach[1:]
		for _, imp := range byRel[cur].Imports {
			target := rel(module, imp)
			if target == imp {
				continue
			}
			if _, ok := via[target]; ok {
				continue
			}
			via[target] = via[cur] + " -> " + target
			if under(target, tfproviderRoot) {
				out = append(out, Violation{
					Rule: "R-TFP-001", From: cur, To: target,
					Detail: "the server's binary links no package of the Terraform provider: " + via[target],
				})
				continue
			}
			reach = append(reach, target)
		}
	}
	sortViolations(out)
	return out
}
