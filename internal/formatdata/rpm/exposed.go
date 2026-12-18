package rpm

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What an endpoint with exposure rules reads of a local or a virtual repository (formats/rpm.md R-RPM-029, Q-RPM-93): the format filters
// a root's published generation by the endpoint's view at request time, and the data port hands it the files of the generations the
// retention keeps and the signature of the repomd.xml it built, made with the repository's key, which the format never holds.

// Generations lists the content-addressed files of a root's retained generations, the newest first (R-RPM-012), each a map of a path
// below the root to its SHA-256: a client that read an endpoint's repomd.xml before the last build still fetches the files it names.
func (s *Store) Generations(ctx context.Context, repoID int64, root string) ([]map[string]string, error) {
	var gens []q.RpmRootGenerationsRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		gens, err = qs.RpmRootGenerations(ctx, q.RpmRootGenerationsParams{RepoID: repoID, Root: root})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]string, 0, len(gens))
	for _, g := range slices.Backward(gens) {
		files := map[string]string{}
		if err := json.Unmarshal(g.Files, &files); err != nil {
			return nil, fmt.Errorf("rpm: generation %d of root %q: %w", g.Generation, root, err)
		}
		out = append(out, files)
	}
	return out, nil
}

// SignRepoMD signs the repomd.xml of an endpoint's generation with the keys a build of the repository signs with, the primary alone
// under the rotation model announce (R-RPM-006, R-RPM-008), at the time at, or at the first time every key can sign when that is later
// (Q-DEB-40): the same repomd.xml under the same keys has the same signature on every replica. A repository without a key to sign with
// has nothing an endpoint with rules can serve: 404.
func (s *Store) SignRepoMD(ctx context.Context, repoID int64, repomd []byte, at time.Time) ([]byte, error) {
	keys, err := s.openKeys(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, errs.NotFoundBecause("the repository has no signing key to sign the metadata of an endpoint with exposure rules")
	}
	if e := earliestOf(keys); e.After(at) {
		at = e
	}
	return openpgp.DetachSign(repomd, keys, at)
}
