package archtest

import "path"

// packageInsertMethod is the generated statement that writes a package row, with the folds of its names that the search reads
// (ha-and-helm.md Q-HA-511).
const packageInsertMethod = "InsertPackage"

// packageInsertCallers are the packages that may name the statement: internal/packages, whose Insert folds the names (Q-HA-571), and
// the generated statements that define it. Their subpackages may not.
func packageInsertCallers() []string {
	return []string{"internal/packages", "internal/meta/postgres/q"}
}

// CheckPackageInserts implements the rule of Q-HA-571 that a package row is written through packages.Insert alone: below internal/ and
// cmd/, every other package's non-test Go file that names a selector InsertPackage (a call, a method value, a call through an
// interface) or holds the name in a string literal is a violation. Four journal replays and reinstates called the statement with empty
// folds, and the search never found the rows they made. It reads syntax, not types, as CheckDataKeyCallers does; a statement of
// another name (NPMInsertPackage) is another selector.
func CheckPackageInserts(root string) ([]Violation, error) {
	var out []Violation
	for _, dir := range []string{"internal", "cmd"} {
		err := walkSources(root, dir, false, func(rel string, content []byte) {
			if underAny(rel, unchecked()) || contains(packageInsertCallers(), path.Dir(rel)) {
				return
			}
			for _, what := range selectorNames(rel, content, packageInsertMethod) {
				out = append(out, Violation{
					Rule: "R-HA-013", From: rel, To: what,
					Detail: "a package row is written by packages.Insert, which stores the folds of its names that the search reads (Q-HA-571)",
				})
			}
		})
		if err != nil {
			return nil, err
		}
	}
	sortViolations(out)
	return out, nil
}
