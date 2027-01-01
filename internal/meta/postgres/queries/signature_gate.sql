-- The statements of the signature gate of a repository, stage 3 of the signatures (signatures.md R-SIG-061 to R-SIG-067, R-SIG-073;
-- internal/signatures/store/gate.go). A project travels as its uuid's text, '' for the installation's scope; a digest as bytea.

-- name: SignatureGateRows :many
-- The counting signatures (the roles publisher and provenance, R-SIG-062) of the subjects attached in the repositories of a gate's view,
-- with what the gate judges each by (R-SIG-066): the integrity state, the key IDs, the OIDC issuer and the identity of the signer, and the
-- trust row of the scope (the project's when one exists, else the installation's) with its anchors, the timestamping anchors its time rests on and the epoch it was computed under;
-- beside a project's row the installation's of the same signature, which decides for the installation's chosen anchors where only the
-- project proves the time (R-SIG-062); whether Quader issued the signature itself (identity_id, stage 2), which never passes (R-SIG-062), and whether it is past the end date
-- its signer set, which never passes either (Q-SIG-28240). The signature's id names what
-- passed an artifact in the API's member gate (R-SIG-073).
SELECT s.id, s.subject_sha256, s.state, s.key_ids,
       COALESCE(s.signer ->> 'oidcIssuer', '')::text AS oidc_issuer, COALESCE(s.signer ->> 'identity', '')::text AS identity,
       (s.identity_id IS NOT NULL)::boolean AS issued, signature_expired(s.signer)::boolean AS expired,
       (t.signature_id IS NOT NULL)::boolean AS has_trust, COALESCE(t.state, '')::text AS trust_state,
       COALESCE(t.anchor_ids, '{}')::bigint[] AS trust_anchor_ids, COALESCE(t.time_anchor_ids, '{}')::bigint[] AS trust_time_anchor_ids,
       COALESCE(t.anchor_epoch, 0)::bigint AS trust_epoch, (t.project_id IS NOT NULL)::boolean AS of_project,
       (i.signature_id IS NOT NULL)::boolean AS has_installation, COALESCE(i.state, '')::text AS installation_state,
       COALESCE(i.anchor_ids, '{}')::bigint[] AS installation_anchor_ids, COALESCE(i.time_anchor_ids, '{}')::bigint[] AS installation_time_anchor_ids,
       COALESCE(i.anchor_epoch, 0)::bigint AS installation_epoch
  FROM signatures s
  LEFT JOIN LATERAL (SELECT x.signature_id, x.project_id, x.state, x.anchor_ids, x.time_anchor_ids, x.anchor_epoch
                       FROM signature_trust x
                      WHERE x.signature_id = s.id
                        AND (x.project_id IS NULL OR x.project_id::text = sqlc.arg(project_id)::text)
                      ORDER BY x.project_id NULLS LAST
                      LIMIT 1) AS t ON true
  LEFT JOIN signature_trust i ON i.signature_id = s.id AND i.project_id IS NULL AND t.project_id IS NOT NULL
 WHERE s.subject_sha256 = ANY(sqlc.arg(subjects)::bytea[])
   AND s.role IN ('publisher', 'provenance')
   AND EXISTS (SELECT 1 FROM signature_attachments a WHERE NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                AND a.signature_id = s.id AND a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]))
 ORDER BY s.id;

-- name: SignatureGateFetches :many
-- The state of the background fetch of the subjects' signatures in the remote repositories of a gate's view (R-SIG-067), and how long ago
-- the last run ended, 0 for none.
SELECT f.repo_id, f.target::text AS target, f.subject_sha256, (f.queued_at IS NOT NULL)::boolean AS queued,
       (f.fetched_at IS NOT NULL)::boolean AS fetched, (f.failed_at IS NOT NULL)::boolean AS failed,
       COALESCE(EXTRACT(EPOCH FROM now() - GREATEST(f.fetched_at, f.failed_at)), 0)::float8 AS ended_seconds
  FROM signature_fetches f
 WHERE f.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND f.subject_sha256 = ANY(sqlc.arg(subjects)::bytea[]);

-- name: SignatureGateFiles :many
-- What the gate asks of signature files the repository holds (R-SIG-063, H-1197), per digest: whether the verifier read it as a signature
-- of a file the repository holds (a signature it carries is valid, or no_key: read whole, its key not known here), and whether such a check
-- is still to come (pending against a stored file). A file the verifier could not read (malformed, unsupported, failed), whose signature
-- does not verify (invalid) or that signs no file the repository holds is neither, and the gate judges it as an artifact. Within the bound
-- of an object. The signatures a file carries are those attached in the repository to its item, which the attachment follows (R-SIG-004):
-- the file read whole, or each object located inside it (an attestation of a PyPI provenance, keyed by its own digest, R-PYPI-027).
SELECT c.blob_sha256::bytea AS sha256,
       bool_or(s.state IN ('valid', 'no_key'))::boolean AS read,
       bool_or(s.state = 'pending')::boolean AS pending
  FROM items c
  JOIN signature_attachments a ON a.item_id = c.id AND a.repo_id = c.repo_id
  JOIN signatures s ON s.id = a.signature_id
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.blob_sha256 = ANY(sqlc.arg(digests)::bytea[]) AND c.trashed_at IS NULL
   AND o.size <= sqlc.arg(max_size)::bigint
   AND s.state IN ('valid', 'no_key', 'pending')
   AND EXISTS (SELECT 1 FROM items i
                WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.blob_sha256 = s.subject_sha256 AND i.trashed_at IS NULL)
 GROUP BY c.blob_sha256;

