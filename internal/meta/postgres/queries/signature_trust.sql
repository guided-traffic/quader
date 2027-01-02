-- The statements of the verification, the trust step and the management of signatures on artifacts (signatures.md R-SIG-008,
-- R-SIG-011, R-SIG-012, R-SIG-015 to R-SIG-021, R-SIG-034, R-SIG-038, R-SIG-039; internal/signatures/store and internal/signatures/job).
-- The conventions of queries/signatures.sql hold: every parameter carries its type, a time travels as RFC 3339 text ('' for none), a
-- batch travels as parallel arrays, one element per row. A project travels as its uuid's text, '' for the installation's scope; an
-- anchor set travels as the text of a bigint array ('{1,2}').

-- name: SignatureSettings :one
-- The one row with the name of its last writer, the public Sigstore root the task stored and its last confirmation, and the backlog: signatures due or waiting
-- for their check, and trust rows computed under an older anchor epoch.
SELECT st.project_anchors, st.anchor_epoch, st.version, st.updated_at,
       COALESCE(CASE p.kind WHEN 'ci_mapping' THEN 'ci' ELSE p.kind END || ':' || p.name, '')::text AS updated_by_name,
       COALESCE(st.trust_root_error, '')::text AS trust_root_error, st.trust_root_error_at,
       (tr.name IS NOT NULL)::boolean AS root_stored, COALESCE(tr.tuf_version_number, 0)::bigint AS root_tuf_version,
       tr.fetched_at AS root_fetched_at, st.trust_root_checked_at AS root_checked_at, st.trusted_root_held_for, st.npm_keys_held_for,
       (SELECT count(*) FROM signatures s WHERE s.due OR s.state = 'pending')::bigint AS pending,
       (SELECT count(*) FROM signature_trust t WHERE t.anchor_epoch < st.anchor_epoch)::bigint AS stale
  FROM signature_settings st
  LEFT JOIN principal p ON p.id = st.updated_by
  LEFT JOIN signature_trust_roots tr ON tr.name = 'trusted_root.json'
 WHERE st.id;

-- name: SignatureLockSettings :one
-- The switch, the version and the epoch, locked for a write of the switch or of a project anchor.
SELECT project_anchors, version, anchor_epoch FROM signature_settings WHERE id FOR UPDATE;

-- name: SignatureUpdateSwitch :execrows
-- The switch under the row's version (R-SIG-019); the store raises the anchor epoch when its value changed (R-SIG-012).
UPDATE signature_settings
   SET project_anchors = sqlc.arg(project_anchors)::boolean, version = version + 1, updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
 WHERE id AND version = sqlc.arg(version)::bigint;

-- name: SignatureRaiseEpoch :one
-- A write of an anchor, a block or a stored public root raises the anchor epoch in its transaction (R-SIG-012).
UPDATE signature_settings SET anchor_epoch = anchor_epoch + 1 WHERE id RETURNING anchor_epoch;

-- name: SignatureEpoch :one
-- The anchor epoch, the switch and the hold of the public root and npm's keys (Q-SIG-8430), as a run of the job reads them once.
SELECT anchor_epoch, project_anchors, trusted_root_held_for, npm_keys_held_for FROM signature_settings WHERE id;

-- name: SignatureHoldEpoch :one
-- The anchor epoch, held until the transaction ends (R-SIG-012): a write that raises it waits for the transaction, and the transaction
-- reads the epoch a write committed before it. The job's last statement of a transaction that wrote verdicts: one decided under the
-- anchors of an older epoch is rolled back. The batch after it takes it first, behind the blocks (SignatureBlocksHold).
SELECT anchor_epoch FROM signature_settings WHERE id FOR SHARE;

