package maven

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// The package screens of the format (R-MVN-021, R-MVN-023): a version row is keyed by its version folder and ordered by Maven's order
// (R-MVN-004), and described by what its POM and its main JAR left in its attributes (rows.Facts) and by its live files:
//
//	summary  the POM's description
//	details  + the licences' names, kind "maven-artifact", pom (packaging, name, url, parent, scm, relocation), licenses (name and
//	         url), dependencies (a group per scope), java and plugin (read from the main JAR's content), files (per classifier and
//	         extension the newest build's file, the POM first, then the main artifact, then the classified ones, each with its size,
//	         its build and its `.asc`), and of a snapshot version earlierBuilds and earlierBuildCount (R-MVN-009)

// Facts is the part of the data port (Store) the screens and the extractors of the runtime and the dependencies read and write
// (R-MVN-021, R-MVN-023).
type Facts interface {
	// PutVersionFacts writes, in tx, the rows of the runtime and the dependencies (package_runtimes, package_dependencies) a version
	// declares, from the JSON of its facts; nil facts declare none.
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, facts []byte) error
	// ViewVersions reads what the screens show of versions: their attributes and, when files is set, per classifier and extension the
	// newest build's live file. A version the port does not find is absent.
	ViewVersions(ctx context.Context, vs []rows.VersionRef, files bool) (map[int64]rows.ViewVersion, error)
	// ViewFind returns at most limit versions of the repositories (qualified names) whose POM's description contains text in any case.
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
}

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by Maven's order, two versions it makes equal by their text (R-MVN-004, Q-MVN-4).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a version with a qualifier below the release and for every snapshot version (R-MVN-004).
func (viewAdapter) Prerelease(v string) bool { return version.IsPrerelease(v) }

