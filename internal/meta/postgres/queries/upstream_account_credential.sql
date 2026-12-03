-- The credentials of declared upstream accounts the replicas have read (repositories-and-proxy.md R-REPO-077, Q-REPO-495, 00182):
-- internal/repository's CredentialLedger is the tables' one door. Statements that return at most one row are :many, so the caller never
-- meets the driver's no-rows error.

-- name: UpstreamAccountFingerprintKey :many
SELECT sealed_key FROM upstream_account_fingerprint_key;

-- name: InsertUpstreamAccountFingerprintKey :exec
-- The first replica that records a credential creates the key; a second one racing it inserts nothing and reads the first one's.
INSERT INTO upstream_account_fingerprint_key (sealed_key) VALUES (sqlc.arg(sealed_key)::text) ON CONFLICT DO NOTHING;

-- name: UpdateUpstreamAccountFingerprintKey :exec
-- The walk of secrets-reencrypt (R-ARCH-021): the same key sealed under the active key of the ring.
UPDATE upstream_account_fingerprint_key SET sealed_key = sqlc.arg(sealed_key)::text;

-- name: InsertUpstreamAccountCredential :many
-- A credential no replica has read before returns its row; one read before returns none. A replica inserting the same row at the same
-- time waits for the first one's commit and then inserts nothing, so the event is written once.
INSERT INTO upstream_account_credential (repository_id, file, fingerprint)
VALUES (sqlc.arg(repository_id)::bigint, sqlc.arg(file)::text, sqlc.arg(fingerprint)::bytea)
ON CONFLICT DO NOTHING
RETURNING (EXISTS (SELECT 1 FROM upstream_account_credential c
                    WHERE c.repository_id = sqlc.arg(repository_id)::bigint AND c.file = sqlc.arg(file)::text))::boolean AS replaced;
