package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres"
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
}