-- name: SignatureAnchors :many
-- Anchors by id (0: any), by scope ('': every scope but project; 'project': every project's; else that scope) and by project ('': any),
-- in scope order and then by id (the caller orders a scope's anchors by their folded title, Q-HA-511), with the project's key, the creator's name and the number of signatures the anchor knows or, as a
-- timestamping authority, proved the time of: in the installation's scope, or for a project anchor in its project's.
SELECT a.id, a.scope, COALESCE(a.project_id::text, '')::text AS project_id, COALESCE(pr.key, '')::text AS project_key, a.key,
       a.title, a.kind, a.material, a.enabled, COALESCE(a.note, '')::text AS note, a.version, a.created_at, a.updated_at, a.suspended_at,
       COALESCE(CASE p.kind WHEN 'ci_mapping' THEN 'ci' ELSE p.kind END || ':' || p.name, '')::text AS created_by_name,
       (SELECT count(*) FROM signature_trust t
         WHERE (t.anchor_ids @> ARRAY[a.id]::bigint[] OR (t.time_anchor_ids <> '{}' AND t.time_anchor_ids @> ARRAY[a.id]::bigint[]))
           AND t.project_id IS NOT DISTINCT FROM a.project_id)::bigint AS signatures
  FROM signature_anchors a
  LEFT JOIN project pr ON pr.id = a.project_id
  LEFT JOIN principal p ON p.id = a.created_by
 WHERE (sqlc.arg(id)::bigint = 0 OR a.id = sqlc.arg(id)::bigint)
   AND (sqlc.arg(project_id)::text = '' OR a.project_id::text = sqlc.arg(project_id)::text)
   AND (sqlc.arg(id)::bigint <> 0 OR sqlc.arg(project_id)::text <> ''
        OR (sqlc.arg(scope)::text = '' AND a.scope <> 'project') OR a.scope = sqlc.arg(scope)::text)
 ORDER BY CASE a.scope WHEN 'shipped' THEN 0 WHEN 'configuration' THEN 1 WHEN 'installation' THEN 2 ELSE 3 END, a.id;

-- name: SignatureAnchorLock :many
-- One anchor, locked for a change.
SELECT id, scope, COALESCE(project_id::text, '')::text AS project_id, key, title, kind, material, enabled,
       COALESCE(note, '')::text AS note, version, suspended_at
  FROM signature_anchors WHERE id = sqlc.arg(id)::bigint FOR UPDATE;

-- name: SignatureAnchorLockShipped :many
-- A shipped anchor by its key, locked for a change: its ID is the one quader migrate gave it in this database.
SELECT id, title, kind, material, enabled, COALESCE(note, '')::text AS note
  FROM signature_anchors WHERE scope = 'shipped' AND project_id IS NULL AND key = sqlc.arg(key)::text FOR UPDATE;

-- name: SignatureAnchorsOfScope :many
-- Every anchor of a scope that names no project (shipped, configuration), locked, for quader migrate's declared state.
SELECT id, key, title, kind, material, enabled, COALESCE(note, '')::text AS note, suspended_at
  FROM signature_anchors WHERE scope = sqlc.arg(scope)::text AND project_id IS NULL
 ORDER BY key FOR UPDATE;

-- name: SignatureAnchorInsert :many
-- A new anchor; no row when the key is taken in the scope and project.
INSERT INTO signature_anchors (scope, project_id, key, title, kind, material, enabled, note, created_by)
VALUES (sqlc.arg(scope)::text, NULLIF(sqlc.arg(project_id)::text, '')::uuid, sqlc.arg(key)::text, sqlc.arg(title)::text,
        sqlc.arg(kind)::text, sqlc.arg(material)::jsonb, sqlc.arg(enabled)::boolean, NULLIF(sqlc.arg(note)::text, ''),
        NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (scope, project_id, key) DO NOTHING
RETURNING id;

-- name: SignatureProjectAnchorCount :one
-- The trust anchors a project holds, switched off or on (R-SIG-019).
SELECT count(*) FROM signature_anchors WHERE scope = 'project' AND project_id = sqlc.arg(project_id)::text::uuid;

-- name: SignatureAnchorUpdate :execrows
-- The members of an anchor a change may set; its version rises. A decision about the anchor (decided: an administrator's change or the
-- Helm values', not the replay's or a release's) that leaves it on or gives it other material ends the mark of a restore (R-SIG-041).
UPDATE signature_anchors
   SET title = sqlc.arg(title)::text, kind = sqlc.arg(kind)::text, material = sqlc.arg(material)::jsonb,
       enabled = sqlc.arg(enabled)::boolean, note = NULLIF(sqlc.arg(note)::text, ''), version = version + 1, updated_at = now(),
       suspended_at = CASE WHEN sqlc.arg(decided)::boolean AND (sqlc.arg(enabled)::boolean OR material IS DISTINCT FROM sqlc.arg(material)::jsonb)
                           THEN NULL ELSE suspended_at END
 WHERE id = sqlc.arg(id)::bigint;

-- name: SignatureAnchorSuspended :exec
-- Marks an anchor the replay suspended (R-SIG-041); a second pass leaves the first time.
UPDATE signature_anchors SET suspended_at = now(), version = version + 1 WHERE id = sqlc.arg(id)::bigint AND suspended_at IS NULL;

-- name: SignatureAnchorDelete :execrows
-- Removes an anchor.
DELETE FROM signature_anchors WHERE id = sqlc.arg(id)::bigint;

-- name: SignatureAnchorsEnabled :many
-- Every anchor that is switched on, in id order: what the job builds its scopes from (R-SIG-008, R-SIG-016). The caller drops the
-- project anchors while the switch is off.
SELECT id, scope, COALESCE(project_id::text, '')::text AS project_id, key, title, kind, material
  FROM signature_anchors WHERE enabled ORDER BY id;

-- name: SignatureAnchorRefs :many
-- The titles and scopes of anchors, by id.
SELECT id, title, scope FROM signature_anchors WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id;

-- name: SignatureBlocks :many
-- Blocks by id (an empty list: every block), newest first, with the creator's name and the signatures they block in the
-- installation's scope.
SELECT b.id, b.kind, b.value, COALESCE(b.issuer, '')::text AS issuer, b.reason, b.created_at,
       COALESCE(CASE p.kind WHEN 'ci_mapping' THEN 'ci' ELSE p.kind END || ':' || p.name, '')::text AS created_by_name,
       (SELECT count(*) FROM signature_trust t WHERE t.block_id = b.id AND t.project_id IS NULL)::bigint AS signatures
  FROM signature_blocks b
  LEFT JOIN principal p ON p.id = b.created_by
 WHERE cardinality(sqlc.arg(ids)::bigint[]) = 0 OR b.id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY b.created_at DESC, b.id DESC;

-- name: SignatureBlockInsert :many
-- A new block; no row when the same signer is blocked already.
INSERT INTO signature_blocks (kind, value, issuer, reason, created_by)
VALUES (sqlc.arg(kind)::text, sqlc.arg(value)::text, NULLIF(sqlc.arg(issuer)::text, ''), sqlc.arg(reason)::text,
        NULLIF(sqlc.arg(actor)::text, '')::uuid)
ON CONFLICT (kind, value, issuer) DO NOTHING
RETURNING id;

-- name: SignatureBlockDelete :many
-- Lifts a block and answers what it blocked.
DELETE FROM signature_blocks WHERE id = sqlc.arg(id)::bigint
RETURNING kind, value, COALESCE(issuer, '')::text AS issuer;

-- name: SignatureFindingHolders :many
-- The repositories that hold an attachment of an invalid signature (kind invalid) or of a signature whose installation trust row is
-- blocked (kind blocked).
SELECT DISTINCT r.id AS repo_id, pr.key AS project_key, r.key AS repo_key, r.format
  FROM signature_attachments a
  JOIN signatures s ON s.id = a.signature_id AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
  JOIN repositories r ON r.id = a.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE ('invalid' = ANY(sqlc.arg(kinds)::text[]) AND s.state = 'invalid')
    OR ('blocked' = ANY(sqlc.arg(kinds)::text[])
        AND EXISTS (SELECT 1 FROM signature_trust t WHERE t.signature_id = s.id AND t.project_id IS NULL AND t.state = 'blocked'))
 ORDER BY pr.key, r.key;

-- name: SignatureFindings :many
-- One page of findings, newest first (R-SIG-038): invalid signatures with an attachment, found when they were checked, and signatures
-- whose installation trust row is blocked, found when it was computed; within the repositories asked (all_repos, or repo_ids), one
-- repository (repo_id, 0 none), a fragment of the signer's text or a key ID in any case (q, textfold.Pattern of it, Q-HA-511), after the cursor (after_at, after_id).
SELECT f.signature_id, f.kind, f.scheme, f.role, f.reason, f.signer, f.subject_sha256, f.subject_name, f.found_at, f.block_id
  FROM (SELECT s.id AS signature_id, 'invalid'::text AS kind, o.scheme, s.role, COALESCE(s.reason, '')::text AS reason, s.signer,
               s.subject_sha256, COALESCE(s.subject_name, '')::text AS subject_name,
               COALESCE(s.checked_at, s.received_at)::timestamptz AS found_at, 0::bigint AS block_id, s.key_ids
          FROM signatures s
          JOIN signature_objects o ON o.sha256 = s.object_sha256
         WHERE s.state = 'invalid' AND 'invalid' = ANY(sqlc.arg(kinds)::text[])
        UNION ALL
        SELECT s.id, 'blocked'::text, o.scheme, s.role, COALESCE(s.reason, '')::text, s.signer, s.subject_sha256,
               COALESCE(s.subject_name, '')::text, t.computed_at, COALESCE(t.block_id, 0)::bigint, s.key_ids
          FROM signature_trust t
          JOIN signatures s ON s.id = t.signature_id
          JOIN signature_objects o ON o.sha256 = s.object_sha256
         WHERE t.state = 'blocked' AND t.project_id IS NULL AND 'blocked' = ANY(sqlc.arg(kinds)::text[])) AS f
 WHERE EXISTS (SELECT 1 FROM signature_attachments a
                WHERE a.signature_id = f.signature_id AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                  AND (sqlc.arg(all_repos)::boolean OR a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]))
                  AND (sqlc.arg(repo_id)::bigint = 0 OR a.repo_id = sqlc.arg(repo_id)::bigint))
   AND (sqlc.arg(q)::text = '' OR COALESCE(f.signer::text, '') ~ sqlc.arg(q)::text
        OR EXISTS (SELECT 1 FROM unnest(f.key_ids) k WHERE k ~ sqlc.arg(q)::text))
   AND (sqlc.arg(after_at)::text = ''
        OR (f.found_at, f.signature_id) < (NULLIF(sqlc.arg(after_at)::text, '')::timestamptz, sqlc.arg(after_id)::bigint))
 ORDER BY f.found_at DESC, f.signature_id DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: SignatureFindingFiles :many
-- Where the signatures of a page are held within the repositories asked: per repository with an attachment, the files of the
-- subject's blob there ('' when the repository holds only the attachment, as an npm registry signature's: then a row per location of the
-- attachment, with the subject's name), at most per_signature rows per signature, those of the repository repo_id (0: none) before the
-- others.
SELECT x.signature_id, x.repo_id, x.project_key, x.repo_key, x.format, x.path, x.location, x.subject_name
  FROM (SELECT h.signature_id, h.repo_id, h.project_key, h.repo_key, h.format, h.path, h.location, h.subject_name,
               row_number() OVER (PARTITION BY h.signature_id ORDER BY h.repo_id = sqlc.arg(repo_id)::bigint DESC, h.project_key, h.repo_key, h.path, h.location) AS n
          FROM (SELECT DISTINCT a.signature_id, r.id AS repo_id, pr.key AS project_key, r.key AS repo_key, r.format,
                       COALESCE(i.path, '')::text AS path, (CASE WHEN i.id IS NULL THEN a.location ELSE '' END)::text AS location,
                       (CASE WHEN i.id IS NULL THEN COALESCE(s.subject_name, '') ELSE '' END)::text AS subject_name
                  FROM signature_attachments a
                  JOIN signatures s ON s.id = a.signature_id AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                  JOIN repositories r ON r.id = a.repo_id
                  JOIN project pr ON pr.id = r.project_id
                  LEFT JOIN items i ON i.repo_id = a.repo_id AND i.blob_sha256 = s.subject_sha256 AND i.kind = 'file'
                                   AND i.trashed_at IS NULL
                 WHERE a.signature_id = ANY(sqlc.arg(signature_ids)::bigint[])
                   AND (sqlc.arg(all_repos)::boolean OR a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]))) AS h) AS x
 WHERE x.n <= sqlc.arg(per_signature)::bigint
 ORDER BY x.signature_id, x.project_key, x.repo_key, x.path, x.location;

