// Package tuftest builds a TUF repository with keys made in the test and serves it over TLS with net/http/httptest (signatures.md
// R-SIG-017): the unit tests of internal/signatures/shipped and the integration test of the task signature-trust-root refresh against
// it. The repository uses consistent snapshots as the public Sigstore TUF repository does, one Ed25519 key signs the root and the targets
// and another, the online key, the snapshot and the timestamp, and every role expires a week after it was signed, so that no test depends
// on the date. Delegate moves npm's keys into a delegated role with a key of its own, as the public repository does. TrustedRoot makes a
// Sigstore trusted_root.json of keys made in the test, to serve as a target or to put into an anchor.
package tuftest

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// lifetime is how long a role's metadata is valid after it was signed.
const lifetime = 7 * 24 * time.Hour

// Repo is a TUF repository served by a TLS test server. Its methods are safe for concurrent use with the server.
type Repo struct {
	// URL is the repository's base URL (the server's, no trailing slash).
	URL string

	t       testing.TB
	srv     *httptest.Server
	offline tufKey // signs the root

	mu      sync.Mutex
	signer  tufKey            // signs the targets; the offline key until RotateTargetsKey
	npm     *tufKey           // signs the delegated role; nil while the targets metadata lists npm's keys itself
	files   map[string][]byte // the served path below URL -> the document
	root    []byte            // 1.root.json
	online  []tufKey          // the online key of each root version, the newest last; the last one signs
	version int64             // the version of targets, snapshot and timestamp
	targets map[string]string // the target's name -> its served path
}

// New starts a repository whose first targets version holds targets (name -> document; a name may hold one directory, as
// registry.npmjs.org/keys.json does). The server stops when the test ends.
func New(t testing.TB, targets map[string][]byte) *Repo {
	t.Helper()
	r := &Repo{t: t, offline: newKey(t), files: map[string][]byte{}, targets: map[string]string{}}
	r.signer = r.offline
	r.srv = httptest.NewTLSServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.srv.Close)
	r.URL = r.srv.URL
	r.root = r.signRoot()
	r.Publish(targets)
	return r
}

// tufKey is a key of the repository: its signer and its public half as the root names it.
type tufKey struct {
	signer signature.Signer
	public *metadata.Key
}

func newKey(t testing.TB) tufKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("tuftest: key: %v", err)
	}
	signer, err := signature.LoadSigner(priv, crypto.Hash(0))
	if err != nil {
		t.Fatalf("tuftest: signer: %v", err)
	}
	key, err := metadata.KeyFromPublicKey(priv.Public())
	if err != nil {
		t.Fatalf("tuftest: key: %v", err)
	}
	return tufKey{signer: signer, public: key}
}

// Root returns the repository's root.json of version 1: the TUF root a client starts its chain from (shipped.RefreshOptions.Root).
func (r *Repo) Root() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.root...)
}

// Client returns an HTTP client that trusts the server's certificate.
func (r *Repo) Client() *http.Client { return r.srv.Client() }

// Certificate returns the server's TLS certificate, for a client that is built elsewhere.
func (r *Repo) Certificate() *x509.Certificate { return r.srv.Certificate() }

// Version returns the version of the targets, snapshot and timestamp metadata now served: one number, raised by each Publish.
func (r *Repo) Version() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.version
}

// Publish signs a new version of the targets, the snapshot and the timestamp that holds targets; a target left out is no longer
// listed.
func (r *Repo) Publish(targets map[string][]byte) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.version++
	r.publish(targets, Versions{Snapshot: r.version, Targets: r.version, NPMRole: r.version})
}

// Versions are the versions PublishAt gives the roles; NPMRole counts after Delegate.
type Versions struct{ Snapshot, Targets, NPMRole int64 }

// PublishAt is Publish with versions of the test's choice, higher or lower than those served before. The next Publish counts on from the
// last Publish.
func (r *Repo) PublishAt(targets map[string][]byte, v Versions) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.publish(targets, v)
}

// roleNPM is the delegated role of the public repository that signs npm's keys, the targets below the directory of its name.
const roleNPM = "registry.npmjs.org"

