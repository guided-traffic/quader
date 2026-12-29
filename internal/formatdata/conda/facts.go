package conda

import (
	"context"
	"math"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// What the conda format reads of a stored package version beyond its records (formats/conda.md R-CONDA-023): the packages its files
// depend on, the Python they run on, and the statements of the package screens over the version's files and attributes. A version is
// every live file of its name and version in the repository, whatever its subdir and build (Q-CONDA-33), so it declares what its files
// declare together.

// python is the name of the package a file depends on for its Python.
const python = "python"

// Dependencies reads the packages a version depends on from the records of its live files (R-API-086, R-CONDA-023): one row per name and
// version part of the files' depends, each once, the range the version part with the build dropped ("" for any version). A name conda
// does not accept for a package (the virtual packages "__glibc", "__cuda") is no row: no repository holds it. Constrains name no
// dependency; they only bound a package another dependency brings.
func Dependencies(records [][]byte) []dependents.Dependency {
	seen := map[dependents.Dependency]bool{}
	var out []dependents.Dependency
	for _, raw := range records {
		rec, err := condapkg.ParseRecord(raw)
		if err != nil {
			continue
		}
		for _, s := range rec.Index.Depends {
			d, ok := condapkg.ParseDepend(s)
			if !ok || !condapkg.ValidName(d.Name) {
				continue
			}
			dep := dependents.Dependency{Name: d.Name, Range: d.Version}
			if !seen[dep] {
				seen[dep] = true
				out = append(out, dep)
			}
		}
	}
	return out
}

// Runtimes reads the Python a version runs on (R-VULN-038, R-CONDA-023, Q-CONDA-59): each alternative of the python its files depend on,
// written as the PEP 440 specifier set the end-of-life table reads (exactly "3.10" as "==3.10", starting with it as "==3.10.*", not
// starting with it as "!=3.10.*", the comparisons as written). The version runs on a Python one of the needs admits, so a need per
// alternative and per file is a union. PEP 440 has no pattern, so one is written as what all it matches start with ("3.*.1" as "==3.*").
// A version declares nothing when one of its files runs on any Python (no python among its depends, or one without a bound), or when a
// spec does not read as conda's or has more alternatives than the table keeps: a version read narrower than it is could be graded as at
// its runtime's end when it is not.
func Runtimes(records [][]byte) []runtimes.Need {
	var out []runtimes.Need
	seen := map[runtimes.Need]bool{}
	for _, raw := range records {
		rec, err := condapkg.ParseRecord(raw)
		if err != nil {
			return nil
		}
		needs, ok := pythonNeeds(rec.Index.Depends)
		if !ok {
			return nil
		}
		for _, n := range needs {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(out) > maxNeeds {
		return nil
	}
	return out
}

// maxNeeds is the most needs the table keeps of a version (runtimes.Put); a version with more declares none rather than fewer, which
// would read it narrower.
const maxNeeds = 20

// pythonNeeds reads the needs of one file's depends; false when the file runs on any Python or on one the needs cannot name.
func pythonNeeds(depends []string) ([]runtimes.Need, bool) {
	var out []runtimes.Need
	bounded := false
	for _, s := range depends {
		d, ok := condapkg.ParseDepend(s)
		if !ok || d.Name != python {
			continue
		}
		if d.Version == "" {
			return nil, false
		}
		sp, err := version.ParseSpec(d.Version)
		if err != nil {
			return nil, false
		}
		alts, ok := sp.Alternatives(maxNeeds)
		if !ok {
			return nil, false
		}
		for _, alt := range alts {
			declared, ok := pep440Of(alt)
			if !ok {
				return nil, false
			}
			out = append(out, runtimes.Need{Product: runtimeeol.ProductPython, Declared: declared})
		}
		bounded = true
	}
	return out, bounded
}

// pep440Of writes the clauses of one alternative as a PEP 440 specifier set; false for an alternative without a bound, and for one longer
// than the table keeps, which would leave the need out.
func pep440Of(alt []version.Clause) (string, bool) {
	var parts []string
	for _, c := range alt {
		switch c.Op {
		case version.OpAny:
			continue
		case version.OpPattern:
			if start := c.PatternPrefix(); start != "" {
				parts = append(parts, "=="+start+".*")
			}
			continue
		}
		parts = append(parts, pep440Ops()[c.Op]+c.Text+prefixSuffix(c.Op))
	}
	set := strings.Join(parts, ",")
	return set, set != "" && len(set) <= runtimes.MaxDeclared
}

// pep440Ops are the PEP 440 operators of conda's: a prefix is PEP 440's "==" with ".*", a version without operator its "==".
func pep440Ops() map[version.Op]string {
	return map[version.Op]string{
		version.OpEq: "==", version.OpNe: "!=", version.OpLt: "<", version.OpLe: "<=", version.OpGt: ">", version.OpGe: ">=",
		version.OpPrefix: "==", version.OpNotPrefix: "!=", version.OpCompatible: "~=",
	}
}

func prefixSuffix(op version.Op) string {
	if op == version.OpPrefix || op == version.OpNotPrefix {
		return ".*"
	}
	return ""
}

// versionsRecords reads the records of the live files of versions, for the task describe.
func versionsRecords(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][][]byte, error) {
	rs, err := qs.CondaVersionsRecords(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][][]byte, len(versionIDs))
	for _, r := range rs {
		out[r.ID] = append(out[r.ID], r.Record)
	}
	return out, nil
}

// RuntimeSource reads the runtimes of conda versions from their live files' records, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	rs, err := versionsRecords(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(rs))
	for id, recs := range rs {
		out[id] = Runtimes(recs)
	}
	return out, nil
}

// DependencySource reads the dependencies of conda versions from their live files' records, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := versionsRecords(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for id, recs := range rs {
		out[id] = Dependencies(recs)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the runtime and the dependencies of a version, read from the records of its live
// files in the transaction that recorded, removed or restored one of them.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID, repoID int64, name, ver string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	recs, err := qs.CondaVersionRecords(ctx, q.CondaVersionRecordsParams{RepoID: repoID, Name: name, Version: ver})
	if err != nil {
		return err
	}
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(recs)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(recs))
}

// VersionFacts implements the port.
func (s *Store) VersionFacts(ctx context.Context, tx meta.Tx, repoID int64, name, ver string) ([]byte, error) {
	var out []byte
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.CondaVersionFacts(ctx, q.CondaVersionFactsParams{RepoID: repoID, Name: name, Version: ver})
		if len(rs) > 0 {
			out = rs[0]
		}
		return err
	})
	return out, err
}

// VersionAttributes implements the port.
func (s *Store) VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(versionIDs))
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CondaVersionAttributes(ctx, versionIDs)
		for _, r := range rs {
			out[r.ID] = []byte(r.Attributes)
		}
		return err
	})
	return out, err
}

// ViewFiles implements the port.
func (s *Store) ViewFiles(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	if len(versionIDs) == 0 {
		return nil, nil
	}
	var out []rows.ViewFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CondaViewFiles(ctx, versionIDs)
		out = make([]rows.ViewFile, len(rs))
		for i, r := range rs {
			out[i] = rows.ViewFile{
				VersionID: r.VersionID, Subdir: r.Subdir, File: r.File, JSON: r.Record, StoredAt: r.StoredAt.Time, Unverified: r.Unverified,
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
		out, err = qs.CondaViewFind(ctx, q.CondaViewFindParams{Repos: repos, Text: textfold.Pattern(text), MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
