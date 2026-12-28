-- The dates of the documents a replica makes at the request (formats/alpine.md Q-APK-47, formats/composer.md Q-COMPOSER-4, migration
-- 00397). internal/formatdata/docstamp runs them.

-- name: DocumentStamp :many
-- The date of a document whose bytes are the ones it was last served with; no row for other bytes and for a document without a date.
SELECT dated_at FROM document_stamps WHERE document = sqlc.arg(document)::bytea AND content = sqlc.arg(content)::bytea;

-- name: DocumentStampPut :one
-- Dates a document's new bytes: the database's second, at least a second after the date before. A row another request wrote for the same
-- bytes meanwhile keeps its date.
INSERT INTO document_stamps AS s (document, content, dated_at)
VALUES (sqlc.arg(document)::bytea, sqlc.arg(content)::bytea, date_trunc('second', clock_timestamp()))
ON CONFLICT (document) DO UPDATE
   SET content  = excluded.content,
       dated_at = CASE WHEN s.content = excluded.content THEN s.dated_at
                       ELSE GREATEST(excluded.dated_at, s.dated_at + interval '1 second') END
RETURNING dated_at;

-- name: DocumentStampsPrune :exec
-- Deletes at most 100 dates older than 30 days, those no other request holds: every new date runs it, so the table holds the documents of
-- the last 30 days. The same bytes are dated anew after it, later than before, which costs a client one full answer.
DELETE FROM document_stamps
 WHERE document IN (SELECT p.document FROM document_stamps p
                     WHERE p.dated_at < now() - interval '30 days'
                     ORDER BY p.dated_at LIMIT 100 FOR UPDATE SKIP LOCKED);
