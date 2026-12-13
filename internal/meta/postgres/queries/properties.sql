-- Item properties (storage.md R-STOR-020, R-STOR-009; internal/items/properties.go) and the administrator's property sets
-- (R-STOR-021; internal/properties/sets). The properties of an item are item_properties rows, one per key and value (00002); the
-- formats write theirs below their namespace through packages.Writer.SetProperties (packages.sql).

-- name: ReadItemProperties :many
-- The properties of an item, every key or those named (an empty list is every key), in byte order of key and value.
SELECT key, value
  FROM item_properties
 WHERE item_id = sqlc.arg(item_id)::bigint
   AND (cardinality(sqlc.arg(keys)::text[]) = 0 OR key = ANY(sqlc.arg(keys)::text[]))
 ORDER BY key COLLATE "C", value COLLATE "C";

-- name: RemoveItemPropertyKeys :exec
-- Removes the named keys, with all their values, from the items.
DELETE FROM item_properties
 WHERE item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND key = ANY(sqlc.arg(keys)::text[]);

-- name: AddItemPropertyValues :exec
-- Adds every value of a JSON array of {"key","value"} objects to each item (sqlc has no multi-array unnest); a value the item
-- holds already stays once.
INSERT INTO item_properties (item_id, key, value)
SELECT i.id, p ->> 'key', p ->> 'value'
  FROM unnest(sqlc.arg(item_ids)::bigint[]) AS i(id)
 CROSS JOIN jsonb_array_elements(sqlc.arg(props)::text::jsonb) AS p
ON CONFLICT DO NOTHING;

-- name: ItemsOverPropertyValues :many
-- The first item of the list that holds more property values than the bound, with its path and its count: the change that made it
-- so is rolled back (property_values_exceeded).
SELECT p.item_id, i.path, count(*)::bigint AS n
  FROM item_properties p JOIN items i ON i.id = p.item_id AND i.trashed_at IS NULL
 WHERE p.item_id = ANY(sqlc.arg(item_ids)::bigint[])
 GROUP BY p.item_id, i.path
HAVING count(*) > sqlc.arg(bound)::bigint
 ORDER BY i.path COLLATE "C"
 LIMIT 1;

-- name: TouchItemsUpdated :exec
-- A change of properties moves items.updated_at (R-STOR-020) and nothing else: no package's revision, no document.
UPDATE items SET updated_at = now() WHERE id = ANY(sqlc.arg(item_ids)::bigint[]) AND trashed_at IS NULL;

-- name: ListPropertySets :many
-- Every property set with its definitions as a JSON array in the editor's order and its repositories as qualified names.
SELECT s.name, s.description, s.revision, s.created_at, s.updated_at,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('property', e.property, 'valueType', e.value_type,
                                                     'defaultValue', e.default_value, 'allowedValues', to_jsonb(e.allowed_values))
                                  ORDER BY e.position)
                   FROM property_set_entries e WHERE e.set_name = s.name), '[]'::jsonb)::jsonb AS entries,
       COALESCE((SELECT array_agg(p.key || '/' || r.key ORDER BY p.key || '/' || r.key)
                   FROM property_set_repositories a
                   JOIN repositories r ON r.id = a.repo_id
                   JOIN project p ON p.id = r.project_id
                  WHERE a.set_name = s.name), '{}')::text[] AS repositories
  FROM property_sets s
 WHERE (sqlc.arg(name)::text = '' OR s.name = sqlc.arg(name)::text)
   AND (sqlc.arg(repo_id)::bigint = 0 OR EXISTS (
          SELECT 1 FROM property_set_repositories a WHERE a.set_name = s.name AND a.repo_id = sqlc.arg(repo_id)::bigint))
 ORDER BY s.name COLLATE "C";

