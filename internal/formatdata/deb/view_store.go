package deb

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// viewStore is the group of the data port that the package screens read (R-DEB-030).
type viewStore struct{ *group }

// Describe reads, for the versions with the given ids, what a package screen shows: the architectures, the coordinates, the first line
// of the description, the control fields of R-DEB-030 and R-DEB-038 (the whole Description among them), the licences the reader of
// the package file kept (R-DEB-039) and the names of the maintainer scripts of every file (R-DEB-3980). The control data of the version is that of its first file by architecture;
// the packages of one version differ in the architecture and rarely in the rest.
func (s viewStore) Describe(ctx context.Context, versionIDs []int64) (map[int64]rows.VersionView, error) {
	out := map[int64]rows.VersionView{}
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		files, err := qs.DebViewRows(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, f := range files {
			if !f.VersionID.Valid {
				continue
			}
			v, ok := out[f.VersionID.Int64]
			if !ok {
				v = rows.VersionView{VersionID: f.VersionID.Int64, Fields: map[string]string{}}
				if p, err := control.Parse([]byte(f.Control)); err == nil {
					v.Description, _, _ = strings.Cut(p.Value("Description"), "\n")
					for _, name := range viewFields() {
						if val, ok := p.Get(name); ok {
							v.Fields[name] = val
						}
					}
				}
				v.Licenses, v.ScriptsRead = f.Licenses, true
			}
			v.Scripts, v.ScriptsRead = addScripts(v, f)
			v.Architectures = append(v.Architectures, f.Architecture)
			out[f.VersionID.Int64] = v
		}
		cs, err := qs.DebViewCoordinates(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, c := range cs {
			if v, ok := out[c.VersionID.Int64]; ok {
				v.Coordinates = append(v.Coordinates, rows.Coordinate{Suite: c.Suite, Component: c.Component})
				out[c.VersionID.Int64] = v
			}
		}
		// A file a remote cached has the coordinates of the parsed indexes that list it (R-DEB-037).
		rcs, err := qs.DebViewRemoteCoordinates(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, c := range rcs {
			if v, ok := out[c.VersionID.Int64]; ok {
				v.Coordinates = append(v.Coordinates, rows.Coordinate{Suite: c.Suite, Component: c.Component})
				out[c.VersionID.Int64] = v
			}
		}
		return nil
	})
	return out, err
}

// addScripts are the scripts of a version with those of its file f (R-DEB-3980): each name once in the order of debfile.ScriptNames, and
// known only while the scripts of every file are.
func addScripts(v rows.VersionView, f q.DebViewRowsRow) (names []string, read bool) {
	if !v.ScriptsRead || scriptsState(f.Reader, f.ScriptsRead) != rows.ScriptsRead {
		return nil, false
	}
	names = append(slices.Clone(v.Scripts), f.Scripts...)
	slices.SortFunc(names, scriptOrder)
	return slices.Compact(names), true
}

// viewFields are the control fields a package screen shows (R-DEB-030, R-DEB-038).
func viewFields() []string {
	out := []string{"Maintainer", "Section", "Priority", "Installed-Size", "Homepage", "Source", "Multi-Arch", "Essential", "Description"}
	for _, r := range control.RelationFields {
		out = append(out, r.Field)
	}
	return out
}

// Stored lists the versions of a package a repository serves, newest arrival first: the versions with a live file.
func (s viewStore) Stored(ctx context.Context, repoID int64, pkg string, limit int) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		out, err = qs.DebStoredVersions(ctx, q.DebStoredVersionsParams{RepoID: repoID, Package: pkg, MaxRows: int64(limit)})
		return err
	})
	return out, err
}

// Listed reads what the repository lists of the named packages, by package, per suite, component and architecture.
func (s viewStore) Listed(ctx context.Context, repoID int64, pkgs []string) (map[string][]rows.Listed, error) {
	out := map[string][]rows.Listed{}
	if len(pkgs) == 0 {
		return out, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.DebListedVersions(ctx, q.DebListedVersionsParams{RepoID: repoID, Packages: pkgs})
		for _, r := range rs {
			out[r.Package] = append(out[r.Package], rows.Listed{Suite: r.Suite, Component: r.Component, Architecture: r.Architecture, Version: r.Version})
		}
		return err
	})
	return out, err
}

// Find returns the ids of at most limit versions whose control data contains the text.
func (s viewStore) Find(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	var out []int64
	if text == "" || len(repos) == 0 {
		return nil, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		ids, err := qs.DebFindVersions(ctx, q.DebFindVersionsParams{Repos: repos, Needle: textfold.Pattern(text), MaxRows: int64(limit)})
		for _, id := range ids {
			if id.Valid {
				out = append(out, id.Int64)
			}
		}
		return err
	})
	return out, err
}

// FindSource returns the ids of at most limit versions of the repositories whose package files name the source package (R-DEB-038).
func (s viewStore) FindSource(ctx context.Context, repos []string, source string, limit int) ([]int64, error) {
	var out []int64
	if source == "" || len(repos) == 0 {
		return nil, nil
	}
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		ids, err := qs.DebFindSourceVersions(ctx, q.DebFindSourceVersionsParams{Repos: repos, Source: source, MaxRows: int64(limit)})
		for _, id := range ids {
			if id.Valid {
				out = append(out, id.Int64)
			}
		}
		return err
	})
	return out, err
}
