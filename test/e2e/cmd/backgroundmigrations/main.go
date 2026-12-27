// Command backgroundmigrations prints the names of the background data migrations this tree's binary declares
// (app.BackgroundMigrations, R-HA-022) as a JSON array. The upgrade from the published release runs it with `go run` and
// compares the migration report with it (R-HA-020). It is a command of its own because test/e2e is one test binary that every
// e2e leg compiles: importing internal/app there would link the whole server into each of them.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/guided-traffic/quader/internal/app"
)

func main() {
	names := []string{}
	for _, m := range app.BackgroundMigrations() {
		names = append(names, m.Name)
	}
	if err := json.NewEncoder(os.Stdout).Encode(names); err != nil {
		fmt.Fprintln(os.Stderr, "backgroundmigrations:", err)
		os.Exit(1)
	}
}
