package rubygems

import (
	"context"
	"encoding/json"
	"math"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// What the RubyGems format reads of a stored gem version beyond its files' rows (formats/rubygems.md R-GEMS-024, R-GEMS-025): the gems its
// files depend on, the Ruby they run on, and the statements of the package screens over the version's files. A version is every live
// .gem of its name and version in the repository, one per platform (R-GEMS-003), so it declares what its files declare together; each
// is read from the specification its push kept (gemfile.Spec).

// kindRuntime is the kind of a gem's dependency a consumer installs with it (Gem::Dependency#type).
const kindRuntime = gemfile.Runtime

// maxNeeds is the most needs the table keeps of a version (runtimes.Put); a version with more declares none rather than fewer, which
// would read it narrower.
const maxNeeds = 20

// specsOf reads the kept specifications; one that does not read is left out.
func specsOf(raw [][]byte) []gemfile.Spec {
	out := make([]gemfile.Spec, 0, len(raw))
	for _, b := range raw {
		var s gemfile.Spec
		if json.Unmarshal(b, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// Dependencies reads the gems a version depends on from the specifications of its live files (R-API-086, R-GEMS-025): one row per
// runtime dependency of any of them, by the gem's name as written, the kind runtime and the range its requirement as a gemspec writes it
// (">= 0" for none), each once. A development dependency builds and tests the gem itself and reaches no consumer, so it is no row; nor is
// a name RubyGems refuses, which no repository holds.
func Dependencies(specs [][]byte) []dependents.Dependency {
	seen := map[dependents.Dependency]bool{}
	var out []dependents.Dependency
	for _, s := range specsOf(specs) {
		for _, d := range s.Runtime() {
			if names.Valid(d.Name) != nil {
				continue
			}
			dep := dependents.Dependency{Name: d.Name, Kind: kindRuntime, Range: d.Requirement.String()}
			if !seen[dep] {
				seen[dep] = true
				out = append(out, dep)
			}
		}
	}
	return out
}

// Runtimes reads the Ruby a version runs on (R-VULN-038, R-GEMS-025, Q-GEMS-28): each file's required_ruby_version as a gemspec writes
// it, one need per distinct requirement. The version runs on a Ruby one of its files runs on, so the needs are a union, and a version
// declares nothing when one of its files runs on any Ruby (no required_ruby_version, or ">= 0"): a version read narrower than it is could
// be graded as at its runtime's end when it is not.
func Runtimes(specs [][]byte) []runtimes.Need {
	ss := specsOf(specs)
	if len(ss) == 0 {
		return nil
	}
	seen := map[runtimes.Need]bool{}
	var out []runtimes.Need
	for _, s := range ss {
		if s.RequiredRuby.IsDefault() {
			return nil
		}
		n := runtimes.Need{Product: runtimeeol.ProductRuby, Declared: s.RequiredRuby.String()}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) > maxNeeds {
		return nil
	}
	return out
}

// versionsSpecs reads the specifications of the live files of versions, for the task describe.
func versionsSpecs(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][][]byte, error) {
	rs, err := qs.RubyGemsVersionsSpecs(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][][]byte, len(versionIDs))
	for _, r := range rs {
		out[r.ID] = append(out[r.ID], []byte(r.Spec))
	}
	return out, nil
}

// RuntimeSource reads the runtimes of gem versions from their live files' specifications, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	rs, err := versionsSpecs(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(rs))
	for id, specs := range rs {
		out[id] = Runtimes(specs)
	}
	return out, nil
}

// DependencySource reads the dependencies of gem versions from their live files' specifications, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := versionsSpecs(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for id, specs := range rs {
		out[id] = Dependencies(specs)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the runtime and the dependencies of a version, read from the specifications of its
// live files in the transaction that recorded, removed, restored or copied one of them.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID, repoID int64, fold, version string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	rs, err := qs.RubyGemsVersionSpecs(ctx, q.RubyGemsVersionSpecsParams{RepoID: repoID, NameFold: fold, Version: version})
	if err != nil {
		return err
	}
	specs := make([][]byte, len(rs))
	for i, r := range rs {
		specs[i] = []byte(r)
	}
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(specs)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(specs))
}

// ViewFiles implements the port.
func (s *Store) ViewFiles(ctx context.Context, versionIDs []int64, spec bool) ([]rows.ViewFile, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	var out []rows.ViewFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RubyGemsViewFiles(ctx, q.RubyGemsViewFilesParams{WithSpec: spec, Ids: versionIDs})
		out = make([]rows.ViewFile, len(rs))
		for i, r := range rs {
			f := rows.ViewFile{
				VersionID: r.VersionID, Platform: r.Platform, Size: r.Size, Unread: r.Unread, Attestations: r.Attestations, Yanked: r.Yanked,
				YankReason: r.YankReason, Summary: r.Summary,
			}
			copy(f.SHA256[:], r.Sha256)
			if r.Spec != "" {
				f.Spec = []byte(r.Spec)
			}
			out[i] = f
		}
		return err
	})
	return out, err
}

// AddressFiles implements the port.
func (s *Store) AddressFiles(ctx context.Context, versions []rows.VersionRef) ([]rows.AddressFile, error) {
	if len(versions) == 0 {
		return nil, nil
	}
	var p q.RubyGemsAddressFilesParams
	for _, v := range versions {
		p.Repos, p.Folds, p.Versions = append(p.Repos, v.Repo), append(p.Folds, v.Fold), append(p.Versions, v.Version)
	}
	var out []rows.AddressFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RubyGemsAddressFiles(ctx, p)
		out = make([]rows.AddressFile, len(rs))
		for i, r := range rs {
			out[i] = rows.AddressFile{
				VersionRef: rows.VersionRef{Repo: r.Repo, Fold: r.NameFold, Version: r.Version}, Name: r.Name,
				Address: r.Address, Platform: r.Platform, RequiredRuby: []byte(r.RequiredRuby),
			}
		}
		return err
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RubyGemsViewFind(ctx, q.RubyGemsViewFindParams{Repos: repos, Text: textfold.Pattern(text), MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
