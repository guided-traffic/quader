package postgres

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestR_OPS_015_AMissingPartitionIsToldApartFromAViolatedConstraint: the audit writer creates the partitions for the first and
// drops the event for the second, so the two check violations must not be confused. Unit tier, microseconds.
func TestR_OPS_015_AMissingPartitionIsToldApartFromAViolatedConstraint(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"no partition for the row", &pgconn.PgError{
			Code: "23514", TableName: "audit_event",
			Message: `no partition of relation "audit_event" found for row`,
		}, true},
		{"wrapped", fmt.Errorf("audit: insert x: %w", &pgconn.PgError{Code: "23514", TableName: "audit_event"}), true},
		{"a violated CHECK constraint", &pgconn.PgError{Code: "23514", TableName: "audit_event", ConstraintName: "audit_event_outcome_check"}, false},
		{"another table's partitions", &pgconn.PgError{Code: "23514", TableName: "job"}, false},
		{"a unique violation", &pgconn.PgError{Code: "23505", TableName: "audit_event"}, false},
		{"not a database error", fmt.Errorf("connection refused"), false},
	}
	for _, c := range cases {
		if got := IsMissingPartition(c.err); got != c.want {
			t.Errorf("%s: IsMissingPartition = %v, want %v", c.name, got, c.want)
		}
		if c.want && !IsDataError(c.err) {
			t.Errorf("%s: a missing partition is a data error too; the writer asks IsMissingPartition first", c.name)
		}
	}
}
