-- name: TerraformPutVersion :execrows
-- The row of a module version with its README, NULL for none, and the interface its root's .tf files declare, NULL for none (R-TF-022,
-- Q-TF-90); a row the reindex finds again keeps its publisher and time. It counts a row only where it wrote one, so an unchanged reindex
-- raises no revision.
INSERT INTO tf_versions AS v (repo_id, name, version, kind, sort_key, published_by, published_at, readme, readme_file, interface)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at), NULLIF(sqlc.arg(readme)::text, ''), NULLIF(sqlc.arg(readme_file)::text, ''),
        sqlc.narg(interface)::jsonb)
ON CONFLICT (repo_id, name, version) DO UPDATE SET kind = EXCLUDED.kind, sort_key = EXCLUDED.sort_key, readme = EXCLUDED.readme,
                                                   readme_file = EXCLUDED.readme_file, interface = EXCLUDED.interface
 WHERE (v.kind, v.sort_key, v.readme, v.readme_file, v.interface)
       IS DISTINCT FROM (EXCLUDED.kind, EXCLUDED.sort_key, EXCLUDED.readme, EXCLUDED.readme_file, EXCLUDED.interface);

-- name: TerraformPutFile :execrows
-- The row of a stored file of a version, counted only where it was written.
INSERT INTO tf_files AS f (repo_id, name, version, file, item_id, sha256, size)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(file)::text, sqlc.arg(item_id)::bigint,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint)
ON CONFLICT (repo_id, name, version, file) DO UPDATE SET item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size
 WHERE (f.item_id, f.sha256, f.size) IS DISTINCT FROM (EXCLUDED.item_id, EXCLUDED.sha256, EXCLUDED.size);

-- name: TerraformTombstone :exec
-- The number of a removed version, never accepted again (R-TF-003); a tombstone that exists stays as it is.
INSERT INTO tf_tombstones (repo_id, name, version, kind, sha256, deleted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(kind)::text, sqlc.arg(sha256)::bytea,
        sqlc.arg(deleted_by)::text)
ON CONFLICT (repo_id, name, version) DO NOTHING;

-- name: TerraformDeleteVersion :exec
-- The row of a version that left the repository; its files' rows go with it.
DELETE FROM tf_versions WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: TerraformTombstoned :one
SELECT EXISTS (
    SELECT 1 FROM tf_tombstones
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
)::boolean AS tombstoned;

