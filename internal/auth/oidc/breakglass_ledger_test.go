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
	holds    int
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
	if s.opened {
		m.holds++
	}
	if s.endSessions {
		clear(m.sessions)
	}
	return recorded{generation: gen, newest: s.newest}, nil
}

func (m *memLedger) unusable(context.Context) error {
	m.holds++
	clear(m.sessions)
	return nil
}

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

func refusedAsRotating(t *testing.T, err error, retry time.Duration) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeBreakGlassRotating || e.Status() != 503 || e.RetryAfter != retry {
		t.Fatalf("err = %v, want 503 break_glass_rotating with Retry-After %s", err, retry)
	}
}

// TestR_AUTH_014_AReplicaWithAnOlderPasswordFileRefuses: the newest password is the one a replica recorded last, in the
// database's order; a replica whose file holds an older one refuses the local login, and the sessions of the older one end
// (Q-AUTH-610). Two replica states, old file and new file, in memory. Milliseconds, a few 30-byte files.
func TestR_AUTH_014_AReplicaWithAnOlderPasswordFileRefuses(t *testing.T) {
	const old, rotated = "break-glass-old-password-1\n", "break-glass-rotated-password-22\n"
	ctx := context.Background()

	t.Run("R-AUTH-014 a running replica notices the rotation: the replica with the old file refuses until its file changes, the old session ends", func(t *testing.T) {
		l := newMemLedger()
		a, fileA := replicaOn(t, l, old)
		b, fileB := replicaOn(t, l, old)
		if a.gen != 1 || b.gen != 1 || admits(a, l) != nil || admits(b, l) != nil || l.holds != 0 {
			t.Fatalf("before the rotation: generations %d %d, holds %d", a.gen, b.gen, l.holds)
		}
		l.sessions["opened-with-old"] = 1

		if err := os.WriteFile(fileA, []byte(rotated), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := a.CheckRotation(ctx); err != nil {
			t.Fatal(err)
		}
		if admits(a, l) != nil || l.holds != 1 {
			t.Fatalf("the replica with the new file: generation %d of %d, holds %d", a.gen, l.last, l.holds)
		}
		refusedAsRotating(t, admits(b, l), 10*time.Second)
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
		if admits(b, l) != nil || l.holds != 1 || len(l.sessions) != 1 {
			t.Fatalf("the late replica: generation %d of %d, holds %d, sessions %v; it must end nothing the new password opened", b.gen, l.last, l.holds, l.sessions)
		}
	})

	t.Run("R-AUTH-014 a rollout replaces every replica before one notices: the first with the new file ends the old session, one still on the old file refuses", func(t *testing.T) {
		l := newMemLedger()
		_, _ = replicaOn(t, l, old) // the replica of the old file, gone in the rollout
		l.sessions["opened-with-old"] = 1

		fresh, _ := replicaOn(t, l, rotated)
		if admits(fresh, l) != nil || l.holds != 1 || len(l.sessions) != 0 {
			t.Fatalf("the replica that started with the new file: generation %d of %d, holds %d, sessions %v", fresh.gen, l.last, l.holds, l.sessions)
		}
		lagging, _ := replicaOn(t, l, old) // a pod whose kubelet still delivers the old Secret
		refusedAsRotating(t, admits(lagging, l), 10*time.Second)
		if l.last != 2 {
			t.Fatalf("the old password was recorded again: newest %d", l.last)
		}
	})

	t.Run("R-AUTH-014 the order is the order of the records, not of anything a replica says: a password recorded once stays older than every later one", func(t *testing.T) {
		for _, tc := range []struct {
			prev, gen       int64
			inserted        bool
			want            int64
			ends, holdOpens bool
		}{
			{0, 1, true, 1, true, false},   // the first password of an installation: no hold
			{1, 2, true, 2, true, true},    // a rotation
			{2, 2, false, 2, false, false}, // the newest password, recorded by another replica first
			{2, 1, false, 2, false, false}, // a replaced password: the newest stays
		} {
			s := decide(tc.prev, tc.gen, tc.inserted)
			if s.newest != tc.want || s.endSessions != tc.ends || s.opened != tc.holdOpens {
				t.Fatalf("decide(%d, %d, %v) = %+v", tc.prev, tc.gen, tc.inserted, s)
			}
		}
	})
}
