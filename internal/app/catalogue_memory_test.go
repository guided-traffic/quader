package app

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
)

// TestR_BAS_105_TheChartCountsTheCatalogueBuilder: the Helm chart's check of a worker's memory counts what each of the builder's workers
// holds of the documents at most (Q-BAS-166520). Where it fails, the template's figures and the workers' limits of values.yaml and of the
// profiles follow the bounds.
func TestR_BAS_105_TheChartCountsTheCatalogueBuilder(t *testing.T) {
	template, err := os.ReadFile("../../deploy/helm/quader/templates/_validate_roles.tpl")
	if err != nil {
		t.Fatal(err)
	}
	if line := fmt.Sprintf("(mul %d %d) -}}", catalogueWorkers, catalogue.WorkerMaxBytes>>20); !strings.Contains(string(template), line) {
		t.Errorf("_validate_roles.tpl lacks %q", line)
	}
}