-- name: TerraformClearTombstone :exec
DELETE FROM tf_tombstones WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: TerraformViewRows :many
-- The rows of the generic versions the package screens ask about, one row per file: a provider version's protocols and signing key,
-- each zip's h1: hash, which its details show (R-TF-013), and the head of its documentation set (R-TF-023). The signing key is the one
-- the download answer names: the primary key when a stored signature of it exists, else the publish's (R-TF-021). A module's README is
-- named always and its text read only when asked for (R-TF-022): a list never carries it; its views are named, in the order of their
-- paths, only when asked for, each with its README's file name ('' for none) and never its text (Q-TF-88); the root's interface
-- (Q-TF-90) and the provisioners of the submodules (not of the examples) only with the views. A file whose item carries the property unencrypted_key ("true") came over HTTP without TLS (Q-TF-109).
SELECT pv.id AS version_id, v.repo_id, v.name, v.version, v.kind, v.sort_key, v.published_by, v.published_at,
       v.protocols, (v.readme IS NOT NULL)::boolean AS has_readme, COALESCE(v.readme_file, '')::text AS readme_file,
       CASE WHEN sqlc.arg(readme)::boolean THEN COALESCE(v.readme, '') ELSE '' END::text AS readme,
       COALESCE((SELECT k.fingerprint FROM tf_signing_keys k
                   JOIN tf_signatures s ON s.repo_id = k.repo_id AND s.fingerprint = k.fingerprint
                  WHERE k.repo_id = v.repo_id AND k.state = 'primary' AND s.name = v.name AND s.version = v.version),
                v.signed_by, '')::text AS signed_by,
       f.file, f.item_id, f.sha256, f.size, COALESCE(f.h1, '')::text AS h1,
       EXISTS (SELECT 1 FROM item_properties ip
                WHERE ip.item_id = f.item_id AND ip.key = sqlc.arg(unencrypted_key)::text AND ip.value = 'true')::boolean AS unencrypted_source,
       COALESCE(d.source, '')::text AS docs_source, COALESCE(d.pages, 0)::int AS docs_pages, COALESCE(d.listed, 0)::int AS docs_listed,
       CASE WHEN sqlc.arg(views)::boolean THEN
         COALESCE((SELECT array_agg(mv.path ORDER BY mv.path) FROM tf_module_views mv
                    WHERE mv.repo_id = v.repo_id AND mv.name = v.name AND mv.version = v.version), '{}')
       ELSE '{}' END::text[] AS view_paths,
       CASE WHEN sqlc.arg(views)::boolean THEN
         COALESCE((SELECT array_agg(COALESCE(mv.readme_file, '') ORDER BY mv.path) FROM tf_module_views mv
                    WHERE mv.repo_id = v.repo_id AND mv.name = v.name AND mv.version = v.version), '{}')
       ELSE '{}' END::text[] AS view_readme_files,
       (CASE WHEN sqlc.arg(views)::boolean THEN v.interface END)::jsonb AS interface,
       CASE WHEN sqlc.arg(views)::boolean THEN
         COALESCE((SELECT array_agg(DISTINCT p.name) FROM tf_module_views mv
                    CROSS JOIN LATERAL jsonb_array_elements_text(mv.interface -> 'provisioners') AS p(name)
                    WHERE mv.repo_id = v.repo_id AND mv.name = v.name AND mv.version = v.version AND starts_with(mv.path, 'modules/')), '{}')
       ELSE '{}' END::text[] AS submodule_provisioners
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN tf_versions v ON v.repo_id = pk.repo_id AND v.name = pk.name AND v.version = pv.version
  JOIN tf_files f ON f.repo_id = v.repo_id AND f.name = v.name AND f.version = v.version
  LEFT JOIN tf_doc_sets d ON d.repo_id = v.repo_id AND d.name = v.name AND d.version = v.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY pv.id, f.file;

-- name: TerraformModuleView :many
-- One view of a module version with its README's text and its interface (R-TF-022, Q-TF-88, Q-TF-90); no row for a version without
-- that view.
SELECT mv.path, COALESCE(mv.readme_file, '')::text AS readme_file, COALESCE(mv.readme, '')::text AS readme, mv.interface
  FROM tf_module_views mv
 WHERE mv.repo_id = sqlc.arg(repo_id)::bigint AND mv.name = sqlc.arg(name)::text AND mv.version = sqlc.arg(version)::text
   AND mv.path = sqlc.arg(path)::text;

-- name: TerraformPutView :execrows
-- The row of a view of a module version (Q-TF-88), counted only where it was written, so an unchanged reindex raises no revision.
INSERT INTO tf_module_views AS mv (repo_id, name, version, path, readme, readme_file, interface)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(path)::text,
        NULLIF(sqlc.arg(readme)::text, ''), NULLIF(sqlc.arg(readme_file)::text, ''), sqlc.narg(interface)::jsonb)
ON CONFLICT (repo_id, name, version, path) DO UPDATE SET readme = EXCLUDED.readme, readme_file = EXCLUDED.readme_file,
                                                         interface = EXCLUDED.interface
 WHERE (mv.readme, mv.readme_file, mv.interface) IS DISTINCT FROM (EXCLUDED.readme, EXCLUDED.readme_file, EXCLUDED.interface);

-- name: TerraformDeleteViewsBut :execrows
-- The views of a module version its archive no longer documents (Q-TF-88).
DELETE FROM tf_module_views
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND NOT (path = ANY(sqlc.arg(keep)::text[]));

-- name: TerraformStored :many
-- The versions of a package a repository serves, newest first by the time they were published: a file of each is live, and no
-- tombstone withholds it.
SELECT v.version
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text
   AND NOT EXISTS (SELECT 1 FROM tf_tombstones t WHERE t.repo_id = v.repo_id AND t.name = v.name AND t.version = v.version)
   AND EXISTS (SELECT 1 FROM tf_files f JOIN items i ON i.id = f.item_id
                WHERE f.repo_id = v.repo_id AND f.name = v.name AND f.version = v.version AND i.trashed_at IS NULL)
 ORDER BY v.published_at DESC, v.sort_key DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformReindexRepository :many
