package backup

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestR_BAK_014_ARunsErrorAndReportKeepNoSecretOfTheStoresError: what the run record keeps of a run's error and of a verification's
// findings, both the object store's texts that the backup screens show, passes the scrubber before it is stored; a record without one
// is kept as written. Unit, microseconds.
func TestR_BAK_014_ARunsErrorAndReportKeepNoSecretOfTheStoresError(t *testing.T) {
	runErr := json.RawMessage(`{"code":"target_unavailable","message":"Put \"https://key:s3cr3t@store.example/b/o?X-Amz-Signature=abc\": EOF","exitCode":3}`)
	report := json.RawMessage(`{"findings":[{"kind":"missing","detail":"Get \"https://s3cr3t@store.example/b/m\": EOF"}]}`)
	r, e, err := scrubbedRecord(report, runErr)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []json.RawMessage{r, e} {
		if strings.Contains(string(b), "s3cr3t") || strings.Contains(string(b), "Signature=abc") || !json.Valid(b) {
			t.Errorf("stored %s", b)
		}
	}
	plain := json.RawMessage(`{"code":"interrupted","message":"interrupted by a termination signal"}`)
	if _, e, _ := scrubbedRecord(nil, plain); string(e) != string(plain) {
		t.Errorf("a record without a secret was rewritten: %s", e)
	}
}
