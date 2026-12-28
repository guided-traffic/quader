package evaluate

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// claimKeys implements [repository.ClaimKeys] with the ecosystems' [Keys]: a change of a claim queues what the evaluation will match.
type claimKeys map[string]Ecosystem

// NewClaimKeys returns the port through which a change of a claim finds the advisories of an ecosystem that do not name the stored
// package (R-VULN-010, Q-VULN-32400).
func NewClaimKeys(ecosystems []Ecosystem) repository.ClaimKeys {
	out := claimKeys{}
	for _, e := range ecosystems {
		if e.Keys != nil {
			out[e.Name] = e
		}
	}
	return out
}

// KeyNames implements [repository.ClaimKeys]. It reads the claimed packages' versions in pages of [BatchNames]; what it holds are the ids of
// the packages and the distinct key names.
func (c claimKeys) KeyNames(ctx context.Context, tx meta.Tx, ecosystem string, names, prefixes []string) ([]string, bool, error) {
	eco, ok := c[ecosystem]
	if !ok {
		return nil, false, nil
	}
	ev, err := store.EvalOf(tx)
	if err != nil {
		return nil, true, err
	}
	packages, err := ev.ClaimedPackages(ctx, eco.Formats, names, prefixes)
	if err != nil {
		return nil, true, err
	}
	found := map[string]bool{}
	for ids := range slices.Chunk(packages, BatchNames) {
		versions := make([]store.StoredVersion, BatchNames) // a full page: there may be another one
		for after := int64(0); len(versions) == BatchNames; {
			if versions, err = ev.ClaimableVersionsPage(ctx, ids, after, BatchNames); err != nil {
				return nil, true, err
			}
			if len(versions) == 0 {
				break
			}
			keys, err := eco.Keys.Versions(ctx, ev, versions)
			if err != nil {
				return nil, true, err
			}
			for _, n := range keyNames(keys) {
				found[n] = true
			}
			after = versions[len(versions)-1].VersionID
		}
	}
	return slices.Sorted(maps.Keys(found)), true, nil
}
