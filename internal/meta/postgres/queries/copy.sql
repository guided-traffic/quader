-- The copy and the move of items between repositories (storage.md R-STOR-019, R-STOR-119): the units are read here, the target's
-- rows are inserted on the source's blobs (the guard trigger of 00002 holds each blob live), and every unit runs in a savepoint of
-- its own.

-- name: ListCopyItems :many
-- A keyset batch of the live files and explicit folders at a path and below it, in path order, with the version each file belongs
-- to and that version's upstream mark: the units of a copy are cut from it (Q-STOR-742).
SELECT i.id, i.path, i.kind, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, i.generated,
       COALESCE(i.version_id, 0)::bigint AS version_id, COALESCE(p.name, '')::text AS package,
       COALESCE(v.version, '')::text AS version, COALESCE(v.upstream, false)::boolean AS upstream
  FROM items i
  LEFT JOIN package_versions v ON v.id = i.version_id AND v.trashed_at IS NULL
  LEFT JOIN packages p ON p.id = v.package_id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.trashed_at IS NULL
   AND (i.path = sqlc.arg(path)::text OR (i.path >= sqlc.arg(lo)::text AND (sqlc.arg(hi)::text = '' OR i.path < sqlc.arg(hi)::text)))
   AND (i.kind = 'file' OR i.explicit_folder)
   AND i.path > sqlc.arg(after)::text
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: ListVersionItems :many
-- The live files of a version: the closure of a version whose format names none (R-STOR-119).
SELECT i.id, i.path, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, i.generated
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.version_id = sqlc.arg(version_id)::bigint AND i.kind = 'file'
   AND i.trashed_at IS NULL
 ORDER BY i.path;

-- name: FindCopyVersion :many
-- The live version of a package of a repository by its normalized name and version, with its package's row.
SELECT v.id, v.version, v.display_version, COALESCE(v.lead_item_id, 0)::bigint AS lead_item_id, v.attributes, v.created_at,
       COALESCE(v.created_by::text, '')::text AS created_by, p.id AS package_id, p.name, p.display_name,
       p.attributes AS package_attributes, v.upstream
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
   AND v.trashed_at IS NULL;

-- name: CopyVersionByID :many
-- A live version and its package by the version's id: what the target's format reads of the source's version. upstream is the mark
-- of a version a copy brought out of a remote (R-REPO-023, Q-STOR-810), fetched the one that outlasts a file of the repository's own
-- (vulnerability-scanning.md R-VULN-010); a remote's own rows carry neither.
SELECT v.id, v.version, v.display_version, COALESCE(v.lead_item_id, 0)::bigint AS lead_item_id, v.attributes, v.created_at,
       COALESCE(v.created_by::text, '')::text AS created_by, p.id AS package_id, p.name, p.display_name,
       p.attributes AS package_attributes, v.upstream, v.fetched
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE v.id = sqlc.arg(id)::bigint AND v.trashed_at IS NULL;

-- name: ItemsAtPaths :many
-- The live files of a repository at the paths a format's closure names.
SELECT i.id, i.path, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, i.generated, COALESCE(i.version_id, 0)::bigint AS version_id
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = ANY(sqlc.arg(paths)::text[]) AND i.kind = 'file' AND i.trashed_at IS NULL
 ORDER BY i.path;

-- name: DocumentsAtPaths :many
-- The documents a remote stores at the paths a format's closure names (Q-STOR-36070): cache entries without an item, one the upstream
-- deleted since included, as the remote serves it, each with the state of its stored bytes.
SELECT e.path, e.blob_sha256, b.size, b.content_status
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = ANY(sqlc.arg(paths)::text[]) AND e.variant = '' AND e.kind = 'metadata'
 ORDER BY e.path;

-- name: ShareCopySources :many
-- The source files of a copy's units, read again in the copy's transaction and held FOR SHARE until it ends: a delete of a source waits
-- for the copy, and the copy links the blob the source holds now. has_properties and has_signatures say whether the item has anything for
-- CopyItemProperties and CopySignatureAttachments to copy.
SELECT i.id, i.path, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, COALESCE(i.version_id, 0)::bigint AS version_id,
       EXISTS (SELECT 1 FROM item_properties p WHERE p.item_id = i.id) AS has_properties,
       EXISTS (SELECT 1 FROM signature_attachments a WHERE a.item_id = i.id AND a.repo_id = i.repo_id) AS has_signatures
  FROM items i
 WHERE i.id = ANY(sqlc.arg(ids)::bigint[]) AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
 ORDER BY i.path
   FOR SHARE OF i;

-- name: ShareCopyDocuments :many
-- ShareCopySources for the documents of a remote: a refresh waits for the copy.
SELECT e.path, e.blob_sha256, b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = ANY(sqlc.arg(paths)::text[]) AND e.variant = '' AND e.kind = 'metadata'
 ORDER BY e.path
   FOR SHARE OF e;

