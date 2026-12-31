package nuget

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/nuspec"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// incoming is a package that passed steps 1 to 4 of R-NUGET-005: the archive, the
// .nuspec and the identity it declares, normalized. It is the payload that travels from
// the push handler (or from Inspect) to OnCommit.
type incoming struct {
	result *nupkg.Result
	meta   *nuspec.Metadata
	// declaredID is the ID as the .nuspec spells it, lowerID the package name.
	declaredID, lowerID string
	version             version.Version
	// lowerVersion is the URL form, the identity of the version.
	lowerVersion string
	// within says which of the icon and the license file the .nuspec names are within R-NUGET-024's limits; nil when it names neither.
	within *rows.WithinLimits
	// fromV2 says a remote filled the package from an upstream that speaks v2, whose feed states no deprecation: its fill queues no
	// description (R-NUGET-036, R-NUGET-045).
	fromV2 bool
}

// nupkgPath and nuspecPath are the canonical paths of the lead item and of the generated
// .nuspec of the incoming version (R-NUGET-005).
func (in *incoming) nupkgPath() string  { return NupkgPath(in.lowerID, in.lowerVersion) }
func (in *incoming) nuspecPath() string { return NuspecPath(in.lowerID, in.lowerVersion) }

// symbolPackageMessage is what a package with the type SymbolsPackage is told on the
// package road (R-NUGET-005 step 4).
const symbolPackageMessage = "This is a symbol package: push it to the symbol publish resource (PUT v3/symbolpackage), after its package was pushed."

// readIncoming runs steps 1 to 4 of R-NUGET-005 on a spooled package: the archive and
// the .nuspec within the limits (nupkg.Inspect), then the identity - the ID by the rule of
// a local repository, the version, every dependency ID by the upstream rule, every
// dependency range and every dependency group's framework - and the refusal of a symbol package. A refusal is a 400 *errs.Error;
// a cancelled context returns its own error.
func readIncoming(ctx context.Context, sp formats.Spooled, lim nupkg.Limits) (*incoming, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, err
	}
	return readLocal(ctx, ra, sp.Size(), lim)
}

// readLocal is readIncoming over any reader of the package's bytes: the spool of a push, or ranged reads of a stored package for the
// reindex (R-NUGET-025), which so reads a package exactly as its push did.
func readLocal(ctx context.Context, ra io.ReaderAt, size int64, lim nupkg.Limits) (*incoming, error) {
	res, err := nupkg.Inspect(ctx, ra, size, lim)
	if err != nil {
		return nil, err
	}
	m := res.Metadata
	if err := id.ValidateLocal(m.ID); err != nil {
		return nil, err
	}
	v, err := version.Parse(m.Version)
	if err != nil {
		return nil, err
	}
	if m.IsSymbols() {
		return nil, nuspec.Invalid(errSymbolPackage, symbolPackageMessage)
	}
	if err := checkDependencies(dependencyRows(m.DependencyGroups)); err != nil {
		return nil, err
	}
	within, err := withinLimits(ctx, res)
	if err != nil {
		return nil, err
	}
	return &incoming{
		result: res, meta: m, declaredID: m.ID, lowerID: id.Lower(m.ID), version: v, lowerVersion: v.URLForm(), within: within,
	}, nil
}

// withinLimits reads the icon and the license file the .nuspec names out of the package being read, as the flat container reads them
// (R-NUGET-024): at most 1 MiB, an icon PNG or JPEG by its bytes, a license UTF-8 text. A file outside them, or one the package does not
// hold, is false and the package is still accepted; the registration and the search link only a file found within (Q-NUGET-194). Nil
// when the .nuspec names neither. Only a failure to read the bytes (a cancelled context, an object store that fails) is an error.
func withinLimits(ctx context.Context, res *nupkg.Result) (*rows.WithinLimits, error) {
	m := res.Metadata
	names := rows.Embedded{Icon: strings.TrimSpace(m.Icon)}
	if l := m.License; l != nil && l.Type == "file" {
		names.License = strings.TrimSpace(l.Value)
	}
	if names.Icon == "" && names.License == "" {
		return nil, nil
	}
	var out rows.WithinLimits
	for _, f := range []struct {
		file string
		ok   *bool
	}{{"icon", &out.Icon}, {"license", &out.License}} {
		path := names.Path(f.file)
		if path == "" {
			continue
		}
		ok, err := embeddedWithin(ctx, res.Archive, f.file, path)
		if err != nil {
			return nil, err
		}
		*f.ok = ok
	}
	return &out, nil
}

