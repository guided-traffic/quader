-- Queries of the remote engine (R-REPO-025 to R-REPO-029, R-REPO-043): the cache
-- entries, the URL map, the circuit of a repository's upstream and the gone marks.
--
-- Instants are read as microseconds since the epoch and written through
-- timestamptz 'epoch' + n * interval '1 microsecond' (exact, unlike to_timestamp),
-- so that the domain package never imports the driver types (R-ARCH-002). Every
-- freshness decision is taken by the database clock: the remaining lifetime of an
-- entry is computed here, so no replica clock decides whether a document is fresh
-- (R-REPO-027), and validated_at, which the invalidations are compared with, is
-- written with clock_timestamp() (Q-REPO-93).

-- name: ProxyClock :one
-- The database clock in microseconds: the fetched_at of a response, taken when its
-- headers arrive, so that two fetches of one document on two replicas are ordered by
-- one clock (R-REPO-026: the upsert keeps the newer fetched_at).
SELECT (extract(epoch FROM clock_timestamp()) * 1000000)::bigint AS now_us;

-- name: ProxyEntryGet :many
-- One cache entry with the size and the content status of its blob. ttl_us is the
-- remaining lifetime of a metadata entry on the database clock (negative when expired),
-- 0 for an artifact. A blob whose content_status is not ok makes the entry a cache miss
-- (storage.md R-STOR-027). used_age_us is how long ago the entry's use was last recorded,
-- on the database clock: the engine notes a use of a document only when it is older than
-- the granularity (R-REPO-046). remote_url is the repository's address a document was asked
-- at, gone_remote_url the one that answered that it has the document no longer (Q-REPO-206370), '' for none.
SELECT e.kind,
       COALESCE(e.item_id, 0)::bigint AS item_id,
       e.blob_sha256,
       b.size AS blob_size,
       b.content_status AS blob_content_status,
       e.upstream_url,
       COALESCE(e.upstream_etag, '')::text AS upstream_etag,
       COALESCE(e.media_type, '')::text AS media_type,
       COALESCE(e.remote_url, '')::text AS remote_url,
       COALESCE(e.gone_remote_url, '')::text AS gone_remote_url,
       COALESCE((extract(epoch FROM e.upstream_last_modified) * 1000000)::bigint, 0)::bigint AS last_modified_us,
       (extract(epoch FROM e.fetched_at) * 1000000)::bigint AS fetched_us,
       (extract(epoch FROM e.validated_at) * 1000000)::bigint AS validated_us,
       COALESCE((extract(epoch FROM e.expires_at) * 1000000)::bigint, 0)::bigint AS expires_us,
       COALESCE((extract(epoch FROM e.upstream_gone_at) * 1000000)::bigint, 0)::bigint AS gone_us,
       COALESCE((extract(epoch FROM (e.expires_at - clock_timestamp())) * 1000000)::bigint, 0)::bigint AS ttl_us,
       (extract(epoch FROM (clock_timestamp() - e.last_used_at)) * 1000000)::bigint AS used_age_us
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = sqlc.arg(path)::text COLLATE "C"
   AND e.variant = sqlc.arg(variant)::text;

-- name: ProxyRepositoryKeyShare :many
-- The repository's row FOR KEY SHARE, taken by the fill of an adapter whose documents are checked with settings an update may change
-- (proxy.SettingsChecked, repositories-and-proxy.md R-REPO-011, Q-REPO-720) after the shared lock of the settings and before it locks the
-- entry: the update takes the settings exclusively and then drops the entries, so the two wait for each other in one order. The key share
-- orders the fill with the row's removal and its move. url is the upstream address the repository has now, as the update the lock waited for
-- left it: what was fetched from another one is not stored for an adapter bound to it (proxy.AddressBound, Q-REPO-85600). invalidated says
-- that everything the repository stores was invalidated by a row that is still there, as a change of what it asks its upstream with writes
-- one: such an adapter then stores nothing that was fetched with an earlier config_version (Q-REPO-192540).
SELECT r.id, COALESCE(r.config -> 'remote' ->> 'url', '')::text AS url, r.config_version,
       EXISTS (SELECT 1 FROM remote_cache_invalidations i WHERE i.repo_id = r.id AND i.scope = 'all' AND i.prefix = '') AS invalidated
  FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint FOR KEY SHARE OF r;

