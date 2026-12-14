package formats

import "encoding/json"

// ModuleLayouter is the optional interface of a [Format] without package names whose repositories may name a layout in a setting, so
// that the version-oriented functions identify modules and versions in their paths: the cleanup rules' conditions over versions and the
// latest-version lookup (formats/generic.md R-GENERIC-012, ADR-523). The layout decides nothing about storage or resolution. ModuleLayout
// reads a repository's configuration document and returns the layout it names, nil when it names none. [CapabilitiesOf] finds it.
type ModuleLayouter interface {
	ModuleLayout(config json.RawMessage) ModuleLayout
}

// ModuleLayout reads the modules and versions of a repository's paths ([ModuleLayouter]). It is a constant of the layout: it reads
// nothing but its arguments.
type ModuleLayout interface {
	// Module reads a stored file's path below the repository's root: its module (the name the layout gives it, `org.acme:app`) and
	// its version; ok is false for a path outside the layout, which no version-oriented function selects.
	Module(path string) (module, version string, ok bool)
	// Version reads a version of the layout: its stored sort key (internal/formats/versionkey) and whether it is a pre-release; ok is
	// false for a string that is no version of the layout.
	Version(version string) (sortKey []byte, prerelease, ok bool)
	// VersionLine is [VersionLiner]'s answer for a version of the layout.
	VersionLine(version string) (major, minor, patch, line string, ok bool)
	// Folder is the folder below the root whose child folders are a module's versions (`org/acme/app` of `org.acme:app`); ok is false
	// for a string that names no module of the layout.
	Folder(module string) (folder string, ok bool)
}
