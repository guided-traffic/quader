package ollama

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The remote class's part of the data port (formats/ollama.md R-OLL-011, R-OLL-016): the remote's own key in ollama_remote_keys
// (migration 00242), the tags a remote holds, the tags the last lookup read of ollama.com's page in ollama_listed_tags (Q-OLL-76), the
// version of a client's pull, and the purge of the remote caches after a restore.
//
//	create remote ─▶ CreateRemoteKey (ed25519, the seed sealed under repo_id) ─▶ ollama_remote_keys
//	401 Bearer    ─▶ SignTokenRequest (opened for the one signature, never returned) ─▶ Authorization of the token request
//	API           ─▶ RemoteKey (the public half and its fingerprint)
//
// A remote created where no data port runs (a preset of the project upstream, written by quader migrate, which holds no key ring)
// gets its key at its first use, the API's read or a signature (Q-OLL-29): keyRow creates it then, once.

// RemoteKeys is the sealed column of the Ollama remotes' private keys (R-OLL-011, R-ARCH-021): the key's seed is sealed with the
// stored-secret key ring, bound to its row (the repository's id) and its column, so a sealed key copied to another row does not open.
// Registering it is what makes `quader admin secrets status`, the start-up canary and `secrets-reencrypt` cover it.
var RemoteKeys = secrets.Register("ollama_remote_keys", "repo_id", "private_key")

func (s *Store) ring() (*secrets.KeyRing, error) {
	if s.o.Ring == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "ollama: the remote keys need the stored-secret key ring")
	}
	return s.o.Ring, nil
}

// rowOf is the row key a remote's sealed key is bound to.
func rowOf(repoID int64) secrets.RowKey { return secrets.Row(strconv.FormatInt(repoID, 10)) }

// CreateRemoteKey generates the own key of a remote repository in the transaction that creates it (R-OLL-011, Q-OLL-10): ed25519,
// its seed sealed under the repository's id. A remote that has a key keeps it; a repository that is no Ollama remote gets none.
func (s *Store) CreateRemoteKey(ctx context.Context, tx meta.Tx, repoID int64) error {
	ring, err := s.ring()
	if err != nil {
		return err
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("ollama: generate the remote's key: %w", err)
	}
	seed := key.Seed()
	defer clear(seed)
	defer clear(key)
	sealed, err := ring.Seal(RemoteKeys, rowOf(repoID), seed)
	if err != nil {
		return fmt.Errorf("ollama: seal the remote's key: %w", err)
	}
	return qs.OllamaInsertRemoteKey(ctx, q.OllamaInsertRemoteKeyParams{RepoID: repoID, PublicKey: rows.AuthorizedKey(pub), PrivateKey: sealed})
}

// noKey is the answer for a repository that is no Ollama remote.
func noKey() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no key of an Ollama remote.")
}

// keyRow reads a remote's key, created first when the remote has none yet (Q-OLL-29); a repository that is no Ollama remote answers
// NotFound. Two replicas that create it at once keep the first key: the insert does nothing on a conflict and both read the row after.
func (s *Store) keyRow(ctx context.Context, repoID int64) (q.OllamaRemoteKeyRow, error) {
	var r q.OllamaRemoteKeyRow
	get := func(qs *q.Queries) (err error) {
		r, err = qs.OllamaRemoteKey(ctx, repoID)
		return err
	}
	err := s.read(ctx, nil, get)
	if postgres.IsNoRows(err) {
		err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			if err := s.CreateRemoteKey(ctx, tx, repoID); err != nil {
				return err
			}
			return s.read(ctx, tx, get)
		})
	}
	switch {
	case postgres.IsNoRows(err):
		return q.OllamaRemoteKeyRow{}, noKey()
	case err != nil:
		return q.OllamaRemoteKeyRow{}, err
	}
	return r, nil
}

// RemoteKey returns the public half of a remote's key for the management API (R-OLL-011); a repository that is no Ollama remote
// answers NotFound.
func (s *Store) RemoteKey(ctx context.Context, repoID int64) (rows.RemoteKey, error) {
	r, err := s.keyRow(ctx, repoID)
	if err != nil {
		return rows.RemoteKey{}, err
	}
	pub, err := parsePublic(r.PublicKey)
	if err != nil {
		return rows.RemoteKey{}, err
	}
	return rows.RemoteKey{PublicKey: r.PublicKey, Fingerprint: rows.Fingerprint(pub), CreatedAt: r.CreatedAt.Time.UTC()}, nil
}

// parsePublic reads the stored public half back; the column holds what AuthorizedKey wrote.
func parsePublic(line string) (ed25519.PublicKey, error) {
	key, err := rows.ParseAuthorizedKey(strings.TrimSpace(line))
	if err != nil {
		return nil, fmt.Errorf("ollama: the stored public key: %w", err)
	}
	return key, nil
}

