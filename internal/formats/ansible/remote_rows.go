package ansible

import (
	"context"
	"maps"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/textfold"
)

var (
	_ formats.DocumentRowsDropper = remoteAdapter{}
	_ RemovalHook                 = remoteAdapter{}
)

// DropDocumentRows implements [formats.DocumentRowsDropper]: the documents the cache cleanup removes take the rows the fill parsed from
// them, in the cleanup's transaction (storage.md R-STOR-045, Q-STOR-787), each kind by its canonical path (Q-ANS-162):
//
//   - a collection document the upstream's deprecation flag of the collection (R-ANS-060);
//   - a version document the digest it announced and the fetch row of the version's documentation (R-ANS-018, R-ANS-042);
//   - a docs-blob document the documentation rows of the version (R-ANS-033);
//   - a role lookup the facts of the roles of its owner and name (R-ANS-056);
//   - a role's content document the README of the role;
//   - a role's own document the facts of the role, unless a stored lookup names it.
//
// What an archive the repository holds still needs stays (the data port's rule): the first digest of a cached version (R-ANS-018), its
// documentation, the flag of a collection and the facts of a role a cached archive belongs to. The version lists, the discovery document
// and the versions of a role produce no row of the format (their URL-map rows are the engine's), and a path that is no document of the
// remote is left alone.
func (a remoteAdapter) DropDocumentRows(ctx context.Context, tx formats.Tx, e formats.RemovedDocuments) error {
	d, roles := removedDocuments(e.Documents)
	if d.Empty() && len(roles) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	if err := st.DropDocuments(ctx, tx, e.Repo.ID, d); err != nil {
		return err
	}
	if err := dropRoleFacts(ctx, tx, st, e.Repo.ID, roles); err != nil {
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

// removedDocuments sorts the removed entries by the rows their kind produced, roles being the numbers of the removed role documents; an
// entry of another variant than the one its kind is stored with was never filled by the format.
func removedDocuments(docs []formats.RemovedDocument) (d rows.RemovedDocuments, roles []int64) {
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
		case kindRole:
			if id, err := strconv.ParseInt(t.roleID, 10, 64); err == nil {
				roles = append(roles, id)
			}
		}
	}
	return d, roles
}

// ItemsRemoved implements [RemovalHook]: the cached archives a removal takes (an eviction, a mirror's retention, a person's deletion) take,
// in the removal's transaction, their versions out of the package lists and every row that neither a stored document nor another archive
// stands for any more (Q-ANS-5390, Q-ANS-14850):
//
//	the documentation of a version   its docs-blob document
//	the announced digest             its version document
//	the upstream's deprecation       the collection document, or another cached version of the collection
//	the facts of a role              a lookup of its owner and name, its own document, or another cached version of the role
//	the README of a role             its content document, or another cached version of the role
//
// The rows of a stored document go with the document (DropDocumentRows), so whichever goes last takes them. What Quader reads from an
// archive itself (the manifest, the changelog, the fragments) hangs on the item in the schema and needs no line here.
func (a remoteAdapter) ItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	collections, roles := a.f.removedArchives(e.Items), removedRoleArchives(e.Items)
	if len(collections)+len(roles) == 0 {
		return nil
	}
	st, err := storeOf(e.Data)
	if err != nil {
		return err
	}
	if err := dropVersions(ctx, e, collections, roles); err != nil {
		return err
	}
	type source struct {
		doc  rows.DocumentKey
		drop func(*rows.RemovedDocuments)
	}
	var sources []source
	stands := func(path string, drop func(*rows.RemovedDocuments)) {
		sources = append(sources, source{doc: rows.DocumentKey{Path: path, Variant: documentVariant}, drop: drop})
	}
	for name, removed := range collections {
		ns, n := split(name)
		stands(CollectionDocumentPath(ns, n), func(d *rows.RemovedDocuments) { d.Collections = append(d.Collections, name) })
		for _, r := range removed {
			k := rows.VersionKey{Name: name, Version: r.version}
			stands(DocsDocumentPath(ns, n, r.version), func(d *rows.RemovedDocuments) { d.Docs = append(d.Docs, k) })
			stands(VersionDocumentPath(ns, n, r.version), func(d *rows.RemovedDocuments) { d.Versions = append(d.Versions, k) })
		}
	}
	var ids []int64
	for name := range roles {
		rid := roleIDOf(name)
		id, err := strconv.ParseInt(rid, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		stands(RoleContentDocumentPath(rid), func(d *rows.RemovedDocuments) { d.Contents = append(d.Contents, id) })
	}
	docs := make([]rows.DocumentKey, len(sources))
	for i, s := range sources {
		docs[i] = s.doc
	}
	stored, err := st.StoredDocuments(ctx, tx, e.Repo.ID, docs)
	if err != nil {
		return err
	}
	var gone rows.RemovedDocuments
	for _, s := range sources {
		if !stored[s.doc] {
			s.drop(&gone)
		}
	}
	if !gone.Empty() {
		if err := st.DropDocuments(ctx, tx, e.Repo.ID, gone); err != nil {
			return err
		}
	}
	return dropRoleFacts(ctx, tx, st, e.Repo.ID, ids)
}