-- name: SignatureViews :many
-- The signatures of the subjects (or npm's subject names) attached in the repositories asked, with their object's scheme, media type
-- and size, and their trust row in the scope: the project's row when one exists, else the installation's; with the current epoch; whether
-- the signature is past the end date its signer set (Q-SIG-28240); and
-- for a signature Quader made itself the identity that made it (R-SIG-055), and for its receipt attestation the bundle the API decodes
-- (about 2.5 KiB, read for that signature alone) and where the job serves it (signing_attestations, 00105).
SELECT s.id, s.object_sha256, s.part, s.subject_sha256, COALESCE(s.subject_name, '')::text AS subject_name, s.role,
       COALESCE(s.predicate_type, '')::text AS predicate_type, s.content_sha256, COALESCE(s.content_locator, '')::text AS content_locator,
       s.state, COALESCE(s.reason, '')::text AS reason, s.signer, s.key_ids, s.signed_digest, COALESCE(s.digest_alg, '')::text AS digest_alg,
       s.claimed_at, s.proven_at, COALESCE(s.time_proof, '')::text AS time_proof, s.received_at, s.checked_at, s.due, s.priority,
       s.attempts, s.not_before, signature_expired(s.signer)::boolean AS expired,
       o.scheme, COALESCE(o.media_type, '')::text AS media_type, o.size AS object_size,
       (t.signature_id IS NOT NULL)::boolean AS has_trust, COALESCE(t.project_id::text, '')::text AS trust_project_id,
       COALESCE(t.state, '')::text AS trust_state, COALESCE(t.anchor_ids, '{}')::bigint[] AS trust_anchor_ids,
       COALESCE(t.block_id, 0)::bigint AS trust_block_id, COALESCE(t.anchor_epoch, 0)::bigint AS trust_epoch, t.computed_at AS trust_computed_at,
       (SELECT st.anchor_epoch FROM signature_settings st WHERE st.id)::bigint AS current_epoch,
       COALESCE(s.identity_id, 0)::bigint AS identity_id, COALESCE(si.subject, '')::text AS identity_subject,
       COALESCE(si.cert_sha256, ''::bytea)::bytea AS identity_cert_sha256, COALESCE(si.state, '')::text AS identity_state,
       (CASE WHEN sa.signature_id IS NOT NULL THEN o.raw END)::bytea AS issued_bundle,
       COALESCE(sa.served_as, '')::text AS served_as, COALESCE(sa.api_reason, '')::text AS served_reason
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
  LEFT JOIN signing_identities si ON si.id = s.identity_id
  LEFT JOIN LATERAL (SELECT x.signature_id, x.served_as, x.api_reason
                       FROM signing_attestations x
                      WHERE s.identity_id IS NOT NULL AND x.signature_id = s.id
                      LIMIT 1) AS sa ON true
  LEFT JOIN LATERAL (SELECT x.signature_id, x.project_id, x.state, x.anchor_ids, x.block_id, x.anchor_epoch, x.computed_at
                       FROM signature_trust x
                      WHERE x.signature_id = s.id
                        AND (x.project_id IS NULL OR x.project_id::text = sqlc.arg(project_id)::text)
                      ORDER BY x.project_id NULLS LAST
                      LIMIT 1) AS t ON true
 WHERE (s.subject_sha256 = ANY(sqlc.arg(subjects)::bytea[]) OR s.subject_name = ANY(sqlc.arg(subject_names)::text[]))
   AND EXISTS (SELECT 1 FROM signature_attachments a WHERE NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                AND a.signature_id = s.id AND a.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]))
 ORDER BY s.id;

-- name: SignatureViewAttachments :many
-- The attachments of signatures in the repositories asked.
SELECT repo_id, signature_id, location, COALESCE(item_id, 0)::bigint AS item_id, source, COALESCE(name, '')::text AS name, created_at
  FROM signature_attachments a
 WHERE NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
   AND signature_id = ANY(sqlc.arg(signature_ids)::bigint[]) AND repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
 ORDER BY signature_id, repo_id, location;

-- name: SignatureObjectHolders :many
-- The repositories that hold an attachment of a signature of the object (the permission of its download, R-SIG-034), each with the
-- attachment's location and the subject's name.
SELECT DISTINCT r.id AS repo_id, pr.key AS project_key, r.key AS repo_key, r.format, a.location, COALESCE(s.subject_name, '')::text AS subject_name
  FROM signatures s
  JOIN signature_attachments a ON a.signature_id = s.id AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
  JOIN repositories r ON r.id = a.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE s.object_sha256 = sqlc.arg(sha256)::bytea
 ORDER BY pr.key, r.key, a.location;

-- name: SignatureDueRows :many
-- The due signatures whose time has come, by priority and then not_before, but those the run has in flight; with their object, what
-- the blobs table knows of their subject (subject_stored false: no blob has the digest) and of their object (object_stored false: no
-- bytes of its own and no blob has its item blob, Q-SIG-496), and the arrivals the row has seen, which the check's deferral compares
-- (Q-SIG-494). One job runs at a time (coalesce), so nothing is locked across a check.
SELECT s.id, s.object_sha256, s.part, s.subject_sha256, COALESCE(s.subject_name, '')::text AS subject_name, s.role,
       s.content_sha256, COALESCE(s.content_locator, '')::text AS content_locator, s.state, s.signed_digest,
       COALESCE(s.digest_alg, '')::text AS digest_alg, s.priority, s.attempts, s.not_before, s.arrivals,
       COALESCE(s.publisher::text, '')::text AS publisher,
       o.scheme, COALESCE(o.media_type, '')::text AS media_type, o.raw, o.item_blob, COALESCE(o.locator, '')::text AS locator, o.size,
       o.first_seen_at, (o.raw IS NOT NULL OR ob.sha256 IS NOT NULL)::boolean AS object_stored,
       (b.sha256 IS NOT NULL)::boolean AS subject_stored, b.sha512 AS subject_sha512, COALESCE(b.size, 0)::bigint AS subject_size,
       (b.created_at)::timestamptz AS subject_created_at
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
  LEFT JOIN blobs ob ON ob.sha256 = o.item_blob
  LEFT JOIN blobs b ON b.sha256 = s.subject_sha256
 WHERE s.due AND s.not_before <= now() AND NOT (s.id = ANY(sqlc.arg(in_flight)::bigint[]))
 ORDER BY s.priority, s.not_before, s.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: SignatureLockState :many
-- One signature's state, locked for the write of its verdict.
SELECT state FROM signatures WHERE id = sqlc.arg(id)::bigint FOR UPDATE;

-- name: SignatureSetReceived :exec
-- The receipt of a signature (R-SIG-007): the earlier of its object's and its subject's, as the check used it.
UPDATE signatures SET received_at = NULLIF(sqlc.arg(received_at)::text, '')::timestamptz
 WHERE id = sqlc.arg(id)::bigint AND received_at > NULLIF(sqlc.arg(received_at)::text, '')::timestamptz;

-- name: SignatureAddParts :execrows
-- The rows of parts 1 to parts-1 of an object for the subject, subject name and publisher statement of a part-0 row (R-SIG-003): the
-- parts a detector could not name, due at the part-0 row's priority.
INSERT INTO signatures (object_sha256, part, subject_sha256, subject_name, role, content_sha256, content_locator, signed_digest,
                        digest_alg, priority, publisher)
SELECT s.object_sha256, p.part::smallint, s.subject_sha256, s.subject_name, s.role, s.content_sha256, s.content_locator,
       CASE WHEN s.content_sha256 IS NULL AND o.scheme = 'npm-registry' THEN s.signed_digest END,
       CASE WHEN s.content_sha256 IS NULL AND o.scheme = 'npm-registry' THEN s.digest_alg END, s.priority, s.publisher
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 CROSS JOIN generate_series(1, sqlc.arg(parts)::int - 1) AS p(part)
 WHERE s.id = sqlc.arg(id)::bigint AND s.part = 0
ON CONFLICT (object_sha256, part, subject_sha256, subject_name, text_sha256(publisher::text)) DO NOTHING;

-- name: SignatureHoldParts :many
-- Holds, in id order, the rows of the object's other parts that SignatureCopyPartAttachments attaches in a repository that holds none of
-- them yet, whatever their state (R-SIG-008): a verdict or a trust row written meanwhile is read once it has committed, and one written
-- later waits and reads the new attachments.
SELECT p.id FROM signatures p
 WHERE p.id IN (SELECT n.id
                  FROM signatures s
                  JOIN signature_attachments a ON a.signature_id = s.id
                  JOIN signatures n ON n.object_sha256 = s.object_sha256 AND n.subject_sha256 = s.subject_sha256
                                   AND n.subject_name IS NOT DISTINCT FROM s.subject_name AND n.publisher IS NOT DISTINCT FROM s.publisher
                                   AND n.part BETWEEN 1 AND sqlc.arg(parts)::int - 1
                 WHERE s.id = sqlc.arg(id)::bigint
                   AND NOT EXISTS (SELECT 1 FROM signature_attachments x WHERE x.signature_id = n.id AND x.repo_id = a.repo_id))
 ORDER BY p.id
   FOR NO KEY UPDATE OF p;

