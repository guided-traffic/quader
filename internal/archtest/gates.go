package archtest

// gateRule is the requirement the check holds: a download gate decides on the item, its verdicts and the caller's subject, never on
// a header the client sends (malware-scanning.md R-MAL-013; the vulnerability block, the signature gate and the delivery rules
// decide the same way). A client that could talk a gate past a refusal with a header would read what the gate holds back.
const gateRule = "R-MAL-013"

// GatePackages are the packages that decide a download gate: the malware gate, the signature gate, the vulnerability block and the
// delivery rules. Their inputs are values the serve point builds from the item and the caller's subject.
var GatePackages = []string{"internal/malware/gate", "internal/signatures/gate", "internal/vuln/enforce", "internal/remotecuration/rules"}

// gateBanned are the imports through which a gate could read the client's request: net/http (an *http.Request, a Header) and the
// server's request helpers.
var gateBanned = []string{"net/http", "internal/httpserver", "internal/api"}

// CheckGateImports finds every package of gates that imports one of gateBanned, and every package of gates that does not exist.
func CheckGateImports(module string, pkgs []Package, gates []string) []Violation {
	var out []Violation
	found := map[string]bool{}
	for _, p := range pkgs {
		if !underAny(p.Rel, gates) {
			continue
		}
		found[gateOf(p.Rel, gates)] = true
		for _, imp := range p.Imports {
			r := imp
			if under(imp, module) {
				r = rel(module, imp)
			}
			if underAny(r, gateBanned) {
				out = append(out, Violation{
					Rule: gateRule, From: p.Rel, To: imp,
					Detail: "a gate decides on the item and the caller's subject; it reads nothing of the client's request",
				})
			}
		}
	}
	for _, g := range gates {
		if !found[g] {
			out = append(out, Violation{Rule: gateRule, From: g, Detail: "the gate package does not exist; name where the gate is decided now"})
		}
	}
	sortViolations(out)
	return out
}

// gateOf is the entry of gates that rel lies below.
func gateOf(rel string, gates []string) string {
	for _, g := range gates {
		if under(rel, g) {
			return g
		}
	}
	return ""
}
