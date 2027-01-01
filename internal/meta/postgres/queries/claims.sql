-- Queries of namespace claims (R-REPO-023, R-REPO-048). A claim is a row of
-- namespace_claims; the claims of a repository are one revisioned resource,
-- repositories.claims_version.

-- name: ListNamespaceClaims :many
-- Every claim of the installation with the format of its repository: the input
-- of the per-replica claim index.
SELECT c.repo_id, r.format, c.pattern, c.source, c.scope
  FROM namespace_claims c
  JOIN repositories r ON r.id = c.repo_id
 ORDER BY c.repo_id, c.pattern COLLATE "C";

-- name: LockRepositoryForClaims :many
-- The row of a repository whose manual claims are written (R-REPO-023). FOR NO KEY UPDATE, as the
-- claims version needs: FOR UPDATE would wait for the FOR KEY SHARE that a publish into the
-- repository holds from its body to its commit, while holding the configuration lock (4, 5) the
-- publish's pre-commit step waits for (Q-REPO-285, Q-ARCH-1118).
SELECT r.*
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE p.key = sqlc.arg(project)::text AND r.key = sqlc.arg(key)::text
   FOR NO KEY UPDATE OF r;

-- name: ListRepositoryClaims :many
-- Every claim of a repository, the automatic ones included. Who needs the manual ones takes ListManualClaims.
SELECT pattern, source, scope, created_at, reserved
  FROM namespace_claims
 WHERE repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY pattern COLLATE "C";

-- name: ListManualClaims :many
-- The manual claims of a repository, which namespace_claims_manual (00396) finds without a visit to its automatic ones (Q-REPO-747).
SELECT pattern, source, scope, created_at, reserved
  FROM namespace_claims
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND source = 'manual'
 ORDER BY pattern COLLATE "C";

-- name: CountRepositoryClaims :one
SELECT count(*)::bigint FROM namespace_claims WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: CountAutoClaims :one
-- The automatic claims of a repository, which have a bound of their own (R-REPO-023, Q-REPO-747).
SELECT count(*)::bigint FROM namespace_claims WHERE repo_id = sqlc.arg(repo_id)::bigint AND source = 'auto';

-- name: ListOtherClaims :many
-- The claims of the other repositories of a format with the two facts that decide
-- whether one is in effect together with a repository: whether the two share a
-- virtual repository of the format, and whether the repository is a member of any
-- (a global claim is in effect in every virtual repository of the format, so it
-- matters only to a repository such a virtual repository contains). A virtual
-- repository of another format, the files protocol's that takes members of every
-- format, routes by no claim (Q-REPO-543) and counts for neither. A repository being
-- deleted is left out: its claims keep routing until the deletion job removes the
-- row (Q-REPO-106), but they decide no new claim, as they decide no shadowing check
-- (Q-REPO-530). Two repositories share a virtual repository also when one or both are reached through nested virtual repositories
-- (R-REPO-018): sharing holds the effective members of every virtual repository of the format that contains the repository.
-- It reads every claim, for the overlap of a manual one; whoever asks for one name takes ListOtherClaimsOfName. R-REPO-023, R-REPO-048.
WITH RECURSIVE up(virtual_id) AS (
    SELECT m.virtual_id FROM virtual_members m WHERE m.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.virtual_id = m.member_id
), down(id) AS (
    SELECT u.virtual_id FROM up u JOIN repositories v ON v.id = u.virtual_id AND v.format = sqlc.arg(format)::text
  UNION
    SELECT m.member_id FROM down d JOIN virtual_members m ON m.virtual_id = d.id
), sharing AS (
    SELECT d.id AS member_id FROM down d
)
SELECT c.repo_id, r.key AS repo_key, c.pattern, c.scope,
       (c.repo_id IN (SELECT s.member_id FROM sharing s))::boolean AS shares_virtual,
       EXISTS (SELECT 1
                 FROM virtual_members m
                 JOIN repositories v ON v.id = m.virtual_id
                WHERE m.member_id = sqlc.arg(repo_id)::bigint AND v.format = sqlc.arg(format)::text) AS in_virtual
  FROM namespace_claims c
  JOIN repositories r ON r.id = c.repo_id
 WHERE r.format = sqlc.arg(format)::text AND c.repo_id <> sqlc.arg(repo_id)::bigint AND r.lifecycle = 'active'
 ORDER BY r.key, c.pattern COLLATE "C";