-- name: SignatureTrustForgetHeld :execrows
-- The installation rows of the checked signatures (valid, no_key) among those held before a further repository attaches them, as
-- SignatureTrustForgetAttached removes them for a detector's batch, and under the same condition (R-SIG-008).
DELETE FROM signature_trust t
 USING signatures s
 WHERE t.signature_id = s.id AND t.project_id IS NULL AND s.id = ANY(sqlc.arg(ids)::bigint[]) AND s.state IN ('valid', 'no_key')
   AND (SELECT st.project_anchors FROM signature_settings st WHERE st.id)
   AND EXISTS (SELECT 1 FROM signature_anchors pa WHERE pa.scope = 'project' AND pa.enabled);

-- name: SignatureCopyPartAttachments :execrows
-- The attachments of a part-0 row, made for the rows of the object's other parts against the same subject, subject name and publisher
-- statement. A part this attaches in a remote whose upstream keys its check reads (SignatureKeyRemotes), and that held none of it, is due
-- again at discovery's priority where no known key verified it or a key refuted it (R-SIG-006, Q-SIG-81550); it answers the parts made
-- due. The update reads the attachments as they were before the copy.
WITH copied AS (
     INSERT INTO signature_attachments (repo_id, signature_id, location, item_id, source, name)
     SELECT a.repo_id, n.id, a.location, a.item_id, a.source, a.name
       FROM signatures s
       JOIN signature_attachments a ON a.signature_id = s.id
       JOIN signatures n ON n.object_sha256 = s.object_sha256 AND n.subject_sha256 = s.subject_sha256
                        AND n.subject_name IS NOT DISTINCT FROM s.subject_name AND n.publisher::text IS NOT DISTINCT FROM s.publisher::text
                        AND n.part BETWEEN 1 AND sqlc.arg(parts)::int - 1
      WHERE s.id = sqlc.arg(id)::bigint
     ON CONFLICT (repo_id, signature_id, location) DO NOTHING
  RETURNING signature_id, repo_id)
UPDATE signatures p SET due = true, priority = 3, attempts = 0, not_before = now()
 WHERE NOT p.due AND (p.state = 'no_key' OR (p.state = 'invalid' AND p.reason = 'signature_mismatch'))
   AND EXISTS (SELECT 1 FROM copied c JOIN repositories r ON r.id = c.repo_id
                WHERE c.signature_id = p.id AND r.class = 'remote' AND r.format IN ('deb', 'rpm', 'apk', 'npm', 'terraform', 'vsx')
                  AND NOT EXISTS (SELECT 1 FROM signature_attachments o WHERE o.signature_id = p.id AND o.repo_id = c.repo_id));

-- name: SignatureInvalidDetails :one
-- What the event signature.invalid names (R-SIG-039): the object, the subject, the scheme, the role, the reason, the signer, the
-- repositories that hold an attachment (at most max_rows, as project/repository) and their count.
SELECT s.object_sha256, s.subject_sha256, COALESCE(s.subject_name, '')::text AS subject_name, o.scheme, s.role,
       COALESCE(s.reason, '')::text AS reason, s.signer,
       ARRAY(SELECT DISTINCT pr.key || '/' || r.key FROM signature_attachments a
               JOIN repositories r ON r.id = a.repo_id JOIN project pr ON pr.id = r.project_id
              WHERE a.signature_id = s.id AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
              ORDER BY 1 LIMIT sqlc.arg(max_rows)::int)::text[] AS repositories,
       (SELECT count(DISTINCT a.repo_id) FROM signature_attachments a WHERE a.signature_id = s.id
           AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL))::bigint AS repository_count
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE s.id = sqlc.arg(id)::bigint;

-- name: SignatureUpstreamKeys :many
-- The keys the upstreams of the remote repositories that attach the signatures announce, for the integrity check alone (R-SIG-006),
-- each from the repository that attaches the signature and from no other: the armored OpenPGP keys of a Debian remote's
-- deb.upstreamKeys or an RPM remote's rpm.upstreamKeys, the PEM keys of an apk remote's apk.upstreamKeys (Q-SIG-515) or a VS Code
-- extension remote's vsx.upstreamKeys (formats/vsx.md Q-VSX-9660), the blob of an npm remote's stored keys document at keys_path, and
-- the blob of a Terraform remote's latest stored download answer of the version whose SHA256SUMS.sig the attachment's location names
-- (the answer lies at <version folder>/download/<os>/<arch> and names the keys in signing_keys, Q-SIG-499), and the blob and the ID of
-- the key a VS Code extension remote stored at <vsx_key_prefix><id> for the .vsix the signature covers, the key its version names
-- (formats/vsx.md R-VSX-015, Q-VSX-66).
-- trash: a trashed .vsix keeps the key its version names, so a check while it lies in the trash reads the verdict its fill proved (R-STOR-022).
SELECT DISTINCT a.signature_id, r.id AS repo_id, r.format,
       COALESCE(CASE r.format WHEN 'deb' THEN r.config -> 'deb' ->> 'upstreamKeys'
                              WHEN 'rpm' THEN r.config -> 'rpm' ->> 'upstreamKeys' END, '')::text AS openpgp_keys,
       COALESCE(CASE r.format WHEN 'apk' THEN r.config -> 'apk' ->> 'upstreamKeys'
                              WHEN 'vsx' THEN r.config -> 'vsx' ->> 'upstreamKeys' END, '')::text AS pem_keys,
       (SELECT e.blob_sha256 FROM remote_cache_entries e
         WHERE r.format = 'npm' AND e.repo_id = r.id AND e.path = sqlc.arg(keys_path)::text AND e.kind = 'metadata'
         ORDER BY e.fetched_at DESC LIMIT 1)::bytea AS npm_keys_blob,
       (SELECT e.blob_sha256 FROM remote_cache_entries e
         WHERE r.format = 'terraform' AND e.repo_id = r.id AND e.kind = 'metadata'
           AND starts_with(e.path, regexp_replace(a.location, '[^/]*$', '') || 'download/')
         ORDER BY e.fetched_at DESC LIMIT 1)::bytea AS terraform_answer_blob,
       vk.blob_sha256::bytea AS vsx_key_blob, COALESCE(vk.key_id, '')::text AS vsx_key_id
  FROM signature_attachments a
  JOIN repositories r ON r.id = a.repo_id
  LEFT JOIN LATERAL (
       SELECT e.blob_sha256, f.key_id
         FROM signatures s
         JOIN items i ON i.repo_id = r.id AND i.blob_sha256 = s.subject_sha256 AND i.kind = 'file'
         JOIN vsx_files f ON f.item_id = i.id AND f.key_id <> ''
         JOIN remote_cache_entries e ON e.repo_id = r.id AND e.kind = 'metadata' AND e.path = sqlc.arg(vsx_key_prefix)::text || f.key_id
        WHERE r.format = 'vsx' AND s.id = a.signature_id
        ORDER BY e.fetched_at DESC LIMIT 1) vk ON true
 WHERE a.signature_id = ANY(sqlc.arg(signature_ids)::bigint[]) AND r.class = 'remote'
   AND r.format IN ('deb', 'rpm', 'apk', 'npm', 'terraform', 'vsx')
 ORDER BY a.signature_id, r.id;

-- name: SignatureDiscovery :one
-- Discovery's cursor and the start of its pass (R-SIG-011).
SELECT discovery_after, discovery_pass_at FROM signature_settings WHERE id;

-- name: SignatureSetDiscovery :exec
-- Advances discovery's cursor; a restart begins a new pass from the first item.
UPDATE signature_settings
   SET discovery_after = sqlc.arg(after)::bigint,
       discovery_pass_at = CASE WHEN sqlc.arg(restart)::boolean THEN now() ELSE discovery_pass_at END
 WHERE id;

