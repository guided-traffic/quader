package cargo

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of a search (R-CARGO-014).
const (
	// perPageDefault and perPageMax are crates.io's.
	perPageDefault = 10
	perPageMax     = 100
	// maxSearchCrates bounds the crates a search of a local repository reads, the exact name first and then by name (H-4068).
	maxSearchCrates = 1000
	// maxSearchWords is how many words a query passed to an upstream has (Q-CARGO-1650).
	maxSearchWords = 16
)

// searchAnswer is the body of a search, the fields Cargo reads (R-CARGO-014).
type searchAnswer struct {
	Crates []searchCrate `json:"crates"`
	Meta   struct {
		Total int `json:"total"`
	} `json:"meta"`
}

type searchCrate struct {
	Name        string  `json:"name"`
	MaxVersion  string  `json:"max_version"`
	Description *string `json:"description"`
	// copied says that the version shown is a local repository's copy of an upstream's.
	copied bool
}

// yields reports whether the crate a local member shows gives way to the same crate of a remote member: what it shows is a copy of an
// upstream's version, and the remote names one that is no lower. What an upstream says of its crate is not a copy's to say (Q-REPO-233980).
func (c searchCrate) yields(remote searchCrate) bool {
	return c.copied && semver.CompareStrings(remote.MaxVersion, c.MaxVersion) >= 0
}

// handleSearch is GET api/v1/crates?q=<q>&per_page=<n> (R-CARGO-014, Q-CARGO-14): per_page is 10 by default and at most 100, and a value
// that is no number is the default. A remote passes the query to its upstream (remoteSearch); a local, and a remote that cannot ask its
// upstream for the caller or keeps a word of the query from it (keptAway), answer from their rows (rowsSearch); a virtual answers its
// members' searches (virtualSearch).
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	query := rq.URL.Query()
	perPage, err := strconv.Atoi(query.Get("per_page"))
	if err != nil || perPage < 1 {
		perPage = perPageDefault
	}
	perPage = min(perPage, perPageMax)
	out, err := f.search(ctx, rq, query.Get("q"), perPage)
	if err != nil {
		return err
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaJSON, body, time.Time{})
}

// search answers the search of the request's repository by its class.
func (f *Format) search(ctx context.Context, rq *formats.Request, q string, perPage int) (*searchAnswer, error) {
	if rq.Repo.Class == formats.Virtual {
		// A virtual repository holds no crate of its own: each member's read decides what it contributes.
		return virtualSearch(ctx, rq, q, perPage)
	}
	// The answer draws on every crate: the caller's read of the repository decides it, readable the crates (R-BAS-081).
	all, err := readAccess(ctx, rq)
	if err != nil {
		return nil, err
	}
	if rq.Repo.Class == formats.Remote {
		away, err := keptAway(ctx, rq, rq.RepoRef(), q)
		if err != nil {
			return nil, err
		}
		if !away {
			if out, err := remoteSearch(ctx, rq, all, q, perPage); err != nil || out != nil {
				return out, err
			}
		}
	}
	return rowsSearch(ctx, rq, all, q, perPage)
}

// keptAway reports whether a search is kept from the member's upstream (R-CUR-002, R-CARGO-014): a word of q names a crate the
// configuration keeps away from the member, or q has more words than the guard reads. The rows answer such a search.
func keptAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, q string) (bool, error) {
	words := searchguard.Words(q, names.Rune, "-_")
	if len(words) > maxSearchWords {
		return true, nil
	}
	return searchguard.KeepsAway(ctx, rq, member, words)
}

