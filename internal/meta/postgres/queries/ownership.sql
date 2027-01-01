-- Queries of package ownership (R-AUTHZ-018, R-AUTHZ-019).
--
-- The check and the claim of a write run on the writer's commit transaction; the
-- owner operations run in transactions of their own. Every statement that decides
-- reads the claim row with FOR UPDATE first, so the check and the claim of one
-- write and every owner change of the same name run one after the other. A name
-- without a row has nothing to lock: of two concurrent first publishes the primary
-- key of package_ownership decides (INSERT ... ON CONFLICT DO NOTHING, rule 5).
-- Identifiers travel as text and instants as microseconds, as in authz.sql.

-- name: OwnershipLockState :many
SELECT state FROM package_ownership
 WHERE domain = sqlc.arg(domain)::text AND format = sqlc.arg(format)::text
   AND package_name = sqlc.arg(package_name)::text
   FOR UPDATE;

-- name: OwnershipState :many
SELECT state FROM package_ownership
 WHERE domain = sqlc.arg(domain)::text AND format = sqlc.arg(format)::text
   AND package_name = sqlc.arg(package_name)::text;

-- name: OwnershipOtherSpelling :many
-- The claimed name that the format takes for the same name in another spelling (R-AUTHZ-018 rule 1), the first in byte order.
SELECT package_name FROM package_ownership
 WHERE domain = sqlc.arg(domain)::text AND format = sqlc.arg(format)::text AND name_fold = sqlc.arg(name_fold)::text
   AND package_name <> sqlc.arg(package_name)::text AND state = 'claimed'
 ORDER BY package_name COLLATE "C"
 LIMIT 1;

