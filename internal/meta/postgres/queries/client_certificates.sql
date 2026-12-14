-- Named client certificates (repositories-and-proxy.md R-REPO-034, 00266; their hosts 00267): read by every replica's snapshot and by the management API,
-- written by the store internal/clientcerts, the remote repositories that name one read from repositories.config.

-- name: ListClientCertificates :many
-- Every certificate with the remote repositories that name it, as qualified names; an empty name lists all.
SELECT c.name, c.certificate_pem, c.private_key, c.subject, c.issuer, c.not_before, c.not_after, c.sha256_fingerprint, c.hosts,
       c.created_at,
       COALESCE((SELECT array_agg(p.key || '/' || r.key ORDER BY p.key || '/' || r.key)
                   FROM repositories r
                   JOIN project p ON p.id = r.project_id
                  WHERE r.class = 'remote' AND r.config -> 'remote' ->> 'clientCertificate' = c.name), '{}')::text[] AS repositories
  FROM client_certificates c
 WHERE (sqlc.arg(name)::text = '' OR c.name = sqlc.arg(name)::text)
 ORDER BY c.name COLLATE "C";

-- name: InsertClientCertificate :execrows
INSERT INTO client_certificates (name, certificate_pem, private_key, subject, issuer, not_before, not_after, sha256_fingerprint, hosts,
                                 created_by)
VALUES (sqlc.arg(name)::text, sqlc.arg(certificate_pem)::text, sqlc.arg(private_key)::text, sqlc.arg(subject)::text,
        sqlc.arg(issuer)::text, sqlc.arg(not_before)::text::timestamptz, sqlc.arg(not_after)::text::timestamptz,
        sqlc.arg(sha256_fingerprint)::text, sqlc.arg(hosts)::text[],
        (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text))
ON CONFLICT (name) DO NOTHING;

-- name: ClientCertificateForUpdate :many
SELECT name FROM client_certificates WHERE name = sqlc.arg(name)::text FOR UPDATE;

-- name: ClientCertificateReferences :many
-- The remote repositories whose document names the certificate, as qualified names: the 409 certificate_in_use of a delete, read after
-- the delete locked the row, so a repository write that named it has committed or waits for the delete.
SELECT (p.key || '/' || r.key)::text AS repository
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.class = 'remote' AND r.config -> 'remote' ->> 'clientCertificate' = sqlc.arg(name)::text
 ORDER BY 1;

-- name: DeleteClientCertificate :execrows
DELETE FROM client_certificates WHERE name = sqlc.arg(name)::text;

-- name: ShareClientCertificate :many
-- A repository write that names a certificate holds its row against a delete until it commits (FOR KEY SHARE) and checks its upstream
-- host against the hosts (Q-REPO-593); no row is the 422 unknown_reference of a name no certificate has.
SELECT name, hosts FROM client_certificates WHERE name = sqlc.arg(name)::text FOR KEY SHARE;

-- name: ClientCertificateSealedAfter :many
-- A batch of the walk of secrets-reencrypt over client_certificates.private_key, by name.
SELECT name, private_key
  FROM client_certificates
 WHERE name COLLATE "C" > sqlc.arg(after_name)::text COLLATE "C"
 ORDER BY name COLLATE "C"
 LIMIT sqlc.arg(batch)::bigint
   FOR UPDATE;

-- name: ClientCertificateUpdateSealed :exec
UPDATE client_certificates SET private_key = sqlc.arg(sealed)::text WHERE name = sqlc.arg(name)::text;
