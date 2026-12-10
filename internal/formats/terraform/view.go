package terraform

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// View is the format's part of the package screens (R-TF-013): the versions order by precedence, and a version shows its kind, its
// archive, the archive's size and SHA-256. A module has no description, no keywords and no README the format reads (Q-TF-16).
func (Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by the precedence of semantic versioning; a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of Compare's order (Q-API-429).
func (viewAdapter) SortKey(v string) []byte { return version.Key(v) }

// Prerelease is a version with a pre-release part, which `~>` and `>=` constraints of Terraform and OpenTofu never select unless it is
// named exactly. A string that is no version is none.
func (viewAdapter) Prerelease(v string) bool {
	sv, err := version.Parse(v)
	return err == nil && len(sv.Pre) > 0
}

// Stored lists the versions of a module a local repository serves, newest first by publish time.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	p, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := p.Stored(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a deleted version leaves the repository with its archive, and its tombstone keeps only the number.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name, which the generic rows answer: a module version has no description and no keywords.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe returns the facts of each version with a row; a module has no member that names other versions.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	p, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	keys := make([]rows.VersionKey, len(vs))
	for i, v := range vs {
		keys[i] = rows.VersionKey{VersionID: int64(v.ID), RepoID: v.Repo.ID, Name: v.Package, Version: v.Version}
	}
	rs, err := p.ViewRows(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.VersionID]formats.ViewData, len(rs))
	for _, r := range rs {
		d := formats.ViewData{}
		if want.Has(formats.ViewDetails) {
			d.Metadata = Metadata(r.Version)
		}
		out[formats.VersionID(r.VersionID)] = d
	}
	return out, nil
}

// Metadata is the object of a version's details (R-TF-013): its kind and the files of the version, a module's one archive.
func Metadata(v rows.Version) map[string]any {
	files := make([]map[string]any, 0, len(v.Files))
	for _, f := range v.Files {
		files = append(files, map[string]any{"name": f.Name, "size": f.Size, "sha256": hex.EncodeToString(f.SHA256[:])})
	}
	md := map[string]any{"kind": v.Kind, "files": files, "publishedAt": v.PublishedAt.UTC().Format(time.RFC3339)}
	if v.Kind == rows.KindModule && len(v.Files) == 1 {
		md["archive"] = archiveTypeOfFile(v.Files[0].Name)
	}
	return md
}

func archiveTypeOfFile(name string) string {
	if name == archiveFile(ArchiveZip) {
		return ArchiveZip
	}
	return ArchiveTarGz
}