-- The class of the Terraform repository a reindex job names; a job about any other repository finds nothing.
SELECT r.class::text AS class
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'terraform';

-- name: TerraformArchivesAfter :many
-- The live module archives of a local repository after a path, in path order, with the item's digest, size and author (the reindex,
-- R-TF-011). The trash can's items are not.
SELECT i.id AS item_id, i.path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.created_by::text, '00000000-0000-0000-0000-000000000000')::text AS created_by, i.created_at
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
   AND i.path LIKE 'modules/%/archive.%' AND i.path > sqlc.arg(after)::text
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformBumpPackage :execrows
-- Raises the revision of a package whose rows the reindex changed, so the documents' validators change.
UPDATE packages SET rev_seq = rev_seq + 1 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: TerraformPutProviderVersion :execrows
-- The row of a provider version with its protocols and the key that signed its SHA256SUMS (R-TF-006, R-TF-008); each file of the
-- publish writes it again with the same values, which changes nothing.
INSERT INTO tf_versions AS v (repo_id, name, version, kind, sort_key, published_by, published_at, protocols, signed_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, 'provider', sqlc.arg(sort_key)::bytea,
        sqlc.arg(published_by)::text, sqlc.arg(published_at), sqlc.arg(protocols)::text[], sqlc.arg(signed_by)::text)
ON CONFLICT (repo_id, name, version) DO UPDATE SET sort_key = EXCLUDED.sort_key, protocols = EXCLUDED.protocols,
                                                   signed_by = EXCLUDED.signed_by
 WHERE (v.sort_key, v.protocols, v.signed_by) IS DISTINCT FROM (EXCLUDED.sort_key, EXCLUDED.protocols, EXCLUDED.signed_by);

-- name: TerraformPutProviderFile :execrows
-- The row of a stored file of a provider version, with the h1: hash of a zip, empty for any other file.
INSERT INTO tf_files AS f (repo_id, name, version, file, item_id, sha256, size, h1)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(file)::text, sqlc.arg(item_id)::bigint,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, NULLIF(sqlc.arg(h1)::text, ''))
ON CONFLICT (repo_id, name, version, file) DO UPDATE SET item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
                                                        h1 = EXCLUDED.h1
 WHERE (f.item_id, f.sha256, f.size, f.h1) IS DISTINCT FROM (EXCLUDED.item_id, EXCLUDED.sha256, EXCLUDED.size, EXCLUDED.h1);

-- name: TerraformNowText :one
-- The transaction's time, to the second as RFC 3339 text: a generated key is created one hour before it.
SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text AS now;

-- name: TerraformRepoRef :many
-- The repository a key belongs to: its reference "<project>/<key>" and its project. No row for an unknown id.
SELECT r.id, p.key::text AS project, (p.key || '/' || r.key)::text AS ref
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: TerraformInsertKey :exec
-- A generated or imported key (R-TF-008, R-TF-021); private_key is the sealed secret.
INSERT INTO tf_signing_keys (id, repo_id, fingerprint, algorithm, bits, key_created, state, origin, public_key, private_key, created_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(fingerprint)::text, sqlc.arg(algorithm)::smallint,
        sqlc.arg(bits)::int, sqlc.arg(key_created)::text::timestamptz, sqlc.arg(state)::text, sqlc.arg(origin)::text,
        sqlc.arg(public_key)::text, sqlc.arg(private_key)::text, NULLIF(sqlc.arg(created_by)::text, '')::uuid);

-- name: TerraformSigningKeySecrets :many
-- The sealed keys that sign, with their row ids, the AAD they were sealed under: the primary first, then the next key of a rotation
-- (R-TF-008, R-TF-021). No row without a key.
SELECT k.id::text AS id, k.fingerprint, k.state, COALESCE(k.private_key, '')::text AS private_key
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.state IN ('primary', 'next')
 ORDER BY (k.state = 'primary') DESC;

-- name: TerraformShareSigners :many
-- The fingerprints of the keys that sign, the primary first, share-locked: a publish's commit holds them against a promotion or a
-- retirement until it has stored the signatures its keys made (R-TF-021).
SELECT k.fingerprint
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.state IN ('primary', 'next')
 ORDER BY (k.state = 'primary') DESC
   FOR SHARE;

