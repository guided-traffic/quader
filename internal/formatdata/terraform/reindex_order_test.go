package terraform

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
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

// TestR_TF_011_AReindexHoldsThePackagesBeforeItWritesTheirVersions: a step takes the package rows of its modules or providers before the
// first row of a version and before the keys, the order of a publish and a removal (Q-ARCH-207040). Microseconds, no data.
func TestR_TF_011_AReindexHoldsThePackagesBeforeItWritesTheirVersions(t *testing.T) {
	var modules, providers []string
	archive := q.TerraformArchivesAfterRow{Path: "modules/acme/net/aws/1.0.0/archive.zip", Sha256: make([]byte, 32)}
	docs := readOf[moduledoc.Module]{string(archive.Sha256): {}}
	res, err := (&Store{}).writeArchives(t.Context(), q.New(statementLog{&modules}), 1, []q.TerraformArchivesAfterRow{archive}, docs, "")
	if err != nil || res.Written != 1 {
		t.Fatalf("the modules: %+v, %v, want one written", res, err)
	}
	if modules[0] != "LockPackagesOfNames" || !slices.Contains(modules, "TerraformPutFile") || modules[len(modules)-1] != "TerraformBumpPackage" {
		t.Errorf("the modules: %q, want the packages' locks, the versions and then the revisions", modules)
	}
	groups := groupProviderItems([]q.TerraformProviderItemsAfterRow{{Path: "providers/acme/net/1.0.0/x"}})
	s := &Store{o: Options{Blobs: smallFiles{}}}
	if err := s.writeProviders(t.Context(), q.New(statementLog{&providers}), 1, groups, providerFiles{}, &res); err != nil {
		t.Fatal(err)
	}
	if providers[0] != "LockPackagesOfNames" || !slices.Contains(providers, "TerraformTombstoned") {
		t.Errorf("the providers: %q, want the packages' locks first", providers)
	}
}
