package ansible

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// DropDocuments implements ansible.RemoteStore: the rows the remote's fill parsed from the documents the cache cleanup removes, in its
// transaction (storage.md R-STOR-045, Q-ANS-162), one statement per table and kind. What a cached archive needs stays (the statements'
// guards): the flag of a collection and the facts and README of a role the repository holds a live version of, the digest, the
// documentation and its fetch row of a version whose archive is a live item.
func (s remoteStore) DropDocuments(ctx context.Context, tx meta.Tx, repoID int64, d rows.RemovedDocuments) error {
	if d.Empty() {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if len(d.Collections) > 0 {
		if err := qs.AnsibleRemoteDropDeprecations(ctx, q.AnsibleRemoteDropDeprecationsParams{RepoID: repoID, Names: d.Collections}); err != nil {
			return err
		}
	}
	if len(d.Versions) > 0 {
		names, versions := versionColumns(d.Versions)
		if err := qs.AnsibleRemoteDropAnnounced(ctx, q.AnsibleRemoteDropAnnouncedParams{RepoID: repoID, Names: names, Versions: versions}); err != nil {
			return err
		}
	}
	if len(d.Docs) > 0 {
		names, versions := versionColumns(d.Docs)
		if err := qs.AnsibleRemoteDropDocs(ctx, q.AnsibleRemoteDropDocsParams{RepoID: repoID, Names: names, Versions: versions}); err != nil {
			return err
		}
	}
	if len(d.Versions)+len(d.Docs) > 0 {
		names, versions := versionColumns(append(append([]rows.VersionKey{}, d.Versions...), d.Docs...))
		if err := qs.AnsibleRemoteDropFetches(ctx, q.AnsibleRemoteDropFetchesParams{RepoID: repoID, Names: names, Versions: versions}); err != nil {
			return err
		}
	}
	if len(d.Lookups) > 0 {
		p := q.AnsibleRolesDropLookupsParams{
			RepoID: repoID, OwnerPatterns: make([]string, len(d.Lookups)), NamePatterns: make([]string, len(d.Lookups)),
		}
		for i, l := range d.Lookups {
			p.OwnerPatterns[i], p.NamePatterns[i] = exactPattern(l.Owner), exactPattern(l.Name)
		}
		if err := qs.AnsibleRolesDropLookups(ctx, p); err != nil {
			return err
		}
	}
	if len(d.Contents) > 0 {
		return qs.AnsibleRolesDropReadmes(ctx, q.AnsibleRolesDropReadmesParams{RepoID: repoID, Ids: d.Contents})
	}
	return nil
}

// StoredDocuments implements ansible.RemoteStore: the stored documents among the paths, each locked against its removal in tx (Q-ANS-5390).
func (s remoteStore) StoredDocuments(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string]bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	stored, err := qs.AnsibleRemoteStoredDocuments(ctx, q.AnsibleRemoteStoredDocumentsParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(stored))
	for _, p := range stored {
		out[p] = true
	}
	return out, nil
}

// exactPattern matches a whole text equal to s but for case, folded by Quader (R-HA-013): the upstream compares a lookup's owner and
// name without case.
func exactPattern(s string) string { return "^" + textfold.Pattern(s) + "$" }

// versionColumns are the names and the versions of the keys side by side, the arrays of a statement.
func versionColumns(keys []rows.VersionKey) (names, versions []string) {
	names, versions = make([]string, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		names[i], versions[i] = k.Name, k.Version
	}
	return names, versions
}
