package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// VersionNames names versions that are hashes for a list without version rows (api-and-ui.md R-UI-283): the format's
// formats.VersionNamer with its data port; a repository of a format without one is asked nothing and has no names.
type VersionNames interface {
	VersionNames(ctx context.Context, repo formats.RepoRef, of []formats.NameVersion) (map[formats.NameVersion]formats.VersionName, error)
}

// versionNames are the names of the versions of a remote repository's downloads (R-CUR-012, R-OPS-052). A list never fails for a name: a
// failed read is logged and leaves its versions unnamed.
func (s *Server) versionNames(ctx context.Context, repo formats.RepoRef, of []formats.NameVersion) map[formats.NameVersion]formats.VersionName {
	if s.o.RemoteDownloads.Names == nil || len(of) == 0 {
		return nil
	}
	names, err := s.o.RemoteDownloads.Names.VersionNames(ctx, repo, of)
	if err != nil {
		httpserver.Logger(ctx).Warn("the names of the downloads' versions could not be read", "repository", repo.Name.String(), "error", err)
		return nil
	}
	return names
}

// versionRefs are the refs of a version's name as the API answers them; nil, an absent member, for none.
func versionRefs(n formats.VersionName) *[]gen.PackageVersionRef {
	if len(n.Refs) == 0 {
		return nil
	}
	out := make([]gen.PackageVersionRef, 0, len(n.Refs))
	for _, r := range n.Refs {
		out = append(out, gen.PackageVersionRef{Name: r.Name, Kind: gen.PackageVersionRefKind(r.Kind)})
	}
	return &out
}
