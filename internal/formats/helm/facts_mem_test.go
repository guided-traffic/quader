package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// twinFacts are the twin's rows of the facts of the port (view.go): the facts of a version by its id, the platform's deprecations by
// chart and canonical version, the archives a test lets the twin's job read, and the versions whose read of the README and values was
// queued (QueueDescribe).
type twinFacts struct {
	charts       map[int64][]byte
	keys         map[int64][2]string
	deprecations map[vkey]bool
	blobs        map[[32]byte][]byte
	described    []vkey
}

func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID int64, facts []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var m chart.Metadata
	if err := json.Unmarshal(facts, &m); err != nil {
		return err
	}
	if t.facts.charts == nil {
		t.facts.charts, t.facts.keys = map[int64][]byte{}, map[int64][2]string{}
	}
	t.facts.charts[versionID] = facts
	t.facts.keys[versionID] = [2]string{m.Name, canonical(m.Version)}
	return nil
}

func (t *twin) ViewVersions(_ context.Context, ids []int64, withFiles bool) (map[int64]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[int64]rows.ViewVersion{}
	for _, id := range ids {
		c, ok := t.facts.charts[id]
		if !ok {
			continue
		}
		k := t.facts.keys[id]
		v := rows.ViewVersion{VersionID: id, Chart: c}
		row, rk, ok := t.live(k[0], k[1])
		if ok {
			v.Path, v.SHA256, v.Size = ArchivePath(row.Name, row.Display), row.SHA256, row.Size
			if withFiles {
				v.Files = row.Files
			}
		}
		// The index's facts say deprecated for a Chart.yaml that does and for the platform's flag (Q-HELM-32).
		v.Deprecated = (ok && t.facts.deprecations[rk]) || chartDeprecated(c)
		out[id] = v
	}
	return out, nil
}

func (t *twin) ViewFind(_ context.Context, _ []string, text, keyword string, limit int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []int64
	for _, id := range t.sortedIDs() {
		var m chart.Metadata
		_ = json.Unmarshal(t.facts.charts[id], &m)
		if (text != "" && strings.Contains(strings.ToLower(m.Description), strings.ToLower(text))) ||
			(keyword != "" && slices.Contains(m.Keywords, keyword)) {
			out = append(out, id)
		}
	}
	return out[:min(len(out), limit)], nil
}

func (t *twin) ViewDeprecated(_ context.Context, _ []string, limit int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []int64
	for _, id := range t.sortedIDs() {
		k := t.facts.keys[id]
		_, rk, ok := t.live(k[0], k[1])
		if (ok && t.facts.deprecations[rk]) || chartDeprecated(t.facts.charts[id]) {
			out = append(out, id)
		}
	}
	return out[:min(len(out), limit)], nil
}

func (t *twin) SetDeprecation(_ context.Context, _ formats.Tx, c rows.DeprecationChange) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{c.RepoID, c.Name, c.Version}
	row, ok := t.versions[k]
	if !ok || row.State != rows.StateLive {
		return false, nil
	}
	// The row's facts say deprecated already for a Chart.yaml that does, as the index's facts do (Q-HELM-32).
	if (t.facts.deprecations[k] || chartDeprecated(row.Chart)) == c.Deprecated {
		return false, nil
	}
	if t.facts.deprecations == nil {
		t.facts.deprecations = map[vkey]bool{}
	}
	t.facts.deprecations[k] = c.Deprecated
	return true, nil
}

// QueueDescribe records the read of a live version's README and values while its row holds none, as the job's queue would hold it.
func (t *twin) QueueDescribe(_ context.Context, _ formats.Tx, repoID int64, name, version string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, name, version}
	if v, ok := t.versions[k]; ok && v.State == rows.StateLive && v.Files == nil {
		t.facts.described = append(t.facts.described, k)
	}
	return nil
}

// runDescribes runs the queued reads as the job helm-describe runs them: the archive the twin holds by the row's digest, read by
// chartarchive.ReadDocs into the row that still lacks them. It returns the archives it opened.
func (t *twin) runDescribes(ctx context.Context) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	opened := 0
	for _, k := range t.facts.described {
		v, ok := t.versions[k]
		b, held := t.facts.blobs[v.SHA256]
		if !ok || !held || v.Files != nil {
			continue
		}
		opened++
		docs, err := chartarchive.ReadDocs(ctx, bytes.NewReader(b))
		if err != nil {
			continue
		}
		v.Files = docs.JSON()
		t.versions[k] = v
	}
	t.facts.described = nil
	return opened
}

// StoredProvenance reads the bytes a test let the twin hold (holdBlob).
func (t *twin) StoredProvenance(_ context.Context, sum [32]byte, _ int64) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.facts.blobs[sum]
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "the twin holds no blob of the digest")
	}
	return b, nil
}

// holdBlob lets the twin read a stored file's bytes by their digest, as the blob store would.
func (t *twin) holdBlob(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.facts.blobs == nil {
		t.facts.blobs = map[[32]byte][]byte{}
	}
	t.facts.blobs[sha256.Sum256(data)] = data
}

// sortedIDs are the ids of the versions with facts, in order; the caller holds the lock.
func (t *twin) sortedIDs() []int64 {
	ids := make([]int64, 0, len(t.facts.charts))
	for id := range t.facts.charts {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
