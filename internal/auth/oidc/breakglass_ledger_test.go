package oidc

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// memLedger is the ledger's storage in memory: the generations in the order of their records and the break-glass sessions with
// the generation each was opened with. What a record decides is decide's, the code the PostgreSQL ledger runs.
type memLedger struct {
	gens     map[[32]byte]int64
	last     int64
	sessions map[string]int64 // live session ID -> generation
}

func newMemLedger() *memLedger {
	return &memLedger{gens: map[[32]byte]int64{}, sessions: map[string]int64{}}
}

func (m *memLedger) record(_ context.Context, content []byte) (recorded, error) {
	fp := sha256.Sum256(content)
	prev := m.last
	gen, known := m.gens[fp]
	if !known {
		m.last++
		gen = m.last
		m.gens[fp] = gen
	}
	s := decide(prev, gen, !known)
	if s.endSessions {
		clear(m.sessions)
	}
	return recorded{generation: gen, newest: s.newest}, nil
}

func (m *memLedger) unusable(context.Context) error {
	clear(m.sessions)
	return nil
}

func (m *memLedger) newest(context.Context) (int64, error) { return m.last, nil }

// replica is one replica's break-glass account on a password file of its own, as a kubelet delivers it to its node.
func replicaOn(t *testing.T, l passwordLedger, content string) (*BreakGlass, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	b := &BreakGlass{
		s: &Service{}, log: slog.New(slog.DiscardHandler), ledger: l,
		cfg: config.AuthBreakGlass{Enabled: true, Username: "admin", PasswordFile: file, CheckInterval: 10 * time.Second},
	}
	loaded, err := b.load()
	if err != nil {
		t.Fatal(err)
	}
	if err := b.recordLoaded(context.Background(), loaded); err != nil {
		t.Fatal(err)
	}
	return b, file
}

// admits is what a sign-in on the replica meets once its password is verified: the check against the newest generation.
func admits(b *BreakGlass, l *memLedger) error {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.admit(b.gen, l.last)
}

// statusIs checks the settings status of the replica's password (R-AUTH-040).
func statusIs(t *testing.T, b *BreakGlass, want PasswordStatus) {
	t.Helper()
	s := &Service{o: Options{Auth: config.Auth{BreakGlass: b.cfg}}, bg: b}
	if got, err := s.BreakGlassPassword(context.Background()); err != nil || got != want {
		t.Fatalf("BreakGlassPassword() = %q, %v; want %q", got, err, want)
	}
}

func refusedAsRotating(t *testing.T, err error, retry time.Duration) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeBreakGlassRotating || e.Status() != 503 || e.RetryAfter != retry {
		t.Fatalf("err = %v, want 503 break_glass_rotating with Retry-After %s", err, retry)
	}
}

// TestR_AUTH_014_AReplicaWithAnOlderPasswordFileRefuses: the newest password is the one a replica recorded last, in the
// database's order; a replica whose file holds an older one refuses the local login, and the sessions of the older one end
// (Q-AUTH-610). The replica that recorded the new password signs in at once: no rotation hold holds it back. The settings status
// of the replica with the older file says superseded. Two replica states, old file and new file, in memory. Milliseconds, a few
// 30-byte files.
func TestR_AUTH_014_AReplicaWithAnOlderPasswordFileRefuses(t *testing.T) {
	const old, rotated = "break-glass-old-password-1\n", "break-glass-rotated-password-22\n"
	ctx := context.Background()

	t.Run("R-AUTH-014 a running replica notices the rotation: it signs in with the new password at once, the replica with the old file refuses until its file changes and says superseded, the old session ends", func(t *testing.T) {
		l := newMemLedger()
		a, fileA := replicaOn(t, l, old)
		b, fileB := replicaOn(t, l, old)
		if a.gen != 1 || b.gen != 1 || admits(a, l) != nil || admits(b, l) != nil {
			t.Fatalf("before the rotation: generations %d %d", a.gen, b.gen)
		}
		statusIs(t, b, PasswordOK)
		l.sessions["opened-with-old"] = 1

		if err := os.WriteFile(fileA, []byte(rotated), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := a.CheckRotation(ctx); err != nil {
			t.Fatal(err)
		}
		if err := admits(a, l); err != nil {
			t.Fatalf("the replica with the new file: generation %d of %d, %v; a rotation must not hold its sign-in back", a.gen, l.last, err)
		}
		statusIs(t, a, PasswordOK)
		refusedAsRotating(t, admits(b, l), 10*time.Second)
		statusIs(t, b, PasswordSuperseded)
		if len(l.sessions) != 0 {
			t.Fatalf("live sessions %v: the session of the old password survived", l.sessions)
		}

		l.sessions["opened-with-new"] = 2
		if err := os.WriteFile(fileB, []byte(rotated), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := b.CheckRotation(ctx); err != nil {
			t.Fatal(err)
		}
		if admits(b, l) != nil || len(l.sessions) != 1 {
			t.Fatalf("the late replica: generation %d of %d, sessions %v; it must end nothing the new password opened", b.gen, l.last, l.sessions)
		}
		statusIs(t, b, PasswordOK)
	})

	t.Run("R-AUTH-014 a rollout replaces every replica before one notices: the first with the new file ends the old session, one still on the old file refuses", func(t *testing.T) {
		l := newMemLedger()
		_, _ = replicaOn(t, l, old) // the replica of the old file, gone in the rollout
		l.sessions["opened-with-old"] = 1

		fresh, _ := replicaOn(t, l, rotated)
		if admits(fresh, l) != nil || len(l.sessions) != 0 {
			t.Fatalf("the replica that started with the new file: generation %d of %d, sessions %v", fresh.gen, l.last, l.sessions)
		}
		lagging, _ := replicaOn(t, l, old) // a pod whose kubelet still delivers the old Secret
		refusedAsRotating(t, admits(lagging, l), 10*time.Second)
		statusIs(t, lagging, PasswordSuperseded)
		if l.last != 2 {
			t.Fatalf("the old password was recorded again: newest %d", l.last)
		}
	})

	t.Run("R-AUTH-014 the order is the order of the records, not of anything a replica says: a password recorded once stays older than every later one", func(t *testing.T) {
		for _, tc := range []struct {
			prev, gen int64
			inserted  bool
			want      int64
			ends      bool
		}{
			{0, 1, true, 1, true},   // the first password of an installation
			{1, 2, true, 2, true},   // a rotation
			{2, 2, false, 2, false}, // the newest password, recorded by another replica first
			{2, 1, false, 2, false}, // a replaced password: the newest stays
		} {
			s := decide(tc.prev, tc.gen, tc.inserted)
			if s.newest != tc.want || s.endSessions != tc.ends {
				t.Fatalf("decide(%d, %d, %v) = %+v", tc.prev, tc.gen, tc.inserted, s)
			}
		}
	})
}
