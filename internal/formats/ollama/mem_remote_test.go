package ollama

import (
	"context"
	"crypto/ed25519"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// remoteTwin is the remote class's part of the in-memory twin: a remote's own key, the tags it holds, by name, and the tags the package
// screens list as versions, by their negative IDs. The PostgreSQL port reads the held tags and the listed ones from the remote's cache
// entries (ollama_remote_tags, 00245); the twin is told them.
type remoteTwin struct {
	key      ed25519.PrivateKey
	held     map[string][]rows.HeldTag
	versions map[int64]remoteVersion
	// listed are the tags the lookups kept of a name's page (ollama_listed_tags, Q-OLL-76), by name.
	listed map[string][]byte
}

// remoteVersion is a tag a remote fetched as the screens list it: the entry `<name>/_tags/<tag>` whose document is the manifest. The
// remote's other files are its items.
type remoteVersion struct {
	name, tag string
	doc       []byte
}

// listTag records that the screens list a remote's tag as the version id, a negative number.
func (t *twin) listTag(id int64, name, tag string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.remote.versions == nil {
		t.remote.versions = map[int64]remoteVersion{}
	}
	t.remote.versions[id] = remoteVersion{name: name, tag: tag, doc: doc}
}

// listedTag is the remote's tag the version id names; ok is false for an ID of package_versions, which is positive.
func (t *twin) listedTag(id int64) (remoteVersion, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.remote.versions[id]
	return v, ok && id < 0
}

// holdTag records that the remote holds a tag of a name.
func (t *twin) holdTag(name string, h rows.HeldTag) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.remote.held == nil {
		t.remote.held = map[string][]rows.HeldTag{}
	}
	t.remote.held[name] = append(t.remote.held[name], h)
}

func (t *twin) SignTokenRequest(_ context.Context, _ int64, tokenURL string) (string, error) {
	t.mu.Lock()
	key := t.remote.key
	t.mu.Unlock()
	if key == nil {
		return "", errs.E(errs.NotFound, errs.CodeNotFound, "The repository has no key.")
	}
	return rows.TokenAuthorization(key.Public().(ed25519.PublicKey), ed25519.Sign(key, rows.TokenRequestText(tokenURL))), nil
}

func (t *twin) HeldTags(_ context.Context, _ int64, name string, limit int) ([]rows.HeldTag, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := slices.Clone(t.remote.held[name])
	slices.SortFunc(out, func(a, b rows.HeldTag) int { return b.FetchedAt.Compare(a.FetchedAt) })
	return out[:min(len(out), limit)], nil
}

func (t *twin) ListedTags(_ context.Context, _ int64, name string) ([]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.remote.listed[name]
	return b, ok, nil
}

func (t *twin) KeepListedTags(_ context.Context, _ int64, name string, tags []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.remote.listed == nil {
		t.remote.listed = map[string][]byte{}
	}
	t.remote.listed[name] = tags
	return nil
}

func (t *twin) ForgetListedTags(_ context.Context, _ int64, name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.remote.listed, name)
	return nil
}

func (t *twin) IsChild(_ context.Context, _ int64, name string, target [32]byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, refs := range t.refs {
		if k.name == name && slices.ContainsFunc(refs, func(r rows.Reference) bool { return r.Target == target && r.Kind == rows.KindChild }) {
			return true, nil
		}
	}
	return false, nil
}
