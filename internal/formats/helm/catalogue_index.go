package helm

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Where the catalogue reads a remote's charts (remote-curation.md R-CUR-007, R-CUR-008, Q-CUR-296): the rows the fill of the stored index
// wrote, or, for a remote that stores no index yet, the upstream's index as the catalogue keeps it parsed per replica, read once and then
// revalidated after the catalogue's period. Both answer the lookup and the search alike.
//
//	remote stores index.yaml ─▶ storedIndex: the rows of helm_remote_entries (HelmRemoteSearch, RemoteChartEntries)
//	it stores none           ─▶ discover.Kept(index.yaml) ─▶ keptIndex: each chart's versions and the folded texts of the search

// chartSource is an index the catalogue reads.
type chartSource interface {
	// chartEntries are the versions of the chart of the name, in no particular order; none for a name the index does not list.
	chartEntries(ctx context.Context, name string) ([]rows.RemoteEntry, error)
	// searchNames are at most limit names after after, byte for byte, of the charts with a version whose name, description or keywords
	// (whose name alone with namesOnly) hold every word, without regard to case (textfold, R-HA-013).
	searchNames(ctx context.Context, words []string, namesOnly bool, after string, limit int) ([]string, error)
}

// storedIndex is the index the remote stores: the rows its fill wrote.
type storedIndex struct {
	st     Store
	repoID int64
}

func (s storedIndex) chartEntries(ctx context.Context, name string) ([]rows.RemoteEntry, error) {
	return s.st.RemoteChartEntries(ctx, s.repoID, name)
}

func (s storedIndex) searchNames(ctx context.Context, words []string, namesOnly bool, after string, limit int) ([]string, error) {
	return s.st.RemoteSearch(ctx, s.repoID, words, namesOnly, after, limit)
}

// source is the index of the remote u is lent for: the stored one's rows, else the upstream's index kept by the catalogue. found is
// false when the upstream has no index.
func (a remoteAdapter) source(ctx context.Context, u discover.Upstream) (chartSource, bool, error) {
	b := a.f.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return nil, false, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the Helm format has no data port or no repository to read.")
	}
	repoID := ider.RepositoryID()
	if _, stored, err := b.st.RemoteServesName(ctx, repoID, ""); err != nil || stored {
		return storedIndex{st: b.st, repoID: repoID}, err == nil, err
	}
	v, found, err := discover.Kept(ctx, u, fileIndex, "", keepIndex(u.Base()))
	if err != nil || !found {
		return nil, false, err
	}
	ki, ok := v.(*keptIndex)
	if !ok {
		return nil, false, errs.E(errs.Internal, errs.CodeInternal, "The catalogue kept another form of a Helm remote's index.")
	}
	return ki, true, nil
}

// keptIndex is an upstream's index as the catalogue keeps it: each chart's versions with the chart fields the catalogue answers (the
// description, the keywords and the deprecation), and the folded texts the search matches.
type keptIndex struct {
	// names are the charts, byte for byte.
	names  []string
	charts map[string]keptChart
}

// keptChart is one chart of a keptIndex.
type keptChart struct {
	entries []rows.RemoteEntry
	// name is the chart's name folded; texts each version's description and keywords folded, in the order of entries.
	name  string
	texts []string
}

// entryOverhead is what a version counts in a keptIndex besides its strings: the row's fixed fields and the slices' headers.
const entryOverhead = 256

// keepIndex parses an upstream's index into the keptIndex the catalogue keeps (discover.KeepParse); an index Helm does not read is the
// upstream's failure. The read is charged to the replica's memory guard as a fill's is (PrepareFill), and the guard's refusal is returned
// as it is: it says nothing of the index.
func keepIndex(remoteURL *url.URL) discover.KeepParse {
	return func(ctx context.Context, doc []byte) (any, int64, error) {
		base, err := upstreamurl.Join(remoteURL)
		if err != nil {
			return nil, 0, err
		}
		release, err := workmem.Charge(ctx, index.HoldCost(int64(len(doc))))
		if err != nil {
			return nil, 0, err
		}
		defer release()
		up, err := index.Read(doc, base, func(n int64) (func(), error) { return workmem.Charge(ctx, n) })
		switch {
		case errors.Is(err, index.ErrUpstream):
			return nil, 0, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index.yaml is no chart repository index Helm reads.",
				indexRefusal(err)...)
		case err != nil:
			return nil, 0, err
		}
		ki := &keptIndex{charts: map[string]keptChart{}}
		var size int64
		for i := range up.Entries {
			e := &up.Entries[i]
			// The chart fields the catalogue answers, not the whole entry a fill's row holds.
			facts, err := json.Marshal(&chart.Metadata{
				Name: e.Chart.Name, Version: e.Chart.Version, Description: e.Chart.Description, Keywords: e.Chart.Keywords, Deprecated: e.Chart.Deprecated,
			})
			if err != nil {
				return nil, 0, err
			}
			c, listed := ki.charts[e.Chart.Name]
			if !listed {
				ki.names = append(ki.names, e.Chart.Name)
				c.name = textfold.Fold(e.Chart.Name)
				size += int64(2*len(e.Chart.Name) + entryOverhead)
			}
			text := textfold.Fold(e.Chart.Description) + "\x00" + textfold.Fold(strings.Join(e.Chart.Keywords, "\x00"))
			c.entries = append(c.entries, rows.RemoteEntry{
				Name: e.Chart.Name, Version: e.Version, Display: e.Chart.Version, Created: e.Created, Chart: facts,
			})
			c.texts = append(c.texts, text)
			ki.charts[e.Chart.Name] = c
			size += int64(len(e.Chart.Name) + len(e.Version) + len(e.Chart.Version) + len(facts) + len(text) + entryOverhead)
		}
		slices.Sort(ki.names)
		return ki, size, nil
	}
}

func (ki *keptIndex) chartEntries(_ context.Context, name string) ([]rows.RemoteEntry, error) {
	return slices.Clone(ki.charts[name].entries), nil
}

func (ki *keptIndex) searchNames(_ context.Context, words []string, namesOnly bool, after string, limit int) ([]string, error) {
	folded := make([]string, 0, len(words))
	for _, w := range words {
		if f := textfold.Fold(w); f != "" {
			folded = append(folded, f)
		}
	}
	var out []string
	from, _ := slices.BinarySearch(ki.names, after)
	for _, name := range ki.names[from:] {
		if len(out) >= limit {
			break
		}
		if name == after {
			continue
		}
		if c := ki.charts[name]; c.matches(folded, namesOnly) {
			out = append(out, name)
		}
	}
	return out, nil
}

// matches reports whether a version of the chart holds every folded word in its name, description or keywords (its name alone with
// namesOnly), as the statement HelmRemoteSearch matches a row.
func (c keptChart) matches(words []string, namesOnly bool) bool {
	for _, text := range c.texts {
		all := true
		for _, w := range words {
			if !strings.Contains(c.name, w) && (namesOnly || !strings.Contains(text, w)) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}
