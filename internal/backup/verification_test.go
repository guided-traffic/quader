package backup

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/errs"
)

// Q-BAK-85: a failure to record a verification is a configuration error when the login may not write the record (the backup's own
// login, H-555), temporary when the database does not answer.
func TestR_BAK_019_AFailureToRecordAVerification(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		code int
		fail string
	}{
		{"the login may not insert", fmt.Errorf("insert: %w", &pgconn.PgError{Code: "42501", Message: "permission denied for table backup_verification"}), ExitUsage, CodeRecordRefused},
		{"the database does not answer", errs.E(errs.Unavailable, errs.CodeUnavailable, "down"), ExitTemporary, CodeTemporary},
		{"anything else", errors.New("boom"), ExitFailed, CodeInternal},
	} {
		err := VerificationNotRecorded(c.err)
		if ExitCode(err) != c.code || ErrorCode(err) != c.fail {
			t.Errorf("%s: exit %d code %s", c.name, ExitCode(err), ErrorCode(err))
		}
	}
	if err := VerificationNotRecorded(&pgconn.PgError{Code: "42501"}); !strings.Contains(err.Error(), "H-555") {
		t.Errorf("the refusal does not say why: %v", err)
	}
}

func TestR_BAK_019_TheScopeOfAVerification(t *testing.T) {
	for want, o := range map[VerifyScope]VerifyOptions{ScopeLatest: {Latest: true}, ScopeAll: {All: true}, ScopeBackup: {ID: "20261107T020000Z-7f3a"}} {
		if got := o.Scope(); got != want {
			t.Errorf("%+v: %s, want %s", o, got, want)
		}
	}
}
