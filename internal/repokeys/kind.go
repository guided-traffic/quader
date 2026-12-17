package repokeys

import (
	"errors"
	"sync"
	"time"
)

// Kind is what differs between the keys of formats (R-REPO-080): how a key is generated and imported, the form of its fingerprint, and
// the public block clients fetch. The custody stores what a kind returns and never looks inside a key.
//
// Two kinds are built: openpgp (openpgp.go) and rsa (rsa.go, abuild's raw RSA keys, which apk reads). An rsa key's Material carries a
// KeyName, the file name its public key is served under, and a zero BoundSince, since it has no binding time. A further kind (OpenWrt's
// ECDSA P-256 keys) adds its file and widens the check repo_signing_keys_kind by its branch; nothing else of the custody changes.
type Kind interface {
	// Name is the kind's name in repo_signing_keys.kind, the API and the audit events ("openpgp", "rsa").
	Name() string
	// Generate makes a key for the repository owner whose creation time is created; now is the database's time, against which the key
	// is read back.
	Generate(owner Owner, created, now time.Time) (Material, error)
	// Import reads a private key a person gives for the repository owner, under the kind's rules at the database's time now; the
	// passphrase is used once. A key the rules refuse is an error that wraps [ErrRefused] and whose text names the reason without key
	// material.
	Import(owner Owner, text, passphrase []byte, now time.Time) (Material, error)
	// ValidFingerprint reports whether text is a fingerprint in the kind's form (the journal's entries are checked with it).
	ValidFingerprint(text string) bool
	// PublicBlock is the one block a client fetches: the public parts of the served keys, primary first.
	PublicBlock(publics []string) ([]byte, error)
}

// Owner is the repository a key is made or imported for: an OpenPGP key's user id names it ("quader <project>/<key>"), an RSA key's
// file name starts with its key.
type Owner struct {
	Project, Key string
}

// Ref is "<project>/<key>".
func (o Owner) Ref() string { return o.Project + "/" + o.Key }

// Material is a key as a kind made or read it: what the custody stores of it. Secret is the private key, which the custody seals at
// once and clears.
type Material struct {
	Fingerprint string
	// KeyName is the name a kind serves the public key under; empty for a kind whose keys have none (openpgp).
	KeyName   string
	Algorithm int
	Bits      int
	// Created is the key's own creation time.
	Created time.Time
	// BoundSince is the creation time of the key's earliest valid binding (Q-DEB-40): no signature is made before it. Zero for a kind
	// without a binding time.
	BoundSince time.Time
	// Public is the public part as the kind serves it (an armoured certificate for openpgp).
	Public string
	Secret []byte
}

// ErrRefused is wrapped by a kind's refusal of an imported key: the API answers it 422 signing_key_unsupported.
var ErrRefused = errors.New("repokeys: the key kind refuses the key")

var kinds = struct {
	mu sync.RWMutex
	by map[string]Kind
}{by: map[string]Kind{}}

func registerKind(k Kind) {
	kinds.mu.Lock()
	defer kinds.mu.Unlock()
	kinds.by[k.Name()] = k
}

// KindOf returns the kind of a name, false for one the custody does not know.
func KindOf(name string) (Kind, bool) {
	kinds.mu.RLock()
	defer kinds.mu.RUnlock()
	k, ok := kinds.by[name]
	return k, ok
}
