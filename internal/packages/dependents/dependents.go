// Package dependents keeps who depends on a package (api-and-ui.md R-API-086, Q-API-455): one row of the table package_dependencies
// (migration 00139) per name a stored version depends on, in the kind its format names it, with the range it asks for, and the names a
// version provides (Debian's Provides). A format's extractor reads them from the format's own stored rows where those are written (a
// local publish's commit, a remote's fill or describe) and hands them to [Put]; the task describe's entry [Fill] reads what was
// stored before, from the same rows, without reading an archive. A version's mark (package_dependency_reads) is the lock of its rows:
// [Put] takes it first, [Fill] claims it only where no current extractor marked the version, so the two never write over each other.
// The reads are the package view's (internal/packages/view).
package dependents

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Reader is the version of the extractors: a version whose dependencies an older one read is read again by the task describe.
// Raise it when an extractor reads more or other names. 2: a Debian version's versioned Provides keeps the version alone ("2.0", not
// "= 2.0"), which the marks of "Used by" hold a dependent's constraint against (Q-API-490). 3: a name above 256 characters is kept.
const Reader = 3

// Which formats name dependencies is the format's declaration (formats.DependencyRanges, R-API-086, Q-API-490), which this domain
// package does not import: a format that declares it has a [Source] in the task describe's wiring, which a test of internal/app holds.

// MaxName is the longest name of a package in bytes: a name takes an exact claim, and a claim's pattern has 1,024 (Q-REPO-746). The table's
// check holds the same.
const MaxName = 1024

// The other bounds of a row (the table's checks) and of a version: a name or a kind beyond them is no name of a package or a kind of a format,
// and is not kept; a range is cut at a character boundary.
const (
	maxKind    = 64
	maxRange   = 256
	maxPerItem = 2000
)

// Dependency is one row: a name the version depends on (or, with Provides, a name it provides) as the format matches names, the kind
// the format names the relation by ("" for a format with one list), and the range or constraint as written ("" for none).
type Dependency struct {
	Name     string
	Kind     string
	Range    string
	Provides bool
}

// clean makes every text storable (Q-ARCH-1596), drops the rows that are no rows of the table (an empty or overlong name or kind), cuts
// an overlong range, and keeps each row once, at most maxPerItem of them.
func clean(in []Dependency) []Dependency {
	type key struct {
		name, kind, rng string
		provides        bool
	}
	seen := map[key]bool{}
	out := make([]Dependency, 0, len(in))
	for _, d := range in {
		d.Name, d.Kind = strings.TrimSpace(storedtext.Clean(d.Name)), strings.TrimSpace(storedtext.Clean(d.Kind))
		d.Range = storedtext.Cut(strings.TrimSpace(d.Range), maxRange)
		if d.Name == "" || len(d.Name) > MaxName || utf8.RuneCountInString(d.Kind) > maxKind {
			continue
		}
		k := key{d.Name, d.Kind, d.Range, d.Provides}
		if seen[k] {
			continue
		}
		seen[k] = true
		if out = append(out, d); len(out) == maxPerItem {
			break
		}
	}
	return out
}

// Queries returns the statements of the transaction tx.
func Queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "dependents: the transaction is not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// Put replaces the rows of a version with deps and marks the version read by the current extractor, in the transaction of qs. It takes
// the version's mark first, which holds every other writer of the version until the transaction ends. A version that no longer exists
// writes nothing.
func Put(ctx context.Context, qs *q.Queries, versionID int64, deps []Dependency) error {
	if err := qs.PackageDependenciesMark(ctx, q.PackageDependenciesMarkParams{VersionID: versionID, Reader: Reader}); err != nil {
		return err
	}
	return write(ctx, qs, versionID, deps)
}

// PutFrom is [Put] with the dependencies src reads after the mark: for an extractor whose version's facts other transactions write too
// (Debian's files of a version, one per architecture), which reads them once those are committed.
func PutFrom(ctx context.Context, qs *q.Queries, versionID int64, src Source) error {
	if err := qs.PackageDependenciesMark(ctx, q.PackageDependenciesMarkParams{VersionID: versionID, Reader: Reader}); err != nil {
		return err
	}
	deps, err := src(ctx, qs, []int64{versionID})
	if err != nil {
		return err
	}
	return write(ctx, qs, versionID, deps[versionID])
}

// write replaces the rows of a version whose mark the transaction holds.
func write(ctx context.Context, qs *q.Queries, versionID int64, deps []Dependency) error {
	if err := qs.PackageDependenciesClear(ctx, versionID); err != nil {
		return err
	}
	deps = clean(deps)
	p := q.PackageDependenciesPutParams{
		VersionID: versionID,
		Names:     make([]string, len(deps)), Kinds: make([]string, len(deps)), Ranges: make([]string, len(deps)), Provides: make([]bool, len(deps)),
	}
	for i, d := range deps {
		p.Names[i], p.Kinds[i], p.Ranges[i], p.Provides[i] = d.Name, d.Kind, d.Range, d.Provides
	}
	return qs.PackageDependenciesPut(ctx, p)
}

// VersionOfItem returns the version a file belongs to; found is false for a file no version links (yet): the task describe reads
// its version once it is linked.
func VersionOfItem(ctx context.Context, qs *q.Queries, itemID int64) (versionID int64, found bool, err error) {
	ids, err := qs.PackageDependenciesVersionOfItem(ctx, itemID)
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	return ids[0], true, nil
}