-- name: ProxyEntryLock :many
-- The entry of a fill under its row lock: the fill transaction decides on what is
-- stored now (the stale-copy rule of the format, an artifact's digest), not on what
-- the request read before the transfer. remote_url is the repository's address the
-- document was asked at, gone_remote_url the one that marked it (Q-REPO-206370), '' for none.
SELECT e.kind,
       COALESCE(e.item_id, 0)::bigint AS item_id,
       e.blob_sha256,
       COALESCE(e.upstream_etag, '')::text AS upstream_etag,
       (extract(epoch FROM e.fetched_at) * 1000000)::bigint AS fetched_us,
       (extract(epoch FROM e.validated_at) * 1000000)::bigint AS validated_us,
       COALESCE((extract(epoch FROM e.upstream_gone_at) * 1000000)::bigint, 0)::bigint AS gone_us,
       COALESCE(e.remote_url, '')::text AS remote_url,
       COALESCE(e.gone_remote_url, '')::text AS gone_remote_url
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = sqlc.arg(path)::text COLLATE "C"
   AND e.variant = sqlc.arg(variant)::text
   FOR UPDATE OF e;

-- name: ProxyRepositoryAddress :many
-- The upstream address the repository has now, without a lock: between two answers of two addresses for one document, the one of this
-- address is stored, and its mark stands (Q-REPO-206370). A change after the read expires either.
SELECT COALESCE(config -> 'remote' ->> 'url', '')::text AS url FROM repositories WHERE id = sqlc.arg(repo_id)::bigint;

-- name: ProxyHeldArtifacts :many
-- The artifacts a remote holds at the given paths, with what its upstream stated of the bytes that were stored: a name's fill compares
-- them with what the upstream states now (repositories-and-proxy.md R-REPO-041). fetched_at is when the bytes were stored: an artifact's
-- entry never takes others.
SELECT e.path, e.blob_sha256, b.size::bigint AS size,
       COALESCE(e.upstream_etag, '')::text AS upstream_etag,
       COALESCE((extract(epoch FROM e.upstream_last_modified) * 1000000)::bigint, 0)::bigint AS last_modified_us,
       (extract(epoch FROM e.fetched_at) * 1000000)::bigint AS fetched_us
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = ANY (sqlc.arg(paths)::text[] COLLATE "C")
   AND e.variant = ''
   AND e.kind = 'artifact';

-- name: ProxyEntryState :one
-- What the entries of one path say, any variant (R-REPO-048 steps 1 and 2): how many
-- exist, how many carry a gone mark of the address the repository has (Q-REPO-206370) and the newest of these.
SELECT count(*)::bigint AS total,
       count(e.upstream_gone_at) FILTER (WHERE e.gone_remote_url = r.config -> 'remote' ->> 'url')::bigint AS gone,
       COALESCE(max((extract(epoch FROM e.upstream_gone_at) * 1000000)::bigint)
         FILTER (WHERE e.gone_remote_url = r.config -> 'remote' ->> 'url'), 0)::bigint AS gone_us
  FROM remote_cache_entries e
  JOIN repositories r ON r.id = e.repo_id
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = sqlc.arg(path)::text COLLATE "C";

-- name: ProxyEntryBelow :one
-- Whether one repository holds an entry, any kind and variant, gone or not, in the byte range [from, to) (a prefix: the caller computes
-- the end of its range): a package document that is the folder of its versions' entries (formats.FolderDocument, ADR-581) is stored
-- when one of them is (R-REPO-048 steps 1 and 2). The primary key serves the range.
SELECT EXISTS (
  SELECT 1
    FROM remote_cache_entries
   WHERE repo_id = sqlc.arg(repo_id)::bigint
     AND path >= sqlc.arg(range_from)::text COLLATE "C"
     AND (sqlc.arg(range_to)::text = '' OR path < sqlc.arg(range_to)::text COLLATE "C")
)::boolean AS stored;

-- name: ProxyMetadataUpsert :many
-- The entry of a fetched document. A row that is already newer (fetched_at) is kept:
-- the statement then returns no row and the caller serves what is stored
-- (R-REPO-026: the upsert keeps the newer fetched_at), unless force is set: the format
-- recorded the document as the newer one by an order of its own (npm: time.modified), so
-- the entry follows its records whatever fetch time it has. validated_at is the database
-- clock now, expires_at is that plus the period. A gone mark is cleared by a 2xx. media_type is the
-- media type of the answer without parameters (RemoteDocument.MediaType), NULL when it sent none.
-- voided_at takes the newest invalidation of the path there is and never goes back: the fold leaves
-- a refreshed entry alone, and what was read of the document before the invalidation does not count.
-- remote_url is the repository's address the request was sent with (Q-REPO-206370).
INSERT INTO remote_cache_entries
       (repo_id, path, variant, kind, blob_sha256, upstream_url, upstream_public, remote_url, upstream_etag, media_type, upstream_last_modified,
        fetched_at, validated_at, expires_at, voided_at, upstream_gone_at, last_used_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(variant)::text, 'metadata',
        sqlc.arg(blob_sha256)::bytea, sqlc.arg(upstream_url)::text, sqlc.arg(upstream_public)::boolean, sqlc.arg(remote_url)::text,
        NULLIF(sqlc.arg(upstream_etag)::text, ''),
        NULLIF(sqlc.arg(media_type)::text, ''),
        CASE WHEN sqlc.arg(last_modified_us)::bigint = 0 THEN NULL
             ELSE timestamptz 'epoch' + sqlc.arg(last_modified_us)::bigint * interval '1 microsecond' END,
        timestamptz 'epoch' + sqlc.arg(fetched_us)::bigint * interval '1 microsecond',
        clock_timestamp(),
        clock_timestamp() + sqlc.arg(ttl_seconds)::bigint * interval '1 second',
        (SELECT max(i.created_at) FROM remote_cache_invalidations i
          WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.scope IN ('metadata', 'all')
            AND (i.prefix = '' OR starts_with(sqlc.arg(path)::text COLLATE "C" || '/', i.prefix || '/'))),
        NULL,
        timestamptz 'epoch' + sqlc.arg(fetched_us)::bigint * interval '1 microsecond')
ON CONFLICT (repo_id, path, variant) DO UPDATE
   SET blob_sha256 = EXCLUDED.blob_sha256, upstream_url = EXCLUDED.upstream_url, upstream_public = EXCLUDED.upstream_public,
       remote_url = EXCLUDED.remote_url,
       upstream_etag = EXCLUDED.upstream_etag, media_type = EXCLUDED.media_type,
       upstream_last_modified = EXCLUDED.upstream_last_modified,
       fetched_at = EXCLUDED.fetched_at, validated_at = EXCLUDED.validated_at, expires_at = EXCLUDED.expires_at,
       voided_at = GREATEST(remote_cache_entries.voided_at, EXCLUDED.voided_at), upstream_gone_at = NULL, gone_remote_url = NULL
 WHERE remote_cache_entries.kind = 'metadata'
   AND (sqlc.arg(force)::boolean OR remote_cache_entries.fetched_at <= EXCLUDED.fetched_at)
RETURNING (extract(epoch FROM validated_at) * 1000000)::bigint AS validated_us,
          (extract(epoch FROM expires_at) * 1000000)::bigint AS expires_us;

-- name: ProxyMetadataUsed :execrows
-- One flush of the metadata uses a replica noted for one repository (R-REPO-046): a JSON
-- array of {"p", "v"}, the path and the variant of each document served since the last flush. A
-- row is written only when its recorded use is more than the granularity older than the
-- database clock now, so a document costs one write per granularity however many replicas
-- serve it. The rows are locked in path order, so two replicas flushing the same repository
-- cannot deadlock. The time is the database clock at the flush, at most one flush interval
-- after the use: it can only keep a document longer.
WITH u AS (
  SELECT (d ->> 'p') COLLATE "C" AS path, d ->> 'v' AS variant
    FROM jsonb_array_elements(sqlc.arg(uses)::text::jsonb) AS d
), due AS (
  SELECT e.path, e.variant
    FROM remote_cache_entries e
    JOIN u ON e.path = u.path AND e.variant = u.variant
   WHERE e.repo_id = sqlc.arg(repo_id)::bigint
     AND e.kind = 'metadata'
     AND e.last_used_at < clock_timestamp() - make_interval(secs => sqlc.arg(granularity_secs)::float8)
   ORDER BY e.path, e.variant
     FOR UPDATE OF e
)
UPDATE remote_cache_entries e
   SET last_used_at = GREATEST(e.last_used_at, clock_timestamp())
  FROM due
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = due.path
   AND e.variant = due.variant;

-- name: ProxyMetadataRenew :many
-- A 304, or a 2xx the format kept the stored document for: only the freshness moves
-- (R-REPO-027). The stored validators stay unless the response sent new ones. voided_at as in
-- ProxyMetadataUpsert. Only a document of remote_url, the address of the repository that was asked,
-- is renewed (Q-REPO-206370). same_us is for an answer that named the stored bytes by their digest
-- (R-OCI-022), 0 for every other: it is the validated_at of the entry the request had read, which
-- then becomes the asked address's, with the validators of this answer alone. A mark of another
-- address stays: it counts under that address alone.
UPDATE remote_cache_entries
   SET validated_at = clock_timestamp(),
       expires_at = clock_timestamp() + sqlc.arg(ttl_seconds)::bigint * interval '1 second',
       voided_at = GREATEST(voided_at, (SELECT max(i.created_at) FROM remote_cache_invalidations i
          WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.scope IN ('metadata', 'all')
            AND (i.prefix = '' OR starts_with(sqlc.arg(path)::text COLLATE "C" || '/', i.prefix || '/')))),
       upstream_url = CASE WHEN remote_url = sqlc.arg(remote_url)::text THEN upstream_url ELSE sqlc.arg(upstream_url)::text END,
       upstream_etag = COALESCE(NULLIF(sqlc.arg(upstream_etag)::text, ''), CASE WHEN remote_url = sqlc.arg(remote_url)::text THEN upstream_etag END),
       upstream_last_modified = CASE WHEN remote_url = sqlc.arg(remote_url)::text THEN upstream_last_modified END,
       remote_url = sqlc.arg(remote_url)::text,
       upstream_gone_at = CASE WHEN gone_remote_url <> sqlc.arg(remote_url)::text THEN upstream_gone_at END,
       gone_remote_url = NULLIF(gone_remote_url, sqlc.arg(remote_url)::text)
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND path = sqlc.arg(path)::text COLLATE "C"
   AND variant = sqlc.arg(variant)::text
   AND kind = 'metadata'
   AND (remote_url = sqlc.arg(remote_url)::text
        OR (extract(epoch FROM validated_at) * 1000000)::bigint = sqlc.arg(same_us)::bigint)
RETURNING (extract(epoch FROM validated_at) * 1000000)::bigint AS validated_us,
          (extract(epoch FROM expires_at) * 1000000)::bigint AS expires_us;

-- name: ProxyMetadataMarkGone :many
-- The upstream answered 404 or 410 for a stored document (R-REPO-029): the entry is marked, not deleted. Only the entry the request had
-- read is, told by its validated_at (read_us): one stored or renewed meanwhile is another answer's (Q-REPO-206370). A second answer leaves
-- the time of the mark, unless an invalidation is newer than the mark, recorded by the entry or still a row: the mark then takes the time
-- of this answer (Q-REPO-206360). The mark counts for remote_url, the address that answered, and replaces one of another address, but
-- none of present_url, the address the repository has now (Q-REPO-206370). first says that the entry carried no mark of this address.
WITH e AS (
  SELECT repo_id, path, variant, voided_at, upstream_gone_at, gone_remote_url,
         COALESCE(gone_remote_url = sqlc.arg(remote_url)::text, false) AS own
    FROM remote_cache_entries
   WHERE repo_id = sqlc.arg(repo_id)::bigint
     AND path = sqlc.arg(path)::text COLLATE "C"
     AND variant = sqlc.arg(variant)::text
     AND kind = 'metadata'
     AND (extract(epoch FROM validated_at) * 1000000)::bigint = sqlc.arg(read_us)::bigint
     FOR UPDATE
)
UPDATE remote_cache_entries r
   SET upstream_gone_at = clock_timestamp(), gone_remote_url = sqlc.arg(remote_url)::text
  FROM e
 WHERE r.repo_id = e.repo_id AND r.path = e.path AND r.variant = e.variant
   AND (e.own OR e.gone_remote_url IS DISTINCT FROM sqlc.arg(present_url)::text)
   AND (NOT e.own OR e.upstream_gone_at < GREATEST(e.voided_at, (SELECT max(i.created_at) FROM remote_cache_invalidations i
             WHERE i.repo_id = e.repo_id AND i.scope IN ('metadata', 'all')
               AND (i.prefix = '' OR starts_with(e.path COLLATE "C" || '/', i.prefix || '/')))))
RETURNING (NOT e.own)::boolean AS first;

-- name: ProxyMarkBackgroundDownloaded :execrows
-- The background download a probe started stored the content of the document at path (R-REPO-065): the entry records the digest it
-- held, while it still holds it, so that a remote OCI repository lists the tag (R-API-081, migration 00083).
UPDATE remote_cache_entries
   SET background_sha256 = sqlc.arg(digest)::bytea
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND path = sqlc.arg(path)::text COLLATE "C"
   AND variant = ''
   AND kind = 'metadata'
   AND blob_sha256 = sqlc.arg(digest)::bytea;

-- name: ProxyArtifactInsert :execrows
-- The entry of a fetched artifact, written in the transaction of the item commit
-- after the caller locked the row and found none (an existing entry is never
-- replaced, R-REPO-041).
INSERT INTO remote_cache_entries
       (repo_id, path, variant, kind, item_id, blob_sha256, upstream_url, upstream_public, upstream_etag, upstream_last_modified,
        fetched_at, validated_at, expires_at, upstream_gone_at, last_used_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(path)::text, sqlc.arg(variant)::text, 'artifact',
        sqlc.arg(item_id)::bigint, sqlc.arg(blob_sha256)::bytea, sqlc.arg(upstream_url)::text, sqlc.arg(upstream_public)::boolean,
        NULLIF(sqlc.arg(upstream_etag)::text, ''),
        CASE WHEN sqlc.arg(last_modified_us)::bigint = 0 THEN NULL
             ELSE timestamptz 'epoch' + sqlc.arg(last_modified_us)::bigint * interval '1 microsecond' END,
        clock_timestamp(), clock_timestamp(), NULL, NULL, clock_timestamp())
ON CONFLICT (repo_id, path, variant) DO NOTHING;

-- name: ProxyUrlMapGet :many
-- The address a document recorded for a path, if that document was asked at remote_url, the repository's address (Q-REPO-206370).
SELECT upstream_url FROM remote_url_map
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = sqlc.arg(path)::text COLLATE "C"
   AND remote_url = sqlc.arg(remote_url)::text;

-- name: ProxyUrlMapPut :exec
-- One statement for a batch of a document's rows; paths holds no path twice. remote_url is the repository's address the document was
-- asked at.
INSERT INTO remote_url_map (repo_id, path, upstream_url, remote_url)
SELECT sqlc.arg(repo_id)::bigint, unnest(sqlc.arg(paths)::text[]), unnest(sqlc.arg(upstream_urls)::text[]), sqlc.arg(remote_url)::text
ON CONFLICT (repo_id, path) DO UPDATE
   SET upstream_url = EXCLUDED.upstream_url, remote_url = EXCLUDED.remote_url, recorded_at = now()
 WHERE (remote_url_map.upstream_url, remote_url_map.remote_url) IS DISTINCT FROM (EXCLUDED.upstream_url, EXCLUDED.remote_url);

-- name: ProxyUrlMapAdd :exec
-- The rows of a document the object store did not take (Q-REPO-15560): a path that has a row of the same address keeps it. A
-- row of another address is replaced while remote_url is the one the repository has, so a fetch that outlived a change replaces none.
INSERT INTO remote_url_map (repo_id, path, upstream_url, remote_url)
SELECT sqlc.arg(repo_id)::bigint, unnest(sqlc.arg(paths)::text[]), unnest(sqlc.arg(upstream_urls)::text[]), sqlc.arg(remote_url)::text
ON CONFLICT (repo_id, path) DO UPDATE
   SET upstream_url = EXCLUDED.upstream_url, remote_url = EXCLUDED.remote_url, recorded_at = now()
 WHERE remote_url_map.remote_url IS DISTINCT FROM EXCLUDED.remote_url
   AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = EXCLUDED.repo_id AND r.config -> 'remote' ->> 'url' = EXCLUDED.remote_url);

