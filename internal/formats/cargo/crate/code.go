package crate

import "slices"

// Code is what of a crate runs on the machine that builds a project depending on it (R-CARGO-007, Q-CARGO-8430), as Cargo 1.100.1 decides
// it. A value of another type is left out and refuses nothing.
type Code struct {
	// BuildScripts are the files of the build script below the package's folder, empty for a crate without one: those package.build names,
	// or build.rs where the key says nothing and the file lies at the package's root. [ParseManifest], which sees no file, leaves nil there.
	BuildScripts []string
	// ProcMacro says that the library is a procedural macro.
	ProcMacro bool
}

// buildScript is the build script where package.build is true or says nothing.
const buildScript = "build.rs"

// codeOf reads p, the table [package], and the table [lib] of the document.
func codeOf(doc, p map[string]any) Code {
	var c Code
	switch v := p["build"].(type) {
	case bool:
		c.BuildScripts = []string{}
		if v {
			c.BuildScripts = []string{buildScript}
		}
	case string:
		if v != "" {
			c.BuildScripts = []string{v}
		}
	case []any: // Cargo's unstable list of several
		c.BuildScripts = append([]string{}, saidList(p, "build")...)
	}
	lib, _ := doc["lib"].(map[string]any)
	if types, ok := lib[either(lib, "crate-type", "crate_type")].([]any); ok {
		c.ProcMacro = slices.Contains(types, any("proc-macro")) // Cargo reads the flag only of a library without a crate type
		return c
	}
	c.ProcMacro, _ = lib[either(lib, "proc-macro", "proc_macro")].(bool)
	return c
}

// atRoot decides what the manifest leaves open: found says that build.rs lies at the package's root.
func (c *Code) atRoot(found bool) {
	switch {
	case c.BuildScripts != nil:
	case found:
		c.BuildScripts = []string{buildScript}
	default:
		c.BuildScripts = []string{}
	}
}