-- name: SignatureGateAnchors :many
-- Every anchor as the replica's snapshot of the gate holds it (R-SIG-066): its scope and key for the references of a repository's member,
-- whether it is switched on, and the epoch of the write that last narrowed it.
SELECT id, scope, COALESCE(project_id::text, '')::text AS project_id, key, enabled, narrowed_epoch
  FROM signature_anchors
 ORDER BY id;

-- name: SignatureGateBlocks :many
-- Every block with the epoch its creation raised (R-SIG-066).
SELECT id, kind, value, COALESCE(issuer, '')::text AS issuer, anchor_epoch FROM signature_blocks ORDER BY id;

-- name: SignatureGateSettings :one
-- The switch for project Owners and the anchor epoch, for the replica's snapshot.
SELECT project_anchors, anchor_epoch FROM signature_settings WHERE id;

-- name: SignatureGatePrioritize :execrows
-- The priority work of a waiting download (R-SIG-067): the subjects' pending signatures, and those a waiting signature file carries, are
-- due at priority 0 now: those attached to its item, as SignatureGateFiles reads them.
UPDATE signatures SET priority = 0, not_before = LEAST(not_before, now())
 WHERE (subject_sha256 = ANY(sqlc.arg(subjects)::bytea[]) OR object_sha256 = ANY(sqlc.arg(subjects)::bytea[])
        OR id IN (SELECT a.signature_id FROM signature_attachments a JOIN items c ON c.id = a.item_id
                   WHERE c.blob_sha256 = ANY(sqlc.arg(subjects)::bytea[]) AND c.trashed_at IS NULL))
   AND due AND state = 'pending' AND (priority > 0 OR not_before > now());

-- name: SignatureGateRaiseFetch :execrows
-- The priority work of a waiting download (R-SIG-067): the waiting job signature-fetch of a target runs first. An enqueue of a key that
-- waits returns the waiting job unchanged, so the gate raises it here; a job that runs already is left alone.
UPDATE job SET priority = 0, run_at = LEAST(run_at, now())
 WHERE kind = 'signature-fetch' AND dedup_key = ANY(sqlc.arg(keys)::text[]) AND state = 'queued' AND (priority > 0 OR run_at > now());

-- name: SignatureRefusalRecord :exec
-- A download a gate refused (R-SIG-073): one row per repository and artifact; a second refusal raises last_at and count.
INSERT INTO signature_refusals (repo_id, subject_sha256, path, reason)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(subject)::bytea, sqlc.arg(path)::text, sqlc.arg(reason)::text)
ON CONFLICT (repo_id, subject_sha256) DO UPDATE
   SET path = EXCLUDED.path, reason = EXCLUDED.reason, last_at = now(), count = signature_refusals.count + 1;

-- name: SignatureRefusalsExpire :execrows
-- The refused downloads older than signatures.gate.refusals_retention, removed by discovery (R-SIG-073).
DELETE FROM signature_refusals WHERE last_at < now() - make_interval(secs => sqlc.arg(retention_seconds)::float8);

-- name: SignatureAnchorNarrowed :exec
-- A write that narrowed an anchor records the epoch it raised (R-SIG-066).
UPDATE signature_anchors SET narrowed_epoch = sqlc.arg(epoch)::bigint WHERE id = sqlc.arg(id)::bigint;

-- name: SignatureBlockEpoch :exec
-- A new block records the epoch its creation raised (R-SIG-066).
UPDATE signature_blocks SET anchor_epoch = sqlc.arg(epoch)::bigint WHERE id = sqlc.arg(id)::bigint;

-- name: SignatureGateAnchorRefs :many
-- The anchors a repository's member signatures.anchors may name (R-SIG-061): every anchor of the installation's scopes and those of the
-- repository's project (by its key), as "<scope>/<key>"; authority says that it is a timestamping authority, which knows no signer and is
-- no reference.
SELECT (a.scope || '/' || a.key)::text AS ref, COALESCE(a.material -> 'ca' ->> 'use' = 'timestamping', false)::boolean AS authority
  FROM signature_anchors a
 WHERE a.project_id IS NULL OR a.project_id = (SELECT p.id FROM project p WHERE p.key = sqlc.arg(project_key)::text)
 ORDER BY 1;
