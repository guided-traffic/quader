package items

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The properties of items (storage.md R-STOR-020, R-STOR-009): the rows of item_properties, one per key and value. A client's change
// moves items.updated_at and nothing else: no package's revision and no format's document, unlike the formats' own writes below
// their namespace (packages.Writer.SetProperties). The decisions are the generic layer's (internal/files); the store checks the
// bounds, writes the rows and the event in one transaction.

// The defaults of storage.properties, for a store whose configuration leaves them zero.
const (
	defaultMaxValuesPerItem  = 1000
	defaultMaxRecursiveItems = 100_000
)

// auditValuesBound is the size of the data of artifact.properties_changed past which each key keeps only its first values in the
// event and the event says truncated: a merge patch of a megabyte must not fail its write on the audit row's bound.
const auditValuesBound = 256 << 10

func (s *Store) maxValuesPerItem() int64 {
	if n := s.cfg.Properties.MaxValuesPerItem; n > 0 {
		return int64(n)
	}
	return defaultMaxValuesPerItem
}

func (s *Store) maxRecursiveItems() int64 {
	if n := s.cfg.Properties.MaxRecursiveItems; n > 0 {
		return int64(n)
	}
	return defaultMaxRecursiveItems
}

// Properties reads the properties of an item, every key or those named, in byte order of key and value.
func (s *Store) Properties(ctx context.Context, itemID int64, keys []string) (properties.Set, error) {
	out := properties.Set{}
	err := s.read(ctx, func(qs *q.Queries) error {
		if keys == nil {
			keys = []string{}
		}
		rows, err := qs.ReadItemProperties(ctx, q.ReadItemPropertiesParams{ItemID: itemID, Keys: keys})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out[r.Key] = append(out[r.Key], r.Value)
		}
		return nil
	})
	return out, err
}

// PropertyChange is one client's write of properties: the item at Path and, with Recursive, every item below it.
type PropertyChange struct {
	Repo      repository.Repository
	Path      string
	Recursive bool
	Change    properties.Change
	Actor     audit.Actor
	Source    audit.Source
	Endpoint  string
	// Check is asked with the paths of the items the change writes, 1,000 at a time, in its transaction and before anything changes:
	// the generic layer decides annotate on each. An error stops the change with nothing written.
	Check func(ctx context.Context, paths []string) error
	// Extra runs in the transaction after Check: the generic layer records the allowed write.
	Extra func(ctx context.Context, tx meta.Tx) error
}

// ChangeProperties writes a client's change of properties (R-STOR-020) in one transaction: the item at the path, or with Recursive the
// item and every item below it, each decided by Check first. A path with no live item is errs.NotFound; an item Quader generates
// is never annotated by a client (409 generated_item), and a recursive change leaves the generated items below the path as they
// are. A subtree of more items than storage.properties.max_recursive_items is refused before a row is read (422
// property_subtree_too_large), and an item that would hold more values than storage.properties.max_values_per_item rolls the
// change back (422 property_values_exceeded). It returns the number of items changed.
func (s *Store) ChangeProperties(ctx context.Context, spec PropertyChange) (int, error) {
	if spec.Path == "" {
		return 0, rootHasNoProperties()
	}
	repo := RepoOf(spec.Repo)
	bound := s.maxRecursiveItems()
	if spec.Recursive {
		lo, hi := subtreeBounds(spec.Path)
		var count int64
		if err := s.read(ctx, func(qs *q.Queries) (err error) {
			count, err = qs.CountSubtree(ctx, q.CountSubtreeParams{RepoID: repo.ID, Path: spec.Path, Lo: lo, Hi: hi})
			return err
		}); err != nil {
			return 0, err
		}
		if count > bound {
			return 0, subtreeTooLarge(count, bound)
		}
	}
	var changed int
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := s.propertyRows(ctx, qs, repo.ID, spec.Path, spec.Recursive, bound)
		if err != nil {
			return err
		}
		if err := checkRows(ctx, spec.Check, rows); err != nil {
			return err
		}
		if spec.Extra != nil {
			if err := spec.Extra(ctx, tx); err != nil {
				return err
			}
		}
		ids := make([]int64, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		if err := s.writeProperties(ctx, qs, ids, spec.Change); err != nil {
			return err
		}
		changed = len(ids)
		return s.recordPropertiesChanged(ctx, tx, repo.Name, propertiesEvent{
			path: spec.Path, recursive: spec.Recursive, items: len(ids), change: spec.Change,
			actor: spec.Actor, source: spec.Source, endpoint: spec.Endpoint,
		})
	})
	if err != nil {
		return 0, err
	}
	return changed, nil
}

