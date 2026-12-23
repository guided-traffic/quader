package session

import (
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_AUTH_014_ASessionOfAReplacedBreakGlassPasswordDoesNotAuthenticate: the validation read says whether a break-glass
// session was opened with the newest password any replica has recorded (Q-AUTH-610); a session of an older one is refused on
// every replica and never cached. Microseconds, no database.
func TestR_AUTH_014_ASessionOfAReplacedBreakGlassPasswordDoesNotAuthenticate(t *testing.T) {
	row := q.SessionBySecretRow{
		ID: "s1", PrincipalID: "p1", PrincipalKind: "user", PrincipalStatus: "active", IsBreakGlass: true, AuthMethod: MethodBreakGlass,
		IdleS: 900, AbsoluteLeftS: 3600,
	}
	t.Run("R-AUTH-014 a session of the newest password authenticates", func(t *testing.T) {
		row.PasswordCurrent = true
		if e, err := entryFrom(row, time.Now()); err != nil || !e.breakGlass {
			t.Fatalf("entry %+v, err %v", e, err)
		}
	})
	t.Run("R-AUTH-014 a session of a replaced password is gone", func(t *testing.T) {
		row.PasswordCurrent = false
		if _, err := entryFrom(row, time.Now()); !errors.Is(err, errGone) {
			t.Fatalf("err = %v, want errGone", err)
		}
	})
}

// TestR_AUTH_014_ASessionOfAnotherMethodIsNotTheLocalAdministrator: the session's method and the kind of its principal agree, or the
// row authenticates nobody, so a session a login provider opened never acts as the local administrator whatever wrote it. Unit,
// microseconds.
func TestR_AUTH_014_ASessionOfAnotherMethodIsNotTheLocalAdministrator(t *testing.T) {
	for _, c := range []struct {
		name, method string
		breakGlass   bool
		live         bool
	}{
		{"the local administrator with its own method", MethodBreakGlass, true, true},
		{"the local administrator through a login provider", MethodOIDC, true, false},
		{"a user through a login provider", MethodOIDC, false, true},
		{"a user with the local administrator's method", MethodBreakGlass, false, false},
	} {
		t.Run("R-AUTH-014 "+c.name, func(t *testing.T) {
			_, err := entryFrom(q.SessionBySecretRow{
				ID: "s1", PrincipalID: "p1", PrincipalKind: "user", PrincipalStatus: "active", IsBreakGlass: c.breakGlass, AuthMethod: c.method,
				PasswordCurrent: true, IdleS: 900, AbsoluteLeftS: 3600,
			}, time.Now())
			if c.live != (err == nil) || !c.live && !errors.Is(err, errGone) {
				t.Fatalf("err = %v, live %v", err, c.live)
			}
		})
	}
}
