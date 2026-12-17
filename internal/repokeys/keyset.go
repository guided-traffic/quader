package repokeys

import (
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// The states of a key (R-REPO-080): primary signs and is served; next is served and, under co-sign, signs beside the primary; withheld
// (set only by the journal's replay after a restore) neither signs nor is served and keeps its sealed private key; retired neither signs
// nor is served and has its private key erased.
const (
	StatePrimary  = "primary"
	StateNext     = "next"
	StateWithheld = "withheld"
	StateRetired  = "retired"
)

// The origins of a key.
const (
	OriginGenerated = "generated"
	OriginImported  = "imported"
)

// Rotation is how a format uses a repository's next key (R-REPO-080).
type Rotation string

const (
	// CoSign: every index is signed by the primary and the next key, so a client that trusts either keeps verifying (Debian,
	// R-DEB-017).
	CoSign Rotation = "co-sign"
	// Announce: the next key is served beside the primary and the index is signed by the primary alone, since dnf 4.20 and dnf5 refuse
	// a signature file with two signatures (RPM, R-RPM-008, Q-RPM-9).
	Announce Rotation = "announce"
)

// Valid reports whether the rotation is one the custody knows.
func (r Rotation) Valid() bool { return r == CoSign || r == Announce }

// Key is a signing key of a repository without its private part (repo_signing_keys).
type Key struct {
	ID          string
	RepoID      int64
	Format      string
	Kind        string
	Fingerprint string
	// KeyName is the name the kind serves the public key under; empty for openpgp.
	KeyName   string
	Algorithm int
	Bits      int
	// KeyCreated is the key's own creation time.
	KeyCreated time.Time
	// BoundSince is the creation time of the earliest valid binding self-signature; zero for a kind without one.
	BoundSince time.Time
	State      string
	Origin     string
	// PublicKey is the public part as the kind serves it.
	PublicKey string
	CreatedAt time.Time
	// CreatedBy, PromotedBy and RetiredBy are "<kind>:<name>" of the principal, empty when there is none or it is gone.
	CreatedBy  string
	PromotedAt *time.Time
	PromotedBy string
	WithheldAt *time.Time
	RetiredAt  *time.Time
	RetiredBy  string
}

// SigningKey is a key as an index build signs with it: the opened private key, for one signing call. It is never sent in an answer,
// written to a log or kept beyond the call.
type SigningKey struct {
	Key
	Secret []byte
}

// keySet is the keys of one repository, oldest first.
type keySet []Key

func (ks keySet) inState(state string) (Key, bool) {
	for _, k := range ks {
		if k.State == state {
			return k, true
		}
	}
	return Key{}, false
}

func (ks keySet) byFingerprint(fp string) (Key, bool) {
	for _, k := range ks {
		if k.Fingerprint == fp {
			return k, true
		}
	}
	return Key{}, false
}

// served are the keys whose public parts clients fetch, primary first: the primary and the next key under either rotation (R-DEB-018,
// R-RPM-008 step 1).
func (ks keySet) served() []Key {
	var out []Key
	for _, state := range []string{StatePrimary, StateNext} {
		if k, ok := ks.inState(state); ok {
			out = append(out, k)
		}
	}
	return out
}

// signers are the keys that sign an index, primary first: none without a primary (the build's failure no_signing_key, a next key never
// signs alone), the primary alone under announce, the primary and the next key under co-sign.
func (ks keySet) signers(r Rotation) []Key {
	primary, ok := ks.inState(StatePrimary)
	if !ok {
		return nil
	}
	out := []Key{primary}
	if next, ok := ks.inState(StateNext); ok && r == CoSign {
		out = append(out, next)
	}
	return out
}

func stateError(text string) error { return errs.E(errs.Conflict, errs.CodeSigningKeyState, text) }

func noSuchKey() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository has no signing key with this fingerprint.")
}

// checkCreateNext refuses a second next key.
func (ks keySet) checkCreateNext() error {
	if _, exists := ks.inState(StateNext); exists {
		return stateError("The repository has a next key already: promote it or retire it first (R-REPO-080).")
	}
	return nil
}