-- name: SignatureRetryFailed :execrows
-- Once a day the failed signatures are due again at the priority of discovery, with their attempts anew (R-SIG-011).
WITH slot AS (
    UPDATE signature_settings SET failed_retried_at = now()
     WHERE id AND (failed_retried_at IS NULL OR failed_retried_at <= now() - interval '1 day')
    RETURNING 1)
UPDATE signatures
   SET due = true, priority = 3, attempts = 0, not_before = now()
 WHERE state = 'failed' AND NOT due AND EXISTS (SELECT 1 FROM slot);

-- name: SignatureStats :one
-- What the worker's gauges show after a run (R-SIG-039): the due rows by priority, the oldest due row's receipt, the invalid
-- signatures with an attachment, the trust rows under an older epoch, the public root the task stored, and the task's last success.
SELECT (SELECT count(*) FROM signatures WHERE due AND priority = 0)::bigint AS due0,
       (SELECT count(*) FROM signatures WHERE due AND priority = 1)::bigint AS due1,
       (SELECT count(*) FROM signatures WHERE due AND priority = 2)::bigint AS due2,
       (SELECT count(*) FROM signatures WHERE due AND priority = 3)::bigint AS due3,
       COALESCE((SELECT extract(epoch FROM now() - min(received_at)) FROM signatures WHERE due), 0)::double precision AS oldest_pending,
       (SELECT count(*) FROM signatures s WHERE s.state = 'invalid'
           AND EXISTS (SELECT 1 FROM signature_attachments a WHERE a.signature_id = s.id
               AND NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)))::bigint AS invalid,
       (SELECT count(*) FROM signature_trust t, signature_settings st WHERE st.id AND t.anchor_epoch < st.anchor_epoch)::bigint AS stale,
       (SELECT tr.fetched_at FROM signature_trust_roots tr WHERE tr.name = 'trusted_root.json') AS root_fetched_at,
       (SELECT st.trust_root_checked_at FROM signature_settings st WHERE st.id) AS root_checked_at;

-- name: SignatureTrustMissing :many
-- The next signatures in id order after after_id whose state the trust step judges (valid, no_key) and that have no row of the
-- installation, with the stored fields the judgement reads. A signature Quader made itself (identity_id set) gets no trust row (R-SIG-054).
SELECT s.id, o.scheme, s.state, s.key_ids, s.signed_digest, COALESCE(s.digest_alg, '')::text AS digest_alg, s.evidence, s.signer,
       s.received_at, s.proven_at, COALESCE(s.time_proof, '')::text AS time_proof, s.checked_at
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE s.id > sqlc.arg(after_id)::bigint AND s.state IN ('valid', 'no_key') AND s.identity_id IS NULL
   AND NOT EXISTS (SELECT 1 FROM signature_trust t WHERE t.signature_id = s.id AND t.project_id IS NULL)
 ORDER BY s.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: SignatureTrustStale :many
-- The next signatures whose row of the installation was computed under an older epoch than epoch, the oldest epoch first and by id within
-- one (signature_trust_anchor_epoch), after the pair after_epoch and after_id; with that epoch and the fields of SignatureTrustMissing.
SELECT s.id, o.scheme, s.state, s.key_ids, s.signed_digest, COALESCE(s.digest_alg, '')::text AS digest_alg, s.evidence, s.signer,
       s.received_at, s.proven_at, COALESCE(s.time_proof, '')::text AS time_proof, s.checked_at, t.anchor_epoch
  FROM signature_trust t
  JOIN signatures s ON s.id = t.signature_id
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE t.project_id IS NULL AND t.anchor_epoch < sqlc.arg(epoch)::bigint
   AND (t.anchor_epoch, t.signature_id) > (sqlc.arg(after_epoch)::bigint, sqlc.arg(after_id)::bigint)
   AND s.state IN ('valid', 'no_key') AND s.identity_id IS NULL
 ORDER BY t.anchor_epoch, t.signature_id
 LIMIT sqlc.arg(row_limit)::int;

-- name: SignatureTrustOf :many
-- The stored fields the judgement reads of the signatures named.
SELECT s.id, o.scheme, s.state, s.key_ids, s.signed_digest, COALESCE(s.digest_alg, '')::text AS digest_alg, s.evidence, s.signer,
       s.received_at, s.proven_at, COALESCE(s.time_proof, '')::text AS time_proof, s.checked_at
  FROM signatures s
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE s.id = ANY(sqlc.arg(ids)::bigint[])
 ORDER BY s.id;

-- name: SignatureBlocksHold :many
-- Every block, held until the transaction ends, before a batch of the trust job holds the anchor epoch as its first lock (R-SIG-012): the
-- removal of one deletes the block and the references of the trust rows before it raises the epoch, so it ends before the batch takes the
-- epoch, or waits for the batch with nothing in its hands.
SELECT id FROM signature_blocks ORDER BY id FOR KEY SHARE;

-- name: SignatureTrustHold :many
-- Holds the signatures of a batch the trust step still judges (valid, no_key), in id order, before it writes their rows (R-SIG-012), and
-- answers when each was checked last. A detector's batch, a copy and a check hold the signatures they attach or judge the same way: the
-- later of the two reads what the earlier wrote.
SELECT s.id, s.checked_at FROM signatures s
 WHERE s.id = ANY(sqlc.arg(ids)::bigint[]) AND s.state IN ('valid', 'no_key')
 ORDER BY s.id
   FOR NO KEY UPDATE OF s;

-- name: SignatureReachingProjects :many
-- The projects among project_ids that reach the signatures (R-SIG-008): an attachment in one of their repositories, or in a
-- repository of the project upstream_key that one of their virtual repositories lists.
SELECT a.signature_id, r.project_id::text AS project_id
  FROM signature_attachments a
  JOIN repositories r ON r.id = a.repo_id
 WHERE a.signature_id = ANY(sqlc.arg(signature_ids)::bigint[]) AND r.project_id::text = ANY(sqlc.arg(project_ids)::text[])
UNION
SELECT a.signature_id, v.project_id::text
  FROM signature_attachments a
  JOIN repositories m ON m.id = a.repo_id
  JOIN project up ON up.id = m.project_id AND up.key = sqlc.arg(upstream_key)::text
  JOIN virtual_members vm ON vm.member_id = m.id
  JOIN repositories v ON v.id = vm.virtual_id
 WHERE a.signature_id = ANY(sqlc.arg(signature_ids)::bigint[]) AND v.project_id::text = ANY(sqlc.arg(project_ids)::text[])
 ORDER BY 1, 2;

-- name: SignatureReachedRepositories :many
-- The repositories whose attachments a project reaches, in id order: the two ways of SignatureReachingProjects read the other way, its own
-- and those of the project upstream_key its virtual ones list.
SELECT r.id FROM repositories r WHERE r.project_id = sqlc.arg(project_id)::text::uuid
UNION
SELECT m.id
  FROM repositories v
  JOIN virtual_members vm ON vm.virtual_id = v.id
  JOIN repositories m ON m.id = vm.member_id
  JOIN project up ON up.id = m.project_id AND up.key = sqlc.arg(upstream_key)::text
 WHERE v.project_id = sqlc.arg(project_id)::text::uuid
 ORDER BY 1;

-- name: SignatureTrustReachBatch :many
-- The next signatures in id order after after_id attached in a repository a project reaches whose state the trust step judges (valid, no_key)
-- and whose row of that project is missing or was computed under an older epoch than epoch, with the stored fields the judgement reads
-- (R-SIG-012). It walks the repository's attachments by their key; after_id bounds both sides of the join, so no batch reads what an
-- earlier one passed.
SELECT s.id, o.scheme, s.state, s.key_ids, s.signed_digest, COALESCE(s.digest_alg, '')::text AS digest_alg, s.evidence, s.signer,
       s.received_at, s.proven_at, COALESCE(s.time_proof, '')::text AS time_proof, s.checked_at
  FROM (SELECT DISTINCT a.signature_id FROM signature_attachments a
         WHERE a.repo_id = sqlc.arg(repo_id)::bigint AND a.signature_id > sqlc.arg(after_id)::bigint) AS r
  JOIN signatures s ON s.id = r.signature_id
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE s.id > sqlc.arg(after_id)::bigint AND s.state IN ('valid', 'no_key') AND s.identity_id IS NULL
   AND NOT EXISTS (SELECT 1 FROM signature_trust t
                    WHERE t.signature_id = s.id AND t.project_id = sqlc.arg(project_id)::text::uuid
                      AND t.anchor_epoch >= sqlc.arg(epoch)::bigint)
 ORDER BY s.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: SignatureAwaitChecks :one
