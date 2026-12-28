package repository

// Assemble returns a copy of a virtual repository that holds the given members, deploy target and
// merged-metadata period the way the snapshot links them: Members, DeployTarget and Virtual answer
// from them. A member that is itself an assembled virtual repository is expanded as the snapshot
// expands a nested virtual repository (R-REPO-018): Members answers its effective members in its
// place, unless it takes no part (disabled, or a Lifecycle other than Active, the zero value
// included). Production code never calls it, the snapshot is the only source of a repository with
// members; it exists so that the packages that resolve through a virtual repository can test
// against one without a database (internal/virtual, internal/formathost, the format kit). The pin
// rules are not assembled: routing is replaced in such tests.
func Assemble(v Repository, members []Repository, target *Repository, mergedTTLSeconds int) Repository {
	keys := make([]string, len(members))
	for i, m := range members {
		keys[i] = MemberRef(v.Name.Project, m.Name)
	}
	st := &virtualState{
		settings: VirtualSettings{Members: keys, MergedMetadataTTLSeconds: &mergedTTLSeconds, Pinning: Pinning{Rules: []PinRule{}}},
		direct:   append([]Repository(nil), members...),
	}
	st.link(v.Name, v.Format)
	if target != nil {
		t := *target
		st.target = &t
		k := MemberRef(v.Name.Project, target.Name)
		st.settings.DeployTarget = &k
	}
	v.virt = st
	return v
}