-- name: TerraformLockKeys :many
-- The keys of a repository that are not retired, locked for a change of their states (R-TF-021): a creation, a promotion and a
-- retirement of one repository run one after the other, and a publish's commit waits for them.
SELECT k.id::text AS id, k.fingerprint, k.state
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint AND k.state <> 'retired'
 ORDER BY k.id
   FOR UPDATE;

-- name: TerraformFingerprintKnown :one
-- Whether a key is known to any Terraform repository in any state: a key is imported once, so a retired one never comes back.
SELECT EXISTS (SELECT 1 FROM tf_signing_keys WHERE fingerprint = sqlc.arg(fingerprint)::text)::boolean AS known;

-- name: TerraformRetireKey :execrows
-- A key leaves the signing (R-TF-021): its private key is erased, its public half stays for the versions it signed.
UPDATE tf_signing_keys
   SET state = 'retired', private_key = NULL, retired_at = now(), retired_by = NULLIF(sqlc.arg(retired_by)::text, '')::uuid
 WHERE id = sqlc.arg(id)::text::uuid AND state <> 'retired';

-- name: TerraformPromoteKey :execrows
UPDATE tf_signing_keys SET state = 'primary', promoted_at = now() WHERE id = sqlc.arg(id)::text::uuid AND state = 'next';