-- Waits for the checks that write a verdict of a repository's signatures now: a check holds its row FOR UPDATE (SignatureLockState) before it
-- reads which projects reach it, and only a due one is checked. A check that writes later reads the reach of now. It answers how many due
-- signatures after after_id it looked at, at most row_limit, and the last.
WITH waited AS (
     SELECT s.id FROM signatures s
      WHERE s.due AND s.id > sqlc.arg(after_id)::bigint
        AND s.id IN (SELECT a.signature_id FROM signature_attachments a WHERE a.repo_id = sqlc.arg(repo_id)::bigint)
      ORDER BY s.id
      LIMIT sqlc.arg(row_limit)::int
        FOR KEY SHARE OF s)
SELECT count(*)::int AS looked_at, COALESCE(max(id), 0)::bigint AS last_id FROM waited;

-- name: SignatureTrustUpsert :exec
-- The trust rows of a batch under one epoch. A row of a signature, a project or a block that went meanwhile is not written (the
-- block's reference is then empty). The block is read under FOR KEY SHARE (R-SIG-012): a removal of the block that has deleted it and
-- not committed yet is waited for, and the reference read again is empty, where the foreign key's own check would fail the batch; the
-- removal raised the epoch, so the batch's hold of the epoch then rolls it back and the run continues in a new one. The signature and
-- the project are read under FOR KEY SHARE the same way: the orphan removal of signature-verify and a project's deletion run beside a
-- batch, and a row they deleted and have not committed is waited for and then not written, where the foreign key's check would fail the
-- batch (neither raises the epoch, so the batch commits the rest).
INSERT INTO signature_trust (signature_id, project_id, state, anchor_ids, time_anchor_ids, block_id, anchor_epoch, computed_at)
SELECT t.signature_id, NULLIF(t.project_id, '')::uuid, t.state, t.anchor_ids::bigint[], t.time_anchor_ids::bigint[],
       (SELECT b.id FROM signature_blocks b WHERE b.id = t.block_id FOR KEY SHARE), sqlc.arg(epoch)::bigint, now()
  FROM (SELECT unnest(sqlc.arg(signature_ids)::bigint[]) AS signature_id, unnest(sqlc.arg(project_ids)::text[]) AS project_id,
               unnest(sqlc.arg(states)::text[]) AS state, unnest(sqlc.arg(anchor_ids)::text[]) AS anchor_ids,
               unnest(sqlc.arg(time_anchor_ids)::text[]) AS time_anchor_ids, unnest(sqlc.arg(block_ids)::bigint[]) AS block_id) AS t
 WHERE EXISTS (SELECT 1 FROM signatures s WHERE s.id = t.signature_id FOR KEY SHARE)
   AND (t.project_id = '' OR EXISTS (SELECT 1 FROM project p WHERE p.id = NULLIF(t.project_id, '')::uuid FOR KEY SHARE))
ON CONFLICT (signature_id, project_id) DO UPDATE
   SET state = EXCLUDED.state, anchor_ids = EXCLUDED.anchor_ids, time_anchor_ids = EXCLUDED.time_anchor_ids, block_id = EXCLUDED.block_id,
       anchor_epoch = EXCLUDED.anchor_epoch, computed_at = EXCLUDED.computed_at;

-- name: SignatureTrustPrune :execrows
-- The project rows of the signatures that the batch does not write again: a project that no longer reaches a signature, or whose
-- anchors no longer apply.
DELETE FROM signature_trust t
 WHERE t.signature_id = ANY(sqlc.arg(signature_ids)::bigint[]) AND t.project_id IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM (SELECT unnest(sqlc.arg(keep_signature_ids)::bigint[]) AS signature_id,
                                         unnest(sqlc.arg(keep_project_ids)::text[]) AS project_id) AS k
                    WHERE k.signature_id = t.signature_id AND k.project_id = t.project_id::text);

-- name: SignatureTrustForgetAttached :execrows
-- Before a batch attaches signatures in a repository: the installation rows of the checked ones (valid, no_key) the repository holds no
-- attachment of yet (R-SIG-008). SignatureTrustMissing takes them again, and the trust step computes them with the projects that reach them
-- now, so a project that starts to reach a checked signature reads its own trust, not the installation's. Only a project whose own anchor
-- applies has a row of its own: while none is in force, the installation's rows stay (Q-SIG-15300). The anchor or the switch that brings the
-- first one into force raises the epoch, and every row is computed again. A batch that records an attachment again changes nothing.
DELETE FROM signature_trust t
 USING signatures s
 WHERE t.signature_id = s.id AND t.project_id IS NULL AND s.id = ANY(sqlc.arg(signature_ids)::bigint[])
   AND s.state IN ('valid', 'no_key')
   AND NOT EXISTS (SELECT 1 FROM signature_attachments a WHERE a.signature_id = s.id AND a.repo_id = sqlc.arg(repo_id)::bigint)
   AND (SELECT st.project_anchors FROM signature_settings st WHERE st.id)
   AND EXISTS (SELECT 1 FROM signature_anchors pa WHERE pa.scope = 'project' AND pa.enabled);

-- name: SignatureTrustDelete :execrows
-- Every trust row of the signatures named (an integrity verdict without a trust step).
DELETE FROM signature_trust WHERE signature_id = ANY(sqlc.arg(signature_ids)::bigint[]);

-- name: SignatureTrustDropOther :execrows
-- At most row_limit trust rows of signatures in a state without a trust step (R-SIG-008: anchors never repair the bytes).
DELETE FROM signature_trust t
 WHERE t.signature_id IN (SELECT x.signature_id FROM signature_trust x JOIN signatures s ON s.id = x.signature_id
                           WHERE s.state NOT IN ('valid', 'no_key') LIMIT sqlc.arg(row_limit)::int);

-- name: SignatureSetIntegrity :execrows
-- The integrity verdict of a no_key signature an anchor's key decided (R-SIG-012): valid, or invalid with the reason.
UPDATE signatures SET state = sqlc.arg(state)::text, reason = NULLIF(sqlc.arg(reason)::text, ''), checked_at = now()
 WHERE id = sqlc.arg(id)::bigint AND state = 'no_key';

-- name: SignatureAddKeyIDs :exec
-- The identifiers the keys of anchors that verified a signature in the trust step add to its key_ids (R-SIG-066), in the order given and
-- after those it holds; one it holds already is not added again.
UPDATE signatures
   SET key_ids = key_ids || ARRAY(SELECT k FROM unnest(sqlc.arg(key_ids)::text[]) WITH ORDINALITY AS u(k, n)
                                   WHERE NOT (k = ANY(key_ids)) ORDER BY n)
 WHERE id = sqlc.arg(id)::bigint AND NOT (key_ids @> sqlc.arg(key_ids)::text[]);

-- name: SignatureTrustBacklog :one
-- Whether the trust step has work: a valid or no_key signature without an installation row at the epoch, or a trust row of a
-- signature in another state.
SELECT (EXISTS (SELECT 1 FROM signatures s
                 WHERE s.state IN ('valid', 'no_key') AND s.identity_id IS NULL
                   AND NOT EXISTS (SELECT 1 FROM signature_trust t
                                    WHERE t.signature_id = s.id AND t.project_id IS NULL AND t.anchor_epoch >= st.anchor_epoch))
        OR EXISTS (SELECT 1 FROM signature_trust t JOIN signatures s ON s.id = t.signature_id
                    WHERE s.state NOT IN ('valid', 'no_key')))::boolean AS pending
  FROM signature_settings st WHERE st.id;

-- name: SignatureTrustRoots :many
-- The TUF targets the task stored or quader migrate recorded from the release (Q-SIG-433), and the TUF metadata the task keeps for its
-- next run (R-SIG-017).
SELECT name, document, tuf_version_number, fetched_at FROM signature_trust_roots ORDER BY name;

-- name: SignatureStoreTrustRoot :exec
-- Stores a TUF target or a role's metadata the task fetched.
INSERT INTO signature_trust_roots (name, document, tuf_version_number, fetched_at)
VALUES (sqlc.arg(name)::text, sqlc.arg(document)::bytea, sqlc.arg(tuf_version_number)::bigint, now())
ON CONFLICT (name) DO UPDATE SET document = EXCLUDED.document, tuf_version_number = EXCLUDED.tuf_version_number, fetched_at = EXCLUDED.fetched_at;

