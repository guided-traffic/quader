package formats

// OwnVersions is the number of live versions of a package that are the repository's own, those without the mark of an upstream's version
// ([VersionRow.Upstream]). A name is the repository's own from the first of them on: a write that brings one while there is none runs the
// shadowing check (repositories-and-proxy.md R-REPO-048) and asks the namespace auto claim (R-REPO-023), whatever copies of an upstream's
// versions the package holds. The ownership rule counts every live version instead (authorization.md R-AUTHZ-018,
// [OwnershipWrite.FirstVersion]).
func OwnVersions(live []VersionRow) int {
	n := 0
	for _, v := range live {
		if !v.Upstream {
			n++
		}
	}
	return n
}
