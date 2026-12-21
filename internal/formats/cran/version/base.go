package version

// BasePackage reports a package R itself ships with priority "base" (R 4.6.2's `rownames(installed.packages(priority = "base"))`), by
// its name as written: a dependency on one of them is met by R alone, so no repository holds it and nothing looks it up (formats/cran.md
// R-CRAN-025). Names are case-sensitive, so `Stats` is no base package.
func BasePackage(name string) bool {
	switch name {
	case "base", "compiler", "datasets", "graphics", "grDevices", "grid", "methods",
		"parallel", "splines", "stats", "stats4", "tcltk", "tools", "utils":
		return true
	}
	return false
}