-- name: SignatureStoreReleaseRoot :exec
-- Records a TUF target of the release quader migrate applies, read when the release was built (R-SIG-017, Q-SIG-433): the next upgrade
-- compares its own snapshot with it.
INSERT INTO signature_trust_roots (name, document, tuf_version_number, fetched_at)
VALUES (sqlc.arg(name)::text, sqlc.arg(document)::bytea, sqlc.arg(tuf_version_number)::bigint,
        COALESCE(NULLIF(sqlc.arg(built_at)::text, '')::timestamptz, now()))
ON CONFLICT (name) DO UPDATE SET document = EXCLUDED.document, tuf_version_number = EXCLUDED.tuf_version_number, fetched_at = EXCLUDED.fetched_at;

-- name: SignatureRootsHeldLock :one
-- The hold of the public root and npm's keys after a restore (Q-SIG-8430), with the settings row locked: the first statement of the
-- transactions that set or end it.
SELECT trusted_root_held_for, npm_keys_held_for, roots_held_at, roots_let_go_at FROM signature_settings WHERE id FOR UPDATE;

-- name: SignatureRootsHeld :one
-- Whether a restore holds the public root or npm's keys out of use, and when the task signature-trust-root last ran to its end, with a
-- success or a failure (R-SIG-017): what decides whether signature-verify asks for a refresh.
SELECT (trusted_root_held_for > 0 OR npm_keys_held_for > 0)::boolean AS held, trust_root_checked_at, trust_root_error_at
  FROM signature_settings WHERE id;

-- name: SignatureRootsHold :exec
-- Sets the hold; 0 ends one ('' for no time).
UPDATE signature_settings
   SET trusted_root_held_for = sqlc.arg(trusted_root_held_for)::bigint, npm_keys_held_for = sqlc.arg(npm_keys_held_for)::bigint,
       roots_held_at = NULLIF(sqlc.arg(held_at)::text, '')::timestamptz,
       roots_let_go_at = NULLIF(sqlc.arg(let_go_at)::text, '')::timestamptz
 WHERE id;

-- name: SignatureTrustRootSucceeded :exec
-- A run of the task that succeeded, a newer root or not, clears the last failure, records that the root in use was confirmed current
-- (R-SIG-039, Q-SIG-536).
UPDATE signature_settings SET trust_root_error = NULL, trust_root_error_at = NULL, trust_root_checked_at = now() WHERE id;

-- name: SignatureTrustRootFailed :one
-- A run of the task that failed: the failure is kept, and report says whether the event signature.trust_root.failed is due (at most
-- once a day, R-SIG-039).
UPDATE signature_settings
   SET trust_root_error = left(sqlc.arg(detail)::text, 2000), trust_root_error_at = now(),
       trust_root_reported_at = CASE WHEN trust_root_reported_at IS NULL OR trust_root_reported_at <= now() - interval '1 day'
                                     THEN now() ELSE trust_root_reported_at END
 WHERE id
RETURNING (trust_root_reported_at = now())::boolean AS report;

-- name: SignatureJournalSwitchOff :execrows
-- The replay of a switch turned off: off again.
UPDATE signature_settings SET project_anchors = false, anchor_epoch = anchor_epoch + 1, version = version + 1, updated_at = now()
 WHERE id AND project_anchors;

-- name: SignatureJournalBlock :many
-- The replay of a block: the signer blocked again; no row when a block of it is there.
INSERT INTO signature_blocks (kind, value, issuer, reason)
VALUES (sqlc.arg(kind)::text, sqlc.arg(value)::text, NULLIF(sqlc.arg(issuer)::text, ''), sqlc.arg(reason)::text)
ON CONFLICT (kind, value, issuer) DO NOTHING
RETURNING id;

-- name: SignatureJournalRemoveAnchor :execrows
-- The replay of a removed anchor: the anchor of the id, scope, project and key goes again.
DELETE FROM signature_anchors
 WHERE id = sqlc.arg(id)::bigint AND scope = sqlc.arg(scope)::text AND key = sqlc.arg(key)::text
   AND COALESCE(project_id::text, '') = sqlc.arg(project_id)::text;

-- name: SignaturePublicProvenance :many
-- The provenance bundles among stored files of a repository that npm may be served (R-SIG-028, Q-SIG-35), while the shipped anchor
-- sigstore-public is switched on: a signature attached at the path that is valid with an installation trust row that names that anchor
-- and is not blocked, or that is invalid by publisher_mismatch alone with the job's record that the public root verified its bundle
-- (held, R-SIG-084, Q-SIG-455). A held one has no trust row: it comes with its signer and key IDs, which the caller matches with the blocks.
-- None while the public root itself is out of use after a restore (Q-SIG-8430).
SELECT a.location::text AS path, COALESCE(s.predicate_type, '')::text AS predicate_type, (s.state = 'invalid')::boolean AS held,
       COALESCE(s.signer ->> 'oidcIssuer', '')::text AS issuer, COALESCE(s.signer ->> 'identity', '')::text AS identity, s.key_ids
  FROM signature_attachments a
  JOIN signatures s ON s.id = a.signature_id
  JOIN signature_anchors an ON an.scope = 'shipped' AND an.key = 'sigstore-public' AND an.enabled
  JOIN signature_settings st ON st.id AND st.trusted_root_held_for = 0
 WHERE a.repo_id = sqlc.arg(repo_id)::bigint AND a.location = ANY(sqlc.arg(paths)::text[])
   AND ((s.state = 'valid'
         AND EXISTS (SELECT 1 FROM signature_trust t
                      WHERE t.signature_id = s.id AND t.project_id IS NULL AND t.state <> 'blocked' AND an.id = ANY(t.anchor_ids)))
     OR (s.state = 'invalid' AND s.reason = 'publisher_mismatch'
         AND COALESCE((convert_from(s.evidence, 'UTF8')::jsonb ->> 'publicRoot')::boolean, false)))
 ORDER BY a.location, s.id;