-- name: ListOtherClaimsOfName :many
-- The claims of the other repositories of a format that can cover a normalized name, with the two facts of ListOtherClaims: the name's
-- exact claim and the manual claims, each arm through its index and no other automatic claim, as VulnClaimHolders reads them (Q-REPO-747,
-- Q-VULN-24480). The prefilter of the manual ones only narrows; the caller matches every row. R-REPO-023, R-REPO-061.
WITH RECURSIVE up(virtual_id) AS (
    SELECT m.virtual_id FROM virtual_members m WHERE m.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.virtual_id = m.member_id
), down(id) AS (
    SELECT u.virtual_id FROM up u JOIN repositories v ON v.id = u.virtual_id AND v.format = sqlc.arg(format)::text
  UNION
    SELECT m.member_id FROM down d JOIN virtual_members m ON m.virtual_id = d.id
), sharing AS (
    SELECT d.id AS member_id FROM down d
)
SELECT r.id AS repo_id, c.pattern::text AS pattern, c.scope::text AS scope,
       (r.id IN (SELECT s.member_id FROM sharing s))::boolean AS shares_virtual,
       EXISTS (SELECT 1
                 FROM virtual_members m
                 JOIN repositories v ON v.id = m.virtual_id
                WHERE m.member_id = sqlc.arg(repo_id)::bigint AND v.format = sqlc.arg(format)::text) AS in_virtual
  FROM repositories r
 CROSS JOIN LATERAL (
    SELECT x.pattern, x.scope FROM namespace_claims x
     WHERE x.repo_id = r.id AND x.pattern = claim_exact(sqlc.arg(name)::text)
    UNION ALL
    SELECT m.pattern, m.scope FROM namespace_claims m
     WHERE m.repo_id = r.id AND m.source = 'manual' AND m.pattern <> claim_exact(sqlc.arg(name)::text)
       AND (position(chr(92) IN m.pattern) > 0
            OR (right(m.pattern, 1) = '*' AND starts_with(sqlc.arg(name)::text, rtrim(m.pattern, '*'))))) c
 WHERE r.format = sqlc.arg(format)::text AND r.id <> sqlc.arg(repo_id)::bigint AND r.lifecycle = 'active';

-- name: DeleteClaims :exec
-- Every claim a write removes, in one statement, since the first publishes of the installation wait for the write's commit; the owners
-- of a removed reservation go with it (ON DELETE CASCADE).
DELETE FROM namespace_claims
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND pattern = ANY(sqlc.arg(patterns)::text[]);

-- name: UpsertManualClaims :exec
-- The manual claims a write adds or gives another scope, pattern and scope pairwise, each pattern once, in one statement as DeleteClaims.
-- A manual claim replaces an automatic claim of the same pattern: the pattern
-- is then a decision of a person (Q-REPO-106). An unchanged manual claim is not
-- written, so it keeps its creation time.
INSERT INTO namespace_claims (repo_id, pattern, source, scope, created_by)
SELECT sqlc.arg(repo_id)::bigint, w.pattern, 'manual', w.scope, NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM (SELECT unnest(sqlc.arg(patterns)::text[]) AS pattern, unnest(sqlc.arg(scopes)::text[]) AS scope) w
ON CONFLICT (repo_id, pattern) DO UPDATE
   SET source = 'manual', scope = EXCLUDED.scope, created_by = EXCLUDED.created_by, created_at = now()
 WHERE namespace_claims.source <> 'manual' OR namespace_claims.scope <> EXCLUDED.scope;

-- name: RepositoryIsMember :one
-- Whether any virtual repository lists the repository as a member: only then can another
-- repository's claim be in effect together with its own (R-REPO-023).
SELECT EXISTS (SELECT 1 FROM virtual_members WHERE member_id = sqlc.arg(repo_id)::bigint) AS is_member;