// Stored lists the versions a local repository serves of a package: those that hold a file, the newest deploy first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	g, a, ok := strings.Cut(q.Package, ":")
	if q.Repo.Class != formats.Local || q.Limit <= 0 || !ok {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, g, a, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve holds no file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find searches the POMs' descriptions; a POM has no keywords, so a search by keyword finds nothing.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, limit)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// Describe reads the versions' attributes, and with the details their files, in one call of the data port (the table at the top of
// this file). Attributes that are no facts of a POM describe nothing.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	refs := make([]rows.VersionRef, 0, len(vs))
	for _, v := range vs {
		if g, a, ok := strings.Cut(v.Package, ":"); ok {
			refs = append(refs, rows.VersionRef{ID: int64(v.ID), GroupID: g, ArtifactID: a, Version: v.Version})
		}
	}
	if len(refs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	details := want.Has(formats.ViewDetails)
	got, err := st.ViewVersions(ctx, refs, details)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		r, ok := got[int64(v.ID)]
		if !ok {
			continue
		}
		var fx facts
		if len(r.Attributes) > 0 && json.Unmarshal(r.Attributes, &fx) != nil {
			continue
		}
		d := formats.ViewData{Description: fx.Description}
		if details {
			describeVersion(&d, fx, r.Files)
			earlierBuilds(&d, r)
		}
		out[v.ID] = d
	}
	return out, nil
}

// The members of a version's metadata (R-MVN-021, R-MVN-023).
const (
	memberKind         = "kind"
	memberPOM          = "pom"
	memberLicenses     = "licenses"
	memberDependencies = "dependencies"
	memberJava         = "java"
	memberPlugin       = "plugin"
	memberFiles        = "files"
	memberEarlier      = "earlierBuilds"
	memberEarlierCount = "earlierBuildCount"
	kindArtifact       = "maven-artifact"
)

// pomView is the member pom: what the POM says of the version beyond its description, its licences and its dependencies.
type pomView struct {
	Packaging  string            `json:"packaging,omitempty"`
	Name       string            `json:"name,omitempty"`
	URL        string            `json:"url,omitempty"`
	Parent     *rows.Coordinates `json:"parent,omitempty"`
	SCM        *rows.SCM         `json:"scm,omitempty"`
	Relocation *rows.Relocation  `json:"relocation,omitempty"`
}

// scopeView is one group of the member dependencies: the dependencies of one scope, in the POM's order.
type scopeView struct {
	Scope        string            `json:"scope"`
	Dependencies []rows.Dependency `json:"dependencies"`
}

// pluginView is the member plugin: the goal prefix of the main JAR's plugin descriptor (Q-MVN-12).
type pluginView struct {
	GoalPrefix string `json:"goalPrefix"`
	Name       string `json:"name,omitempty"`
}

// fileView is one entry of the member files. A hash is no member: it stands in the file's details (R-UI-283).
type fileView struct {
	Path       string `json:"path"`
	Classifier string `json:"classifier,omitempty"`
	Extension  string `json:"extension"`
	Size       int64  `json:"size"`
	// Build is the stamp of the snapshot build the file belongs to, "" for a release's file.
	Build string `json:"build,omitempty"`
	// Signature is the path of the file's `.asc`, "" for none.
	Signature string `json:"signature,omitempty"`
}

// buildView is one entry of the member earlierBuilds: a live build of a snapshot version below its newest (R-MVN-009), named by its
// stamp and its time as a person reads it.
type buildView struct {
	Build    string    `json:"build"`
	Number   int       `json:"number"`
	BuiltAt  time.Time `json:"builtAt"`
	StoredAt time.Time `json:"storedAt"`
	// Uploader is the name of the principal that stored the build, absent for none and for a caller who is not told it.
	Uploader string `json:"uploader,omitempty"`
	Size     int64  `json:"size"`
}

// earlierBuilds adds a snapshot version's live builds below its newest, newest first, at most rows.MaxEarlierBuilds, and the count of
// them all (R-MVN-009, R-MVN-021); a release and a snapshot version of one build get neither. A caller who is not told who uploaded reads
// the list without the uploaders.
func earlierBuilds(d *formats.ViewData, r rows.ViewVersion) {
	if len(r.EarlierBuilds) == 0 {
		return
	}
	list := make([]buildView, len(r.EarlierBuilds))
	for i, b := range r.EarlierBuilds {
		list[i] = buildView{
			Build: layout.Build{Number: b.Number, Time: b.Time}.String(), Number: b.Number, BuiltAt: b.Time.UTC(), StoredAt: b.StoredAt.UTC(),
			Uploader: b.Uploader, Size: b.Size,
		}
	}
	outside := slices.Clone(list)
	for i := range outside {
		outside[i].Uploader = ""
	}
	d.Metadata[memberEarlier], d.Metadata[memberEarlierCount] = list, r.EarlierBuildCount
	d.OutsideMetadata = map[string]any{memberEarlier: outside}
}

// scopeRank is the place of a scope in the member dependencies: Maven's scopes in the order compile, provided, runtime, test, system,
// import; another scope follows them by its name.
func scopeRank(s string) int {
	scopes := [...]string{"compile", "provided", "runtime", "test", "system", "import"}
	if i := slices.Index(scopes[:], s); i >= 0 {
		return i
	}
	return len(scopes)
}

// describeVersion adds the details of a version from its facts and its files. java, plugin and the annotation processors it runs are read
// from the main JAR's content, so they are content metadata of its path, and absent while the version holds no live main JAR.
func describeVersion(d *formats.ViewData, fx facts, files []rows.ViewFile) {
	for _, l := range fx.Licenses {
		if l.Name != "" {
			d.Licenses = append(d.Licenses, l.Name)
		}
	}
	licenses := fx.Licenses
	if licenses == nil {
		licenses = []rows.License{}
	}
	shown, main := viewFiles(files)
	md := map[string]any{
		memberKind: kindArtifact,
		memberPOM: pomView{
			Packaging: fx.Packaging, Name: fx.Name, URL: fx.URL, Parent: fx.Parent, SCM: fx.SCM, Relocation: fx.Relocation,
		},
		memberLicenses:     licenses,
		memberDependencies: scopesOf(fx.Dependencies),
		memberFiles:        shown,
	}
	if main != "" {
		if fx.Java != "" {
			md[memberJava] = fx.Java
			d.ContentMetadata = append(d.ContentMetadata, memberJava)
		}
		if fx.GoalPrefix != "" {
			md[memberPlugin] = pluginView{GoalPrefix: fx.GoalPrefix, Name: fx.PluginName}
			d.ContentMetadata = append(d.ContentMetadata, memberPlugin)
		}
		if len(fx.Processors) > 0 {
			d.Runs = []formats.Run{{Kind: formats.RunAnnotationProcessor, Names: fx.Processors}}
			d.ContentMetadata = append(d.ContentMetadata, formats.ContentRuns)
		}
		if len(d.ContentMetadata) > 0 {
			d.ContentPaths = []string{main}
		}
	}
	d.Metadata = md
}

// scopesOf groups dependencies by their scope, Maven's default `compile` for none, in the order of scopeRank.
func scopesOf(deps []rows.Dependency) []scopeView {
	out := []scopeView{}
	at := map[string]int{}
	for _, dep := range deps {
		scope := dep.Scope
		if scope == "" {
			scope = "compile"
		}
		dep.Scope = ""
		i, ok := at[scope]
		if !ok {
			i, at[scope] = len(out), len(out)
			out = append(out, scopeView{Scope: scope})
		}
		out[i].Dependencies = append(out[i].Dependencies, dep)
	}
	slices.SortStableFunc(out, func(a, b scopeView) int {
		return cmp.Or(cmp.Compare(scopeRank(a.Scope), scopeRank(b.Scope)), strings.Compare(a.Scope, b.Scope))
	})
	return out
}

// viewFiles orders a version's files as the screens list them, the POM first, then the main artifact's files, then the classified ones
// by classifier and extension, and puts each `.asc` beside the file it signs; an `.asc` of another build's file is left out. main is the
// path of the main JAR, "" for none.
func viewFiles(files []rows.ViewFile) (out []fileView, main string) {
	signatures := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f.Extension, ".asc") {
			signatures[f.Path] = true
		}
	}
	out = []fileView{}
	for _, f := range files {
		if strings.HasSuffix(f.Extension, ".asc") {
			continue
		}
		v := fileView{Path: f.Path, Classifier: f.Classifier, Extension: f.Extension, Size: f.Size}
		if f.BuildNumber > 0 {
			v.Build = layout.Build{Number: f.BuildNumber, Time: f.BuildTime}.String()
		}
		if signatures[f.Path+".asc"] {
			v.Signature = f.Path + ".asc"
		}
		if f.Classifier == "" && f.Extension == "jar" {
			main = f.Path
		}
		out = append(out, v)
	}
	rank := func(f fileView) int {
		switch {
		case f.Classifier == "" && f.Extension == "pom":
			return 0
		case f.Classifier == "":
			return 1
		}
		return 2
	}
	slices.SortFunc(out, func(a, b fileView) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Classifier, b.Classifier), strings.Compare(a.Extension, b.Extension))
	})
	return out, main
}