-- name: LockMoveSources :many
-- ShareCopySources for a unit of a move, which removes the sources in the same transaction.
SELECT i.id, i.path, i.blob_sha256, COALESCE(i.size, 0)::bigint AS size, COALESCE(i.version_id, 0)::bigint AS version_id,
       EXISTS (SELECT 1 FROM item_properties p WHERE p.item_id = i.id) AS has_properties,
       EXISTS (SELECT 1 FROM signature_attachments a WHERE a.item_id = i.id AND a.repo_id = i.repo_id) AS has_signatures
  FROM items i
 WHERE i.id = ANY(sqlc.arg(ids)::bigint[]) AND i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
 ORDER BY i.path
   FOR UPDATE OF i;

-- name: InsertCopiedFile :many
-- A copied file: a new item row of the target on the source's blob, with the source's media type, declared digests, upstream URL, whether
-- every reader is told it (Q-CUR-93310), and generated mark (a version's generated item, a NuGet PDB, stays Quader's writing in the target); the caller is its creator, now its
-- time (R-STOR-019). A concurrent write that took the path wins, and no row comes back.
INSERT INTO items (repo_id, path, parent_path, name_fold, kind, blob_sha256, size, media_type,
                   declared_sha256, declared_sha512, declared_sha1, declared_md5, upstream_url, upstream_public, generated, created_by, modified_by)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(parent)::text, sqlc.arg(name_fold)::text, 'file',
       s.blob_sha256, s.size, s.media_type, s.declared_sha256, s.declared_sha512, s.declared_sha1, s.declared_md5, s.upstream_url, s.upstream_public, s.generated,
       NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM items s
 WHERE s.id = sqlc.arg(source_id)::bigint
ON CONFLICT (repo_id, path) WHERE trashed_at IS NULL DO NOTHING
RETURNING id;

-- name: InsertCopiedDocument :many
-- InsertCopiedFile for a document a remote stores: the entry's bytes, media type, upstream URL and its openness become an item of the target.
INSERT INTO items (repo_id, path, parent_path, name_fold, kind, blob_sha256, size, media_type, upstream_url, upstream_public, created_by, modified_by)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(parent)::text, sqlc.arg(name_fold)::text, 'file',
       e.blob_sha256, b.size, e.media_type, e.upstream_url, e.upstream_public,
       NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(source_repo_id)::bigint AND e.path = sqlc.arg(source_path)::text AND e.variant = '' AND e.kind = 'metadata'
ON CONFLICT (repo_id, path) WHERE trashed_at IS NULL DO NOTHING
RETURNING id;

-- name: ReplaceWithCopy :execrows
-- An overwrite by a copy: the target's file takes the source's content in place. Its version link ends; the target's format links it
-- again (Q-STOR-741).
UPDATE items t
   SET blob_sha256 = s.blob_sha256, size = s.size, media_type = s.media_type,
       declared_sha256 = s.declared_sha256, declared_sha512 = s.declared_sha512, declared_sha1 = s.declared_sha1,
       declared_md5 = s.declared_md5, upstream_url = s.upstream_url, upstream_public = s.upstream_public, version_id = NULL,
       modified_at = now(), updated_at = now(), modified_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM items s
 WHERE t.id = sqlc.arg(id)::bigint AND s.id = sqlc.arg(source_id)::bigint AND t.trashed_at IS NULL AND s.trashed_at IS NULL;

-- name: ReplaceWithDocument :execrows
-- ReplaceWithCopy for a document a remote stores.
UPDATE items t
   SET blob_sha256 = e.blob_sha256, size = b.size, media_type = e.media_type,
       declared_sha256 = NULL, declared_sha512 = NULL, declared_sha1 = NULL, declared_md5 = NULL, upstream_url = e.upstream_url,
       upstream_public = e.upstream_public, version_id = NULL, modified_at = now(), updated_at = now(), modified_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE t.id = sqlc.arg(id)::bigint AND t.trashed_at IS NULL
   AND e.repo_id = sqlc.arg(source_repo_id)::bigint AND e.path = sqlc.arg(source_path)::text AND e.variant = '' AND e.kind = 'metadata';

-- name: DeleteCopiedProperties :exec
-- The properties of a replaced target item a copy writes again: those outside the reserved namespaces, and those below the kept ones
-- (the format's own namespace in a copy between repositories of the format).
DELETE FROM item_properties
 WHERE item_id = sqlc.arg(item_id)::bigint
   AND (NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(reserved)::text[]) AS r(prefix) WHERE starts_with(key, r.prefix))
        OR EXISTS (SELECT 1 FROM unnest(sqlc.arg(keep)::text[]) AS k(prefix) WHERE starts_with(key, k.prefix)));

-- name: CopyItemProperties :execrows
-- The source's properties onto the target item (R-STOR-019): with user, those outside the reserved namespaces; always those below the
-- kept ones. A format writes the rest of its own namespace.
INSERT INTO item_properties (item_id, key, value)
SELECT sqlc.arg(target_id)::bigint, p.key, p.value
  FROM item_properties p
 WHERE p.item_id = sqlc.arg(source_id)::bigint
   AND ((sqlc.arg(user_keys)::bool
         AND NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(reserved)::text[]) AS r(prefix) WHERE starts_with(p.key, r.prefix)))
        OR EXISTS (SELECT 1 FROM unnest(sqlc.arg(keep)::text[]) AS k(prefix) WHERE starts_with(p.key, k.prefix)))
