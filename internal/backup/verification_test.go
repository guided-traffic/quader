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

// R-UI-283: a screen names a verification's missing pool object by the files that hold it, so the reader reads the blobs its findings
// name: a plain pool object by the hex of its SHA-256, an encrypted copy with its pool after a dot; the target's other objects name none,
// and a blob named twice is read once.
func TestR_UI_283_TheBlobsAVerificationsFindingsName(t *testing.T) {
	hexA, hexB := strings.Repeat("a1", 32), strings.Repeat("0b", 32)
	for _, c := range []struct {
		name, result string
		want         []string
	}{
		{"no report", ``, nil},
		{"no findings", `{"findings":[]}`, nil},
		{"a plain and an encrypted pool object", `{"findings":[{"object":"` + hexA + `"},{"object":"` + hexB + `.k-2026"}]}`, []string{hexA, hexB}},
		{"a digest with its algorithm, named twice", `{"findings":[{"object":"sha256:` + hexA + `"},{"object":"` + hexA + `"}]}`, []string{hexA}},
		{"the marker and a backup's file", `{"findings":[{"object":"quader/marker.json"},{"object":"backups/20261107T020000Z-7f3a/blobs.list"}]}`, nil},
		{"a name of 64 characters that is no hex", `{"findings":[{"object":"` + strings.Repeat("z", 64) + `"}]}`, nil},
	} {
		var got []string
		for _, d := range findingDigests([]byte(c.result)) {
			got = append(got, fmt.Sprintf("%x", d))
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
