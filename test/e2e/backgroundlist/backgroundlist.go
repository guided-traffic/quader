// Package backgroundlist holds the rule of R-HA-020's upgrade verification on background data migrations (Q-HA-116,
// docs/developer/e2e.md#the-upgrade-tests): the migration report lists exactly the ones the binary declares, and each of them
// succeeds. It has no build tag so that the rule is unit-tested without a cluster.
package backgroundlist

import (
	"errors"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// Entry is an entry of the member `background` of GET /api/v1/system/migrations, the members the verification reads.
type Entry struct {
	Name    string `json:"name"`
	Release string `json:"release"`
	State   string `json:"state"`
}

// Check compares the entries a report lists with the names the binary declares. err names every declared migration the report
// does not list, every listed one the binary does not declare or that is listed twice, and every failed one: no later report
// of the same binary can repair these. waiting lists, as "name (state)", the ones that have not succeeded yet.
func Check(declared []string, listed []Entry) (waiting []string, err error) {
	var errs []error
	seen := map[string]bool{}
	for _, e := range listed {
		switch {
		case !slices.Contains(declared, e.Name):
			errs = append(errs, fmt.Errorf("the report lists the background migration %s, which the binary does not declare", e.Name))
		case seen[e.Name]:
			errs = append(errs, fmt.Errorf("the report lists the background migration %s twice", e.Name))
		case e.State == postgres.BackgroundFailed:
			errs = append(errs, fmt.Errorf("the background migration %s failed", e.Name))
		case e.State != postgres.BackgroundSucceeded:
			waiting = append(waiting, e.Name+" ("+e.State+")")
		}
		seen[e.Name] = true
	}
	for _, name := range declared {
		if !seen[name] {
			errs = append(errs, fmt.Errorf("the report does not list the background migration %s, which the binary declares", name))
		}
	}
	return waiting, errors.Join(errs...)
}