// PropertiesReach is how many items a recursive change of properties writes.
type PropertiesReach struct {
	// Items is the item at the path and every item below it that the change writes; the bound where TooMany.
	Items int64
	// Limit is the most items one change writes (storage.properties.max_recursive_items).
	Limit int64
	// TooMany says that more items than Limit are at the path and below it: the change is refused.
	TooMany bool
}

// PropertiesReach counts what ChangeProperties with Recursive would write at the path now (Q-STOR-51501), with the change's rows and its
// check. The count of a subtree past the bound stops one past it, and none of its rows is read or checked.
func (s *Store) PropertiesReach(ctx context.Context, repo RepoRef, path string, check func(ctx context.Context, paths []string) error) (PropertiesReach, error) {
	if path == "" {
		return PropertiesReach{}, rootHasNoProperties()
	}
	out := PropertiesReach{Limit: s.maxRecursiveItems()}
	var rows []subtreeRow
	err := s.read(ctx, func(qs *q.Queries) error {
		lo, hi := subtreeBounds(path)
		n, err := qs.CountSubtreeUpTo(ctx, q.CountSubtreeUpToParams{RepoID: repo.ID, Path: path, Lo: lo, Hi: hi, UpTo: out.Limit + 1})
		if err != nil {
			return err
		}
		if n > out.Limit {
			out.Items, out.TooMany = out.Limit, true
			return nil
		}
		rows, err = s.propertyRows(ctx, qs, repo.ID, path, true, out.Limit)
		return err
	})
	if err != nil || out.TooMany {
		return out, err
	}
	if err := checkRows(ctx, check, rows); err != nil {
		return PropertiesReach{}, err
	}
	out.Items = int64(len(rows))
	return out, nil
}

// propertyRows reads the items a change writes, in path order, in the change's transaction: the item at the path, locked against a
// concurrent write of it, or the subtree without its generated items.
func (s *Store) propertyRows(ctx context.Context, qs *q.Queries, rid int64, path string, recursive bool, bound int64) ([]subtreeRow, error) {
	if !recursive {
		rows, err := qs.LockLiveItem(ctx, q.LockLiveItemParams{RepoID: rid, Path: path})
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, errs.E(errs.NotFound, errs.CodeNotFound, "No file or folder is at the path.")
		}
		if rows[0].Generated {
			return nil, GeneratedItem()
		}
		return []subtreeRow{{ID: rows[0].ID, Path: path, Kind: rows[0].Kind}}, nil
	}
	all, err := subtree(ctx, qs, rid, path, false)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 || all[0].Path != path {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "No file or folder is at the path.")
	}
	if all[0].Generated {
		return nil, GeneratedItem()
	}
	if int64(len(all)) > bound { // the subtree grew between the count and the transaction
		return nil, subtreeTooLarge(int64(len(all)), bound)
	}
	rows := all[:0]
	for _, r := range all {
		if !r.Generated {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

// writeProperties applies a change to the items: the keys it names lose their values, the keys it sets get theirs, and an item past
// the bound of values rolls the transaction back.
func (s *Store) writeProperties(ctx context.Context, qs *q.Queries, ids []int64, ch properties.Change) error {
	if len(ids) == 0 || ch.Empty() {
		return nil
	}
	if err := qs.RemoveItemPropertyKeys(ctx, q.RemoveItemPropertyKeysParams{ItemIds: ids, Keys: ch.Keys()}); err != nil {
		return err
	}
	if len(ch.Set) > 0 {
		type kv struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}
		var pairs []kv
		for _, k := range ch.Set.Keys() {
			for _, v := range ch.Set[k] {
				pairs = append(pairs, kv{k, v})
			}
		}
		raw, err := json.Marshal(pairs)
		if err != nil {
			return err
		}
		if err := qs.AddItemPropertyValues(ctx, q.AddItemPropertyValuesParams{ItemIds: ids, Props: string(raw)}); err != nil {
			return err
		}
		over, err := qs.ItemsOverPropertyValues(ctx, q.ItemsOverPropertyValuesParams{ItemIds: ids, Bound: s.maxValuesPerItem()})
		if err != nil {
			return err
		}
		if len(over) > 0 {
			return errs.E(errs.Unprocessable, errs.CodePropertyValuesExceeded,
				fmt.Sprintf("The item %s would hold %d property values, more than storage.properties.max_values_per_item (%d); nothing changed.",
					over[0].Path, over[0].N, s.maxValuesPerItem()),
				errs.WithExtension("path", over[0].Path), errs.WithExtension("limit", s.maxValuesPerItem()))
		}
	}
	return qs.TouchItemsUpdated(ctx, ids)
}

// propertiesEvent is what artifact.properties_changed records.
type propertiesEvent struct {
	path      string
	recursive bool
	items     int
	change    properties.Change
	deploy    bool
	actor     audit.Actor
	source    audit.Source
	endpoint  string
}

func (s *Store) recordPropertiesChanged(ctx context.Context, tx meta.Tx, repoKey qname.Repo, ev propertiesEvent) error {
	set, truncated := auditValues(ev.change.Set)
	removed := ev.change.Remove
	if len(removed) > auditListBound {
		removed, truncated = removed[:auditListBound], true
	}
	if removed == nil {
		removed = []string{}
	}
	details := map[string]any{"path": ev.path, "recursive": ev.recursive, "items": ev.items, "set": set, "removed": removed}
	if ev.deploy {
		details["deploy"] = true
	}
	if truncated {
		details["truncated"] = true
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventArtifactPropertiesChanged, Actor: ev.actor, Outcome: audit.Success, Source: ev.source, Endpoint: ev.endpoint,
		Subject: audit.Subject{Kind: "repository", Name: repoKey.String()}, Repository: repoKey.String(), Project: repoKey.Project,
		Path: ev.path, Details: raw,
	})
}

