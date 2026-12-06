package nuget

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// Runtimes reads the runtimes a NuGet version declares from its stored metadata (R-VULN-038): its target frameworks, those of its
// folders (contents.frameworks, R-NUGET-038), or, where the file list names none or was not read yet, those of its dependency groups. A
// .NET target (net6.0, netcoreapp3.1) needs .NET, a .NET Framework target (net462) needs .NET Framework; each is one need, and the version
// runs where any of them runs. A version with a .NET Standard target runs on every runtime of that level and needs none in particular, and
// a target of no runtime of the data (Xamarin, UWP, portable profiles) is no need.
func Runtimes(metadata []byte) []runtimes.Need {
	var m rows.Metadata
	if json.Unmarshal(metadata, &m) != nil {
		return nil
	}
	var frameworks []string
	if c := m.Contents; c != nil && !c.Unreadable {
		frameworks = c.Frameworks
	}
	if len(frameworks) == 0 {
		for _, g := range m.DependencyGroups {
			if g.TargetFramework != "" {
				frameworks = append(frameworks, nupkg.ShortFramework(g.TargetFramework))
			}
		}
	}
	if slices.ContainsFunc(frameworks, runtimeeol.IsDotNetStandard) {
		return nil
	}
	var out []runtimes.Need
	for _, f := range frameworks {
		if n, ok := runtimeeol.DotNetNeed(f); ok && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// RuntimeSource reads the runtimes of NuGet versions from their stored metadata, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	rs, err := qs.PackageDependenciesNuGetMetadata(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(rs))
	for _, r := range rs {
		out[r.VersionID] = Runtimes(r.Metadata)
	}
	return out, nil
}

// putRuntimes writes the runtimes of a version again from its stored metadata, in the transaction of qs: after its file list was read.
func putRuntimes(ctx context.Context, qs *q.Queries, versionID int64) error {
	needs, err := RuntimeSource(ctx, qs, []int64{versionID})
	if err != nil {
		return err
	}
	return runtimes.Put(ctx, qs, versionID, needs[versionID])
}
