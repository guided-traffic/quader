package generic

import (
	_ "embed" // the settings schema
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// settingsSchema is the JSON Schema 2020-12 of the generic member of a repository document: moduleLayout (R-GENERIC-012). The
// repository service validates the member against it when a document is written, and GET /api/v1/formats serves it to the forms, which
// show it behind the advanced settings.
//
//go:embed settings.schema.json
var settingsSchema []byte

// The values of generic.moduleLayout (R-GENERIC-012, Q-GENERIC-48).
const (
	// ModuleLayoutNone identifies no module: every file is its own unit.
	ModuleLayoutNone = "none"
	// ModuleLayoutMaven reads modules and versions by the Maven 2 layout.
	ModuleLayoutMaven = "maven"
)

var _ formats.ModuleLayouter = Format{}

// ModuleLayout implements formats.ModuleLayouter: the layout generic.moduleLayout names, nil for none. The member was validated against
// the schema when it was written, so a member that does not parse is read as the default.
func (Format) ModuleLayout(config json.RawMessage) formats.ModuleLayout {
	var doc struct {
		Generic struct {
			ModuleLayout string `json:"moduleLayout"`
		} `json:"generic"`
	}
	if len(config) == 0 || json.Unmarshal(config, &doc) != nil {
		return nil
	}
	if doc.Generic.ModuleLayout == ModuleLayoutMaven {
		return mavenModules{}
	}
	return nil
}

// mavenModules reads a generic repository's paths by the Maven 2 layout, with the leaves the Maven format reads its own with
// (internal/formats/maven2, ADR-523). A module is `groupId:artifactId`, as Maven names its packages (Q-MVN-2).
type mavenModules struct{}

// Module is the module and version of a release's file or a snapshot build's file, its signature and its checksum files. A
// maven-metadata.xml, a base-version name of a snapshot and every path outside the layout are no module's file.
func (mavenModules) Module(path string) (string, string, bool) {
	p, err := layout.Parse(path)
	if err != nil || p.Kind != layout.KindFile {
		return "", "", false
	}
	return p.File.Package(), p.File.Version, true
}

// Version is Maven Resolver's order (version.SortKey) and Maven's pre-release rule (version.IsPrerelease).
func (mavenModules) Version(v string) ([]byte, bool, bool) {
	if version.Check(v) != nil {
		return nil, false, false
	}
	return version.SortKey(v), version.IsPrerelease(v), true
}

// VersionLine is the Maven format's line of a version (version.Line).
func (mavenModules) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	return version.Line(v)
}

// Folder is `<g with / for .>/<a>` of `<g>:<a>`: the folder whose maven-metadata.xml the layout reads as that artifact's.
func (mavenModules) Folder(module string) (string, bool) {
	g, a, ok := strings.Cut(module, ":")
	if !ok {
		return "", false
	}
	folder := strings.ReplaceAll(g, ".", "/") + "/" + a
	p, err := layout.Parse(folder + "/" + layout.MetadataName)
	if err != nil || p.Document.Artifact != (layout.Coordinates{GroupID: g, ArtifactID: a}) {
		return "", false
	}
	return folder, true
}
