package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/sortkey"
)

func TestBackgroundMigrations(t *testing.T) {
	t.Run("R-HA-022 every background migration a step of this binary depends on is declared, and the declarations are valid", func(t *testing.T) {
		steps, err := postgres.EmbeddedSteps()
		if err != nil {
			t.Fatal(err)
		}
		if err := postgres.CheckBackgroundDependencies(steps, BackgroundMigrations()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-HA-022 the fill of the versions' sort keys is declared under the name of its job kind", func(t *testing.T) {
		for _, m := range BackgroundMigrations() {
			if m.Name == "version_sort_key" {
				if m.Kind() != sortkey.JobKind || m.DoneKey != sortkey.StateKey {
					t.Fatalf("declaration = %+v (kind %s)", m, m.Kind())
				}
				return
			}
		}
		t.Fatalf("version_sort_key is not among %+v", BackgroundMigrations())
	})
}
