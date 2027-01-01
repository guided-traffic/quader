package nuget

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// statementLog is a database that logs the names of the statements it runs: each write writes one row, each read finds none.
type statementLog struct{ names *[]string }

func (d statementLog) add(sql string) { *d.names = append(*d.names, strings.Fields(sql)[2]) }

func (d statementLog) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.add(sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d statementLog) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	d.add(sql)
	return noRows{}, nil
}

func (d statementLog) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	d.add(sql)
	return noRows{}
}

type noRows struct{ pgx.Rows }

func (noRows) Close()            {}
func (noRows) Err() error        { return nil }
func (noRows) Next() bool        { return false }
func (noRows) Scan(...any) error { return nil }

// TestR_NUGET_025_AReindexHoldsThePackagesBeforeItWritesTheirVersions: a step takes the package rows of its versions before it writes the
// first of them, the order of a publish and a removal (Q-ARCH-207040). Microseconds, no data.
func TestR_NUGET_025_AReindexHoldsThePackagesBeforeItWritesTheirVersions(t *testing.T) {
	var log []string
	facts := rows.Rewrite{Facts: rows.PackageFacts{Metadata: []byte(`{}`)}}
	n, _, err := (&Store{}).writeRewrites(t.Context(), q.New(statementLog{&log}), 1, []versionRewrite{{1, "b", facts}, {2, "a", facts}})
	if err != nil || n != 2 {
		t.Fatalf("%d versions written, %v, want 2", n, err)
	}
	if log[0] != "LockPackagesOfNames" || !slices.Contains(log, "NuGetReparseWrite") || log[len(log)-1] != "NuGetReparseBump" {
		t.Errorf("%q, want the packages' locks, the versions and then the revisions", log)
	}
}
