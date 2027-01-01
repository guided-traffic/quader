package rpm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What an endpoint with exposure rules reads of a local or a virtual repository (formats/rpm.md R-RPM-029, Q-RPM-93): the format filters
// a root's published generation by the endpoint's view at request time, and the data port hands it the files of the generations the
// retention keeps and the signature of the repomd.xml it built, made with the repository's key, which the format never holds. On an
// endpoint that does not fill, it also hands what a virtual repository's remote members cache of the root (Q-RPM-96).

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

// PathVersions implements the port: one statement over the packages of a local repository, the parsed rows of a remote and the versions of
// the stored files without a row.
func (s *Store) PathVersions(ctx context.Context, repoID int64, paths []string) ([]rows.PathVersion, error) {
	var out []rows.PathVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmPathVersions(ctx, q.RpmPathVersionsParams{RepoID: repoID, Paths: orEmpty(paths)})
		out = make([]rows.PathVersion, len(rs))
		for i, r := range rs {
			out[i] = rows.PathVersion{Path: r.Path, Name: r.Name, EVR: r.Evr}
		}
		return err
	})
	return out, err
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

// CacheState is what the remote members cache of a root, for the key of an endpoint's cut (Q-RPM-96): per member that caches a package
// file below the root, "<id>:<count>:<sum of ids>", in id order, joined by spaces; "" when none does. One statement for every member.
func (s *Store) CacheState(ctx context.Context, memberIDs []int64, root string) (string, error) {
	var list []q.RpmMembersCacheStateRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.RpmMembersCacheState(ctx, q.RpmMembersCacheStateParams{RepoIds: memberIDs, Prefix: rootPrefix(root)})
		return err
	})
	parts := make([]string, 0, len(list))
	for _, r := range list {
		parts = append(parts, strconv.FormatInt(r.RepoID, 10)+":"+strconv.FormatInt(r.Files, 10)+":"+r.IDSum)
	}
	return strings.Join(parts, " "), err
}

// CachedPackages is the package files the remote members cache below a root, by member, each path with its SHA-256 in hex: what an
// endpoint that does not fill lists of them (Q-RPM-96). One statement for every member.
func (s *Store) CachedPackages(ctx context.Context, memberIDs []int64, root string) (map[int64]map[string]string, error) {
	var list []q.RpmMembersCachedRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.RpmMembersCached(ctx, q.RpmMembersCachedParams{RepoIds: memberIDs, Prefix: rootPrefix(root)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]map[string]string, len(memberIDs))
	for _, r := range list {
		if out[r.RepoID] == nil {
			out[r.RepoID] = map[string]string{}
		}
		out[r.RepoID][r.Path] = hex.EncodeToString(r.BlobSha256)
	}
	return out, nil
}

// rootPrefix is what the path of every file below a root starts with; "" for the repository's root.
func rootPrefix(root string) string {
	if root == "" {
		return ""
	}
	return root + "/"
}
