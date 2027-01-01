package ansible

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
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

// TestR_ANS_012_AReindexHoldsThePackageBeforeItWritesTheVersion: the rows of a collection version and of its documentation are written
// again under the package's row, the order of a publish and a removal (Q-ARCH-207040). Microseconds, no data.
func TestR_ANS_012_AReindexHoldsThePackageBeforeItWritesTheVersion(t *testing.T) {
	sv, err := version.Parse("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		write func(*q.Queries) error
		row   string
	}{
		"the version": {func(qs *q.Queries) error {
			_, _, _, err := writeArchive(t.Context(), qs, 1, q.AnsibleArchivesAfterRow{HasRow: true}, "acme.tools", rows.ArchiveFacts{Version: "1.0.0"}, sv)
			return err
		}, "AnsibleRewriteVersion"},
		"its documentation": {func(qs *q.Queries) error {
			return writeVersionDocs(t.Context(), qs, 1, "acme.tools", "1.0.0", rows.DocSet{Readme: &rows.DocFile{Body: "x"}})
		}, "AnsibleChangelogUpsert"},
	} {
		var log []string
		if err := c.write(q.New(statementLog{&log})); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if log[0] != "LockPackage" || !slices.Contains(log, c.row) || log[len(log)-1] != "AnsibleBumpPackage" {
			t.Errorf("%s: %q, want the package's lock, the rows and then the revision", name, log)
		}
	}
}
