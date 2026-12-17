-- The signing keys of the repositories whose format signs an index it builds (repositories-and-proxy.md R-REPO-080): the custody
-- internal/repokeys is the only user. A time travels as text and is cast to timestamptz here, a principal id as text cast to uuid, the
-- way the format statements do; a principal is read back as "<kind>:<name>", the empty string when it is gone.

-- name: RepoKeysNow :one
-- The transaction's time, to the second as RFC 3339 text: the creation time of a generated key is this minus one hour (Q-DEB-30), and
-- an import is judged against it.
SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')::text AS now;

-- name: RepoKeysRepo :many
-- The repository an operation names: its reference "<project>/<key>", its format and class. No row for an unknown id.
SELECT r.id, p.key::text AS project, (p.key || '/' || r.key)::text AS ref, r.format::text AS format, r.class::text AS class
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: RepoKeysRepoLocked :many
-- The same row, locked against a concurrent change of the repository's keys: every write operation starts here, so the statements
-- after it (READ COMMITTED) see what the operation before it committed, and a request that lost the race finds the next key it
-- would have created.
SELECT r.id, p.key::text AS project, (p.key || '/' || r.key)::text AS ref, r.format::text AS format, r.class::text AS class
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint
   FOR NO KEY UPDATE OF r;

-- name: RepoKeysOf :many
-- Every key of a repository in every state, oldest first, without its private part: times as RFC 3339 text in UTC, an absent time or
-- principal as the empty string. The secret is RepoKeysSealed, read for a signing call alone.
SELECT k.id::text AS id, k.repo_id, k.format, k.kind, k.fingerprint, COALESCE(k.key_name, '')::text AS key_name,
       k.algorithm::int AS algorithm, k.bits::int AS bits,
       to_char(k.key_created AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS key_created,
       COALESCE(to_char(k.bound_since AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS bound_since,
       k.state, k.origin, k.public_key,
       to_char(k.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')::text AS created_at,
       COALESCE(cp.kind || ':' || cp.name, '')::text AS created_by,
       COALESCE(to_char(k.promoted_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS promoted_at,
       COALESCE(pp.kind || ':' || pp.name, '')::text AS promoted_by,
       COALESCE(to_char(k.withheld_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS withheld_at,
       COALESCE(to_char(k.retired_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'), '')::text AS retired_at,
       COALESCE(rp.kind || ':' || rp.name, '')::text AS retired_by
  FROM repo_signing_keys k
  LEFT JOIN principal cp ON cp.id = k.created_by
  LEFT JOIN principal pp ON pp.id = k.promoted_by
  LEFT JOIN principal rp ON rp.id = k.retired_by
 WHERE k.repo_id = sqlc.arg(repo_id)::bigint
 ORDER BY k.created_at, k.id;

-- name: RepoKeysLock :exec
-- Locks the key rows of a repository: every change of a repository's keys waits for the one before it, so the partial unique indexes
-- are never the way two requests find out about each other.
SELECT id FROM repo_signing_keys WHERE repo_id = sqlc.arg(repo_id)::bigint ORDER BY id FOR UPDATE;

-- name: RepoKeysSealed :many
-- The sealed private keys of the keys that may sign (state primary or next), primary first. A key without a private part is not listed.
SELECT id::text AS id, fingerprint, state, private_key::text AS sealed
  FROM repo_signing_keys
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND state IN ('primary', 'next') AND private_key IS NOT NULL
 ORDER BY (state = 'primary') DESC, created_at, id;

-- name: RepoKeysFingerprintKnown :one
-- Whether any repository holds the fingerprint in any state: a retired or withheld key cannot come back by import (Q-DEB-31).
SELECT EXISTS (SELECT 1 FROM repo_signing_keys WHERE fingerprint = sqlc.arg(fingerprint)::text) AS known;

-- name: RepoKeysInsert :exec
-- A new key. A primary key is promoted at insertion; a next key is not. private_key is the sealed secret.
INSERT INTO repo_signing_keys (id, repo_id, format, kind, fingerprint, key_name, algorithm, bits, key_created, bound_since, state,
                               origin, public_key, private_key, created_by, promoted_at, promoted_by)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(repo_id)::bigint, sqlc.arg(format)::text, sqlc.arg(kind)::text,
        sqlc.arg(fingerprint)::text, NULLIF(sqlc.arg(key_name)::text, ''), sqlc.arg(algorithm)::smallint, sqlc.arg(bits)::int,
        sqlc.arg(key_created)::text::timestamptz, NULLIF(sqlc.arg(bound_since)::text, '')::timestamptz,
        sqlc.arg(state)::text, sqlc.arg(origin)::text, sqlc.arg(public_key)::text, sqlc.arg(private_key)::text,
        NULLIF(sqlc.arg(created_by)::text, '')::uuid,
        CASE WHEN sqlc.arg(state)::text = 'primary' THEN now() END,
        CASE WHEN sqlc.arg(state)::text = 'primary' THEN NULLIF(sqlc.arg(created_by)::text, '')::uuid END);

-- name: RepoKeysSetState :execrows
-- Moves a key that is not retired to a state without erasing anything: promotion (primary), reinstatement (primary or next) and the
-- replay's withholding. withheld_at is set exactly for the withheld state, promoted_at and promoted_by at each entry into primary.
UPDATE repo_signing_keys
   SET state = sqlc.arg(state)::text,
       promoted_at = CASE WHEN sqlc.arg(state)::text = 'primary' THEN now() ELSE promoted_at END,
       promoted_by = CASE WHEN sqlc.arg(state)::text = 'primary' THEN NULLIF(sqlc.arg(actor)::text, '')::uuid ELSE promoted_by END,
       withheld_at = CASE WHEN sqlc.arg(state)::text = 'withheld' THEN now() ELSE NULL END
 WHERE id = sqlc.arg(id)::text::uuid AND state <> 'retired';

-- name: RepoKeysRetire :execrows
-- Retires a key: the private key is erased, the public part stays so that the record of which key signed which generation stays
-- readable (R-REPO-080).
UPDATE repo_signing_keys
   SET state = 'retired', private_key = NULL, retired_at = now(), withheld_at = NULL,
       retired_by = NULLIF(sqlc.arg(retired_by)::text, '')::uuid
 WHERE id = sqlc.arg(id)::text::uuid AND state <> 'retired';

-- name: RepoKeysSealedAfter :many
-- One batch of the re-seal walk of secrets-reencrypt (R-ARCH-021 rotation step 3): the sealed private keys after an id cursor, locked
-- so that a concurrent promotion or retirement waits. A retired key has no private key and is not listed.
SELECT id::text AS id, private_key::text AS private_key
  FROM repo_signing_keys
 WHERE private_key IS NOT NULL
   AND id::text > sqlc.arg(after_id)::text
 ORDER BY id::text
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: RepoKeysUpdateSealed :exec
UPDATE repo_signing_keys
   SET private_key = sqlc.arg(sealed)::text
 WHERE id = sqlc.arg(id)::text::uuid AND private_key IS NOT NULL;