-- name: MembershipsOfMember :many
-- The virtual repositories of the repository's format that contain the repository, directly or through nested virtual repositories
-- (R-REPO-018), each with its configuration version, its effective members (the local and remote repositories below it) in id order,
-- whether one of them is remote, the ids of the remote ones, and the virtual repositories nested below it in id order with their
-- configuration versions: what the auto claim's membership and the shadowing check's exposure set are read from (R-REPO-023,
-- R-REPO-048). A virtual repository of another format (the files protocol's, Q-REPO-543) routes by no claim and shadows nothing, so
-- it is left out. The recursion keeps each pair once (UNION), so it ends also on a cycle, which a save refuses; it walks down from
-- the roots of the format only, and every repository below a root is one row of it, so one grouping over it gives every array. The
-- planner costs it by that walk, far below jit_above_cost: a walk down from every container and a subquery per array was costed
-- past it and compiled on every first publish, under the repository's row (Q-HA-574). The pre-commit step of a first publish reads
-- it after it holds the repository's row, which every save of a virtual repository that contains it waits for (lockEffective,
-- Q-ARCH-1118, Q-REPO-589).
WITH RECURSIVE up(virtual_id) AS (
    SELECT m.virtual_id FROM virtual_members m WHERE m.member_id = sqlc.arg(repo_id)::bigint
  UNION
    SELECT m.virtual_id FROM virtual_members m JOIN up ON up.virtual_id = m.member_id
), roots AS (
    SELECT v.id, v.config_version
      FROM up u
      JOIN repositories v ON v.id = u.virtual_id
      JOIN repositories l ON l.id = sqlc.arg(repo_id)::bigint AND l.format = v.format
), down(root, id) AS (
    SELECT r.id, r.id FROM roots r
  UNION
    SELECT d.root, m.member_id FROM down d JOIN virtual_members m ON m.virtual_id = d.id
)
SELECT v.id AS virtual_id, v.config_version AS virtual_version,
       COALESCE(array_agg(d.id ORDER BY d.id) FILTER (WHERE r.class <> 'virtual'), '{}')::bigint[] AS members,
       COALESCE(bool_or(r.class = 'remote'), false)::boolean AS has_remote,
       COALESCE(array_agg(d.id ORDER BY d.id) FILTER (WHERE r.class = 'remote'), '{}')::bigint[] AS remotes,
       COALESCE(array_agg(d.id ORDER BY d.id) FILTER (WHERE r.class = 'virtual' AND d.id <> d.root), '{}')::bigint[] AS nested,
       COALESCE(array_agg(r.config_version ORDER BY d.id) FILTER (WHERE r.class = 'virtual' AND d.id <> d.root), '{}')::bigint[]
           AS nested_versions
  FROM roots v
  JOIN down d ON d.root = v.id
  JOIN repositories r ON r.id = d.id
 GROUP BY v.id, v.config_version
 ORDER BY v.id;

-- name: HoldRepositoryForPublish :one
-- The row of a repository a first publish goes to, in the publish's pre-commit step after the configuration locks and the shared lock of
-- its settings (cluster.LockSettings), which its own update and delete take exclusively, with its configuration version, its claims
-- version and the number of its automatic claims. FOR KEY SHARE orders the step with what takes the row FOR UPDATE: a move and the
-- row's removal. The first publishes into one repository do not wait for each other here (Q-REPO-624, Q-ARCH-97070). The count includes the claims this transaction inserted before. Nothing is written.
SELECT r.id, r.config_version, r.claims_version,
       (SELECT count(*) FROM namespace_claims c WHERE c.repo_id = r.id AND c.source = 'auto')::bigint AS auto_claims
  FROM repositories r
 WHERE r.id = sqlc.arg(id)::bigint
   FOR KEY SHARE OF r;

-- name: HoldExposureRowsForPublish :many
-- The rows of the remote members of the virtual repositories that list a repository a first publish goes to, and of the repositories
-- whose claims kept the name from them when the publish's shadowing check read it, in id order, with their configuration versions and
-- lifecycles, in the publish's pre-commit step after the repository's own and after the shared locks of their settings
-- (cluster.LockSettings): an update of a remote member (its patterns, its switch, R-REPO-068) and the delete of a claim's repository
-- (R-REPO-013) take those exclusively, so they committed before and the versions or the lifecycle show it, or they wait for the
-- publish's commit and their own shadowing check sees the package (R-REPO-048, Q-ARCH-1118, Q-REPO-530, Q-ARCH-97070). FOR KEY SHARE as
-- HoldRepositoryForPublish.
SELECT id, config_version, lifecycle FROM repositories WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id FOR KEY SHARE;