-- name: TerraformKeys :many
-- The keys of a repository without their private part, the primary first, then the next key (the management read, R-TF-008), each with
-- the number of the provider versions it has not signed while it is the next key.
SELECT k.fingerprint, k.algorithm::int AS algorithm, k.bits, to_char(k.key_created AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text AS key_created,
       k.state, k.origin, k.public_key, to_char(k.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS created_at,
       COALESCE(to_char(k.promoted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS promoted_at,
       COALESCE(to_char(k.retired_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS retired_at
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY CASE k.state WHEN 'primary' THEN 0 WHEN 'next' THEN 1 ELSE 2 END, k.key_created DESC, k.fingerprint;

-- name: TerraformPublicKeys :many
-- Every key of a repository with its armored public key, retired ones included: the reindex verifies a stored signature with them.
SELECT k.fingerprint, k.public_key FROM tf_signing_keys k WHERE k.repo_id = sqlc.arg(repo_id)::bigint ORDER BY k.fingerprint;

-- name: TerraformServedKey :many
-- The key a provider version's download answer names (R-TF-021, Q-TF-55): the primary key when tf_signatures holds its signature of the
-- version, else the key that signed the version at its publish or its copy, which a retired key's public half still names; stored says
-- that key's signature is a row, as every signature of a copied version is (Q-TF-84). At most one row.
SELECT k.fingerprint, k.public_key,
       EXISTS (SELECT 1 FROM tf_signatures s
                WHERE s.repo_id = k.repo_id AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
                  AND s.fingerprint = k.fingerprint)::boolean AS stored
  FROM tf_signing_keys k
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint
   AND (k.fingerprint = sqlc.arg(signed_by)::text
        OR (k.state = 'primary' AND EXISTS (
            SELECT 1 FROM tf_signatures s
             WHERE s.repo_id = k.repo_id AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
               AND s.fingerprint = k.fingerprint)))
 ORDER BY (k.fingerprint = sqlc.arg(signed_by)::text) ASC
 LIMIT 1;

-- name: TerraformStoredSignature :many
-- A stored signature of a version's SHA256SUMS by the key whose 64-bit ID ends its fingerprint, while no tombstone withholds the version.
SELECT s.signature
  FROM tf_signatures s
 WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
   AND right(s.fingerprint, 16) = sqlc.arg(key_id)::text
   AND NOT EXISTS (SELECT 1 FROM tf_tombstones t WHERE t.repo_id = s.repo_id AND t.name = s.name AND t.version = s.version);

-- name: TerraformPutSignature :execrows
-- A signature of a version's SHA256SUMS by a key beside the publish's own (R-TF-021); one that exists stays as it is.
INSERT INTO tf_signatures (repo_id, name, version, fingerprint, signature)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(fingerprint)::text, sqlc.arg(signature)::bytea)
ON CONFLICT (repo_id, name, version, fingerprint) DO NOTHING;

-- name: TerraformDeleteSignaturesBut :execrows
-- The stored signatures of every key of a repository but one: a promotion keeps those of the new primary key, and the signature of the
-- key a copied version names as its signer, which is that version's only signature while it waits in the trash (Q-TF-84).
DELETE FROM tf_signatures s
 WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.fingerprint <> sqlc.arg(keep)::text
   AND NOT EXISTS (SELECT 1 FROM tf_versions v
                    WHERE v.repo_id = s.repo_id AND v.name = s.name AND v.version = s.version AND v.signed_by = s.fingerprint);

-- name: TerraformDeleteKeySignatures :execrows
-- The stored signatures of one key: the retirement of the next key takes them with it.
DELETE FROM tf_signatures WHERE repo_id = sqlc.arg(repo_id)::bigint AND fingerprint = sqlc.arg(fingerprint)::text;

-- name: TerraformUnsignedCount :one
-- The provider versions a repository serves that the key has not signed: neither the publish's signature nor a stored one is the key's
-- (R-TF-021). A tombstoned version is not served; its rows wait in the trash.
SELECT count(*)::bigint AS unsigned
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.kind = 'provider' AND v.signed_by <> sqlc.arg(fingerprint)::text
   AND NOT EXISTS (SELECT 1 FROM tf_tombstones t WHERE t.repo_id = v.repo_id AND t.name = v.name AND t.version = v.version)
   AND NOT EXISTS (SELECT 1 FROM tf_signatures s
                    WHERE s.repo_id = v.repo_id AND s.name = v.name AND s.version = v.version AND s.fingerprint = sqlc.arg(fingerprint)::text);

-- name: TerraformUnsignedAfter :many
-- The provider versions the key has not signed after a cursor of package and version, in that order: the walk of the job
-- terraform-resign (R-TF-021).
SELECT v.name, v.version
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.kind = 'provider' AND v.signed_by <> sqlc.arg(fingerprint)::text
   AND (v.name, v.version) > (sqlc.arg(after_name)::text, sqlc.arg(after_version)::text)
   AND NOT EXISTS (SELECT 1 FROM tf_tombstones t WHERE t.repo_id = v.repo_id AND t.name = v.name AND t.version = v.version)
   AND NOT EXISTS (SELECT 1 FROM tf_signatures s
                    WHERE s.repo_id = v.repo_id AND s.name = v.name AND s.version = v.version AND s.fingerprint = sqlc.arg(fingerprint)::text)
 ORDER BY v.name, v.version
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformVersionFiles :many
-- The stored files of one version with their digests, by name.
SELECT f.file, f.sha256 FROM tf_files f
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name = sqlc.arg(name)::text AND f.version = sqlc.arg(version)::text
 ORDER BY f.file;

-- name: TerraformProviderItemsAfter :many
-- The live files of the provider versions of a local repository after a path, in path order, with the item's digest, size, author and
-- the h1: hash the publish recorded as its property: the reindex of the providers (R-TF-011). The trash can's items are not.
SELECT i.id AS item_id, i.path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.created_by::text, '00000000-0000-0000-0000-000000000000')::text AS created_by, i.created_at,
       COALESCE((SELECT p.value FROM item_properties p WHERE p.item_id = i.id AND p.key = 'terraform.h1' LIMIT 1), '')::text AS h1
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
   AND i.path LIKE 'providers/%' AND i.path > sqlc.arg(after)::text
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: ListSealedTerraformKeysAfter :many
-- The sealed private keys after an id, in id order: the walk of secrets-reencrypt over tf_signing_keys.private_key (R-ARCH-021). The
-- rows of a batch are locked, so a concurrent change of a key waits.
SELECT k.id::text AS id, k.private_key::text AS private_key
  FROM tf_signing_keys k
 WHERE k.private_key IS NOT NULL AND k.id::text > sqlc.arg(after_id)::text
 ORDER BY k.id::text
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: UpdateSealedTerraformKey :exec
UPDATE tf_signing_keys SET private_key = sqlc.arg(sealed)::text WHERE id = sqlc.arg(id)::text::uuid;

-- name: TerraformDeleteDocSet :exec
-- The documentation set of a provider version, with its pages, before the set that replaces it (R-TF-023).
DELETE FROM tf_doc_sets WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: TerraformPutDocSet :exec
INSERT INTO tf_doc_sets (repo_id, name, version, source, pages, ignored, listed, license, license_url)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(source)::text, sqlc.arg(pages)::int,
        sqlc.arg(ignored)::int, sqlc.arg(listed)::int, sqlc.arg(license)::text, sqlc.arg(license_url)::text);

-- name: TerraformStartRegistryDocSet :exec
-- The head of a set a remote fetches from its upstream (R-TF-024, Q-TF-96): written before its first page, or brought up to date by a
-- later run with what the upstream lists now; the pages it holds stay. listed is the index's count less the pages of not_served, the
-- pages the upstream did not serve that the index still lists (Q-TF-117), so a later run's listed is as low as the last run left it. A
-- version without a row writes nothing (the foreign key's refusal is the caller's sign that the version is gone).
INSERT INTO tf_doc_sets (repo_id, name, version, source, pages, ignored, listed, license, license_url, not_served)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, 'registry', 0, sqlc.arg(ignored)::int,
        sqlc.arg(listed)::int, sqlc.arg(license)::text, sqlc.arg(license_url)::text, sqlc.arg(not_served)::text[])
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET listed = GREATEST(EXCLUDED.listed, tf_doc_sets.pages), ignored = EXCLUDED.ignored, license = EXCLUDED.license,
       license_url = EXCLUDED.license_url, not_served = EXCLUDED.not_served, built_at = now()
 WHERE tf_doc_sets.source = 'registry';

-- name: TerraformDocNotServed :many
-- The pages of a registry set the upstream did not serve, as "<kind>/<slug>" (Q-TF-117): what a further run of the fetch neither asks
-- for again nor counts in listed. No row when the version has no set.
SELECT unnest(d.not_served)::text AS page FROM tf_doc_sets d
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text
   AND d.source = 'registry';

-- name: TerraformAddDocPages :execrows
-- Pages of a registry set as the job fetched them (R-TF-024): a page the set holds already stays; the head counts what the set holds
-- after the statement. listed drops by the pages the upstream did not serve, which not_served keeps (Q-TF-117). A write is progress, so
-- the task describe may take the set up again five times from here (Q-TF-116).
WITH added AS (
  INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, subcategory, description, body, truncated)
  SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, p.kind, p.slug, p.title, p.subcategory,
         p.description, p.body, p.truncated
    FROM (SELECT unnest(sqlc.arg(kinds)::text[]) AS kind, unnest(sqlc.arg(slugs)::text[]) AS slug,
                 unnest(sqlc.arg(titles)::text[]) AS title, unnest(sqlc.arg(subcategories)::text[]) AS subcategory,
                 unnest(sqlc.arg(descriptions)::text[]) AS description, unnest(sqlc.arg(bodies)::text[]) AS body,
                 unnest(sqlc.arg(truncated)::boolean[]) AS truncated) p
  ON CONFLICT (repo_id, name, version, kind, slug) DO NOTHING
  RETURNING 1
)
UPDATE tf_doc_sets d
   SET pages = d.pages + (SELECT count(*) FROM added)::int,
       listed = GREATEST(d.listed - cardinality(sqlc.arg(not_served)::text[]), d.pages + (SELECT count(*) FROM added)::int),
       not_served = d.not_served || sqlc.arg(not_served)::text[], resumes = 0
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text
   AND d.source = 'registry';

-- name: TerraformDocSetComplete :one
-- Whether a version holds a set that needs no further fetch (R-TF-024): a publish's, or a registry set with every page it lists up to
-- the bound of a set.
SELECT EXISTS (SELECT 1 FROM tf_doc_sets d
                WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text
                  AND (d.source = 'publish' OR d.pages >= LEAST(d.listed, 5000)))::boolean;

-- name: TerraformDocSetsToResume :many
-- The task describe's selection (R-TF-024, Q-TF-116): the registry sets after the cursor (their version's generic id) that hold fewer
-- pages than they list, up to the bound of a set, whose version is live, that the task took up fewer than max_resumes times since a run
-- last added a page, and whose fetch is not queued or running, in version order, at most row_limit. A job of a set ended after its
-- attempts, so nothing but another zip of the version would have queued it again.
SELECT pv.id AS version_id, d.repo_id, d.name, d.version
  FROM tf_doc_sets d
  JOIN packages p ON p.repo_id = d.repo_id AND p.name = d.name COLLATE "default"
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = d.version COLLATE "default"
 WHERE d.source = 'registry' AND d.pages < LEAST(d.listed, 5000) AND d.resumes < sqlc.arg(max_resumes)::int
   AND pv.id > sqlc.arg(after)::bigint AND pv.trashed_at IS NULL
   AND NOT EXISTS (
       SELECT 1 FROM job j
        WHERE j.dedup_key = 'terraform-docs:' || d.repo_id::text || ':' || d.name || ':' || d.version
          AND j.state IN ('queued', 'running', 'cancelling'))
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: TerraformDocSetResumed :exec
-- The task describe queued the fetch of a set (Q-TF-116): one more take-up without progress.
UPDATE tf_doc_sets SET resumes = resumes + 1
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND source = 'registry';

