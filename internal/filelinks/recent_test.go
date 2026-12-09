package filelinks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/journal"
)

func anonymousActor() audit.Actor { return audit.Actor{Kind: "anonymous"} }

// marks is the tokens' marker of recently validated credentials (R-AUTH-038) as a set.
type marks map[string]bool

func (m marks) Mark(_ context.Context, h []byte) error  { m[string(h)] = true; return nil }
func (m marks) Seen(_ context.Context, h []byte) bool   { return m[string(h)] }
func (m marks) has(secret string) bool                  { h := token.Hash(secret); return m[string(h[:])] }
func (m marks) seenBefore(secret string, f func()) bool { f(); return m.has(secret) }

// TestR_AUTH_029_ALeakedLinkIsRevokedByItsValue: a link handed in at the revocation of a token by its value is revoked for good, with
// file.link.revoked of the reason leaked and its journal entry, which a restore replays as a revoke; a value handed in again, or one
// that names no link, changes nothing; a value that is no link is malformed.
func TestR_AUTH_029_ALeakedLinkIsRevokedByItsValue(t *testing.T) {
	f := newFake()
	f.live[42] = target.Path
	s := New(Options{Store: f, Ring: ring(t, t.TempDir(), "k1", "k1")})
	ctx := context.Background()
	c, _ := s.Create(ctx, alice(), target)
	finder := Caller{Actor: anonymousActor()}
	l, found, err := s.RevokeLeaked(ctx, finder, c.Secret)
	if err != nil || !found || l.ID != c.Link.ID || l.CreatorName != "alice" {
		t.Fatalf("the leaked link: %+v, %v, %v", l, found, err)
	}
	ev := f.events[len(f.events)-1]
	if ev.Type != audit.EventFileLinkRevoked || ev.Reason != ReasonLeaked || ev.Actor.Kind != "anonymous" || len(ev.Journal) == 0 ||
		strings.Contains(string(ev.Details), c.Secret[8:]) {
		t.Fatalf("the event %+v", ev)
	}
	if ids, reason, ok := revokedEntry(journal.Object{Entry: ev.Journal}); !ok || len(ids) != 1 || reason != ReasonRevoked {
		t.Fatalf("the journal entry replays as %v %q %v", ids, reason, ok)
	}
	if _, err := s.ResolveLink(ctx, token.Hash(c.Secret), token.Request{}); !errors.Is(err, token.ErrRevoked) {
		t.Fatalf("the leaked link still opens: %v", err)
	}
	unknown, _ := token.Generate(token.TypeLNK)
	for _, v := range []string{c.Secret, unknown} {
		if _, found, err := s.RevokeLeaked(ctx, finder, v); found || err != nil {
			t.Fatalf("handed in again or unknown: %v, %v", found, err)
		}
	}
	pat, _ := token.Generate(token.TypePAT)
	if _, _, err := s.RevokeLeaked(ctx, finder, pat); !errors.Is(err, token.ErrMalformed) {
		t.Fatalf("a token that is no link: %v", err)
	}
}

// TestR_STOR_113_ALinkThatOpenedItsFileRecentlyPassesAThrottledAddress: a link that opened its file is marked as a validated token is,
// so while its address is throttled for failed credentials (people behind one address, one of whom guesses) it is still looked up and
// opens its file; a link never seen there is refused before the lookup, and a marked link revoked since is refused by the lookup
// (H-2490 narrowed). The lookup alone marks nothing: the route marks a link once the decision, which checks its creator, allowed its
// file (Q-STOR-542).
func TestR_STOR_113_ALinkThatOpenedItsFileRecentlyPassesAThrottledAddress(t *testing.T) {
	f := newFake()
	f.live[42] = target.Path
	m := marks{}
	s := New(Options{Store: f, Ring: ring(t, t.TempDir(), "k1", "k1"), Recent: m})
	ctx := context.Background()
	known, _ := s.Create(ctx, alice(), target)
	unseen, _ := s.Create(ctx, alice(), target)
	if m.seenBefore(known.Secret, func() { _, _ = s.ResolveLink(ctx, token.Hash(known.Secret), token.Request{}) }) {
		t.Fatal("the lookup marked the link before the decision on its creator")
	}
	if !m.seenBefore(known.Secret, func() { s.Opened(ctx, known.Secret) }) {
		t.Fatal("a link that opened its file is not marked")
	}
	throttled := token.Request{Throttle: &throttle{exceeded: true}, RetryAfter: time.Minute}
	if got, err := s.ResolveLink(ctx, token.Hash(known.Secret), throttled); err != nil || got.ItemID != 42 {
		t.Fatalf("a known link at a throttled address: %+v, %v", got, err)
	}
	before := f.lookups
	var te *token.ThrottledError
	if _, err := s.ResolveLink(ctx, token.Hash(unseen.Secret), throttled); !errors.As(err, &te) || f.lookups != before {
		t.Fatalf("an unseen link at a throttled address: %v, %d lookups", err, f.lookups-before)
	}
	if ok, err := s.Revoke(ctx, alice(), 5, target.Repo, known.Link.ID); !ok || err != nil {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	if _, err := s.ResolveLink(ctx, token.Hash(known.Secret), throttled); !errors.Is(err, token.ErrRevoked) {
		t.Fatalf("a marked link revoked since: %v", err)
	}
}
