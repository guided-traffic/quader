package repository

import (
	"encoding/base64"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
)

// confirmedChange is a change whose candidates are the same in every send; each send says what its check found. address is what a write
// that gives a remote member another upstream address is confirmed for, empty for every other change.
type confirmedChange struct {
	t       *testing.T
	cands   []ShadowCandidate
	address string
}

func changeOver(t *testing.T, names ...string) confirmedChange {
	t.Helper()
	c := confirmedChange{t: t}
	for _, n := range names {
		c.cands = append(c.cands, ShadowCandidate{Virtual: Repository{Name: qname.Repo{Project: "it", Key: "all"}}, Name: n, Remotes: []Repository{{ID: "1", rid: 1}}})
	}
	return c
}

// at is the same change seen from a subtest.
func (c confirmedChange) at(t *testing.T) confirmedChange {
	return confirmedChange{t: t, cands: c.cands, address: c.address}
}

// to is the change over the same candidates that gives a remote member this address.
func (c confirmedChange) to(address string) confirmedChange {
	c.address = address
	return c
}

// send runs the lists of a check over the answers of its remote member (a name without one is free) with the confirmation sent, and
// answers whether the change is stored and the confirmation of its refusal.
func (c confirmedChange) send(confirmation string, answers map[string]ShadowAnswer) (bool, string) {
	c.t.Helper()
	got := map[ShadowKey]ShadowAnswer{}
	for _, cd := range c.cands {
		a := answers[cd.Name]
		if a == 0 {
			a = ShadowNotServed
		}
		got[cd.Key(cd.Remotes[0])] = a
	}
	shadowed, unchecked, _ := shadowLists(shadowFindings(c.cands, got))
	return confirmShadowing(confirmation, c.address, c.cands, shadowed, unchecked)
}

// refused is a send that must be refused: the confirmation of its answer.
func (c confirmedChange) refused(confirmation string, answers map[string]ShadowAnswer) string {
	c.t.Helper()
	stored, next := c.send(confirmation, answers)
	if stored || next == "" {
		c.t.Fatalf("%v with %q: stored %v, confirmation %q; want a refusal with one", answers, confirmation, stored, next)
	}
	return next
}

type answers = map[string]ShadowAnswer

// TestR_REPO_048_AConfirmationCoversTheNamesItsSenderWasShown: a change sent again is stored when every name its own check lists was
// listed before, whichever list each stands in now, and asks again only for a name not shown yet (Q-REPO-53370). Unit tier,
// microseconds, a few names.
func TestR_REPO_048_AConfirmationCoversTheNamesItsSenderWasShown(t *testing.T) {
	c := changeOver(t, "acme-ui", "acme-app", "acme-db", "acme-app")
	shown := answers{"acme-app": ShadowServed, "acme-db": ShadowLate}
	for _, k := range []struct {
		name  string
		now   answers
		store bool
	}{
		{"the same lists", shown, true},
		{"an unchecked name is shadowed now", answers{"acme-app": ShadowServed, "acme-db": ShadowServed}, true},
		{"a shadowed name is unchecked now", answers{"acme-app": ShadowUnchecked, "acme-db": ShadowLate}, true},
		{"the two names changed lists", answers{"acme-app": ShadowLate, "acme-db": ShadowServed}, true},
		{"a listed name is free now", answers{"acme-app": ShadowServed}, true},
		{"a free name is late now", answers{"acme-app": ShadowServed, "acme-ui": ShadowLate}, false},
		{"a free name is shadowed now", answers{"acme-app": ShadowServed, "acme-db": ShadowLate, "acme-ui": ShadowServed}, false},
	} {
		t.Run(k.name, func(t *testing.T) {
			c := c.at(t)
			if stored, _ := c.send(c.refused("", shown), k.now); stored != k.store {
				t.Errorf("stored %v, want %v", stored, k.store)
			}
		})
	}
}

// TestR_REPO_048_TheQuestionsOfAChangeEnd: each answer's confirmation carries what the one sent with the request covered, so a change
// whose remote member answers other names in time at every send is stored after at most one question per name, in every order of
// the names (Q-REPO-53370). Unit tier, milliseconds, three names.
func TestR_REPO_048_TheQuestionsOfAChangeEnd(t *testing.T) {
	names := []string{"acme-app", "acme-db", "acme-ui"}
	c := changeOver(t, names...)
	for order := range 3 * 3 * 3 * 3 {
		confirmation, seen, stored := "", map[string]bool{}, false
		for i, rest := 0, order; i <= len(names) && !stored; i, rest = i+1, rest/3 {
			late := names[rest%3]
			stored, confirmation = c.send(confirmation, answers{late: ShadowLate})
			if stored != seen[late] {
				t.Fatalf("order %d, send %d: stored %v, the name was shown: %v", order, i, stored, seen[late])
			}
			seen[late] = true
		}
		if !stored {
			t.Errorf("order %d: not stored after a question for each name", order)
		}
	}
}

// TestR_REPO_048_AConfirmationOfOtherCandidatesCoversItsListsOnly: where a package came or went beside the change, the confirmation
// covers exactly the lists of its answer (Q-REPO-53370). Unit tier, microseconds, three names.
func TestR_REPO_048_AConfirmationOfOtherCandidatesCoversItsListsOnly(t *testing.T) {
	shown := answers{"acme-app": ShadowServed, "acme-db": ShadowLate}
	confirmation := changeOver(t, "acme-app", "acme-db").refused("", shown)
	other := changeOver(t, "aaa-new", "acme-app", "acme-db")
	if stored, _ := other.send(confirmation, shown); !stored {
		t.Error("the same lists over other candidates: refused, want stored")
	}
	moved := answers{"acme-app": ShadowServed, "acme-db": ShadowServed}
	next := other.refused(confirmation, moved)
	if stored, _ := other.send(next, moved); !stored {
		t.Error("the confirmation of the second answer confirms nothing")
	}
	other.refused(next, answers{"aaa-new": ShadowLate})
}