-- name: ClaimsStillHeld :many
-- Which of the claims (repository id and pattern, pairwise) are still stored, with their scope: the claims of other repositories that
-- kept a name from the remote members of a virtual repository when a first publish's shadowing check read them (R-REPO-048). The
-- pre-commit step reads them after the configuration lock (4, 5), which every write of manual claims takes first (Q-ARCH-1118).
SELECT c.repo_id, c.pattern, c.scope
  FROM namespace_claims c
 WHERE (c.repo_id, c.pattern) IN (SELECT unnest(sqlc.arg(repo_ids)::bigint[]), unnest(sqlc.arg(patterns)::text[]));

-- name: ListHeldPackageNames :many
-- The names of the packages of a repository that hold a live version, in byte order: what a local member would serve once a
-- configuration change puts it in front of a remote member or a claim in a virtual repository (R-REPO-048, Q-REPO-502). own says whether
-- a live version is the repository's own; without one the repository holds the name only as copies of an upstream's versions.
SELECT p.name,
       EXISTS (SELECT 1 FROM package_versions ov WHERE ov.package_id = p.id AND ov.trashed_at IS NULL AND NOT ov.upstream) AS own
  FROM packages p
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint
   AND EXISTS (SELECT 1 FROM package_versions pv WHERE pv.package_id = p.id AND pv.trashed_at IS NULL)
 ORDER BY p.name COLLATE "C";

-- name: FirstFilesOfPackages :many
-- For each of the names, the path of the first file the repository holds of the package: of the files of its live versions that were not
-- generated, the one stored first. The shadowing check of a configuration change compares a held name as a publish at that path
-- (R-REPO-048, Q-REPO-8360). A name without such a file has no row.
SELECT p.name, f.path
  FROM packages p
 CROSS JOIN LATERAL (
       SELECT (i.path COLLATE "C")::text AS path
         FROM package_versions pv
         JOIN items i ON i.version_id = pv.id
        WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
          AND i.kind = 'file' AND NOT i.generated AND i.trashed_at IS NULL
        ORDER BY i.id
        LIMIT 1) f
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = ANY(sqlc.arg(names)::text[]);