// auditListBound is the most entries a list of an event's data holds (R-OPS-014: every array of a data schema is bounded by 1,000).
const auditListBound = 1000

// auditValues is a set as an event's data shows it: its first 1,000 keys in byte order with their first 1,000 values, and each key
// its first ten values once the whole would pass auditValuesBound; truncated says that it shows less than the set.
func auditValues(set properties.Set) (properties.Set, bool) {
	out, truncated := properties.Set{}, false
	keys := set.Keys()
	if len(keys) > auditListBound {
		keys, truncated = keys[:auditListBound], true
	}
	size := 0
	for _, k := range keys {
		vs := set[k]
		if len(vs) > auditListBound {
			vs, truncated = vs[:auditListBound], true
		}
		out[k] = vs
		for _, v := range vs {
			size += len(k) + len(v) + 8
		}
	}
	if size > auditValuesBound {
		for k, vs := range out {
			out[k] = vs[:min(len(vs), 10)]
		}
		truncated = true
	}
	return out, truncated
}

func rootHasNoProperties() error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root has no properties; name a file or a folder.")
}

func subtreeTooLarge(count, bound int64) error {
	return errs.E(errs.Unprocessable, errs.CodePropertySubtreeTooLarge,
		"The path and the items below it are "+strconv.FormatInt(count, 10)+" items, more than storage.properties.max_recursive_items ("+
			strconv.FormatInt(bound, 10)+") allows in one change; nothing changed. Change a folder further down.",
		errs.WithExtension("items", count), errs.WithExtension("limit", bound))
}

// deployProperties writes the properties a deploy carries to its file, in the commit transaction (R-STOR-009). For an identical file,
// whose row the commit does not change and for which no artifact.deployed is written, the write is recorded as
// artifact.properties_changed with deploy true.
func (s *Store) deployProperties(ctx context.Context, tx meta.Tx, qs *q.Queries, repo RepoRef, spec CommitSpec, ref Ref, identical bool) error {
	if len(spec.Properties) == 0 || spec.Origin != OriginUpload {
		return nil
	}
	ch := properties.Change{Set: spec.Properties}
	if err := s.writeProperties(ctx, qs, []int64{ref.ID}, ch); err != nil {
		return err
	}
	if !identical {
		return nil
	}
	return s.recordPropertiesChanged(ctx, tx, repo.Name, propertiesEvent{
		path: spec.Path.Path, items: 1, change: ch, deploy: true, actor: spec.Actor, source: spec.Source, endpoint: spec.Endpoint,
	})
}