// TestR_REPO_048_AConfirmationOfAnotherAddressCountsForThatAddressAlone: the confirmation of a write that gives a remote member another
// upstream address confirms that repository at that address, sent again, and nothing else; no value of another change or another address
// covers its names (Q-REPO-8380, Q-REPO-53370). Unit tier, microseconds, three names.
func TestR_REPO_048_AConfirmationOfAnotherAddressCountsForThatAddressAlone(t *testing.T) {
	names := changeOver(t, "acme-app", "acme-db", "acme-ui")
	moved := names.to("it/up https://elsewhere.example.org/npm/")
	shown := answers{"acme-app": ShadowUnchecked, "acme-db": ShadowUnchecked}
	value := moved.refused("", shown)
	if stored, _ := moved.send(value, shown); !stored {
		t.Error("the same change sent again: refused, want stored")
	}

	others := map[string]confirmedChange{
		"another address":                        names.to("it/up https://third.example.org/npm/"),
		"another repository at the same address": names.to("it/other https://elsewhere.example.org/npm/"),
		"a change without an address":            names,
	}
	// One name of the two, in the other list: only the bits of the value could cover it.
	fewer := answers{"acme-app": ShadowServed}
	if stored, _ := moved.send(value, fewer); !stored {
		t.Error("one of the names shown, in the other list: refused, want stored")
	}
	for name, other := range others {
		for lists, now := range map[string]answers{"the same lists": shown, "one of the names": fewer} {
			if stored, _ := other.send(value, now); stored {
				t.Errorf("%s, %s: stored with the confirmation of the address", name, lists)
			}
			if stored, _ := moved.send(other.refused("", shown), now); stored {
				t.Errorf("the address, %s: stored with the confirmation of %s", lists, name)
			}
		}
	}

	more := answers{"acme-ui": ShadowUnchecked}
	next := moved.refused(value, more)
	for _, now := range []answers{more, shown, {"acme-app": ShadowUnchecked, "acme-db": ShadowUnchecked, "acme-ui": ShadowUnchecked}} {
		if stored, _ := moved.send(next, now); !stored {
			t.Errorf("%v at the same address: refused, although each name was shown", now)
		}
	}
}

// TestR_REPO_048_AValueThatIsNoConfirmationConfirmsNothing: a value that is empty, cut, of another encoding, too long or that inflates
// past what the candidates need covers no name (Q-REPO-53370). Unit tier, milliseconds; the largest value is 1 MiB of zeroes, deflated.
func TestR_REPO_048_AValueThatIsNoConfirmationConfirmsNothing(t *testing.T) {
	c := changeOver(t, "acme-app", "acme-db", "acme-ui")
	good := c.refused("", answers{"acme-app": ShadowLate, "acme-db": ShadowLate})
	now := answers{"acme-app": ShadowServed}
	if stored, _ := c.send(good, now); !stored {
		t.Fatal("the confirmation itself is refused")
	}
	lists, cover, ok := strings.Cut(good, ".")
	if !ok {
		t.Fatalf("%q covers its lists only", good)
	}
	raw, err := base64.RawURLEncoding.DecodeString(cover)
	if err != nil {
		t.Fatal(err)
	}
	enc := func(key, bits []byte) string {
		return lists + "." + base64.RawURLEncoding.EncodeToString(append(slices.Clone(key), bits...))
	}
	key := raw[:shadowKeyBytes]
	bad := map[string]string{
		"nothing": "", "the lists alone": lists, "no encoding": lists + ".%%%", "an empty cover": lists + ".",
		"the candidates' key alone": enc(key, nil), "too many bits": enc(key, deflated(make([]byte, 1<<20))), "too few bits": enc(key, deflated(nil)),
		"more behind the bits": enc(raw, []byte{0}), "other candidates": enc(make([]byte, shadowKeyBytes), raw[shadowKeyBytes:]),
		"too long": good + strings.Repeat("A", maxShadowConfirmation),
	}
	for i := range good {
		bad[fmt.Sprintf("cut after %d", i)] = good[:i]
	}
	for name, v := range bad {
		if stored, _ := c.send(v, now); stored {
			t.Errorf("%s: stored", name)
		}
	}
}

// TestR_REPO_048_TheLengthOfAConfirmationIsBounded: a confirmation over 10,000 names, as many as one check reads the stored state of,
// carries its cover whatever the names' pattern; one that would be longer than the bound is that of its lists alone (Q-REPO-53370).
// Unit tier, milliseconds, 40,000 short names in memory.
func TestR_REPO_048_TheLengthOfAConfirmationIsBounded(t *testing.T) {
	for _, k := range []struct {
		names int
		cover bool
	}{{10_000, true}, {40_000, false}} {
		names, served, rnd := make([]string, k.names), answers{}, rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed pattern of names, no secret
		for i := range names {
			names[i] = fmt.Sprintf("acme-%05d", i)
			if rnd.IntN(2) == 0 {
				served[names[i]] = ShadowServed
			}
		}
		c := changeOver(t, names...)
		confirmation := c.refused("", served)
		if len(confirmation) > maxShadowConfirmation || strings.Contains(confirmation, ".") != k.cover {
			t.Errorf("%d names: %d characters, want at most %d, with a cover: %v", k.names, len(confirmation), maxShadowConfirmation, k.cover)
		}
		if stored, _ := c.send(confirmation, served); !stored {
			t.Errorf("%d names: the same lists are refused", k.names)
		}
	}
}