-- name: TerraformDocSlugs :many
-- The pages a set holds, by kind and slug: what a further run of the fetch does not ask for again.
SELECT p.kind, p.slug FROM tf_doc_pages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND p.version = sqlc.arg(version)::text;

-- name: TerraformDocProviderVersion :many
-- The row of a remote's provider version whose documentation the job fetches; none when the version, or the remote, is gone.
SELECT v.version FROM tf_versions v
  JOIN repositories r ON r.id = v.repo_id
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
   AND v.kind = 'provider' AND r.class = 'remote' AND r.format = 'terraform';

-- name: TerraformPutDocPages :exec
-- The pages of a set in one statement: hashicorp/aws has 2,786 (R-TF-023).
INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, subcategory, description, body, truncated)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, p.kind, p.slug, p.title, p.subcategory, p.description,
       p.body, p.truncated
  FROM (SELECT unnest(sqlc.arg(kinds)::text[]) AS kind, unnest(sqlc.arg(slugs)::text[]) AS slug, unnest(sqlc.arg(titles)::text[]) AS title,
               unnest(sqlc.arg(subcategories)::text[]) AS subcategory, unnest(sqlc.arg(descriptions)::text[]) AS description,
               unnest(sqlc.arg(bodies)::text[]) AS body, unnest(sqlc.arg(truncated)::boolean[]) AS truncated) p;

