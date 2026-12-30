package helm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// chartAnswers are the read decisions an index was rendered under, one per chart: the archive of the chart's first row and whether the
// caller reads it.
type chartAnswers struct {
	paths   []string
	allowed []bool
}

// note adds the charts of a batch, which holds whole charts, one after the other.
func (c *chartAnswers) note(paths []string, allowed []bool) {
	for i, p := range paths {
		if i == 0 || path.Dir(p) != path.Dir(paths[i-1]) {
			c.paths, c.allowed = append(c.paths, p), append(c.allowed, allowed[i])
		}
	}
}

// key is k for an index without the charts refused: k itself where none is. The refused charts are sealed (Q-ARCH-88660), since the key
// enters the validator, by which nobody is to test the name of a chart that is missing. ok is false where the host has no key to seal
// with: such an index is kept for no one.
func (c *chartAnswers) key(k formats.RenditionKey, scope formats.ReadScope) (_ formats.RenditionKey, ok bool) {
	h, some := sha256.New(), false
	for i, p := range c.paths {
		if !c.allowed[i] {
			some = true
			_, _ = io.WriteString(h, p+"\n")
		}
	}
	if !some {
		return k, true
	}
	k.ReadSet, ok = scope.Seal("helm charts refused\x00" + hex.EncodeToString(h.Sum(nil)))
	return k, ok
}

// chartsKey is where the charts of a remote's index are kept beside its rendition, a line each. They are small, so an index that is too
// large to be kept is validated by them all the same.
func chartsKey(k formats.RenditionKey) formats.RenditionKey {
	k.Variant += "@charts"
	return k
}

// answeredKey is the key of the index a caller who reads the whole repository gets now. For a remote that depends on the claims, whose
// change raises no revision (R-REPO-023, Q-HELM-20981): each chart of the kept index is decided again, in memory. ok is false where the
// replica does not know the charts yet or keeps no such index, and it is rendered.
func answeredKey(ctx context.Context, rq *formats.Request, k formats.RenditionKey, scope formats.ReadScope) (_ formats.RenditionKey, ok bool, err error) {
	if k.Repo.Class != formats.Remote {
		return k, true, nil
	}
	kept, ok := rq.Host.Renditions().Get(chartsKey(k))
	if !ok {
		return k, false, nil
	}
	var c chartAnswers
	for line := range strings.Lines(string(kept)) {
		c.paths = append(c.paths, strings.TrimSuffix(line, "\n"))
	}
	if c.allowed, err = rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, c.paths); err != nil {
		return k, false, err
	}
	k, ok = c.key(k, scope)
	return k, ok, nil
}

// keep puts the rendering of a caller who reads the whole repository into the cache, a remote's with its charts, and returns its
// validator: a hash of the key, and of the body where the index is not kept.
func keep(rq *formats.Request, k formats.RenditionKey, r *rendering, scope formats.ReadScope) string {
	if k.Repo.Class == formats.Remote {
		rq.Host.Renditions().Put(chartsKey(k), []byte(strings.Join(r.charts.paths, "\n")))
		sealed, ok := r.charts.key(k, scope)
		if !ok {
			return bodyETag(k, r.body)
		}
		k = sealed
	}
	rq.Host.Renditions().Put(k, r.body)
	return keyETag(k, nil)
}
