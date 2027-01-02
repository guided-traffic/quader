//go:build integration

package testenv

import (
	"testing"
	"time"
)

// RefusedChange waits until the audit holds a change that the person named actor was refused for want of the permission (authz.denied with
// deny.capability, Q-AUTHZ-15550), of the object of this kind and name, and returns its row as JSON. A replica stores the event up to a
// second after its answer and folds repeats, so the first is enough. text reads one value of the test's database.
func RefusedChange(tb testing.TB, text func(sql string, args ...any) string, actor, kind, name, permission string) string {
	tb.Helper()
	var row string
	WaitFor(tb, "the refused change of the "+kind+" "+name+" in the audit", 5*time.Second, func() bool {
		row = text(`SELECT COALESCE((SELECT to_jsonb(a)::text FROM audit_event a WHERE action = 'authz.denied' AND reason = 'deny.capability'
			AND actor_name = $1 AND resource_type = $2 AND resource_name = $3 AND details->>'permission' = $4 ORDER BY id LIMIT 1), '')`,
			actor, kind, name, permission)
		return row != ""
	})
	return row
}

// RefusedChange is [RefusedChange] on the stack's database.
func (s *Stack) RefusedChange(actor, kind, name, permission string) string {
	s.tb.Helper()
	return RefusedChange(s.tb, s.Text, actor, kind, name, permission)
}