-- name: TerraformDocSet :many
-- The head of a version's set, none when it has none. fetch_stopped says that a registry set holds fewer pages than it lists and that no
-- fetch adds more until another zip of the version is stored (R-TF-024, Q-TF-118): it holds the 5,000 pages a set holds, or the task
-- describe took it up max_resumes times without progress (Q-TF-116) and no fetch of it is queued or running.
SELECT d.source, d.pages, d.ignored, d.built_at, d.listed, d.license, d.license_url,
       (d.source = 'registry' AND d.pages < d.listed
        AND (d.pages >= 5000
             OR (d.resumes >= sqlc.arg(max_resumes)::int AND NOT EXISTS (
                   SELECT 1 FROM job j
                    WHERE j.dedup_key = 'terraform-docs:' || d.repo_id::text || ':' || d.name || ':' || d.version
                      AND j.state IN ('queued', 'running', 'cancelling')))))::boolean AS fetch_stopped
  FROM tf_doc_sets d
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text;

-- name: TerraformDocEntries :many
-- The index of a set: every page without its body.
SELECT p.kind, p.slug, p.title, p.subcategory FROM tf_doc_pages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND p.version = sqlc.arg(version)::text
 ORDER BY p.kind, p.slug;

-- name: TerraformDocPage :many
-- One page of a set.
SELECT p.title, p.subcategory, p.description, p.body, p.truncated FROM tf_doc_pages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND p.version = sqlc.arg(version)::text
   AND p.kind = sqlc.arg(kind)::text AND p.slug = sqlc.arg(slug)::text;

-- name: TerraformCopyVersion :execrows
-- The row of a version a copy gives another repository (storage.md R-STOR-019, formats/terraform.md Q-TF-85): the source's row under the
-- target, published by the copy's actor at the copy's transaction time, a provider version signed by the target's key; a row the target keeps
-- already stays as it is.
INSERT INTO tf_versions (repo_id, name, version, kind, sort_key, published_by, published_at, protocols, signed_by, readme, readme_file,
                         interface)