// rowsSearch answers a search from the repository's rows: the crates whose canonical name contains the canonical q and of which the
// caller may read a version, an exact name first and then by name. max_version is the highest version the caller may read that is not
// yanked, else the highest, and the description is that version's.
func rowsSearch(ctx context.Context, rq *formats.Request, all bool, q string, perPage int) (*searchAnswer, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	crates, err := st.Search(ctx, rq.RepoRef().ID, names.Canonical(q), maxSearchCrates)
	if err != nil {
		return nil, err
	}
	var vs []listed
	for _, c := range crates {
		for _, v := range c.Versions {
			vs = append(vs, listed{canonical: c.Canonical, name: c.Name, version: v.Version})
		}
	}
	ok, err := readable(ctx, rq, vs, all)
	if err != nil {
		return nil, err
	}
	out := &searchAnswer{Crates: []searchCrate{}}
	i := 0
	for _, c := range crates {
		best, bestYanked := -1, true
		for j, v := range c.Versions {
			if !ok[i+j] {
				continue
			}
			if better := best < 0 || bestYanked && !v.Yanked ||
				bestYanked == v.Yanked && semver.CompareStrings(v.Version, c.Versions[best].Version) > 0; better {
				best, bestYanked = j, v.Yanked
			}
		}
		i += len(c.Versions)
		if best < 0 {
			continue
		}
		out.Meta.Total++
		if len(out.Crates) == perPage {
			continue
		}
		sc := searchCrate{Name: c.Name, MaxVersion: c.Versions[best].Version, copied: c.Versions[best].Copied}
		if d := c.Versions[best].Description; d != "" {
			sc.Description = &d
		}
		out.Crates = append(out.Crates, sc)
	}
	return out, nil
}

// maxUpstreamSearchBytes bounds an upstream's search answer: crates.io's page of 100 crates is about 100 KB.
const maxUpstreamSearchBytes = 4 << 20

// remoteSearch passes a search to the remote's upstream (R-CARGO-014, R-CARGO-015): a Volatile query of q and per_page to the api its
// config.json names, kept per replica for the metadata period. The answer names the upstream's crates with their max_version and
// description (H-4064), less the crates the delivery rules refuse as a whole and, for a caller whose grant names crates, the crates whose
// index file the caller may not read; total is the upstream's less the crates its page shows and the answer leaves out, or for such a
// caller the count kept. nil, and the rows answer, when the remote may not ask its upstream for the caller (offline, or a caller who may
// not fill it) or the upstream names no api. On an endpoint with exposure rules the rows answer too (R-CARGO-025): the upstream's
// max_version is a version the endpoint's view cannot judge.
func remoteSearch(ctx context.Context, rq *formats.Request, all bool, q string, perPage int) (*searchAnswer, error) {
	if rq.Endpoint.Rules {
		return nil, nil
	}
	res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{
		Path: formats.Path{Path: pathCrates}, Params: url.Values{"q": {q}, "per_page": {strconv.Itoa(perPage)}}, TTL: metadataTTL(rq),
	})
	if e, ok := errs.As(err); errors.Is(err, formats.ErrOffline) || ok && e.Kind == errs.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var up struct {
		Crates []struct {
			Name        string  `json:"name"`
			MaxVersion  string  `json:"max_version"`
			Description *string `json:"description"`
		} `json:"crates"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := untrusted.UnmarshalJSON(res.Body, untrusted.Limits{DocumentBytes: maxUpstreamSearchBytes}, &up); err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's search answer is no answer of Cargo's web API.")
	}
	set := formats.Delivery(rq)
	out := &searchAnswer{Crates: []searchCrate{}}
	var paths []string
	left := 0
	for _, c := range up.Crates {
		if names.Valid(c.Name) != nil || set != nil && !set.Package(names.Canonical(c.Name)).Delivered {
			left++
			continue
		}
		if len(out.Crates) == perPage {
			continue
		}
		out.Crates = append(out.Crates, searchCrate{Name: c.Name, MaxVersion: c.MaxVersion, Description: c.Description})
		paths = append(paths, names.IndexPath(c.Name))
	}
	out.Meta.Total = countLess(up.Meta.Total, left, len(out.Crates))
	if all || len(paths) == 0 {
		return out, nil
	}
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	kept := out.Crates[:0]
	for i, c := range out.Crates {
		if allowed[i] {
			kept = append(kept, c)
		}
	}
	out.Crates, out.Meta.Total = kept, len(kept)
	return out, nil
}

// countLess is a stated total less the crates of its page the answer leaves out: at least the ones it lists, and within an int32, so that
// what an upstream states makes no sum overflow.
func countLess(total, left, listed int) int {
	return max(min(max(total, 0), math.MaxInt32)-left, listed)
}