func (r *Repo) publish(targets map[string][]byte, v Versions) {
	r.t.Helper()
	expires := time.Now().UTC().Add(lifetime)
	tm, role := metadata.Targets(expires), metadata.Targets(expires)
	tm.Signed.Version, role.Signed.Version = v.Targets, v.NPMRole
	r.targets = map[string]string{}
	for name, doc := range targets {
		tf, err := metadata.TargetFile().FromBytes(name, doc, "sha256")
		if err != nil {
			r.t.Fatalf("tuftest: target %s: %v", name, err)
		}
		if r.npm != nil && strings.HasPrefix(name, roleNPM+"/") {
			role.Signed.Targets[name] = tf
		} else {
			tm.Signed.Targets[name] = tf
		}
		served := hashedPath(name, doc)
		r.targets[name] = served
		r.files[served] = append([]byte(nil), doc...)
	}
	sm := metadata.Snapshot(expires)
	sm.Signed.Version = v.Snapshot
	sm.Signed.Meta["targets.json"] = metadata.MetaFile(v.Targets)
	if r.npm != nil {
		id, err := r.npm.public.ID()
		if err != nil {
			r.t.Fatalf("tuftest: key: %v", err)
		}
		tm.Signed.Delegations = &metadata.Delegations{
			Keys: map[string]*metadata.Key{id: r.npm.public},
			Roles: []metadata.DelegatedRole{{
				Name: roleNPM, KeyIDs: []string{id}, Threshold: 1, Terminating: true, Paths: []string{roleNPM + "/*"},
			}},
		}
		sm.Signed.Meta[roleNPM+".json"] = metadata.MetaFile(v.NPMRole)
		r.put(strconv.FormatInt(v.NPMRole, 10)+"."+roleNPM+".json", sign(r.t, role, r.npm.signer))
	}
	r.put(strconv.FormatInt(v.Targets, 10)+".targets.json", sign(r.t, tm, r.signer.signer))
	online := r.online[len(r.online)-1].signer
	r.put(strconv.FormatInt(v.Snapshot, 10)+".snapshot.json", sign(r.t, sm, online))

	ts := metadata.Timestamp(expires)
	ts.Signed.Version = v.Snapshot
	ts.Signed.Meta["snapshot.json"] = metadata.MetaFile(v.Snapshot)
	r.put("timestamp.json", sign(r.t, ts, online))
}

// Delegate gives npm's keys to the delegated role with a new key, from the next Publish on; called again, it replaces the role's key.
func (r *Repo) Delegate() {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	key := newKey(r.t)
	r.npm = &key
}

// RotateTargetsKey publishes the next root version with a new key for the targets, and a new online key as every root version has; the next
// Publish signs with them.
func (r *Repo) RotateTargetsKey() {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signer = newKey(r.t)
	r.signRoot()
}

// Serve replaces the file of a listed target with doc without signing it: a target not signed by the chain, which a client must refuse.
func (r *Repo) Serve(name string, doc []byte) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	served, ok := r.targets[name]
	if !ok {
		r.t.Fatalf("tuftest: %s is no target of version %d", name, r.version)
	}
	r.files[served] = append([]byte(nil), doc...)
}

// RotateOnlineKey publishes the next root version, signed by the offline key, with a new online key for the snapshot and the timestamp; the
// next Publish signs with it. It returns the new root's bytes.
func (r *Repo) RotateOnlineKey() []byte {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]byte(nil), r.signRoot()...)
}

// WithholdNewestRoot serves the newest root version as 404 and gives the next Publish the online key of the version before it, as someone
// who answers for the repository and holds the rotated-out key would.
func (r *Repo) WithholdNewestRoot() {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.online) < 2 {
		r.t.Fatal("tuftest: no root version was rotated out")
	}
	delete(r.files, strconv.Itoa(len(r.online))+".root.json")
	r.online = r.online[:len(r.online)-1]
}

// signRoot makes the next version of root.json: consistent snapshots, the offline key for the root, the targets' key and a new online key
// for the snapshot and the timestamp.
func (r *Repo) signRoot() []byte {
	r.t.Helper()
	online := newKey(r.t)
	r.online = append(r.online, online)
	rm := metadata.Root(time.Now().UTC().Add(lifetime))
	rm.Signed.Version = int64(len(r.online))
	for role, key := range map[string]tufKey{
		metadata.ROOT: r.offline, metadata.TARGETS: r.signer, metadata.SNAPSHOT: online, metadata.TIMESTAMP: online,
	} {
		if err := rm.Signed.AddKey(key.public, role); err != nil {
			r.t.Fatalf("tuftest: root: %v", err)
		}
	}
	doc := sign(r.t, rm, r.offline.signer)
	r.put(strconv.Itoa(len(r.online))+".root.json", doc)
	return doc
}

func (r *Repo) put(name string, doc []byte) { r.files[name] = doc }

func (r *Repo) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	doc, ok := r.files[strings.TrimPrefix(req.URL.Path, "/")]
	r.mu.Unlock()
	if !ok || req.Method != http.MethodGet {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(doc)
}

// hashedPath is the path a target is served at under consistent snapshots: targets/<dir>/<sha256>.<name>.
func hashedPath(name string, doc []byte) string {
	sum := sha256.Sum256(doc)
	dir, file := path.Split(name)
	return path.Join("targets", dir, hex.EncodeToString(sum[:])+"."+file)
}

// signable is a TUF role's metadata.
type signable interface {
	Sign(signature.Signer) (*metadata.Signature, error)
	ToBytes(bool) ([]byte, error)
}

func sign(t testing.TB, m signable, s signature.Signer) []byte {
	t.Helper()
	if _, err := m.Sign(s); err != nil {
		t.Fatalf("tuftest: sign: %v", err)
	}
	b, err := m.ToBytes(true)
	if err != nil {
		t.Fatalf("tuftest: marshal: %v", err)
	}
	return b
}