-- name: ProxyUrlMapDelete :exec
-- A document that names the default URLs again: the recorded exceptions are dropped, one statement for a batch.
DELETE FROM remote_url_map
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY (sqlc.arg(paths)::text[] COLLATE "C");

-- name: ProxyGoneList :many
-- The documents of a repository that carry a gone mark: the gone packages of the
-- replica's memory, each with the repository's address that answered (R-REPO-029, Q-REPO-206370). The partial index serves it.
SELECT path, variant, COALESCE(gone_remote_url, '')::text AS gone_remote_url
  FROM remote_cache_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND upstream_gone_at IS NOT NULL
 ORDER BY path, variant;

-- name: ProxyGoneListAll :many
-- The same for every repository, for the replica's first load.
SELECT repo_id, path, variant
  FROM remote_cache_entries
 WHERE upstream_gone_at IS NOT NULL
 ORDER BY repo_id, path, variant;

-- name: ProxyCachedArtifacts :many
-- The cached artifact paths in the byte range [from, to) of one repository
-- (prefix covers: the caller computes the end of the prefix range), without the
-- entries of a gone mark. The primary key serves the range.
SELECT path
  FROM remote_cache_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND kind = 'artifact'
   AND path >= sqlc.arg(range_from)::text COLLATE "C"
   AND (sqlc.arg(range_to)::text = '' OR path < sqlc.arg(range_to)::text COLLATE "C")
 ORDER BY path
 LIMIT sqlc.arg(max_rows)::int;