-- name: SignatureVersionBlobs :many
-- The blobs of the files of some versions of a package in some repositories, in one statement for a page of the version list (R-SIG-034):
-- the subjects whose counted signatures give each version its badge, and the paths a repository's gate classifies (R-SIG-073). A version
-- a repository holds as a document and not as files (a remote's OCI tag, R-OCI-036, whose document is the manifest the tag names)
-- answers the document's blob, marked as one and without a path (Q-SIG-219).
SELECT pv.version::text AS version, pv.display_version::text AS display_version, p.repo_id::bigint AS repo_id, i.blob_sha256,
       i.path::text AS path, false::boolean AS document
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.kind = 'file' AND i.trashed_at IS NULL
 WHERE p.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND p.name = sqlc.arg(name)::text
   AND (pv.version = ANY(sqlc.arg(versions)::text[]) OR pv.display_version = ANY(sqlc.arg(versions)::text[]))
UNION ALL
SELECT l.version::text, l.version::text, p.repo_id::bigint, l.document_sha256, ''::text, true::boolean
  FROM packages p
  JOIN package_version_listing l ON l.package_id = p.id AND l.document_sha256 IS NOT NULL
 WHERE p.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND p.name = sqlc.arg(name)::text
   AND l.version = ANY(sqlc.arg(versions)::text[]);

-- name: SignatureRecheckInvalid :execrows
-- The signatures whose invalid verdict an anchor's material of the installation may have decided (R-SIG-012): a log entry or a timestamp
-- a trust root refuted, a signature a key the issuer names refuted, and a publisher's mismatch, whose record that the public root
-- verified the bundle the root decided (R-SIG-084). A write that takes such an anchor away or changes its material makes them due again,
-- so that no verdict outlives the material that decided it, and so does one that gives the installation a public-key anchor, whose key may
-- verify what the named key refuted (Q-SIG-95520). The state stays invalid until the check writes its verdict (fail closed),
-- and a check that finds the same verdict records no new event.
UPDATE signatures SET due = true, attempts = 0, not_before = now()
 WHERE state = 'invalid' AND reason IN ('log_entry_invalid', 'timestamp_invalid', 'signature_mismatch', 'publisher_mismatch') AND NOT due;

-- name: SignatureRecheckMismatch :execrows
-- The signatures a public-key anchor of a project may make valid (R-SIG-016, Q-SIG-95520), due again when such an anchor is created,
-- switched on or given another material: those of the scheme sigstore-bundle, the one whose hint orders the keys, that a named key refuted
-- and that the project reaches by one of the two ways of SignatureReachingProjects. An empty project names every project that holds a
-- public-key anchor that is switched on: the switch of project anchors turned on. The state stays invalid until the check writes its
-- verdict. A row that is due is left as it is and waited for by nobody: a check in flight holds only such rows, and its verdict of the
-- older epoch is not written (holdEpoch).
WITH keyed AS (
     SELECT a.project_id FROM signature_anchors a
      WHERE a.scope = 'project' AND a.kind = 'public-key' AND a.enabled
        AND (sqlc.arg(project)::text = '' OR a.project_id::text = sqlc.arg(project)::text))
UPDATE signatures s SET due = true, attempts = 0, not_before = now()
 WHERE s.state = 'invalid' AND s.reason = 'signature_mismatch' AND NOT s.due
   AND EXISTS (SELECT 1 FROM signature_objects o WHERE o.sha256 = s.object_sha256 AND o.scheme = 'sigstore-bundle')
   AND (EXISTS (SELECT 1 FROM signature_attachments a
                  JOIN repositories r ON r.id = a.repo_id
                 WHERE a.signature_id = s.id AND r.project_id IN (SELECT k.project_id FROM keyed k))
        OR EXISTS (SELECT 1 FROM signature_attachments a
                     JOIN repositories m ON m.id = a.repo_id
                     JOIN project up ON up.id = m.project_id AND up.key = sqlc.arg(upstream_key)::text
                     JOIN virtual_members vm ON vm.member_id = m.id
                     JOIN repositories v ON v.id = vm.virtual_id
                    WHERE a.signature_id = s.id AND v.project_id IN (SELECT k.project_id FROM keyed k)));

-- name: SignatureRecheckMismatchAttached :execrows
-- The signatures of a batch of the scheme sigstore-bundle that a named key refuted, due again at discovery's priority where the repository
-- holds no attachment of them yet (R-SIG-012, Q-SIG-95520): a project that starts to reach one has its anchors' keys asked too. It runs
-- before the batch's attachments are written; the rows are the batch's, which its insert holds (SignatureInsertRows), so a check in flight
-- has written its verdict or reads the new attachment.
UPDATE signatures s SET due = true, priority = 3, attempts = 0, not_before = now()
 WHERE s.id = ANY(sqlc.arg(signature_ids)::bigint[]) AND NOT s.due AND s.state = 'invalid' AND s.reason = 'signature_mismatch'
   AND EXISTS (SELECT 1 FROM signature_objects o WHERE o.sha256 = s.object_sha256 AND o.scheme = 'sigstore-bundle')
   AND NOT EXISTS (SELECT 1 FROM signature_attachments a WHERE a.signature_id = s.id AND a.repo_id = sqlc.arg(repo_id)::bigint);

-- name: SignatureHoldProjectAnchors :one
-- The switch of project anchors, its row held FOR SHARE to the end of the transaction: a write that adds a project's anchor or turns the
-- switch takes the row before it asks which signatures the project reaches, so it committed before and is read here, or waits and reads
-- the members this transaction wrote (Q-SIG-95520).
SELECT project_anchors FROM signature_settings WHERE id FOR SHARE;

-- name: SignatureRecheckMismatchMembers :execrows
-- The signatures of the scheme sigstore-bundle a named key refuted that a project starts to reach because its virtual repository lists
-- further repositories of the project upstream (member_ids, already written), due again at discovery's priority where the project holds a
-- public-key anchor that is switched on (R-SIG-016, Q-SIG-95520). One the project reaches by a repository of its own or by another
-- membership was asked about its keys before. A row that is due is locked and left as it is: a verdict written meanwhile is judged here
-- once it has committed (held reads the row as it is then), and one written later waits and reads the new members (SignatureReachingProjects).
WITH held AS (
     SELECT s.id, s.due
       FROM signatures s
      WHERE (s.due OR (s.state = 'invalid' AND s.reason = 'signature_mismatch'))
        AND EXISTS (SELECT 1 FROM signature_anchors k
                     WHERE k.scope = 'project' AND k.kind = 'public-key' AND k.enabled AND k.project_id::text = sqlc.arg(project)::text)
        AND s.id IN (SELECT a.signature_id FROM signature_attachments a WHERE a.repo_id = ANY(sqlc.arg(member_ids)::bigint[]))
        AND EXISTS (SELECT 1 FROM signature_objects o WHERE o.sha256 = s.object_sha256 AND o.scheme = 'sigstore-bundle')
        AND NOT EXISTS (SELECT 1 FROM signature_attachments a
                          JOIN repositories r ON r.id = a.repo_id
                         WHERE a.signature_id = s.id AND r.project_id::text = sqlc.arg(project)::text)
        AND NOT EXISTS (SELECT 1 FROM signature_attachments a
                          JOIN repositories m ON m.id = a.repo_id
                          JOIN project up ON up.id = m.project_id AND up.key = sqlc.arg(upstream_key)::text
                          JOIN virtual_members vm ON vm.member_id = m.id
                          JOIN repositories v ON v.id = vm.virtual_id
                         WHERE a.signature_id = s.id AND v.project_id::text = sqlc.arg(project)::text
                           AND NOT (vm.virtual_id = sqlc.arg(virtual_id)::bigint AND vm.member_id = ANY(sqlc.arg(member_ids)::bigint[])))
      ORDER BY s.id
        FOR NO KEY UPDATE OF s)
UPDATE signatures u SET due = true, priority = 3, attempts = 0, not_before = now()
  FROM held
 WHERE u.id = held.id AND NOT held.due;

-- name: SignatureRecheckVSXKey :execrows
-- The no_key signatures of openvsx-ed25519 a VS Code extension remote attaches whose .vsix names the key the remote has just stored
-- (formats/vsx.md R-VSX-015, Q-VSX-70): pure Ed25519 keeps no digest for the trust step, so the signature is checked again with its
-- content. The state stays no_key until the check writes its verdict. A row that is due is locked and left as it is, as
-- SignatureRecheckStoredKeys does: a verdict written meanwhile is judged here, and one written later reads the key (KeysInForce).
-- trash: a trashed .vsix is checked again too, so that a restore reads the verdict its key decides (R-STOR-022).
WITH held AS (
     SELECT s.id, s.due
       FROM signatures s
      WHERE (s.due OR s.state = 'no_key')
        AND EXISTS (SELECT 1 FROM signature_objects o WHERE o.sha256 = s.object_sha256 AND o.scheme = 'openvsx-ed25519')
        AND s.subject_sha256 IN (SELECT i.blob_sha256 FROM vsx_files f JOIN items i ON i.id = f.item_id AND i.kind = 'file'
                                  WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.key_id = sqlc.arg(key_id)::text)
        AND EXISTS (SELECT 1 FROM signature_attachments a WHERE a.signature_id = s.id AND a.repo_id = sqlc.arg(repo_id)::bigint)
      ORDER BY s.id
        FOR NO KEY UPDATE OF s)
UPDATE signatures u SET due = true, attempts = 0, not_before = now()
  FROM held
 WHERE u.id = held.id AND NOT held.due;

-- name: SignatureHeldEpoch :one
-- The anchor epoch under which the trust step last followed the held provenances (R-SIG-028, R-SIG-084).
SELECT held_epoch FROM signature_settings WHERE id;

-- name: SignatureHeld :many
-- The held provenances, in id order: invalid by publisher_mismatch alone after the public root verified the bundle, the ones the
-- attestations endpoint of a local npm repository serves while no block matches the signer and sigstore-public is on (R-SIG-084,
-- SignaturePublicProvenance). A block or that switch changes what the endpoint serves without a write of their verdicts.
SELECT s.id
  FROM signatures s
 WHERE s.state = 'invalid' AND s.reason = 'publisher_mismatch' AND s.role = 'provenance'
   AND COALESCE((convert_from(s.evidence, 'UTF8')::jsonb ->> 'publicRoot')::boolean, false)
 ORDER BY s.id;

-- name: SignatureSetHeldEpoch :execrows
-- Records that the trust step followed the held provenances under epoch; no row when the anchor epoch moved since the run read it. The
-- last statement of the transaction that raised their packages' revisions.
UPDATE signature_settings SET held_epoch = sqlc.arg(epoch)::bigint WHERE id AND anchor_epoch = sqlc.arg(epoch)::bigint;
