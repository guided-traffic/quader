package audit

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit/audittest"
)

// TestR_OPS_014_ADetailsCheckRefusesWhatTheSchemaDoesNotName: with the tests' check set, an event whose details hold a member its type's
// schema lacks is an invalid event whose error names the type and the member, one that fits is taken, and without a check nothing is
// judged. Unit, microseconds, bytes.
func TestR_OPS_014_ADetailsCheckRefusesWhatTheSchemaDoesNotName(t *testing.T) {
	typ, ok := Lookup(EventRepositoryDisabled)
	if !ok {
		t.Fatal("repository.disabled is not registered")
	}
	record := func(details string) error {
		_, err := toRow(typ, Event{Actor: Actor{Kind: "user"}, Details: json.RawMessage(details)}, "id", time.Now(), "")
		return err
	}
	const fits, more = `{"class":"local","format":"npm"}`, `{"class":"local","format":"npm","colour":"blue"}`
	if err := record(more); err != nil {
		t.Errorf("no check is set, and the event is refused: %v", err)
	}
	var c audittest.Checker
	SetDetailsCheck(func(t EventType, details json.RawMessage) error { return c.Check(t.Schema, details) })
	t.Cleanup(func() { SetDetailsCheck(nil) })
	if err := record(fits); err != nil {
		t.Errorf("an event that fits its schema is refused: %v", err)
	}
	if err := record(more); !errors.Is(err, ErrInvalidEvent) || !strings.Contains(err.Error(), typ.Name) || !strings.Contains(err.Error(), "'colour'") {
		t.Errorf("an event with another member: %v, want ErrInvalidEvent with the type and the member", err)
	}
}