// planPromote names the key that becomes primary and the primary it retires; a repository without a primary (after a replay) retires
// nobody (Q-DEB-74).
func (ks keySet) planPromote() (next Key, old *Key, err error) {
	next, ok := ks.inState(StateNext)
	if !ok {
		return Key{}, nil, stateError("The repository has no next key to promote (R-REPO-080).")
	}
	if p, ok := ks.inState(StatePrimary); ok {
		old = &p
	}
	return next, old, nil
}

// planRetire names the key a retirement erases: the next key before a promotion, or a key the replay withheld. The primary and a
// retired key answer signing_key_state.
func (ks keySet) planRetire(fp string) (Key, error) {
	k, ok := ks.byFingerprint(fp)
	if !ok {
		return Key{}, noSuchKey()
	}
	if k.State != StateNext && k.State != StateWithheld {
		return Key{}, stateError("The key is " + k.State + "; only the next key or a withheld key can be retired (R-REPO-080).")
	}
	return k, nil
}

// planReinstate names the state a withheld key returns to: primary when the repository has none, else next when it has none.
func (ks keySet) planReinstate(fp string) (Key, string, error) {
	k, ok := ks.byFingerprint(fp)
	if !ok {
		return Key{}, "", noSuchKey()
	}
	if k.State != StateWithheld {
		return Key{}, "", stateError("The key is " + k.State + "; only a withheld key can be reinstated (R-REPO-080).")
	}
	if _, has := ks.inState(StatePrimary); !has {
		return k, StatePrimary, nil
	}
	if _, has := ks.inState(StateNext); !has {
		return k, StateNext, nil
	}
	return Key{}, "", stateError("The repository has a primary and a next key already; retire the next key first (R-REPO-080).")
}

// Outcome is what a replay step did, in the words of the journal replay output.
type Outcome string

// The outcomes of a replay step.
const (
	Applied         Outcome = "applied"
	AlreadyInEffect Outcome = "already in effect"
	SubjectUnknown  Outcome = "subject unknown"
)

// planReplayRetired is the replay of a retirement (Q-DEB-31): a key the restored repository holds as primary or next is withheld; one
// withheld or retired already is in effect; a key the repository does not hold is unknown.
func (ks keySet) planReplayRetired(fp string) (withhold *Key, out Outcome) {
	k, ok := ks.byFingerprint(fp)
	switch {
	case !ok:
		return nil, SubjectUnknown
	case k.State == StateWithheld || k.State == StateRetired:
		return nil, AlreadyInEffect
	}
	return &k, Applied
}

// planReplayPromoted is the replay of a promotion (R-DEB-032):
//   - the restored repository holds the new key as next (created before the snapshot, promoted after it): the new key becomes primary
//     and the old primary is withheld;
//   - it does not hold the new key (created after the snapshot): the old primary is withheld, so the repository has no primary and its
//     builds fail with no_signing_key until an administrator acts, while the generation published before the restore stays served;
//   - the new key is primary already: in effect.
//
// A repository whose primary key is neither the entry's old key nor its new key is not the repository the entry describes: subject
// unknown. The replay never brings a withheld or retired key back to signing: it restricts only.
func (ks keySet) planReplayPromoted(oldFP, newFP string) (withhold, promote *Key, out Outcome) {
	primary, hasPrimary := ks.inState(StatePrimary)
	newKey, hasNew := ks.byFingerprint(newFP)
	switch {
	case hasNew && newKey.State == StatePrimary:
		return nil, nil, AlreadyInEffect
	case hasNew && newKey.State != StateNext:
		return nil, nil, SubjectUnknown
	case hasPrimary && primary.Fingerprint != oldFP:
		return nil, nil, SubjectUnknown
	}
	if !hasPrimary && !hasNew {
		if old, ok := ks.byFingerprint(oldFP); ok && oldFP != "" && old.State != StateNext {
			return nil, nil, AlreadyInEffect
		}
		return nil, nil, SubjectUnknown
	}
	if hasPrimary {
		withhold = &primary
	}
	if hasNew {
		promote = &newKey
	}
	return withhold, promote, Applied
}