-- name: InsertPropertySet :execrows
-- updated_by names the actor where it is a principal (the local administrator of a test's stage is none).
INSERT INTO property_sets (name, description, updated_by)
VALUES (sqlc.arg(name)::text, sqlc.arg(description)::text, (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text))
ON CONFLICT (name) DO NOTHING;

-- name: UpdatePropertySet :execrows
-- Replaces a set's description when its revision matches, and raises the revision.
UPDATE property_sets
   SET description = sqlc.arg(description)::text, revision = revision + 1, updated_at = now(),
       updated_by = (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text)
 WHERE name = sqlc.arg(name)::text AND revision = sqlc.arg(revision)::bigint;

-- name: InsertPropertySetEntries :exec
-- The definitions of a set, as a JSON array in the editor's order, after DeletePropertySetEntries removed the ones it had.
INSERT INTO property_set_entries (set_name, position, property, value_type, default_value, allowed_values)
SELECT sqlc.arg(name)::text, (e.ord - 1)::int, e.v ->> 'property', e.v ->> 'valueType', e.v ->> 'defaultValue',
       COALESCE(ARRAY(SELECT jsonb_array_elements_text(e.v -> 'allowedValues')), '{}')
  FROM jsonb_array_elements(sqlc.arg(entries)::text::jsonb) WITH ORDINALITY AS e(v, ord);

-- name: DeletePropertySetEntries :exec
DELETE FROM property_set_entries WHERE set_name = sqlc.arg(name)::text;

-- name: DeletePropertySet :execrows
-- Deletes a set when its revision matches; an assignment that remains refuses it by its foreign key (property_set_in_use).
DELETE FROM property_sets WHERE name = sqlc.arg(name)::text AND revision = sqlc.arg(revision)::bigint;

-- name: PropertySetRepositories :many
-- The repositories a set is assigned to, as qualified names.
SELECT (p.key || '/' || r.key)::text AS repository
  FROM property_set_repositories a
  JOIN repositories r ON r.id = a.repo_id
  JOIN project p ON p.id = r.project_id
 WHERE a.set_name = sqlc.arg(name)::text
 ORDER BY 1;

-- name: RepositoryIDsByQualifiedName :many
-- The IDs of repositories named `<projectKey>/<repoKey>`; a name no repository has is missing from the result.
SELECT r.id, (p.key || '/' || r.key)::text AS repository, r.class
  FROM repositories r JOIN project p ON p.id = r.project_id
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(names)::text[]) AND r.lifecycle = 'active';

-- name: DeletePropertySetRepositories :exec
DELETE FROM property_set_repositories WHERE set_name = sqlc.arg(name)::text;

-- name: InsertPropertySetRepositories :exec
-- The repositories of a set, after DeletePropertySetRepositories removed the ones it had.
INSERT INTO property_set_repositories (set_name, repo_id)
SELECT sqlc.arg(name)::text, unnest(sqlc.arg(repo_ids)::bigint[])
ON CONFLICT DO NOTHING;

-- name: RepositoryPropertySets :many
-- The names of the sets assigned to a repository.
SELECT set_name FROM property_set_repositories WHERE repo_id = sqlc.arg(repo_id)::bigint ORDER BY set_name COLLATE "C";

-- name: DeleteRepositoryPropertySets :exec
DELETE FROM property_set_repositories WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: InsertRepositoryPropertySets :exec
-- The sets of a repository, after DeleteRepositoryPropertySets removed the ones it had.
INSERT INTO property_set_repositories (set_name, repo_id)
SELECT unnest(sqlc.arg(names)::text[]), sqlc.arg(repo_id)::bigint
ON CONFLICT DO NOTHING;

-- name: PropertySetNamesLocked :many
-- The sets of the list that exist, locked for the change of their revision.
SELECT name FROM property_sets WHERE name = ANY(sqlc.arg(names)::text[]) ORDER BY name COLLATE "C" FOR UPDATE;

-- name: RaisePropertySetRevisions :exec
-- An assignment through a repository changes the sets it adds and removes: their revision rises.
UPDATE property_sets SET revision = revision + 1, updated_at = now(), updated_by = (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text)
 WHERE name = ANY(sqlc.arg(names)::text[]);
