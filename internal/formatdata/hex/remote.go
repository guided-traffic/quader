package hex

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The rows of the class remote (formats/hex.md R-HEX-016, R-HEX-017): internal/meta/postgres/queries/hex_remote.sql.

// blob is a value a bytea parameter binds, never NULL.
func blob(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

// requirementsJSON is the JSON of hex_releases.requirements.
func requirementsJSON(rs []rows.Requirement) ([]byte, error) {
	if rs == nil {
		rs = []rows.Requirement{}
	}
	return json.Marshal(rs)
}

// PutUpstream implements the port.
func (s *Store) PutUpstream(ctx context.Context, tx meta.Tx, up rows.Upstream) (bool, error) {
	n := len(up.Releases)
	arg := q.HexPutUpstreamReleasesParams{
		RepoID: up.RepoID, Name: up.Name, Versions: make([]string, 0, n), Precedences: make([][]byte, 0, n),
		InnerChecksums: make([][]byte, 0, n), OuterChecksums: make([][]byte, 0, n), Requirements: make([]string, 0, n),
		RetiredReasons: make([]int32, 0, n), RetiredMsgs: make([]string, 0, n), Unknowns: make([][]byte, 0, n),
		PublishedMicros: make([]int64, 0, n),
	}
	for _, r := range up.Releases {
		reqs, err := requirementsJSON(r.Requirements)
		if err != nil {
			return false, err
		}
		reason, msg := int32(-1), ""
		if r.Retired != nil {
			reason, msg = r.Retired.Reason, r.Retired.Message
		}
		arg.Versions, arg.Precedences = append(arg.Versions, r.Version), append(arg.Precedences, r.Precedence)
		arg.InnerChecksums, arg.OuterChecksums = append(arg.InnerChecksums, r.InnerChecksum[:]), append(arg.OuterChecksums, r.OuterChecksum[:])
		arg.Requirements, arg.Unknowns = append(arg.Requirements, string(reqs)), append(arg.Unknowns, blob(r.Unknown))
		arg.RetiredReasons, arg.RetiredMsgs = append(arg.RetiredReasons, reason), append(arg.RetiredMsgs, msg)
		arg.PublishedMicros = append(arg.PublishedMicros, r.PublishedAt.UnixMicro())
	}
	changed := false
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		pk, err := qs.HexPutPackage(ctx, q.HexPutPackageParams{RepoID: up.RepoID, Name: up.Name, Unknown: blob(up.Unknown)})
		if err != nil {
			return err
		}
		dropped, err := qs.HexDropUnlisted(ctx, q.HexDropUnlistedParams{RepoID: up.RepoID, Name: up.Name, Versions: arg.Versions})
		if err != nil {
			return err
		}
		written, err := qs.HexPutUpstreamReleases(ctx, arg)
		changed = len(pk) > 0 && pk[0] || dropped > 0 || written > 0
		return err
	})
	return changed, err
}

// UpstreamPackage implements the port.
func (s *Store) UpstreamPackage(ctx context.Context, repoID int64, name string) (rows.UpstreamPackage, bool, error) {
	var out rows.UpstreamPackage
	found := false
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexPackage(ctx, q.HexPackageParams{RepoID: repoID, Name: name})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rows.UpstreamPackage{ReadAt: rs[0].ReadAt.Time, Unknown: rs[0].Unknown}, true
		return nil
	})
	return out, found, err
}

// UpstreamReleases implements the port.
func (s *Store) UpstreamReleases(ctx context.Context, repoID int64, name string) ([]rows.Served, error) {
	var out []rows.Served
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexUpstreamReleases(ctx, q.HexUpstreamReleasesParams{RepoID: repoID, Name: name})
		if err != nil {
			return err
		}
		out = make([]rows.Served, 0, len(rs))
		for _, r := range rs {
			sv, err := served(name, q.HexPackageReleasesRow(r))
			if err != nil {
				return err
			}
			out = append(out, sv)
		}
		return nil
	})
	return out, err
}

// HoldRelease implements the port.
func (s *Store) HoldRelease(ctx context.Context, tx meta.Tx, r rows.Release) (bool, error) {
	mj, err := json.Marshal(r.Meta)
	if err != nil {
		return false, err
	}
	arg := q.HexHoldReleaseParams{
		RepoID: r.RepoID, Name: r.Name, Version: r.Version, ItemID: r.ItemID, OuterChecksum: r.OuterChecksum[:], Meta: mj,
		ReadmeName: r.Readme.Name, Readme: blob(r.Readme.Text), ReadmeCut: r.Readme.Cut,
	}
	var n int64
	err = s.run(ctx, tx, func(qs *q.Queries) error {
		n, err = qs.HexHoldRelease(ctx, arg)
		return err
	})
	return n > 0, err
}

