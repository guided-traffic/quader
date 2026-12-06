package store

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// The reads of the grades' runtimes (R-VULN-038): what the holders of a page declare, and the release lines of the source eol.

// RuntimeNeed is a runtime a version in a repository declares (package_runtimes).
type RuntimeNeed struct {
	RepoID        int64
	Name, Version string
	Need          runtimeeol.Need
}

// RuntimeNeeds returns the runtimes the holders declare, in one statement however many (R-VULN-039); the holders are VulnGradeHolders',
// read in the caller's scope.
func (a *API) RuntimeNeeds(ctx context.Context, holders []Candidate) ([]RuntimeNeed, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	p := q.VulnRuntimeNeedsParams{
		RepoIds: make([]int64, len(holders)), Names: make([]string, len(holders)), Versions: make([]string, len(holders)),
	}
	for i, h := range holders {
		p.RepoIds[i], p.Names[i], p.Versions[i] = h.RepoID, h.Package, h.Version
	}
	var rows []q.VulnRuntimeNeedsRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).VulnRuntimeNeeds(ctx, p)
		return err
	})
	out := make([]RuntimeNeed, 0, len(rows))
	for _, r := range rows {
		out = append(out, RuntimeNeed{RepoID: r.RepoID, Name: r.Name, Version: r.Version, Need: runtimeeol.Need{Product: r.Product, Declared: r.Declared}})
	}
	return out, err
}

// RuntimeLines returns the release lines of the products the source eol stored, by product.
func (a *API) RuntimeLines(ctx context.Context, products []string) (map[string][]runtimeeol.Line, error) {
	var rows []q.RuntimeEOLLinesRow
	err := a.db.Read(ctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).RuntimeEOLLines(ctx, nn(products))
		return err
	})
	return LinesOf(rows), err
}

// LinesOf turns stored rows into the release lines by product, in the rows' order.
func LinesOf(rows []q.RuntimeEOLLinesRow) map[string][]runtimeeol.Line {
	out := map[string][]runtimeeol.Line{}
	for _, r := range rows {
		out[r.Product] = append(out[r.Product], runtimeeol.Line{
			Product: r.Product, Line: r.Line, ReleaseDate: dayOf(r.ReleaseDate), EOLFrom: dayOf(r.EolFrom), Latest: r.Latest,
		})
	}
	return out
}

// dayOf reads a stored day (YYYY-MM-DD) as midnight UTC; the zero time for "".
func dayOf(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