// SignTokenRequest implements the port: the remote's key is opened for this one signature and never leaves the package.
func (s *Store) SignTokenRequest(ctx context.Context, repoID int64, tokenURL string) (string, error) {
	ring, err := s.ring()
	if err != nil {
		return "", err
	}
	r, err := s.keyRow(ctx, repoID)
	if err != nil {
		return "", err
	}
	seed, err := ring.Open(RemoteKeys, rowOf(repoID), r.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("ollama: open the remote's key: %w", err)
	}
	defer clear(seed)
	if len(seed) != ed25519.SeedSize {
		return "", rows.ErrNotEd25519
	}
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	pub, ok := key.Public().(ed25519.PublicKey)
	if !ok {
		return "", rows.ErrNotEd25519
	}
	return rows.TokenAuthorization(pub, ed25519.Sign(key, rows.TokenRequestText(tokenURL))), nil
}

// IsChild implements the port: whether a recorded list of the name names the target as a child.
func (s *Store) IsChild(ctx context.Context, repoID int64, name string, target [32]byte) (child bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		child, err = qs.OllamaIsChild(ctx, q.OllamaIsChildParams{RepoID: repoID, Name: name, Target: target[:]})
		return err
	})
	return child, err
}

// HeldTags implements the port (OllamaHeldTags).
func (s *Store) HeldTags(ctx context.Context, repoID int64, name string, limit int) ([]rows.HeldTag, error) {
	var rs []q.OllamaHeldTagsRow
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.OllamaHeldTags(ctx, q.OllamaHeldTagsParams{RepoID: repoID, Name: name, MaxRows: int32(min(max(limit, 0), 1<<20))}) //nolint:gosec // bounded above
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.HeldTag, 0, len(rs))
	for _, r := range rs {
		h := rows.HeldTag{Tag: r.Tag, ContentSize: r.ContentSize, FetchedAt: r.FetchedAt.Time.UTC()}
		copy(h.Digest[:], r.Digest)
		if h.Children, err = heldChildren(r.Children); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// maxListedModels bounds the models a repository keeps the listed tags of (formats/ollama.md Q-OLL-76): the most recently read stay.
const maxListedModels = 1000

// ListedTags implements the port (OllamaListedTags): found is false where no lookup kept a list of the name.
func (s *Store) ListedTags(ctx context.Context, repoID int64, name string) (tags []byte, found bool, err error) {
	var r q.OllamaListedTagsRow
	err = s.read(ctx, nil, func(qs *q.Queries) (err error) {
		r, err = qs.OllamaListedTags(ctx, q.OllamaListedTagsParams{RepoID: repoID, Name: name})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	}
	return r.Tags, true, nil
}

// KeepListedTags implements the port: the list in place of the one before, and the repository's oldest lists beyond
// maxListedModels removed in the same transaction.
func (s *Store) KeepListedTags(ctx context.Context, repoID int64, name string, tags []byte) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		if err := qs.OllamaKeepListedTags(ctx, q.OllamaKeepListedTagsParams{RepoID: repoID, Name: name, Tags: tags}); err != nil {
			return err
		}
		return qs.OllamaTrimListedTags(ctx, q.OllamaTrimListedTagsParams{RepoID: repoID, MaxRows: maxListedModels})
	})
}

// ForgetListedTags implements the port.
func (s *Store) ForgetListedTags(ctx context.Context, repoID int64, name string) error {
	return s.read(ctx, nil, func(qs *q.Queries) error {
		return qs.OllamaForgetListedTags(ctx, q.OllamaForgetListedTagsParams{RepoID: repoID, Name: name})
	})
}

// heldChildren reads the children of a held list as OllamaHeldTags answers them.
func heldChildren(raw []byte) ([]rows.HeldChild, error) {
	var cs []struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	}
	if err := json.Unmarshal(raw, &cs); err != nil {
		return nil, fmt.Errorf("ollama: the children of a held list: %w", err)
	}
	out := make([]rows.HeldChild, 0, len(cs))
	for _, c := range cs {
		sum, err := hex.DecodeString(c.Digest)
		if err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("ollama: the digest %q of a held list's child", c.Digest)
		}
		out = append(out, rows.HeldChild{Digest: [32]byte(sum), ContentSize: c.Size})
	}
	return out, nil
}

// ResealResult counts the sealed private keys a run of [ResealRemoteKeys] walked.
type ResealResult struct {
	// Resealed were opened and sealed under the active key, Current were under it already, Failed could not be opened with the
	// ring of this replica and were left as they are.
	Resealed, Current, Failed int64
}

