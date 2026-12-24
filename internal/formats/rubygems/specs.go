package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"sort"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// handleSpecs is GET and HEAD of specs.4.8.gz, latest_specs.4.8.gz and prerelease_specs.4.8.gz (R-GEMS-006): gzip of the Marshal of the
// tuples [name, version, platform] of the files the caller may read, rendered from the rows at each request. There is nothing to reindex:
// the files follow the rows at once. A remote's are the upstream's (handleRemoteIndex).
func (f *Format) handleSpecs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if builds(rq) {
		return f.handleBuilt(ctx, rq, w, mediaBytes)
	}
	if rq.Repo.Class == formats.Remote {
		return f.handleRemoteIndex(ctx, rq, w, mediaBytes)
	}
	gems, err := listedGems(ctx, rq)
	if err != nil {
		return err
	}
	var files []rows.Listed
	for _, g := range gems {
		files = append(files, g.files...)
	}
	body := marshal.SpecsGz(specsTuples(rq.Params.Get(paramSpecs), files))
	sum := sha256.Sum256(body)
	return writeDoc(w, rq, mediaBytes, body, hex.EncodeToString(sum[:]))
}

// specsTuples are the tuples of a specs file as the indexer writes them (Gem::Indexer#build_modern_index): every file in the order of its
// name, version and platform; of releases for specs.4.8.gz, of the newest release of each name and platform for
// latest_specs.4.8.gz, of pre-releases for prerelease_specs.4.8.gz. A tuple names the platform the file is served at, as a line of the compact
// index does; the indexer writes the original platform, whose .rz a repository does not serve where RubyGems renamed it (Q-GEMS-61). A file
// at a content address is left out, as rubygems.org leaves it: a client finds it by its line in info, which names its platform and its Ruby.
func specsTuples(file string, files []rows.Listed) []marshal.Tuple {
	type tuple struct {
		marshal.Tuple
		pre bool
	}
	all := make([]tuple, 0, len(files))
	for _, f := range files {
		v, err := gemver.Parse(f.Version)
		if err != nil || names.Address(f.Platform) {
			continue
		}
		all = append(all, tuple{Tuple: marshal.Tuple{Name: f.Name, Version: v, Platform: f.Platform}, pre: f.Prerelease})
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if c := gemver.Compare(a.Version, b.Version); c != 0 {
			return c < 0
		}
		return a.Platform < b.Platform
	})
	var out []marshal.Tuple
	switch file {
	case filePrereleaseSpecs:
		for _, t := range all {
			if t.pre {
				out = append(out, t.Tuple)
			}
		}
	case fileLatestSpecs:
		// The newest release of each name and platform, in the order the name and platform first appear.
		at := map[string]int{}
		for _, t := range all {
			if t.pre {
				continue
			}
			k := t.Name + "\x00" + t.Platform
			i, seen := at[k]
			switch {
			case !seen:
				at[k] = len(out)
				out = append(out, t.Tuple)
			case gemver.Compare(t.Version, out[i].Version) > 0:
				out[i] = t.Tuple
			}
		}
	default:
		for _, t := range all {
			if !t.pre {
				out = append(out, t.Tuple)
			}
		}
	}
	return out
}
