package ansible

import (
	"context"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

var _ formats.DocumentRowsDropper = remoteAdapter{}

// DropDocumentRows implements [formats.DocumentRowsDropper]: the documents the cache cleanup removes take the rows the fill parsed from
// them, in the cleanup's transaction (storage.md R-STOR-045, Q-STOR-787), each kind by its canonical path (Q-ANS-162):
//
//   - a collection document the upstream's deprecation flag of the collection (R-ANS-060);
//   - a version document the digest it announced and the fetch row of the version's documentation (R-ANS-018, R-ANS-042);
//   - a docs-blob document the documentation rows of the version (R-ANS-033);
//   - a role lookup the facts of the roles of its owner and name (R-ANS-056);
//   - a role's content document the README of the role.
//
// What an archive the repository holds still needs stays (the data port's rule): the first digest of a cached version (R-ANS-018), its
// documentation, the flag of a collection and the facts of a role a cached archive belongs to. The version lists, the discovery document
// and the versions of a role produce no row of the format (their URL-map rows are the engine's), and a path that is no document of the
// remote is left alone.
func (a remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	d := removedDocuments(e.Documents)
	if d.Empty() {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	if err := st.DropDocuments(ctx, tx, e.Repo.ID, d); err != nil {
		return err
	}
	// The merges of virtual repositories read the flag, the digests and the documentation of a remote member (R-REPO-020).
	names := slices.Clone(d.Collections)
	for _, k := range append(slices.Clone(d.Versions), d.Docs...) {
		names = append(names, k.Name)
	}
	slices.Sort(names)
	for _, n := range slices.Compact(names) {
		if err := e.Packages.Notify(catalog.MetadataChangedArea, catalog.PackageChanged(e.Repo.ID, n)); err != nil {
			return err
		}
	}
	return nil
}

// removedDocuments sorts the removed entries by the rows their kind produced; an entry of another variant than the one its kind is
// stored with was never filled by the format.
func removedDocuments(docs []formats.RemovedDocument) rows.RemovedDocuments {
	var d rows.RemovedDocuments
	for _, doc := range docs {
		t, err := parseTarget(doc.Path)
		if err != nil {
			continue
		}
		if t.kind == kindRoleLookup {
			if owner, name, ok := parseLookupVariant(doc.Variant); ok {
				d.Lookups = append(d.Lookups, rows.RoleLookup{Owner: owner, Name: name})
			}
			continue
		}
		if doc.Variant != documentVariant {
			continue
		}
		switch t.kind {
		case kindCollection:
			d.Collections = append(d.Collections, t.pkg())
		case kindVersion:
			d.Versions = append(d.Versions, rows.VersionKey{Name: t.pkg(), Version: t.version})
		case kindDocs:
			d.Docs = append(d.Docs, rows.VersionKey{Name: t.pkg(), Version: t.version})
		case kindRoleContent:
			if id, err := strconv.ParseInt(t.roleID, 10, 64); err == nil {
				d.Contents = append(d.Contents, id)
			}
		}
	}
	return d
}