SELECT sqlc.arg(target_repo_id)::bigint, v.name, v.version, v.kind, v.sort_key, sqlc.arg(published_by)::text,
       now(), v.protocols, NULLIF(sqlc.arg(signed_by)::text, ''), v.readme, v.readme_file, v.interface
  FROM tf_versions v
 WHERE v.repo_id = sqlc.arg(source_repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
ON CONFLICT (repo_id, name, version) DO NOTHING;

-- name: TerraformCopyViews :execrows
-- The views of a copied module version (Q-TF-88).
INSERT INTO tf_module_views (repo_id, name, version, path, readme, readme_file, interface)
SELECT sqlc.arg(target_repo_id)::bigint, mv.name, mv.version, mv.path, mv.readme, mv.readme_file, mv.interface
  FROM tf_module_views mv
 WHERE mv.repo_id = sqlc.arg(source_repo_id)::bigint AND mv.name = sqlc.arg(name)::text AND mv.version = sqlc.arg(version)::text
ON CONFLICT (repo_id, name, version, path) DO NOTHING;

-- name: TerraformCopyFiles :execrows
-- The rows of the files a copy linked: each source file's row on the target item linked to its blob; a file the copy left out (the
-- publish's signature) gets none.
INSERT INTO tf_files (repo_id, name, version, file, item_id, sha256, size, h1)
SELECT sqlc.arg(target_repo_id)::bigint, f.name, f.version, f.file, m.target, f.sha256, f.size, f.h1
  FROM tf_files f
  JOIN (SELECT unnest(sqlc.arg(sources)::bigint[]) AS source, unnest(sqlc.arg(targets)::bigint[]) AS target) m ON m.source = f.item_id
 WHERE f.repo_id = sqlc.arg(source_repo_id)::bigint AND f.name = sqlc.arg(name)::text AND f.version = sqlc.arg(version)::text;

-- name: TerraformCopyDocSet :execrows
-- The head of a copied provider version's documentation set (R-TF-023).
INSERT INTO tf_doc_sets (repo_id, name, version, source, pages, ignored, listed, license, license_url)
SELECT sqlc.arg(target_repo_id)::bigint, d.name, d.version, d.source, d.pages, d.ignored, d.listed, d.license, d.license_url
  FROM tf_doc_sets d
 WHERE d.repo_id = sqlc.arg(source_repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text;

-- name: TerraformCopyDocPages :execrows
-- The pages of a copied provider version's documentation set.
INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, subcategory, description, body, truncated)
SELECT sqlc.arg(target_repo_id)::bigint, p.name, p.version, p.kind, p.slug, p.title, p.subcategory, p.description, p.body, p.truncated
  FROM tf_doc_pages p
 WHERE p.repo_id = sqlc.arg(source_repo_id)::bigint AND p.name = sqlc.arg(name)::text AND p.version = sqlc.arg(version)::text;

-- name: TerraformSignerSignature :many
-- The stored signature of the key a version's row names as its signer: the proof the reindex reads of a copied version, which has no
-- signature file (formats/terraform.md R-TF-011, Q-TF-84).
SELECT s.signature
  FROM tf_versions v
  JOIN tf_signatures s ON s.repo_id = v.repo_id AND s.name = v.name AND s.version = v.version AND s.fingerprint = v.signed_by
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text;

-- name: TerraformRequiredVersions :many
-- The required_version constraints a module version's root declares, by generic version (R-VULN-038, Q-TF-16): the runtimes the task
-- describe reads for a version stored before. A version without an interface has none.
SELECT pv.id AS version_id,
       COALESCE((SELECT array_agg(c ORDER BY o) FROM jsonb_array_elements_text(COALESCE(v.interface->'requiredVersions', '[]'::jsonb))
                 WITH ORDINALITY AS r(c, o)), '{}')::text[] AS required_versions
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN tf_versions v ON v.repo_id = pk.repo_id AND v.name = pk.name AND v.version = pv.version
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND v.kind = 'module';

-- name: TerraformVersionID :one
-- The generic version of a module version's row, which the runtimes of the version are written for (R-VULN-038).
SELECT pv.id
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
 WHERE pk.repo_id = sqlc.arg(repo_id)::bigint AND pk.name = sqlc.arg(name)::text AND pv.version = sqlc.arg(version)::text;
