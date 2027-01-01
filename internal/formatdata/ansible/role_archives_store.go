package ansible

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the archives of the roles a remote cached say of them (R-ANS-056, Q-ANS-19880): the table ansible_role_archives, a row per archive
// that goes with its item. It is derived from the archives and not exported by a backup; the reindex a restore enqueues writes it again
// (R-BAK-004, R-ANS-044). Registered here and nowhere else.
func init() {
	tables.Register("ansible_role_archives", tables.Transient, tables.Options{})
}

// PutRoleArchive implements ansible.RoleStore.
func (s roleStore) PutRoleArchive(ctx context.Context, tx meta.Tx, itemID int64, a rows.RoleArchive) (changed bool, err error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	licenses, err := json.Marshal(nonNil(a.Licenses))
	if err != nil {
		return false, err
	}
	platforms := a.Platforms
	if platforms == nil {
		platforms = []rows.RolePlatform{}
	}
	pj, err := json.Marshal(platforms)
	if err != nil {
		return false, err
	}
	n, err := qs.AnsibleRoleArchivePut(ctx, q.AnsibleRoleArchivePutParams{
		ItemID: itemID, Generator: int32(a.Generator), MinAnsibleVersion: a.MinAnsibleVersion, Licenses: licenses, Platforms: pj, //nolint:gosec // a small constant
		Doc: string(a.EntryPoints), ShortDescription: a.ShortDescription, SearchText: textfold.WordText(a.SearchText), Refused: a.Refused,
	})
	return n > 0, err
}

// ViewRoleArchives implements ansible.ViewStore.
func (s viewStore) ViewRoleArchives(ctx context.Context, ids []int64) ([]rows.RoleArchiveView, error) {
	var out []rows.RoleArchiveView
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.AnsibleRoleArchiveViewRows(ctx, ids)
		if err != nil {
			return err
		}
		for _, r := range list {
			v := rows.RoleArchiveView{VersionID: r.VersionID, MinAnsibleVersion: r.MinAnsibleVersion, Licenses: stringList(r.Licenses)}
			_ = json.Unmarshal(r.Platforms, &v.Platforms) //nolint:errcheck // a column this package wrote; an unreadable one shows nothing
			out = append(out, v)
		}
		return nil
	})
	return out, err
}

// isRolePackage reports whether the documentation asked for is a role's of its own, whose entry points are in ansible_role_archives.
func isRolePackage(name string) bool { return strings.HasPrefix(name, rolePackagePrefix) }

// roleDoc is the documentation of a role version: its one entry, and whether a search finds it.
type roleDoc struct {
	state   rows.DocState
	entry   rows.DocEntry
	matches bool
}

// roleDocOf reads the entry points of a role version as its documentation, or that they could not be read; a version whose archive names
// none has the state none.
func roleDocOf(ctx context.Context, qs *q.Queries, repoID int64, name, version string, terms []string) (roleDoc, error) {
	patterns, words := termQueries(terms)
	list, err := qs.AnsibleRoleDocGet(ctx, q.AnsibleRoleDocGetParams{RepoID: repoID, Name: name, Version: version, Patterns: patterns, WordQueries: words})
	if err != nil || len(list) == 0 {
		return roleDoc{state: rows.DocState{State: rows.DocNone}}, err
	}
	r := list[0]
	return roleDoc{
		state: rows.DocState{State: rows.DocAvailable, Source: rows.DocSourceGenerated, Entries: 1, BuiltAt: r.ReadAt.Time.UTC()},
		entry: rows.DocEntry{
			Type: roleEntryType, Name: r.Entry, ShortDescription: r.ShortDescription, HasDocs: r.Refused == "", Doc: r.Doc, OptionsRefused: r.Refused,
		},
		matches: r.Matches,
	}, nil
}

// roleEntryType is the content type of a role.
const roleEntryType = "role"

// tree is the documentation as the tree of the operations has it: a group of one role.
func (d roleDoc) tree() rows.DocTree {
	t := rows.DocTree{State: d.state}
	if d.state.State != rows.DocAvailable {
		return t
	}
	t.Counts, t.CountBeforeQuery = map[string]int{roleEntryType: 1}, 1
	if d.matches {
		t.Entries = []rows.DocEntryHead{{Type: d.entry.Type, Name: d.entry.Name, ShortDescription: d.entry.ShortDescription, HasDocs: d.entry.HasDocs}}
	}
	return t
}

// RebuildRoleArchives is the step of the reindex of a remote for its roles (R-ANS-044): it reads every cached role archive after the
// checkpoint (an item's id) that was not read by this generator, one transaction per archive. An archive the reader cannot read is left as
// it is; one the replica's memory has no room for now ends the step, and the job's next attempt reads it.
func (s roleStore) RebuildRoleArchives(ctx context.Context, repoID int64, reader rows.RoleArchiveReader, checkpoint int64) (next int64, done bool, err error) {
	var list []q.AnsibleRoleArchivesStaleRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.AnsibleRoleArchivesStale(ctx, q.AnsibleRoleArchivesStaleParams{
			RepoID: repoID, After: checkpoint, Generator: docgen.Version, RowLimit: docsReindexBatch,
		})
		return err
	}); err != nil {
		return checkpoint, false, err
	}
	next = checkpoint
	for _, v := range list {
		next = v.ItemID
		if err := s.rereadRoleArchive(ctx, repoID, reader, v); err != nil {
			return next, false, err
		}
	}
	return next, len(list) < docsReindexBatch, nil
}

// rereadRoleArchive reads one archive and writes its facts; what it charges to the replica's memory ends with it (Q-ARCH-179560).
func (s roleStore) rereadRoleArchive(ctx context.Context, repoID int64, reader rows.RoleArchiveReader, v q.AnsibleRoleArchivesStaleRow) error {
	ctx, end := workmem.Scope(ctx)
	defer end()
	a, err := reader.ReadRoleArchive(ctx, rows.ArchiveRef{ItemID: v.ItemID, Path: v.Path, SHA256: digestOf(v.Sha256), Size: v.Size})
	if untrusted.NoRoom(err) {
		return err
	}
	if err != nil {
		return nil //nolint:nilerr // it keeps no row and is read again by the next reindex
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error { return s.rebuildRoleArchive(ctx, tx, repoID, v, a) })
}

// rebuildRoleArchive writes the facts of one archive and raises the revision of its package, whose pages show them.
func (s roleStore) rebuildRoleArchive(ctx context.Context, tx meta.Tx, repoID int64, v q.AnsibleRoleArchivesStaleRow, a rows.RoleArchive) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	// The package's row first, as the fill of an archive and its removal lock it.
	if _, err := qs.AnsibleBumpPackage(ctx, q.AnsibleBumpPackageParams{RepoID: repoID, Name: v.Name}); err != nil {
		return err
	}
	_, err = s.PutRoleArchive(ctx, tx, v.ItemID, a)
	return err
}

// remoteRoleArchives is the reindex of a remote repository for its roles, after its collections. A reader without ReadRoleArchive reads
// nothing.
func remoteRoleArchives(ctx context.Context, run *jobs.Run, st *Store, reader rows.ArchiveReader, repoID int64, cp *reindexCheckpoint) error {
	rr, ok := reader.(rows.RoleArchiveReader)
	if !ok {
		return nil
	}
	for {
		next, done, err := st.RebuildRoleArchives(ctx, repoID, rr, cp.RolesAfter)
		if err != nil {
			return err
		}
		cp.RolesAfter = next
		if err := run.SaveCheckpoint(ctx, cp); err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}
