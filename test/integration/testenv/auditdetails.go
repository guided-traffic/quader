package testenv

import (
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/audit/audittest"
)

// Every event the process of an integration test writes is held to the data schema its type publishes (R-OPS-014), whichever recorder
// writes it: the check stands where the details become the row. A process a test starts from the quader binary writes its events unjudged.
func init() {
	var checker audittest.Checker
	audit.SetDetailsCheck(func(t audit.EventType, details json.RawMessage) error {
		err := checker.Check(t.Schema, details)
		if err != nil && t.Mode == audit.Async {
			// The writer logs an asynchronous event it refuses and goes on, which no test would notice: the process ends instead, from
			// a goroutine of its own, as a request's handler recovers a panic.
			go panic(fmt.Sprintf("the audit event %s does not fit the schema of its type: %v\n%s", t.Name, err, details))
			select {}
		}
		return err
	})
}