-- name: ProxyDocumentStates :many
-- How the stored metadata documents of one repository at the given paths stand, one row for each that is stored (variant ''): the time left
-- of its period and the time since the upstream confirmed it, both on the database clock, the newest invalidation it records (0 for none),
-- when it was marked gone (0 for not), the repository's addresses it was asked at and was marked by, and the content status of its blob. The
-- shadowing check reads it before it answers from an index (R-REPO-048).
SELECT e.path,
       b.content_status AS blob_content_status,
       COALESCE(e.remote_url, '')::text AS remote_url,
       COALESCE(e.gone_remote_url, '')::text AS gone_remote_url,
       COALESCE((extract(epoch FROM e.upstream_gone_at) * 1000000)::bigint, 0)::bigint AS gone_us,
       (extract(epoch FROM e.validated_at) * 1000000)::bigint AS validated_us,
       (extract(epoch FROM (clock_timestamp() - e.validated_at)) * 1000000)::bigint AS age_us,
       COALESCE((extract(epoch FROM e.voided_at) * 1000000)::bigint, 0)::bigint AS voided_us,
       COALESCE((extract(epoch FROM (e.expires_at - clock_timestamp())) * 1000000)::bigint, 0)::bigint AS ttl_us
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint
   AND e.path = ANY (sqlc.arg(paths)::text[] COLLATE "C")
   AND e.variant = ''
   AND e.kind = 'metadata';