// embeddedWithin reads one embedded file at most maxEmbedded bytes and says whether the flat container would serve it.
func embeddedWithin(ctx context.Context, a *nupkg.Archive, file, path string) (bool, error) {
	e, ok := a.Lookup(path)
	if !ok || e.Dir || e.Size > maxEmbedded {
		return false, nil
	}
	body, err := a.Read(ctx, e, maxEmbedded)
	if err != nil {
		if nupkg.IsRefusal(err) {
			return false, nil
		}
		return false, err
	}
	_, ok = embeddedMediaType(file, body)
	return ok, nil
}

// errSymbolPackage is the cause of the refusal of a symbol package on the package road.
var errSymbolPackage = errors.New("the package declares the package type SymbolsPackage")

// maxFramework bounds the framework a dependency group names, in bytes; the longest name of a portable profile is below 100.
const maxFramework = 256

// errFramework is the cause of the refusal of a dependency group's framework.
var errFramework = errors.New("the framework of a dependency group holds a separator or a control character, or is too long")

// checkFramework refuses the framework of a dependency group of a local package that could not stand in the v2 feed's property
// Dependencies, which joins "<id>:<range>:<framework>" with "|" (R-NUGET-005, R-NUGET-041): it would add dependencies there that the
// registration and the package page do not show. The ID and the range beside it cannot hold a separator by their own grammars.
func checkFramework(fw string) error {
	if len(fw) <= maxFramework && !strings.ContainsFunc(fw, func(r rune) bool { return r == '|' || r == ':' || unicode.IsControl(r) }) {
		return nil
	}
	named := fw
	if len(named) > maxFramework {
		named = strings.ToValidUTF8(named[:maxFramework], "") + "..."
	}
	return nuspec.Invalid(errFramework, fmt.Sprintf(
		"The .nuspec names the framework %q in a dependency group: a framework holds no \"|\", no \":\" and no control character, and at most %d bytes.", named, maxFramework))
}

// checkDependencies refuses the dependency groups no local package may carry (R-NUGET-005): a framework of checkFramework, a dependency
// whose ID breaks the upstream rule of an ID, and a version range NuGet's grammar does not read. A dependency without a range is any
// version. A push asks it of the .nuspec, a copy of the source's row.
func checkDependencies(groups []rows.DependencyGroup) error {
	for _, g := range groups {
		if err := checkFramework(g.TargetFramework); err != nil {
			return err
		}
		for _, d := range g.Dependencies {
			if err := id.ValidateUpstream(d.ID); err != nil {
				return dependencyError(err, "the ID of a dependency")
			}
			if d.Version == "" {
				continue
			}
			if _, err := version.ParseRange(d.Version); err != nil {
				return dependencyError(err, "the version range of the dependency "+d.ID)
			}
		}
	}
	return nil
}

// dependencyRows are the dependency groups of a .nuspec as nuget_version.metadata holds them.
func dependencyRows(groups []nuspec.DependencyGroup) []rows.DependencyGroup {
	var out []rows.DependencyGroup
	for _, g := range groups {
		group := rows.DependencyGroup{TargetFramework: g.TargetFramework}
		for _, d := range g.Dependencies {
			group.Dependencies = append(group.Dependencies, rows.Dependency{ID: d.ID, Version: d.Range, Include: d.Include, Exclude: d.Exclude})
		}
		out = append(out, group)
	}
	return out
}

// dependencyError names what is wrong with a dependency in the detail of the refusal,
// keeping the code and the cause of the leaf that refused it.
func dependencyError(err error, what string) error {
	var e *errs.Error
	if errors.As(err, &e) {
		return errs.E(e.Kind, e.Code, what+" is refused: "+e.Detail, errs.WithCause(err))
	}
	return err
}