ON CONFLICT DO NOTHING;

-- name: SavepointCopyUnit :exec
SAVEPOINT copy_unit;

-- name: ReleaseCopyUnit :exec
RELEASE SAVEPOINT copy_unit;

-- name: RollbackCopyUnit :exec
ROLLBACK TO SAVEPOINT copy_unit;

-- name: CopyForgetTrust :execrows
-- Before a copy attaches its sources' signatures in the target (R-STOR-019, Q-STOR-764): the installation's trust rows of the checked
-- ones the target holds no attachment of yet, which the trust step computes again with the projects that reach them then, as
-- SignatureTrustForgetAttached does for a detector's batch, and as there only while a project's anchor is in force (Q-SIG-15300).
DELETE FROM signature_trust t
 USING signature_attachments a, signatures s
 WHERE a.repo_id = sqlc.arg(source_repo_id)::bigint AND a.item_id = ANY(sqlc.arg(source_items)::bigint[])
   AND s.id = a.signature_id AND s.state IN ('valid', 'no_key')
   AND t.signature_id = s.id AND t.project_id IS NULL
   AND NOT EXISTS (SELECT 1 FROM signature_attachments x WHERE x.signature_id = s.id AND x.repo_id = sqlc.arg(target_repo_id)::bigint)
   AND (SELECT st.project_anchors FROM signature_settings st WHERE st.id)
   AND EXISTS (SELECT 1 FROM signature_anchors pa WHERE pa.scope = 'project' AND pa.enabled);

-- name: CopyRecheckMismatch :execrows
-- Before a copy attaches its sources' signatures in the target: those of the scheme sigstore-bundle that a named key refuted and that the
-- target holds no attachment of yet, due again at discovery's priority, as SignatureRecheckMismatchAttached does for a detector's batch
-- (signatures.md R-SIG-012, Q-SIG-95520). Beside them it holds, in id order, every other one the target holds none of, whatever its state,
-- and leaves it as it is: a verdict or a trust row written meanwhile is judged here once it has committed, and one written later, also of a
-- signature made due while the copy is open, waits for the copy and reads its attachments.
WITH held AS (
     SELECT s.id, s.object_sha256, s.due, s.state, s.reason
       FROM signatures s
      WHERE s.id IN (SELECT a.signature_id FROM signature_attachments a
                      WHERE a.repo_id = sqlc.arg(source_repo_id)::bigint AND a.item_id = ANY(sqlc.arg(source_items)::bigint[]))
        AND NOT EXISTS (SELECT 1 FROM signature_attachments x WHERE x.signature_id = s.id AND x.repo_id = sqlc.arg(target_repo_id)::bigint)
      ORDER BY s.id
        FOR NO KEY UPDATE OF s)
UPDATE signatures u SET due = true, priority = 3, attempts = 0, not_before = now()
  FROM held
 WHERE u.id = held.id AND NOT held.due AND held.state = 'invalid' AND held.reason = 'signature_mismatch'
   AND EXISTS (SELECT 1 FROM signature_objects o WHERE o.sha256 = held.object_sha256 AND o.scheme = 'sigstore-bundle');

-- name: CopySignatureAttachments :execrows
-- The signatures of a unit's source items, attached to the target items the copy linked to the same blobs (signatures.md R-SIG-004,
-- Q-STOR-764): the location's path is the target's, the name the target's package where it was the source's, none in a repository without
-- package names. The signatures and their checks are the content's and stay as they are. Quader's own receipt (source issued, role
-- attestation) stays behind: it says where the source received the file, and the target gets its own (R-SIG-053, Q-OCI-57110). npm's
-- registry signature names no repository and goes along.
INSERT INTO signature_attachments (repo_id, signature_id, location, item_id, source, name)
SELECT sqlc.arg(target_repo_id)::bigint, a.signature_id, m.target_path || substr(a.location, length(m.source_path) + 1), m.target_item,
       a.source,
       CASE WHEN sqlc.arg(target_name)::text = '' THEN NULL
            WHEN a.name = sqlc.arg(source_name)::text THEN sqlc.arg(target_name)::text
            ELSE a.name END
  FROM (SELECT unnest(sqlc.arg(source_items)::bigint[]) AS source_item, unnest(sqlc.arg(source_paths)::text[]) AS source_path,
               unnest(sqlc.arg(target_items)::bigint[]) AS target_item, unnest(sqlc.arg(target_paths)::text[]) AS target_path) AS m
  JOIN signature_attachments a ON a.repo_id = sqlc.arg(source_repo_id)::bigint AND a.item_id = m.source_item
                                AND (a.location = m.source_path OR starts_with(a.location, m.source_path || '#'))
 WHERE a.source <> 'issued'
    OR NOT EXISTS (SELECT 1 FROM signatures s WHERE s.id = a.signature_id AND s.role = 'attestation')
ON CONFLICT (repo_id, signature_id, location) DO NOTHING;