// removedRoleArchives sorts the removed role archives of the event by the role's package.
func removedRoleArchives(items []formats.RemovedItem) map[string][]removedArchive {
	out := map[string][]removedArchive{}
	for _, it := range items {
		t, err := parseTarget(formats.Path{Path: it.Item.Path})
		if err != nil || t.kind != kindRoleArchive {
			continue
		}
		out[RolePackage(t.roleID)] = append(out[RolePackage(t.roleID)], removedArchive{version: t.roleRef, item: it})
	}
	return out
}

// dropVersions removes the generic versions of the removed archives, which the fill of each wrote (CommitFill, commitRole), so that no list
// or page names a version the remote no longer holds; a later fill writes it again. The lock of each package, in the order of the names,
// makes the last of several removals see that the others' versions are gone.
func dropVersions(ctx context.Context, e formats.ItemsEvent, groups ...map[string][]removedArchive) error {
	versions := map[string][]formats.VersionID{}
	for _, g := range groups {
		for name, removed := range g {
			for _, r := range removed {
				if r.item.Version != 0 {
					versions[name] = append(versions[name], r.item.Version)
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, name, name)
		if err != nil {
			return err
		}
		for _, v := range versions[name] {
			if err := e.Packages.TrashOrDeleteVersion(ctx, v, true); err != nil {
				return err
			}
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// lookupPage is the number of stored lookups dropRoleFacts reads at a time.
const lookupPage = 5000

// dropRoleFacts drops the facts of those of the roles the repository holds no version of, no stored document of the role gives and no stored
// lookup names (Q-ANS-14850). A lookup is stored as it was asked, so its owner and name are compared without case, as the upstream compares
// them. Each document found is held against its removal, which takes the facts itself when it comes later.
func dropRoleFacts(ctx context.Context, tx formats.Tx, st Store, repoID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	unheld, err := st.UnheldRoles(ctx, tx, repoID, ids)
	if err != nil || len(unheld) == 0 {
		return err
	}
	fold := func(owner, name string) rows.RoleLookup {
		return rows.RoleLookup{Owner: textfold.Fold(owner), Name: textfold.Fold(name)}
	}
	asked := map[rows.RoleLookup]bool{}
	for _, r := range unheld {
		if r.Listed {
			asked[fold(r.Owner, r.Name)] = true
		}
	}
	document := func(id int64) rows.DocumentKey {
		return rows.DocumentKey{Path: RoleDocumentPath(strconv.FormatInt(id, 10)), Variant: documentVariant}
	}
	docs := make([]rows.DocumentKey, 0, len(unheld))
	for _, r := range unheld {
		docs = append(docs, document(r.ID))
	}
	for after := ""; len(asked) > 0; {
		variants, err := st.StoredVariants(ctx, tx, repoID, RoleLookupDocument, after, lookupPage)
		if err != nil {
			return err
		}
		for _, v := range variants {
			if owner, name, ok := parseLookupVariant(v); ok && asked[fold(owner, name)] {
				docs = append(docs, rows.DocumentKey{Path: RoleLookupDocument, Variant: v})
			}
		}
		if len(variants) < lookupPage {
			break
		}
		after = variants[len(variants)-1]
	}
	stored, err := st.StoredDocuments(ctx, tx, repoID, docs)
	if err != nil {
		return err
	}
	named := map[rows.RoleLookup]bool{}
	for d := range stored {
		if owner, name, ok := parseLookupVariant(d.Variant); ok {
			named[fold(owner, name)] = true
		}
	}
	return st.DropRoleFacts(ctx, tx, repoID, slices.DeleteFunc(unheld, func(r rows.UnheldRole) bool {
		return stored[document(r.ID)] || r.Listed && named[fold(r.Owner, r.Name)]
	}))
}
