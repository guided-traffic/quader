package repokeys

import (
	"context"
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/meta"
)

// Format is a format's declaration of its keys (formats.Descriptor.SigningKeys) with the format's hooks, as the composition root binds
// it ([Bind]).
type Format struct {
	Kind     Kind
	Rotation Rotation
	// Remotes gives the format's remote repositories keys as its local ones (formats.SigningKeys.Remotes, formats/hex.md Q-HEX-4): a
	// remote that signs what it renders itself. false: a remote passes its upstream's signatures through and has none.
	Remotes bool
	// Changed runs in the transaction of every change of a repository's keys, the journal's replay included: the format raises its
	// index's change sequence and, where its queue runs, enqueues a build without delay, so that the index is signed again with the keys
	// now in force (R-REPO-080, R-REPO-081). nil does nothing.
	Changed func(ctx context.Context, tx meta.Tx, repoID int64) error
	// Created runs in the transaction that creates a repository that has keys, after its first key (Debian's virtual repository builds
	// its first index at once, R-DEB-026). nil does nothing.
	Created func(ctx context.Context, tx meta.Tx, repoID int64, class string) error
}

// The bindings are process-wide, because the journal's replay is registered once (journal.go) and a process may compose several
// replicas (the integration tests do): a format's binding follows the replica composed last, which writes to the same database wherever
// the replicas share one.
var bindings = struct {
	mu sync.RWMutex
	by map[string]Format
}{by: map[string]Format{}}

// Bind declares that the format's local and virtual repositories, and its remote ones where f.Remotes says so, have keys of the custody,
// with the format's kind, rotation and hooks. A second binding of a format replaces the first.
func Bind(format string, f Format) error {
	if f.Kind == nil {
		return fmt.Errorf("repokeys: the format %q binds no key kind", format)
	}
	if !f.Rotation.Valid() {
		return fmt.Errorf("repokeys: the format %q binds the unknown rotation %q", format, f.Rotation)
	}
	bindings.mu.Lock()
	defer bindings.mu.Unlock()
	bindings.by[format] = f
	return nil
}

// Declared returns the binding of a format, false for a format that declares no keys.
func Declared(format string) (Format, bool) {
	bindings.mu.RLock()
	defer bindings.mu.RUnlock()
	f, ok := bindings.by[format]
	return f, ok
}

// keyed reports whether a repository has keys: its format declares them and the repository's class has them.
func (r repoRef) keyed() (Format, bool) {
	f, ok := Declared(r.Format)
	return f, ok && f.hasKeys(r.Class)
}

// hasKeys reports whether a repository of the class has keys: a local or virtual one always, a remote one where the format declares
// Remotes. Any other remote passes its upstream's signatures through and has none (R-REPO-080).
func (f Format) hasKeys(class string) bool {
	return class == "local" || class == "virtual" || (class == "remote" && f.Remotes)
}

// changed calls the format's hook of a key change.
func (f Format) changed(ctx context.Context, tx meta.Tx, repoID int64) error {
	if f.Changed == nil {
		return nil
	}
	return f.Changed(ctx, tx, repoID)
}
