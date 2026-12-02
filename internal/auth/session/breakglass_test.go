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
