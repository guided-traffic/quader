package version

// DependencyKinds are the fields of a DESCRIPTION that name the packages a package uses, in the order Writing R Extensions names them
// (formats/cran.md R-CRAN-025): each is a kind of dependency.
var DependencyKinds = [...]string{"Depends", "Imports", "LinkingTo", "Suggests", "Enhances"}

// Use is a package a dependency field names: once, however often the field names it, with the conditions of all its entries, all of
// which must hold (R-CRAN-003); Base marks one of the packages R ships itself (BasePackage), which no repository holds.
type Use struct {
	Name  string
	Range Range
	Base  bool
}

// Uses reads a dependency field (ParseDependencies) into the packages it names, in the order of each one's first entry, and the
// conditions it puts on R itself, which is no package (Depends: R (>= 4.1)); a field that names none is no use and no condition. A field
// R would refuse is refused with ParseDependencies' error.
func Uses(field string) (uses []Use, r Range, err error) {
	deps, err := ParseDependencies(field)
	if err != nil {
		return nil, nil, err
	}
	at := map[string]int{}
	for _, d := range deps {
		if d.IsR() {
			if d.Condition != nil {
				r = append(r, *d.Condition)
			}
			continue
		}
		i, seen := at[d.Name]
		if !seen {
			i = len(uses)
			at[d.Name] = i
			uses = append(uses, Use{Name: d.Name, Base: BasePackage(d.Name)})
		}
		if d.Condition != nil {
			uses[i].Range = append(uses[i].Range, *d.Condition)
		}
	}
	return uses, r, nil
}
