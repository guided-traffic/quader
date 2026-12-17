package cargo

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// The bounds of a search (R-CARGO-014).
const (
	// perPageDefault and perPageMax are crates.io's.
	perPageDefault = 10
	perPageMax     = 100
	// maxSearchCrates bounds the crates a search of a local repository reads, the exact name first and then by name (H-4068).
	maxSearchCrates = 1000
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
}

// handleSearch is GET api/v1/crates?q=<q>&per_page=<n> of a local repository (R-CARGO-014, Q-CARGO-14): the crates whose canonical name
// contains the canonical q and of which the caller may read a version, an exact name first and then by name; per_page is 10 by default
// and at most 100, and a value that is no number is the default. max_version is the highest version the caller may read that is not
// yanked, else the highest, and the description is that version's.
func (f *Format) handleSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	// The answer draws on every crate: the caller's read of the repository decides it, readable the crates (R-BAS-081).
	all, err := readAccess(ctx, rq)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	query := rq.URL.Query()
	perPage, err := strconv.Atoi(query.Get("per_page"))
	if err != nil || perPage < 1 {
		perPage = perPageDefault
	}
	perPage = min(perPage, perPageMax)
	crates, err := st.Search(ctx, rq.RepoRef().ID, names.Canonical(query.Get("q")), maxSearchCrates)
	if err != nil {
		return err
	}
	var vs []listed
	for _, c := range crates {
		for _, v := range c.Versions {
			vs = append(vs, listed{canonical: c.Canonical, name: c.Name, version: v.Version})
		}
	}
	ok, err := readable(ctx, rq, vs, all)
	if err != nil {
		return err
	}
	out := searchAnswer{Crates: []searchCrate{}}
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
		sc := searchCrate{Name: c.Name, MaxVersion: c.Versions[best].Version}
		if d := c.Versions[best].Description; d != "" {
			sc.Description = &d
		}
		out.Crates = append(out.Crates, sc)
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaJSON, body, time.Time{})
}