// ResealRemoteKeys seals the private keys of ollama_remote_keys under the active key of the ring (R-ARCH-021 rotation step 3): the walk of
// the task secrets-reencrypt over the column ollama_remote_keys.private_key. It is idempotent and works in batches of one transaction
// each, locking the rows of a batch. The row key of each value is the repository's id.
func ResealRemoteKeys(ctx context.Context, run meta.Runner, ring *secrets.KeyRing, batch int) (ResealResult, error) {
	if batch <= 0 {
		batch = 200
	}
	var res ResealResult
	var after int64
	for {
		var n int
		cursor, step := after, ResealResult{}
		// InTx runs the closure again after a serialization failure: the cursor and the counts of an attempt are local to it.
		err := run.InTx(ctx, func(tx meta.Tx) error {
			cursor, step = after, ResealResult{}
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			list, err := qs.OllamaListSealedRemoteKeysAfter(ctx, q.OllamaListSealedRemoteKeysAfterParams{AfterID: after, Batch: int64(batch)})
			if err != nil {
				return err
			}
			n = len(list)
			for _, r := range list {
				cursor = r.RepoID
				sealed, changed, err := ring.Reseal(RemoteKeys, rowOf(r.RepoID), r.PrivateKey)
				switch {
				case err != nil:
					step.Failed++
				case !changed:
					step.Current++
				default:
					if err := qs.OllamaUpdateSealedRemoteKey(ctx, q.OllamaUpdateSealedRemoteKeyParams{RepoID: r.RepoID, Sealed: sealed}); err != nil {
						return err
					}
					step.Resealed++
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		after = cursor
		res.Resealed += step.Resealed
		res.Current += step.Current
		res.Failed += step.Failed
		if n < batch {
			return res, nil
		}
	}
}

// DownloadQuery asks the version of a client's pull of a model (operations-and-observability.md R-OPS-049) by its remote repository, its
// name and the path of its first file.
type DownloadQuery struct {
	RepoID     int64
	Name, Path string
}

// DownloadVersions answers each query with the version of the model its file belongs to: the most recently validated tag whose manifest
// is the file, names it, or names a child that names it; else the digest of the topmost stored manifest the file belongs to (a pull by
// digest); "" for a path that names no digest or a file of no stored manifest (OllamaDownloadVersions). One statement for all queries,
// outside the path of a fetch: the publisher of the downloads asks it every publication for the units it has not resolved.
func (s *Store) DownloadVersions(ctx context.Context, qs []DownloadQuery) ([]string, error) {
	out := make([]string, len(qs))
	type query struct {
		Ord    int    `json:"ord"`
		RepoID int64  `json:"repo_id"`
		Name   string `json:"name"`
		Digest string `json:"digest"`
	}
	var asked []query
	for i, dq := range qs {
		if hex, ok := contentDigest(dq.Name, dq.Path); ok {
			asked = append(asked, query{Ord: i, RepoID: dq.RepoID, Name: dq.Name, Digest: hex})
		}
	}
	if len(asked) == 0 {
		return out, nil
	}
	b, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	var rs []q.OllamaDownloadVersionsRow
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err = qs.OllamaDownloadVersions(ctx, string(b))
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if r.Ord >= 0 && int(r.Ord) < len(out) {
			out[r.Ord] = r.Version
		}
	}
	return out, nil
}

// contentDigest is the hexadecimal SHA-256 of a manifest or blob path of name in the layout of R-OLL-005
// (`<name>/_manifests/sha256:<hex>`, `<name>/_blobs/sha256:<hex>`); ok is false for any other path.
func contentDigest(name, path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, name+"/")
	if !ok {
		return "", false
	}
	for _, dir := range []string{"_manifests/sha256:", "_blobs/sha256:"} {
		if hex, ok := strings.CutPrefix(rest, dir); ok && len(hex) == 64 && strings.Trim(hex, "0123456789abcdef") == "" {
			return hex, true
		}
	}
	return "", false
}

// EraseFunc empties one remote repository's cache through the storage delete path (internal/backup/fixup's Env.Items).
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Ollama remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008): per repository the cached files through erase, then its cache entries (the tag documents among them) and the manifest rows
// its fills recorded, so that the first pull reads the upstream as on an empty remote. The remote's own key is data and stays. A resumed
// restore runs it again; every step finds what is left.
func PurgeRemoteCaches(ctx context.Context, db meta.Runner, erase EraseFunc) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, "ollama")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("ollama remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "ollama"); err != nil {
			return fmt.Errorf("ollama remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.OllamaPurgeRemote(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("ollama remote caches: forget the manifests of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
