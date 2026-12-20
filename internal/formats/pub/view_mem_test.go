package pub

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The twin's part of the view's port (viewStore): the pubspec each generic version's facts were written from, by the twin, so that the
// screens find the version's row by the name and the version its pubspec names. It is kept beside the twin rather than in it.
var twinFacts sync.Map // *twin → *twinFactsOf

type twinFactsOf struct {
	mu      sync.Mutex
	pubspec map[int64][]byte
}

func (t *twin) facts() *twinFactsOf {
	v, _ := twinFacts.LoadOrStore(t, &twinFactsOf{pubspec: map[int64][]byte{}})
	return v.(*twinFactsOf)
}

// PutVersionFacts records the pubspec of the generic version.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID int64, spec []byte) error {
	f := t.facts()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pubspec[versionID] = append([]byte(nil), spec...)
	return nil
}

// ViewVersions reads the live row of each version whose facts were written, with its package's discontinuation; the row is the one of
// the key's fold, as the statement meets it.
func (t *twin) ViewVersions(_ context.Context, keys []rows.VersionKey, texts bool) ([]rows.ViewVersion, error) {
	f := t.facts()
	f.mu.Lock()
	specs := make(map[int64][]byte, len(keys))
	for _, k := range keys {
		if b, ok := f.pubspec[k.ID]; ok {
			specs[k.ID] = b
		}
	}
	f.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewVersion
	for _, k := range keys {
		id := k.ID
		var who struct{ Name, Version string }
		if json.Unmarshal(specs[id], &who) != nil {
			continue
		}
		for _, v := range t.versions {
			if v.Fold != k.Fold || v.Name != who.Name || v.Version != who.Version || v.State != rows.StateLive {
				continue
			}
			pkg := t.packages[t.pkg(v.RepoID, v.Fold)]
			r := rows.ViewVersion{
				ID: id, Package: pkg, Version: v.Version, SHA256: v.SHA256, Size: v.Size, Pubspec: v.Pubspec, HasReadme: v.Readme != nil,
				Retracted: v.Retracted, RetractReason: v.RetractReason,
			}
			if texts {
				r.Readme, r.Changelog, r.License = v.Readme, v.Changelog, v.License
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// ViewFind finds the versions whose description contains the text, in any case, or whose topics hold the topic, as the statement does
// over the attributes the publish wrote from the same pubspec.
func (t *twin) ViewFind(_ context.Context, _ []string, text, topic string, limit int) ([]int64, error) {
	f := t.facts()
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []int64
	for id, spec := range f.pubspec {
		fx := pubspec.ReadFacts(spec)
		hit := text != "" && strings.Contains(strings.ToLower(fx.Description), strings.ToLower(text))
		for _, tp := range fx.Topics {
			hit = hit || (topic != "" && tp == topic)
		}
		if hit && len(out) < limit {
			out = append(out, id)
		}
	}
	return out, nil
}