-- name: ProxyStoredIndex :one
-- The metadata document of one repository that the upstream confirmed last among those whose last path segment is one of names, without
-- one that is marked gone: what the shadowing check asks the upstream for to see that the repository reads it (R-REPO-048). It looks at
-- the 1,000 documents used last, which the index of the unused documents serves whatever the repository stores.
SELECT path
  FROM (SELECT path, validated_at, upstream_gone_at
          FROM remote_cache_entries
         WHERE repo_id = sqlc.arg(repo_id)::bigint AND kind = 'metadata'
         ORDER BY last_used_at DESC
         LIMIT 1000) AS used
 WHERE upstream_gone_at IS NULL
   AND regexp_replace(path, '^.*/', '') = ANY (sqlc.arg(names)::text[])
 ORDER BY validated_at DESC, path
 LIMIT 1;

-- name: ProxyCircuitLoad :many
-- The state of a repository's circuit. open_remaining_us is how long it stays open
-- on the database clock (0 when closed or past), so a replica converts it to its own
-- clock without trusting the two to agree. last_failure is the code of the failure that
-- opened it: a 429 is a pause the upstream asked for (Q-REPO-219730).
SELECT consecutive_failures,
       (open_until IS NOT NULL)::boolean AS has_open_until,
       COALESCE(GREATEST((extract(epoch FROM (open_until - clock_timestamp())) * 1000000)::bigint, 0), 0)::bigint AS open_remaining_us,
       COALESCE(last_failure, '')::text AS last_failure
  FROM remote_upstream_state
 WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: ProxyCircuitEnsure :exec
