package authz

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// lowerNames is the name rule of a format whose package names compare
// case-insensitively (NuGet's): the one normaliser that folds names and patterns.
type lowerNames struct{}

func (lowerNames) Normalize(name string) (string, bool) { return strings.ToLower(name), name != "" }

// exactNames is the name rule of a format whose names compare as written (npm's).
type exactNames struct{}

func (exactNames) Normalize(name string) (string, bool) { return name, name != "" }

// testRegistry holds the formats the decision point's tests name: generic (paths
// only, exposable through paths alone), an npm-like format (names, versions and
// tags are narrowed by exposure rules), and a NuGet-like format with
// case-insensitive names that is not exposable. The decision point knows nothing
// of these formats but what the registry says.
func testRegistry() *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{
		Facts:    catalog.Facts{ID: "generic", Classes: []catalog.Class{catalog.Local}, Layout: "generic", PatternSubject: catalog.SubjectPath},
		Exposure: catalog.Exposure{Exposable: true},
	})
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "npm", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "npm",
			PatternSubject: catalog.SubjectName, PackageNames: true,
		},
		Names:           exactNames{},
		DocumentPath:    npmDocumentPath,
		DocumentRewrite: []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1`}},
		InPackage:       npmInPackage,
		Exposure:        catalog.Exposure{Exposable: true, Packages: true, Versions: true, Tags: true, Versioning: semverish{}},
	})
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "nuget", Classes: []catalog.Class{catalog.Local, catalog.Remote, catalog.Virtual}, Layout: "nuget",
			PatternSubject: catalog.SubjectName, PackageNames: true, LowerCasePaths: true,
		},
		Names:           lowerNames{},
		DocumentPath:    nugetDocumentPath,
		DocumentRewrite: []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1/index.json`}},
	})
	// Two formats whose packages have no document and so no path (catalog.Facts.NoPackageDocument, Q-AUTHZ-343): an APT-like
	// one that no exposure rule narrows, and a database-like one an exposure rule narrows by paths alone, as ClamAV's.
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "apt", Classes: []catalog.Class{catalog.Local, catalog.Virtual}, Layout: "apt", PatternSubject: catalog.SubjectName,
			PackageNames: true, NoPackageDocument: "an APT archive has no document per package", WholeIndex: true,
		},
		Names:           exactNames{},
		DocumentPath:    noDocumentPath,
		DocumentRewrite: []catalog.Rewrite{},
	})
	r.Register(catalog.Entry{
		Facts: catalog.Facts{
			ID: "defs", Classes: []catalog.Class{catalog.Local}, Layout: "defs", PatternSubject: catalog.SubjectPath, PackageNames: true,
			NoPackageDocument: "a database has no document of its own",
		},
		Names:        exactNames{},
		DocumentPath: noDocumentPath,
		Exposure:     catalog.Exposure{Exposable: true},
	})
	return r
}

// noDocumentPath is the package document path of a format whose packages have none: no path for any name, as
// formats.CatalogEntry derives it from a PackageDocumentPath that reports ok false.
func noDocumentPath(string) (string, bool) { return "", false }

// npmDocumentPath is the package document path of the npm-like format: the name itself, as npm's (R-NPM-003).
func npmDocumentPath(name string) (string, bool) { return name, name != "" }

// nugetDocumentPath is the package document path of the NuGet-like format: "{lower_id}/index.json", as NuGet's
// (R-NUGET-001).
func nugetDocumentPath(name string) (string, bool) {
	return strings.ToLower(name) + "/index.json", name != ""
}

// npmInPackage stands for the rule formats.Register derives (catalog.Entry.InPackage, Q-AUTHZ-255): a pattern with a "-"
// segment after the name names the files of one package.
func npmInPackage(pattern string) (string, bool) {
	if pkg, rest, ok := strings.Cut(pattern, "/-/"); ok && rest != "" && !strings.Contains(pkg, "*") {
		return pkg, true
	}
	return "", false
}

// npmTarballPath is the path of a version's tarball in the npm-like format: "<name>/-/<basename>-<version>.tgz", as npm's
// (R-NPM-006). A version with a slash is no version.
func npmTarballPath(name, version string) (string, bool) {
	if name == "" || version == "" || strings.Contains(version, "/") {
		return "", false
	}
	base := name[strings.LastIndexByte(name, '/')+1:]
	return name + "/-/" + base + "-" + version + ".tgz", true
}