-- name: AutoClaimState :one
-- What the decision of an auto claim reads, in one snapshot and with no lock (R-REPO-023,
-- Q-ARCH-1118): the claims version, whether a virtual repository of the repository's format
-- lists it as a member (only then can another repository's claim be in effect together with its
-- own; one of another format routes by no claim, Q-REPO-543), the patterns of its manual claims in
-- byte order, whether it holds the exact claim of the name (pattern), and the number of its
-- automatic claims. An automatic claim is one exact name, so no list of them is read (Q-REPO-747).
SELECT r.claims_version,
       EXISTS (SELECT 1
                 FROM virtual_members m
                 JOIN repositories v ON v.id = m.virtual_id
                WHERE m.member_id = r.id AND v.format = r.format) AS is_member,
       ARRAY(SELECT c.pattern FROM namespace_claims c WHERE c.repo_id = r.id AND c.source = 'manual' ORDER BY c.pattern COLLATE "C")::text[] AS manual,
       EXISTS (SELECT 1 FROM namespace_claims c WHERE c.repo_id = r.id AND c.pattern = sqlc.arg(pattern)::text) AS held,
       (SELECT count(*) FROM namespace_claims c WHERE c.repo_id = r.id AND c.source = 'auto')::bigint AS auto_claims
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: InsertAutoClaim :execrows
-- The auto claim of a first publish: an existing claim of the pattern stays
-- as it is, so a second publish of the name changes nothing.
INSERT INTO namespace_claims (repo_id, pattern, source, scope, created_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(pattern)::text, 'auto', 'members', NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (repo_id, pattern) DO NOTHING;

-- name: ListClaimingRepositories :many
-- Which of the repositories hold at least one claim (the warning
-- dependency_confusion_unprotected of R-REPO-023).
SELECT DISTINCT repo_id FROM namespace_claims WHERE repo_id = ANY(sqlc.arg(ids)::bigint[]);

-- name: BumpClaimsVersion :one
-- Every write of a repository's claims raises the version, under the row lock this update
-- takes (FOR NO KEY UPDATE: it conflicts with every other claims write and not with the FOR KEY
-- SHARE of the foreign keys that every publish of the repository holds, so two publishers that
-- both hold them do not deadlock).
UPDATE repositories
   SET claims_version = claims_version + 1
 WHERE id = sqlc.arg(id)::bigint
RETURNING claims_version, config_version;

-- name: RaiseClaimsVersion :one
-- The raise of the auto claims a transaction inserted into a repository, one per claim, in the stage of the repository's rows of the
-- pre-commit step (Q-REPO-624): the row this update takes FOR NO KEY UPDATE is held from here to the commit only, and the checks and
-- inserts of the claims ran before it under the configuration locks.
UPDATE repositories
   SET claims_version = claims_version + sqlc.arg(claims)::bigint
 WHERE id = sqlc.arg(id)::bigint
RETURNING claims_version;

-- name: ListClaimsWithin :many
-- What the page of a namespace reads of the claims of several repositories, those whose configuration its reader may read (R-UI-220,
-- R-REPO-023): every manual claim, and, in a row of its own without a pattern, how many automatic claims of a repository name a package
-- that starts with the prefix. An automatic claim is one exact name, so its pattern starts with the prefix as the claim of a name is
-- written (claim_exact, 00396).
SELECT x.repo_id, x.pattern, x.scope, x.reserved, x.auto_claims
  FROM (SELECT m.repo_id, m.pattern, m.scope, m.reserved, 0::bigint AS auto_claims
          FROM namespace_claims m
         WHERE m.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND m.source = 'manual'
         UNION ALL
        SELECT a.repo_id, '', '', false, count(*)
          FROM namespace_claims a
         WHERE a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND a.source = 'auto'
           AND starts_with(a.pattern, claim_exact(sqlc.arg(prefix)::text))
         GROUP BY a.repo_id) x
 ORDER BY x.repo_id, x.pattern COLLATE "C";

-- name: QueueAdvisoriesOfClaimedNames :execrows
-- Queues for the evaluation the advisories of the ecosystem that name a package one of the claims covers, in the transaction that
-- changes the claims or where they are in effect (R-VULN-010, R-VULN-011): the exact names, and the names that start with the literal
-- of a wildcard claim. The evaluation applies the claim rule itself, so a name the prefix takes and a "*" stops short of costs an
-- evaluation and changes nothing. One already queued takes a new enqueue time, as VulnPendingAdd does. Every name and every prefix is
-- one range of the index vuln_affected_name: the database orders text by its bytes (Q-HA-510), so the names with a prefix lie between
-- it and it followed by the last character there is. The OFFSET 0 keeps the planner from comparing every pattern with every name. The
-- rows are taken in the order of the identifiers, so that two changes of claims that queue the same advisories take them in one order.
INSERT INTO vuln_pending_evaluation (ecosystem, advisory_id, enqueued_at)
SELECT sqlc.arg(ecosystem)::text, d.advisory_id, clock_timestamp()
  FROM (SELECT h.advisory_id
          FROM unnest(sqlc.arg(names)::text[]) AS n(name)
         CROSS JOIN LATERAL (SELECT a.advisory_id FROM vuln_affected a
                              WHERE a.ecosystem = sqlc.arg(ecosystem)::text AND a.name = n.name OFFSET 0) h
        UNION
        SELECT h.advisory_id
          FROM unnest(sqlc.arg(prefixes)::text[]) AS p(prefix)
         CROSS JOIN LATERAL (SELECT a.advisory_id FROM vuln_affected a
                              WHERE a.ecosystem = sqlc.arg(ecosystem)::text
                                AND a.name >= p.prefix AND a.name < p.prefix || chr(1114111) OFFSET 0) h) d
 ORDER BY d.advisory_id
ON CONFLICT (ecosystem, advisory_id) DO UPDATE SET enqueued_at = clock_timestamp();

-- name: OtherLocalStoresName :one
-- Whether another local repository of the format stores a package of the name: one probe of the index packages_name, in the pre-commit
-- step that writes an automatic claim of the name (R-VULN-010, Q-VULN-401).
SELECT EXISTS (
    SELECT 1 FROM packages p
      JOIN repositories r ON r.id = p.repo_id
     WHERE p.name = sqlc.arg(name)::text AND p.repo_id <> sqlc.arg(repo_id)::bigint
       AND r.format = sqlc.arg(format)::text AND r.class = 'local' AND r.lifecycle = 'active')::boolean;

-- name: ClaimPatternsOf :many
-- The distinct patterns of the repositories' claims of the scopes: the names a change of where the claims are in effect queues for the
-- evaluation (R-VULN-010).
SELECT DISTINCT pattern FROM namespace_claims
 WHERE repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND scope = ANY(sqlc.arg(scopes)::text[]);

-- name: ReservedClaimPatterns :many
-- The patterns of a repository's reservations (R-AUTHZ-018 rule 1, R-REPO-023): read by the ownership check of a write in its
-- transaction, and by the search of NuGet for the verified flag. Byte order, as the claims are listed.
SELECT pattern FROM namespace_claims
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND reserved
 ORDER BY pattern COLLATE "C";

-- name: ClaimReservationOwners :many
-- The owners of the reservations of the repositories, of one pattern when pattern is not empty, each with its owner reference as
-- authz writes it (refOfRow: "sa:" for a service account, "ci:" for a CI mapping, the kind otherwise; a CI repository is
-- "ci:<issuer>:repo:<id>", R-CI-015) and the reference of who added it; of a user its ID, its display name and its avatar's digest.
SELECT o.id::text AS id, o.repo_id, o.pattern, o.owner_kind,
       COALESCE(o.principal_id::text, '')::text AS principal_id,
       COALESCE(o.ci_issuer_id::text, '')::text AS ci_issuer_id, COALESCE(o.ci_repository_id, '')::text AS ci_repository_id,
       (CASE WHEN o.owner_kind = 'ci_repository' THEN 'ci:' || COALESCE(ci.name, o.ci_issuer_id::text) || ':repo:' || o.ci_repository_id
             WHEN p.kind = 'service_account' THEN 'sa:' || p.name
             WHEN p.kind = 'ci_mapping' THEN 'ci:' || p.name
             ELSE COALESCE(p.kind || ':' || p.name, '') END)::text AS owner_ref,
       o.display, (extract(epoch FROM o.added_at) * 1000000)::bigint AS added_us,
       (CASE WHEN ab.kind IS NULL THEN ''
             WHEN ab.kind = 'service_account' THEN 'sa:' || ab.name
             WHEN ab.kind = 'ci_mapping' THEN 'ci:' || ab.name
             ELSE ab.kind || ':' || ab.name END)::text AS added_by_ref,
       (CASE WHEN u.principal_id IS NULL THEN '' ELSE p.id::text END)::text AS user_id,
       COALESCE(u.display_name, '')::text AS display_name, COALESCE(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256
  FROM namespace_claim_owners o
  LEFT JOIN principal p ON p.id = o.principal_id
  LEFT JOIN app_user u ON u.principal_id = p.id
  LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
  LEFT JOIN ci_issuers ci ON ci.id = o.ci_issuer_id
  LEFT JOIN principal ab ON ab.id = o.added_by
 WHERE o.repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
   AND (sqlc.arg(pattern)::text = '' OR o.pattern = sqlc.arg(pattern)::text)
 ORDER BY o.repo_id, o.pattern COLLATE "C", o.added_at, o.id;

-- name: SetClaimsReserved :exec
-- Makes manual claims reservations, or reservations plain claims again (R-REPO-023), pattern and flag pairwise; the owners go with the
-- second (DeleteClaimOwners).
UPDATE namespace_claims c SET reserved = w.reserved
  FROM (SELECT unnest(sqlc.arg(patterns)::text[]) AS pattern, unnest(sqlc.arg(reserved)::boolean[]) AS reserved) w
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.pattern = w.pattern;

-- name: DeleteClaimOwners :exec
-- The owners of the claims that are no reservations any more.
DELETE FROM namespace_claim_owners WHERE repo_id = sqlc.arg(repo_id)::bigint AND pattern = ANY(sqlc.arg(patterns)::text[]);

-- name: InsertClaimOwners :exec
-- The owners a write adds to reservations, the arrays pairwise: a principal, or the repository of a CI issuer (R-CI-015). An owner the
-- reservation holds already is no row (namespace_claim_owners_unique).
INSERT INTO namespace_claim_owners (id, repo_id, pattern, owner_kind, principal_id, ci_issuer_id, ci_repository_id, display, added_by)
SELECT w.id::uuid, sqlc.arg(repo_id)::bigint, w.pattern, CASE WHEN w.principal_id = '' THEN 'ci_repository' ELSE 'principal' END,
       NULLIF(w.principal_id, '')::uuid, NULLIF(w.ci_issuer_id, '')::uuid, NULLIF(w.ci_repository_id, ''), w.display,
       NULLIF(sqlc.arg(added_by)::text, '')::uuid
  FROM (SELECT unnest(sqlc.arg(ids)::text[]) AS id, unnest(sqlc.arg(patterns)::text[]) AS pattern,
               unnest(sqlc.arg(principal_ids)::text[]) AS principal_id, unnest(sqlc.arg(ci_issuer_ids)::text[]) AS ci_issuer_id,
               unnest(sqlc.arg(ci_repository_ids)::text[]) AS ci_repository_id, unnest(sqlc.arg(displays)::text[]) AS display) w
ON CONFLICT DO NOTHING;

-- name: DeleteClaimOwnersByID :exec
DELETE FROM namespace_claim_owners WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: CountReservedClaims :one
-- The reservations of a repository: a repository that switches package ownership off is warned that they stop acting
-- (reservations_inert, R-REPO-023).
SELECT count(*)::bigint FROM namespace_claims WHERE repo_id = sqlc.arg(repo_id)::bigint AND reserved;

-- name: ReplayInsertClaimOwner :execrows
-- An owner of a reservation the revocation journal brings back (R-REPO-061, R-AUTHZ-031): only when the restored database holds
-- its principal or its CI issuer, so a replay never fails on an identity deleted after the backup. It is an owner since the act.
INSERT INTO namespace_claim_owners (id, repo_id, pattern, owner_kind, principal_id, ci_issuer_id, ci_repository_id, display, added_at)
SELECT sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(pattern)::text,
       CASE WHEN sqlc.arg(principal_id)::text = '' THEN 'ci_repository' ELSE 'principal' END,
       NULLIF(sqlc.arg(principal_id)::text, '')::uuid, NULLIF(sqlc.arg(ci_issuer_id)::text, '')::uuid,
       NULLIF(sqlc.arg(ci_repository_id)::text, ''), sqlc.arg(display)::text, sqlc.arg(added_at)::text::timestamptz
 WHERE (sqlc.arg(principal_id)::text <> '' AND EXISTS (SELECT 1 FROM principal WHERE id::text = sqlc.arg(principal_id)::text))
    OR (sqlc.arg(principal_id)::text = '' AND sqlc.arg(ci_repository_id)::text <> ''
        AND EXISTS (SELECT 1 FROM ci_issuers WHERE id::text = sqlc.arg(ci_issuer_id)::text))
ON CONFLICT DO NOTHING;

-- name: ReplayRetainClaimOwners :execrows
-- The owners of a reservation that a replayed entry does not name go; one added after the act stays (R-REPO-061, R-AUTHZ-031). An owner is
-- the identity namespace_claim_owners_unique keys it with.
DELETE FROM namespace_claim_owners
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND pattern = sqlc.arg(pattern)::text AND added_at <= sqlc.arg(at)::text::timestamptz
   AND NOT coalesce(principal_id::text, ci_issuer_id::text || ':' || ci_repository_id) = ANY(sqlc.arg(owners)::text[]);

-- name: ReplayDeleteClaimOwner :execrows
-- An owner the revocation journal took from a reservation, by its identity (R-REPO-061, R-AUTHZ-031).
DELETE FROM namespace_claim_owners
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND pattern = sqlc.arg(pattern)::text
   AND ((sqlc.arg(principal_id)::text <> '' AND principal_id::text = sqlc.arg(principal_id)::text)
     OR (sqlc.arg(principal_id)::text = '' AND ci_issuer_id::text = sqlc.arg(ci_issuer_id)::text
         AND ci_repository_id = sqlc.arg(ci_repository_id)::text));