INSERT INTO remote_upstream_state (repo_id) VALUES (sqlc.arg(repo_id)::bigint)
ON CONFLICT (repo_id) DO NOTHING;

-- name: ProxyCircuitFailure :many
-- A failure that counts toward the circuit, only while the circuit is closed or half
-- open (open_until absent or past): atomic, so n replicas count each failure once. A
-- closed circuit counts distinct paths: a path whose key is in failed_paths has counted
-- since the last success and counts again only after one (Q-REPO-498). A forced opening
-- (a 429) and the failure of a half-open circuit's probe always count. At the threshold
-- the circuit opens for open_seconds (a 429 passes its Retry-After capped at the period);
-- failed_paths takes no key beyond the threshold. A failure while the circuit is open
-- matches no row, which tells the caller that another replica opened it (R-REPO-029).
UPDATE remote_upstream_state
   SET consecutive_failures = consecutive_failures + CASE
           WHEN sqlc.arg(force_open)::boolean OR open_until IS NOT NULL
             OR NOT (sqlc.arg(path_key)::bigint = ANY (failed_paths)) THEN 1 ELSE 0 END,
       failed_paths = CASE
           WHEN NOT (sqlc.arg(path_key)::bigint = ANY (failed_paths))
            AND cardinality(failed_paths) < LEAST(sqlc.arg(threshold)::int, 100)
           THEN array_append(failed_paths, sqlc.arg(path_key)::bigint)
           ELSE failed_paths END,
       last_failure_at = clock_timestamp(),
       last_failure = left(sqlc.arg(last_failure)::text, 1024),
       open_until = CASE
           WHEN sqlc.arg(open_seconds)::bigint > 0
            AND (sqlc.arg(force_open)::boolean
                 OR ((open_until IS NOT NULL OR NOT (sqlc.arg(path_key)::bigint = ANY (failed_paths)))
                     AND consecutive_failures + 1 >= sqlc.arg(threshold)::int))
           THEN clock_timestamp() + sqlc.arg(open_seconds)::bigint * interval '1 second'
           ELSE open_until END
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND (open_until IS NULL OR open_until <= clock_timestamp())
RETURNING consecutive_failures,
          COALESCE(open_until IS NOT NULL AND open_until > clock_timestamp(), false)::boolean AS opened,
          COALESCE(GREATEST((extract(epoch FROM (open_until - clock_timestamp())) * 1000000)::bigint, 0), 0)::bigint AS open_remaining_us;

-- name: ProxyCircuitSuccess :many
-- A success resets the counter and closes the circuit, and writes only when there is
-- something to reset (healthy traffic causes no writes). was_open tells the caller
-- that it closed an open or half-open circuit and so must notify the other replicas.
WITH old AS (
    SELECT repo_id, open_until IS NOT NULL AS was_open
      FROM remote_upstream_state
     WHERE repo_id = sqlc.arg(repo_id)::bigint
       AND (consecutive_failures > 0 OR open_until IS NOT NULL)
       FOR UPDATE
)
UPDATE remote_upstream_state s
   SET consecutive_failures = 0, failed_paths = '{}', open_until = NULL, last_success_at = clock_timestamp()
  FROM old
 WHERE s.repo_id = old.repo_id
RETURNING COALESCE(old.was_open, false)::boolean AS was_open;