-- name: OwnershipOwners :many
-- The owners of a name in the order they came; display_name and avatar_sha256 are a user's as it is shown today, display is the name
-- it was recorded with.
SELECT o.id::text AS id, o.owner_kind, COALESCE(o.principal_id::text, '')::text AS principal_id,
       COALESCE(p.kind, '')::text AS principal_kind, COALESCE(p.name, '')::text AS principal_name,
       COALESCE(o.ci_issuer_id::text, '')::text AS ci_issuer_id, COALESCE(o.ci_repository_id, '')::text AS ci_repository_id,
       COALESCE(ci.name, '')::text AS ci_issuer_name,
       o.display, o.reason, (extract(epoch FROM o.added_at) * 1000000)::bigint AS added_us,
       COALESCE(ab.kind, '')::text AS added_by_kind, COALESCE(ab.name, '')::text AS added_by_name,
       COALESCE(u.display_name, '')::text AS display_name, COALESCE(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256
  FROM package_owner o
  LEFT JOIN principal p ON p.id = o.principal_id
  LEFT JOIN app_user u ON u.principal_id = p.id
  LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
  LEFT JOIN ci_issuers ci ON ci.id = o.ci_issuer_id
  LEFT JOIN principal ab ON ab.id = o.added_by
 WHERE o.domain = sqlc.arg(domain)::text AND o.format = sqlc.arg(format)::text
   AND o.package_name = sqlc.arg(package_name)::text
 ORDER BY o.added_at, o.id;

-- name: OwnershipInsertClaim :many
-- No row back means a claim exists: under READ COMMITTED the insert waited for a
-- concurrent one to commit and then did nothing (R-AUTHZ-018 rule 5).
INSERT INTO package_ownership (domain, format, package_name, name_fold, state, claim_event)
VALUES (sqlc.arg(domain)::text, sqlc.arg(format)::text, sqlc.arg(package_name)::text, NULLIF(sqlc.arg(name_fold)::text, ''), 'claimed',
        sqlc.arg(claim_event)::text::uuid)
ON CONFLICT DO NOTHING
RETURNING domain;

-- name: OwnershipReclaim :exec
-- A released name, or a claimed one without owners, claimed again; the caller holds
-- the row lock.
UPDATE package_ownership SET state = 'claimed', claimed_at = now(), claim_event = sqlc.arg(claim_event)::text::uuid
 WHERE domain = sqlc.arg(domain)::text AND format = sqlc.arg(format)::text
   AND package_name = sqlc.arg(package_name)::text;

-- name: OwnershipRelease :exec
UPDATE package_ownership SET state = 'released'
 WHERE domain = sqlc.arg(domain)::text AND format = sqlc.arg(format)::text
   AND package_name = sqlc.arg(package_name)::text;

-- name: OwnershipInsertOwner :many
-- No row back means the principal owns the name already (package_owner_unique).
INSERT INTO package_owner (id, domain, format, package_name, owner_kind, principal_id, display, reason, added_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(domain)::text, sqlc.arg(format)::text, sqlc.arg(package_name)::text,
        'principal', sqlc.arg(principal_id)::text::uuid, sqlc.arg(display)::text, sqlc.arg(reason)::text,
        NULLIF(sqlc.arg(added_by)::text, '')::uuid)
ON CONFLICT DO NOTHING
RETURNING (extract(epoch FROM added_at) * 1000000)::bigint AS added_us;

-- name: OwnershipDeleteOwner :execrows
DELETE FROM package_owner WHERE id = sqlc.arg(id)::text::uuid;

-- name: OwnershipHasVersions :one
-- Whether the package holds a live version (R-AUTHZ-018 rule 1 and rule 3); the
-- name is the normalized name the generic package rows store.
SELECT EXISTS (
  SELECT 1 FROM packages p JOIN package_versions v ON v.package_id = p.id
   WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(package_name)::text AND v.trashed_at IS NULL
) AS present;

-- name: OwnershipDeleteDomain :execrows
-- The rows of a repository's domain, removed in the transaction that deletes the
-- repository row, after the row (Q-AUTHZ-156, Q-AUTHZ-33690); the owners go with
-- them by the foreign key.
DELETE FROM package_ownership WHERE domain = sqlc.arg(domain)::text;

-- name: OwnershipOwnedBy :many
-- The names one principal owns, in key order after the cursor (R-AUTHZ-019
-- GET /package-owners). The repository key is resolved for the domain of a
-- repository; a shared domain (R-AUTHZ-020) has none.
SELECT o.domain, o.format, o.package_name, COALESCE(rp.key, '')::text AS repository_project_key, COALESCE(r.key, '')::text AS repository_key, s.state, o.reason,
       (extract(epoch FROM o.added_at) * 1000000)::bigint AS added_us
  FROM package_owner o
  JOIN package_ownership s ON s.domain = o.domain AND s.format = o.format AND s.package_name = o.package_name
  LEFT JOIN repositories r ON r.id = (CASE WHEN o.domain ~ '^repo:[0-9]+$' THEN substr(o.domain, 6)::bigint END)
  LEFT JOIN project rp ON rp.id = r.project_id
 WHERE o.principal_id = sqlc.arg(principal_id)::text::uuid
   AND (sqlc.arg(domain)::text = '' OR o.domain = sqlc.arg(domain)::text)
   AND (o.domain, o.format, o.package_name) > (sqlc.arg(after_domain)::text, sqlc.arg(after_format)::text, sqlc.arg(after_name)::text)
 ORDER BY o.domain, o.format, o.package_name
 LIMIT sqlc.arg(max_rows)::int;

-- name: OwnershipOwnersUnder :many
-- The owners of the claimed names of a domain that are one of the names or start with one of the prefixes (R-REPO-023
-- reservation_names_owned), in byte order of the names: the caller matches the patterns and compares the owners with a reservation's. No
-- name is under a prefix and no prefix under another one, so an owner is one row. Every name and every prefix is one range of the
-- unique index package_owner_unique, as in QueueAdvisoriesOfClaimedNames.
SELECT h.package_name::text AS package_name, COALESCE(h.principal_id::text, '')::text AS principal_id,
       COALESCE(h.ci_issuer_id::text, '')::text AS ci_issuer_id, COALESCE(h.ci_repository_id, '')::text AS ci_repository_id
  FROM (SELECT x.*
          FROM unnest(sqlc.arg(names)::text[]) AS n(name)
         CROSS JOIN LATERAL (SELECT o.package_name, o.principal_id, o.ci_issuer_id, o.ci_repository_id FROM package_owner o
                              WHERE o.domain = sqlc.arg(domain)::text AND o.format = sqlc.arg(format)::text
                                AND o.package_name = n.name OFFSET 0) x
        UNION ALL
        SELECT x.*
          FROM unnest(sqlc.arg(prefixes)::text[]) AS p(prefix)
         CROSS JOIN LATERAL (SELECT o.package_name, o.principal_id, o.ci_issuer_id, o.ci_repository_id FROM package_owner o
                              WHERE o.domain = sqlc.arg(domain)::text AND o.format = sqlc.arg(format)::text
                                AND o.package_name >= p.prefix AND o.package_name < p.prefix || chr(1114111) OFFSET 0) x) h
 ORDER BY h.package_name COLLATE "C";

-- name: OwnershipOwnersUnderFolds :many
-- OwnershipOwnersUnder by the folds of the names, for a format that takes several spellings for one name: names and prefixes are folds,
-- package_name is the name as it is written. Every name and every prefix is one range of the index package_ownership_fold.
SELECT h.package_name::text AS package_name, COALESCE(o.principal_id::text, '')::text AS principal_id,
       COALESCE(o.ci_issuer_id::text, '')::text AS ci_issuer_id, COALESCE(o.ci_repository_id, '')::text AS ci_repository_id
  FROM (SELECT x.*
          FROM unnest(sqlc.arg(names)::text[]) AS n(name)
         CROSS JOIN LATERAL (SELECT s.package_name FROM package_ownership s
                              WHERE s.domain = sqlc.arg(domain)::text AND s.format = sqlc.arg(format)::text
                                AND s.name_fold = n.name OFFSET 0) x
        UNION ALL
        SELECT x.*
          FROM unnest(sqlc.arg(prefixes)::text[]) AS p(prefix)
         CROSS JOIN LATERAL (SELECT s.package_name FROM package_ownership s
                              WHERE s.domain = sqlc.arg(domain)::text AND s.format = sqlc.arg(format)::text
                                AND s.name_fold >= p.prefix AND s.name_fold < p.prefix || chr(1114111) OFFSET 0) x) h
  JOIN package_owner o ON o.domain = sqlc.arg(domain)::text AND o.format = sqlc.arg(format)::text AND o.package_name = h.package_name
 ORDER BY h.package_name COLLATE "C";

-- name: OwnershipReservedNames :many
-- Which of the names a reservation's publish claimed (an owner with the reason reserved, R-AUTHZ-018): NuGet's verified flag
-- (R-NUGET-010).
SELECT DISTINCT o.package_name FROM package_owner o
 WHERE o.domain = sqlc.arg(domain)::text AND o.format = sqlc.arg(format)::text
   AND o.package_name = ANY(sqlc.arg(names)::text[]) AND o.reason = 'reserved';