// HeldReplaced implements the port.
func (s *Store) HeldReplaced(ctx context.Context, tx meta.Tx, up rows.Upstream) ([]rows.Replaced, error) {
	versions, sums := make([]string, len(up.Releases)), make([][]byte, len(up.Releases))
	for i, r := range up.Releases {
		versions[i], sums[i] = r.Version, r.OuterChecksum[:]
	}
	var out []rows.Replaced
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.HexHeldReplaced(ctx, q.HexHeldReplacedParams{RepoID: up.RepoID, Name: up.Name, Versions: versions, OuterChecksums: sums})
		for _, r := range rs {
			out = append(out, rows.Replaced{Version: r.Version, Held: [32]byte(r.OuterChecksum), Listed: [32]byte(r.ListedChecksum), ItemID: r.ItemID})
		}
		return err
	})
	return out, err
}

// RecordReplaced implements the port: proxy.upstream_replaced, transactional, the system's proxy as its actor.
func (s *Store) RecordReplaced(ctx context.Context, tx meta.Tx, e rows.ReplacedEvent) error {
	if s.o.Recorder == nil {
		return nil
	}
	raw, err := json.Marshal(map[string]string{
		"path": e.Path, "package": e.Name, "version": e.Version,
		"cachedSha256": hex.EncodeToString(e.Held[:]), "announcedSha256": hex.EncodeToString(e.Listed[:]),
	})
	if err != nil {
		return err
	}
	ev := audit.Event{
		Type: audit.EventProxyUpstreamReplaced, Outcome: audit.Success, Actor: audit.Actor{Kind: "system", Name: "proxy"},
		Subject: audit.Subject{Kind: "package", Name: e.RepoKey + "/" + e.Name}, Repository: e.RepoKey, Path: e.Path, Details: raw,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// RemoteSettings implements the port.
func (s *Store) RemoteSettings(ctx context.Context, tx meta.Tx, repoID int64) (json.RawMessage, error) {
	var out json.RawMessage
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		v, err := qs.HexRemoteSettings(ctx, repoID)
		out = json.RawMessage(v)
		return err
	})
	return out, err
}

// DropKeyLists implements the port.
func (s *Store) DropKeyLists(ctx context.Context, tx meta.Tx, repoID int64) error {
	return s.run(ctx, tx, func(qs *q.Queries) error { return qs.HexDropKeyLists(ctx, repoID) })
}

// DropUpstream implements the port.
func (s *Store) DropUpstream(ctx context.Context, tx meta.Tx, repoID int64, names []string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if err := qs.HexDropUnheldReleases(ctx, q.HexDropUnheldReleasesParams{RepoID: repoID, Names: names}); err != nil {
			return err
		}
		return qs.HexDropUpstreamPackages(ctx, q.HexDropUpstreamPackagesParams{RepoID: repoID, Names: names})
	})
}

// KeyLists implements the port.
func (s *Store) KeyLists(ctx context.Context, repoID int64) (rows.KeyLists, error) {
	var out rows.KeyLists
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		out = rows.KeyLists{}
		rs, err := qs.HexKeyLists(ctx, repoID)
		for _, r := range rs {
			switch r.List {
			case rows.ListIntermediate:
				out.Intermediate = r.Body
			case rows.ListSigning:
				out.Signing = r.Body
			}
		}
		return err
	})
	return out, err
}

// PutKeyList implements the port.
func (s *Store) PutKeyList(ctx context.Context, tx meta.Tx, repoID int64, list string, body []byte) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.HexPutKeyList(ctx, q.HexPutKeyListParams{RepoID: repoID, List: list, Body: body})
	})
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// format's storage hook updates its rows and packages.rev_seq grows. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every Hex remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/hex.md R-HEX-016): per repository the cached tarballs and documentation through erase, then its cache entries (the
// stored resources of the upstream among them) and the rows its upstream's Packages wrote, so that the first request reads the upstream as
// on an empty remote. The upstream's key lists stay, which the next ones are held to. It leaves local and virtual repositories alone. A
// resumed restore runs it again; every step finds what is left.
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
		rs, err := qs.BackupRemoteRepositories(ctx, "hex")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("hex remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "hex"); err != nil {
			return fmt.Errorf("hex remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			if _, err := qs.BackupHexDeleteRemoteReleases(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupHexDeleteRemotePackages(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("hex remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
