package ollama

import (
	"context"
	"crypto/ed25519"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// remoteTwin is the remote class's part of the in-memory twin: a remote's own key and the tags it holds, by name. The PostgreSQL port
// reads the held tags from the remote's cache entries; the twin is told them.
type remoteTwin struct {
	key  ed25519.PrivateKey
	held map[string][]rows.HeldTag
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
	return rows.SignTokenRequest(key, tokenURL)
}

func (t *twin) HeldTags(_ context.Context, _ int64, name string, limit int) ([]rows.HeldTag, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := slices.Clone(t.remote.held[name])
	slices.SortFunc(out, func(a, b rows.HeldTag) int { return b.FetchedAt.Compare(a.FetchedAt) })
	return out[:min(len(out), limit)], nil
}
