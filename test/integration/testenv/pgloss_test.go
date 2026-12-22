package testenv

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// lostTB is the test of a WaitFor that is to fail.
type lostTB struct {
	testing.TB
	name string
}

func (l *lostTB) Helper()                           {}
func (l *lostTB) Name() string                      { return l.name }
func (l *lostTB) Fatalf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }

// R-HA-051: a lost connection of the harness to PostgreSQL is said with its cause, and a wait of the same test or a subtest ends at once
// instead of at its deadline. Unit, no server, about 0.1 s.
func TestR_HA_051_ALostConnectionToPostgreSQLIsSaidWithItsCause(t *testing.T) {
	const before, after = "2026-12-22 10:00:00.000 UTC", "2026-12-22 16:44:20.000 UTC"
	eof := errors.New("unexpected EOF")
	answer := func(start string) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { return start, nil }
	}
	t.Run("a restart is named, also when the server still recovers at the first question", func(t *testing.T) {
		asked := 0
		got := lossCause(eof, before, func(context.Context) (string, error) {
			if asked++; asked == 1 {
				return "", errors.New("the database system is in recovery mode")
			}
			return after, nil
		})
		if !strings.Contains(got, "PostgreSQL restarted during the test, its processes run since "+after) || !strings.Contains(got, "unexpected EOF") {
			t.Fatal(got)
		}
	})
	t.Run("a connection something else ended is not called a restart", func(t *testing.T) {
		if got := lossCause(eof, before, answer(before)); !strings.Contains(got, "PostgreSQL did not restart") {
			t.Fatal(got)
		}
	})
	t.Run("a wait of the test and of its subtest ends at once with the cause, another test's goes on", func(t *testing.T) {
		name := t.Name()
		lostAdmin.Store(name, "PostgreSQL restarted")
		defer lostAdmin.Delete(name)
		wait := func(name string, within time.Duration) (msg string) {
			defer func() { msg = fmt.Sprint(recover()) }()
			WaitFor(&lostTB{TB: t, name: name}, "the pass", within, func() bool { return false })
			return ""
		}
		for _, n := range []string{name, name + "/a/b"} {
			if got := wait(n, time.Minute); !strings.Contains(got, "PostgreSQL restarted") {
				t.Errorf("%s: %s", n, got)
			}
		}
		if got := wait(name+"2", 30*time.Millisecond); strings.Contains(got, "PostgreSQL") {
			t.Errorf("another test: %s", got)
		}
	})
}