// metadataJSON is nuget_version.metadata of an incoming package (R-NUGET-005).
func (in *incoming) metadataJSON() ([]byte, error) {
	m := in.meta
	out := rows.Metadata{
		Title: m.Title, Summary: m.Summary, Description: m.Description, ReleaseNotes: m.ReleaseNotes,
		Copyright: m.Copyright, Language: m.Language, Authors: m.Authors, Owners: m.Owners, Tags: m.Tags,
		ProjectURL: m.ProjectURL, IconURL: m.IconURL, LicenseURL: m.LicenseURL, Icon: m.Icon, Readme: m.Readme,
		PackageSourceURL: m.PackageSourceURL, ProjectSourceURL: m.ProjectSourceURL, DocsURL: m.DocsURL,
		BugTrackerURL: m.BugTrackerURL, MailingListURL: m.MailingListURL,
		RequireLicenseAcceptance: m.RequireLicenseAcceptance, DevelopmentDependency: m.DevelopmentDependency,
		Serviceable: m.Serviceable, MinClientVersion: m.MinClientVersion,
	}
	if l := m.License; l != nil {
		out.License = &rows.License{Type: l.Type, Version: l.Version, Value: l.Value}
	}
	if r := m.Repository; r != nil {
		out.Repository = &rows.Repository{Type: r.Type, URL: r.URL, Branch: r.Branch, Commit: r.Commit}
	}
	out.DependencyGroups = dependencyRows(m.DependencyGroups)
	for _, t := range m.PackageTypes {
		out.PackageTypes = append(out.PackageTypes, rows.PackageType{Name: t.Name, Version: t.Version})
	}
	if in.result != nil && in.result.Archive != nil {
		out.Contents = nupkg.ContentsOf(in.result.Archive.Entries(), in.lowerID)
	}
	out.EmbeddedWithinLimits = in.within
	return json.Marshal(out)
}

// packageTypes are the lowercased names of the declared package types; a package that
// declares none has the type Dependency (R-NUGET-005).
func (in *incoming) packageTypes() []string {
	types := in.meta.Types()
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = strings.ToLower(t.Name)
	}
	return out
}

// facts are the values of nuget_version the reading of the package fills (R-NUGET-005): what a push stores and what the reindex
// compares with a stored row (R-NUGET-025).
func (in *incoming) facts() (rows.PackageFacts, error) {
	meta, err := in.metadataJSON()
	if err != nil {
		return rows.PackageFacts{}, err
	}
	m := in.meta
	return rows.PackageFacts{
		LowerID: in.lowerID, DeclaredID: in.declaredID, OriginalVersion: in.version.Original(), LowerVersion: in.lowerVersion,
		SortKey: in.version.SortKey(), IsPrerelease: in.version.IsPrerelease(), IsSemver2: in.isSemver2(),
		PackageTypes: in.packageTypes(), Metadata: meta,
		Title: m.Title, Tags: strings.Join(m.Tags, " "), Authors: m.Authors, Summary: m.Summary, Description: m.Description,
	}, nil
}

// versionInput is the NuGet row of the incoming version. versionID is the id the core
// writer gave the version row.
func (in *incoming) versionInput(repo formats.RepoRef, versionID int64, c *pushCommit) (rows.VersionInput, error) {
	f, err := in.facts()
	if err != nil {
		return rows.VersionInput{}, err
	}
	return rows.VersionInput{
		RepoID: repo.ID, VersionID: versionID, LowerID: f.LowerID, DeclaredID: f.DeclaredID,
		OriginalVersion: f.OriginalVersion, LowerVersion: f.LowerVersion, FullVersion: in.version.FullNormalized(), SortKey: f.SortKey,
		IsPrerelease: f.IsPrerelease, IsSemver2: f.IsSemver2, PackageTypes: f.PackageTypes, Metadata: f.Metadata,
		Title: f.Title, Tags: f.Tags, Authors: f.Authors, Summary: f.Summary, Description: f.Description, Origin: c.origin,
		SHA512: c.digests.SHA512,
		Files: []rows.File{{
			Path: in.nupkgPath(), SHA256: hexOf(c.digests.SHA256), Size: c.size,
		}},
		Audit: c.audit, Shadowing: c.shadowing,
	}, nil
}

// isSemver2 is the SemVer 2.0.0 classification of the package (R-NUGET-004):
// version.PackageIsSemver2 over its version and its dependency ranges. readIncoming has parsed
// every range already.
func (in *incoming) isSemver2() bool {
	var ranges []string
	for _, g := range in.meta.DependencyGroups {
		for _, d := range g.Dependencies {
			ranges = append(ranges, d.Range)
		}
	}
	return version.PackageIsSemver2(in.version, ranges...)
}

// ScreenPublish is the package publish resource an upload on the screen sends a .nupkg to, and the symbol publish resource its
// .snupkg follows to (R-NUGET-006, R-NUGET-020), relative to the repository's protocol base path.
func (f *Format) ScreenPublish() (pkg, symbols string) { return "v3/package", "v3/symbolpackage" }
