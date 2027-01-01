-- The search of files (api-and-ui.md R-API-028; internal/items/search.go): the live files of the repositories the caller reads whole or
-- in part (repos), narrowed by the filters, matched by name on one rung of the ladder of textfold.Match, a page at a time by keyset.
-- Every statement runs after SearchCustomPlans in its transaction, so a text and a filter that are not asked are planned away (the
-- CASE on tier and the empty filters fold to constants) and the planner chooses, for the text it gets, between a walk of
-- items_name_fold that stops at the page and the trigram index items_name_trgm (00214).
--
-- The filters, the same in every statement:
--   cs_kind, cs_hex   a checksum: sha256 through items_blob, sha1, md5 and sha512 through the blobs' indexes; '' for none
--   path_low/high     the literal start of a glob, as bounds in byte order (path_high '' for no upper bound); '' for none
--   path_re           the glob as an anchored regular expression over the path, '' for none
--   glob_like         a LIKE pattern of the folded name from the literal of the glob's last segment, '' for none
--   created_*, modified_*, dl_*, not_dl   the date filters as RFC 3339 text, '' for none; has_dl asks for a download at all
--   prop_keys, prop_values  properties the file holds, every pair (key, value) side by side and distinct, through
--                     item_properties_lookup; empty for none. A file holds a pair at most once (item_properties_unique), so the count
--                     of its matching rows is the count of the pairs exactly when it holds every one. The files are an array, as a
--                     checksum's, so the plan reads the matching files by items_pkey: a rare or absent pair costs its few rows, where
--                     IN walked the name's index over every item of the instance (21 ms for none at 100,000 files, R-API-028)
-- The name, by tier (textfold.Match): 0 no name; 1 the name starts with the text (low, high: textfold.PrefixBounds of name_text), equal first; 2 a
-- word of the name starts with it (word: textfold.WordStart), not a prefix; 3 the name holds it (contains: textfold.Contains), not at
-- a word's start; 9 any of them or a similar name (the order of the name or of the time with a text). similar_re is the expression of
-- the names that hold one of the similar words of the text as a whole word (SearchSimilarWords, textfold.WholeWords), '' for none.

-- name: SearchFilesByName :many
SELECT i.id, i.repo_id, (i.path COLLATE "C")::text AS path, COALESCE(i.name_fold, '')::text AS name_fold, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.media_type, '')::text AS media_type, i.created_at, i.modified_at, i.blob_sha256, COALESCE(i.version_id, 0)::bigint AS version_id,
       i.generated
  FROM items i
 WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND (sqlc.arg(cs_kind)::text = ''
        OR (sqlc.arg(cs_kind)::text = 'sha256' AND i.blob_sha256 = decode(sqlc.arg(cs_hex)::text, 'hex'))
        OR (sqlc.arg(cs_kind)::text <> 'sha256' AND i.blob_sha256 = ANY(ARRAY(
              SELECT b.sha256 FROM blobs b
               WHERE CASE sqlc.arg(cs_kind)::text WHEN 'sha1' THEN b.sha1 WHEN 'md5' THEN b.md5 ELSE b.sha512 END
                     = decode(sqlc.arg(cs_hex)::text, 'hex')))))
   AND (sqlc.arg(path_low)::text = '' OR (i.path >= sqlc.arg(path_low)::text AND (sqlc.arg(path_high)::text = '' OR i.path < sqlc.arg(path_high)::text)))
   AND (sqlc.arg(path_re)::text = '' OR i.path ~ sqlc.arg(path_re)::text)
   AND (sqlc.arg(glob_like)::text = '' OR i.name_fold LIKE sqlc.arg(glob_like)::text)
   AND (sqlc.arg(created_from)::text = '' OR i.created_at >= NULLIF(sqlc.arg(created_from)::text, '')::timestamptz)
   AND (sqlc.arg(created_to)::text = '' OR i.created_at < NULLIF(sqlc.arg(created_to)::text, '')::timestamptz)
   AND (sqlc.arg(modified_from)::text = '' OR i.modified_at >= NULLIF(sqlc.arg(modified_from)::text, '')::timestamptz)
   AND (sqlc.arg(modified_to)::text = '' OR i.modified_at < NULLIF(sqlc.arg(modified_to)::text, '')::timestamptz)
   AND (NOT sqlc.arg(has_dl)::boolean OR EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at IS NOT NULL
            AND (sqlc.arg(dl_from)::text = '' OR s.last_download_at >= NULLIF(sqlc.arg(dl_from)::text, '')::timestamptz)
            AND (sqlc.arg(dl_to)::text = '' OR s.last_download_at < NULLIF(sqlc.arg(dl_to)::text, '')::timestamptz)))
   AND (sqlc.arg(not_dl)::text = '' OR NOT EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at >= NULLIF(sqlc.arg(not_dl)::text, '')::timestamptz))
   AND (cardinality(sqlc.arg(prop_keys)::text[]) = 0 OR i.id = ANY(ARRAY(
         SELECT p.item_id FROM item_properties p
           JOIN (SELECT unnest(sqlc.arg(prop_keys)::text[]) AS k, unnest(sqlc.arg(prop_values)::text[]) AS v) w
             ON p.key = w.k AND left(p.value, 256) = left(w.v, 256) AND p.value = w.v
          GROUP BY p.item_id HAVING count(*) = cardinality(sqlc.arg(prop_keys)::text[]))))
   AND CASE sqlc.arg(tier)::int
         WHEN 1 THEN i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text)
         WHEN 2 THEN NOT (i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text))
                 AND (sqlc.arg(contains)::text = '' OR i.name_fold LIKE sqlc.arg(contains)::text) AND i.name_fold ~ sqlc.arg(word)::text
         WHEN 3 THEN NOT (i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text))
                 AND i.name_fold LIKE sqlc.arg(contains)::text AND i.name_fold !~ sqlc.arg(word)::text
         WHEN 9 THEN (i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text))
                 OR i.name_fold ~ sqlc.arg(word)::text
                 OR (sqlc.arg(contains)::text <> '' AND i.name_fold LIKE sqlc.arg(contains)::text)
                 OR (sqlc.arg(similar_re)::text <> '' AND i.name_fold ~ sqlc.arg(similar_re)::text)
         ELSE true END
   AND (NOT sqlc.arg(has_after)::boolean OR (i.name_fold, i.id) > (sqlc.arg(after_name)::text, sqlc.arg(after_id)::bigint))
 ORDER BY i.name_fold, i.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchFilesSimilar :many
-- The last rung: the names that hold a word of the vocabulary like the text (SearchSimilarWords) and are on no rung above. re1 to re8
-- are the expressions of the similar words as whole words (textfold.WholeWords of one word each), the most similar first, '' for a
-- slot not used; each slot is a branch of its own, planned for its word, so a rare word reads items_name_trgm and a common one walks
-- items_name_fold to the page. The rows come in the order of the slot, then of the name; the caller knows each slot's word and
-- similarity, drops a row of a later slot that holds an earlier slot's word (which a filter here would make a walk read every name for),
-- and a cursor in a slot is the caller's re1 with after.
-- The CTE keeps the column name_fold as stored, so each branch's expression and order read items_name_trgm and items_name_fold. The
-- filters are SearchFilesByName's.
WITH f AS NOT MATERIALIZED (
  SELECT i.id, i.repo_id, (i.path COLLATE "C")::text AS path, i.name_fold, COALESCE(i.size, 0)::bigint AS size,
         COALESCE(i.media_type, '')::text AS media_type, i.created_at, i.modified_at, i.blob_sha256, COALESCE(i.version_id, 0)::bigint AS version_id,
         i.generated
    FROM items i
   WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND (sqlc.arg(cs_kind)::text = ''
        OR (sqlc.arg(cs_kind)::text = 'sha256' AND i.blob_sha256 = decode(sqlc.arg(cs_hex)::text, 'hex'))
        OR (sqlc.arg(cs_kind)::text <> 'sha256' AND i.blob_sha256 = ANY(ARRAY(
              SELECT b.sha256 FROM blobs b
               WHERE CASE sqlc.arg(cs_kind)::text WHEN 'sha1' THEN b.sha1 WHEN 'md5' THEN b.md5 ELSE b.sha512 END
                     = decode(sqlc.arg(cs_hex)::text, 'hex')))))
   AND (sqlc.arg(path_low)::text = '' OR (i.path >= sqlc.arg(path_low)::text AND (sqlc.arg(path_high)::text = '' OR i.path < sqlc.arg(path_high)::text)))
   AND (sqlc.arg(path_re)::text = '' OR i.path ~ sqlc.arg(path_re)::text)
   AND (sqlc.arg(glob_like)::text = '' OR i.name_fold LIKE sqlc.arg(glob_like)::text)
   AND (sqlc.arg(created_from)::text = '' OR i.created_at >= NULLIF(sqlc.arg(created_from)::text, '')::timestamptz)
   AND (sqlc.arg(created_to)::text = '' OR i.created_at < NULLIF(sqlc.arg(created_to)::text, '')::timestamptz)
   AND (sqlc.arg(modified_from)::text = '' OR i.modified_at >= NULLIF(sqlc.arg(modified_from)::text, '')::timestamptz)
   AND (sqlc.arg(modified_to)::text = '' OR i.modified_at < NULLIF(sqlc.arg(modified_to)::text, '')::timestamptz)
   AND (NOT sqlc.arg(has_dl)::boolean OR EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at IS NOT NULL
            AND (sqlc.arg(dl_from)::text = '' OR s.last_download_at >= NULLIF(sqlc.arg(dl_from)::text, '')::timestamptz)
            AND (sqlc.arg(dl_to)::text = '' OR s.last_download_at < NULLIF(sqlc.arg(dl_to)::text, '')::timestamptz)))
   AND (sqlc.arg(not_dl)::text = '' OR NOT EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at >= NULLIF(sqlc.arg(not_dl)::text, '')::timestamptz))
   AND (cardinality(sqlc.arg(prop_keys)::text[]) = 0 OR i.id = ANY(ARRAY(
         SELECT p.item_id FROM item_properties p
           JOIN (SELECT unnest(sqlc.arg(prop_keys)::text[]) AS k, unnest(sqlc.arg(prop_values)::text[]) AS v) w
             ON p.key = w.k AND left(p.value, 256) = left(w.v, 256) AND p.value = w.v
          GROUP BY p.item_id HAVING count(*) = cardinality(sqlc.arg(prop_keys)::text[]))))
     AND NOT (i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text))
     AND i.name_fold !~ sqlc.arg(word)::text
     AND (sqlc.arg(contains)::text = '' OR i.name_fold NOT LIKE sqlc.arg(contains)::text)
)
SELECT u.slot::int AS slot, u.id, u.repo_id, u.path, COALESCE(u.name_fold, '')::text AS name_fold, u.size, u.media_type, u.created_at, u.modified_at, u.blob_sha256,
       u.version_id, u.generated
  FROM (
  (SELECT 1 AS slot, f.* FROM f
     WHERE sqlc.arg(re1)::text <> '' AND f.name_fold ~ sqlc.arg(re1)::text
       AND (NOT sqlc.arg(has_after)::boolean OR (f.name_fold, f.id) > (sqlc.arg(after_name)::text, sqlc.arg(after_id)::bigint))
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 2 AS slot, f.* FROM f
     WHERE sqlc.arg(re2)::text <> '' AND f.name_fold ~ sqlc.arg(re2)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 3 AS slot, f.* FROM f
     WHERE sqlc.arg(re3)::text <> '' AND f.name_fold ~ sqlc.arg(re3)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 4 AS slot, f.* FROM f
     WHERE sqlc.arg(re4)::text <> '' AND f.name_fold ~ sqlc.arg(re4)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 5 AS slot, f.* FROM f
     WHERE sqlc.arg(re5)::text <> '' AND f.name_fold ~ sqlc.arg(re5)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 6 AS slot, f.* FROM f
     WHERE sqlc.arg(re6)::text <> '' AND f.name_fold ~ sqlc.arg(re6)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 7 AS slot, f.* FROM f
     WHERE sqlc.arg(re7)::text <> '' AND f.name_fold ~ sqlc.arg(re7)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT 8 AS slot, f.* FROM f
     WHERE sqlc.arg(re8)::text <> '' AND f.name_fold ~ sqlc.arg(re8)::text
     ORDER BY f.name_fold, f.id LIMIT sqlc.arg(max_rows)::int)
  ) u
 ORDER BY u.slot, u.name_fold, u.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchFilesByModified :many
-- The order of the last change, oldest or newest first (descending), each by items_modified; the name, when asked, matches on any rung
-- (tier 9 or 0). The filters are SearchFilesByName's.
SELECT i.id, i.repo_id, (i.path COLLATE "C")::text AS path, COALESCE(i.name_fold, '')::text AS name_fold, COALESCE(i.size, 0)::bigint AS size,
       COALESCE(i.media_type, '')::text AS media_type, i.created_at, i.modified_at, i.blob_sha256, COALESCE(i.version_id, 0)::bigint AS version_id,
       i.generated
  FROM items i
 WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND (sqlc.arg(cs_kind)::text = ''
        OR (sqlc.arg(cs_kind)::text = 'sha256' AND i.blob_sha256 = decode(sqlc.arg(cs_hex)::text, 'hex'))
        OR (sqlc.arg(cs_kind)::text <> 'sha256' AND i.blob_sha256 = ANY(ARRAY(
              SELECT b.sha256 FROM blobs b
               WHERE CASE sqlc.arg(cs_kind)::text WHEN 'sha1' THEN b.sha1 WHEN 'md5' THEN b.md5 ELSE b.sha512 END
                     = decode(sqlc.arg(cs_hex)::text, 'hex')))))
   AND (sqlc.arg(path_low)::text = '' OR (i.path >= sqlc.arg(path_low)::text AND (sqlc.arg(path_high)::text = '' OR i.path < sqlc.arg(path_high)::text)))
   AND (sqlc.arg(path_re)::text = '' OR i.path ~ sqlc.arg(path_re)::text)
   AND (sqlc.arg(glob_like)::text = '' OR i.name_fold LIKE sqlc.arg(glob_like)::text)
   AND (sqlc.arg(created_from)::text = '' OR i.created_at >= NULLIF(sqlc.arg(created_from)::text, '')::timestamptz)
   AND (sqlc.arg(created_to)::text = '' OR i.created_at < NULLIF(sqlc.arg(created_to)::text, '')::timestamptz)
   AND (sqlc.arg(modified_from)::text = '' OR i.modified_at >= NULLIF(sqlc.arg(modified_from)::text, '')::timestamptz)
   AND (sqlc.arg(modified_to)::text = '' OR i.modified_at < NULLIF(sqlc.arg(modified_to)::text, '')::timestamptz)
   AND (NOT sqlc.arg(has_dl)::boolean OR EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at IS NOT NULL
            AND (sqlc.arg(dl_from)::text = '' OR s.last_download_at >= NULLIF(sqlc.arg(dl_from)::text, '')::timestamptz)
            AND (sqlc.arg(dl_to)::text = '' OR s.last_download_at < NULLIF(sqlc.arg(dl_to)::text, '')::timestamptz)))
   AND (sqlc.arg(not_dl)::text = '' OR NOT EXISTS (
         SELECT 1 FROM item_download_stats s
          WHERE s.item_id = i.id AND s.last_download_at >= NULLIF(sqlc.arg(not_dl)::text, '')::timestamptz))
   AND (cardinality(sqlc.arg(prop_keys)::text[]) = 0 OR i.id = ANY(ARRAY(
         SELECT p.item_id FROM item_properties p
           JOIN (SELECT unnest(sqlc.arg(prop_keys)::text[]) AS k, unnest(sqlc.arg(prop_values)::text[]) AS v) w
             ON p.key = w.k AND left(p.value, 256) = left(w.v, 256) AND p.value = w.v
          GROUP BY p.item_id HAVING count(*) = cardinality(sqlc.arg(prop_keys)::text[]))))
   AND CASE sqlc.arg(tier)::int
         WHEN 9 THEN (i.name_fold >= sqlc.arg(low)::text AND (NOT sqlc.arg(has_high)::boolean OR i.name_fold < sqlc.arg(high)::text))
                 OR i.name_fold ~ sqlc.arg(word)::text
                 OR (sqlc.arg(contains)::text <> '' AND i.name_fold LIKE sqlc.arg(contains)::text)
                 OR (sqlc.arg(similar_re)::text <> '' AND i.name_fold ~ sqlc.arg(similar_re)::text)
         ELSE true END
   AND (NOT sqlc.arg(has_after)::boolean
        OR CASE WHEN sqlc.arg(descending)::boolean
                THEN (i.modified_at, i.id) < (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_id)::bigint)
                ELSE (i.modified_at, i.id) > (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_id)::bigint) END)
 ORDER BY (CASE WHEN NOT sqlc.arg(descending)::boolean THEN i.modified_at END) ASC,
          (CASE WHEN NOT sqlc.arg(descending)::boolean THEN i.id END) ASC,
          (CASE WHEN sqlc.arg(descending)::boolean THEN i.modified_at END) DESC,
          (CASE WHEN sqlc.arg(descending)::boolean THEN i.id END) DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchFilePosition :many
-- The keys of a row a cursor names by its sealed id (the last row a page scanned, which the caller may not read): its folded name and
-- its last change; the caller finds the similar word it holds.
-- trash: the row a cursor names keeps its place after it went to the trash.
SELECT COALESCE(i.name_fold, '')::text AS name_fold, i.modified_at
  FROM items i
 WHERE i.id = sqlc.arg(id)::bigint AND i.kind = 'file';

-- name: SearchFileVersions :many
-- The package and version of the page's files that belong to one (items.version_id), for the member package of a hit.
SELECT pv.id, pv.display_version, (p.name COLLATE "C")::text AS name, p.display_name, r.format
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: FolderRevisionTimes :many
-- The time of the revisions that folders of Conan repositories hold (formats/conan.md R-CONAN-005), which the layout names by their hashes:
-- what a screen tells them apart by (R-UI-283). The arrays name one folder each by their place, which ord answers: the repository's
-- qualified name, the package, the version, the recipe revision, and below it the package's ID ('' for the recipe revision's own folder)
-- and the package revision ('' for the package's folder, whose time is its newest revision's). No row for a folder of another format's
-- repository, nor for a revision whose manifest the repository has not accepted. Read by the unique key of the revisions.
SELECT k.ord::bigint AS ord, max(c.revised_at)::timestamptz AS revised_at
  FROM (SELECT unnest(sqlc.arg(repos)::text[]) AS repo, unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(versions)::text[]) AS version,
               unnest(sqlc.arg(rrevs)::text[]) AS rrev, unnest(sqlc.arg(package_ids)::text[]) AS package_id,
               unnest(sqlc.arg(prevs)::text[]) AS prev, generate_series(1, cardinality(sqlc.arg(repos)::text[])) AS ord) k
  JOIN project rp ON rp.key = split_part(k.repo, '/', 1)
  JOIN repositories r ON r.project_id = rp.id AND r.key = split_part(k.repo, '/', 2)
  JOIN conan_revisions c ON c.repo_id = r.id AND c.name = k.name AND c.version = k.version AND c.rrev = k.rrev
                        AND c.package_id = k.package_id AND (k.prev = '' OR c.prev = k.prev)
 WHERE r.format = 'conan' AND c.revised_at IS NOT NULL
 GROUP BY k.ord;

-- name: ItemNameFoldsPending :many
-- The files whose folded name is not written yet (rows a step added the column to or cleared, or a fixture inserted by SQL), at most
-- max_rows in id order through items_name_fold_pending: the migration Job's fill (TextFolds, Q-HA-511) folds them in Go.
-- trash: a trashed file gets its folded name too, which it needs when it is restored.
SELECT id, (path COLLATE "C")::text AS path FROM items WHERE kind = 'file' AND name_fold IS NULL ORDER BY id LIMIT sqlc.arg(max_rows)::int;

-- name: SetItemNameFolds :exec
-- The folded names of files by id, the arrays side by side.
-- trash: the files of ItemNameFoldsPending, trashed ones included.
UPDATE items i
   SET name_fold = f.name_fold
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(name_folds)::text[]) AS name_fold) f
 WHERE i.id = f.id;

-- name: FileSearchSettings :exec
-- The settings of a search's transaction: every statement planned for its values (a generic plan cannot know whether the text makes
-- the name's B-tree or its trigrams the cheaper read, Q-API-283), no JIT compilation, which costs more than a page reads (Q-API-428),
-- and the similarity of a similar word (threshold, textfold.SimilarityThreshold), which the operator % of SearchSimilarWords reads.
SELECT set_config('plan_cache_mode', 'force_custom_plan', true), set_config('jit', 'off', true),
       set_config('pg_trgm.similarity_threshold', sqlc.arg(threshold)::text, true);

-- name: ChecksumReferrers :many
-- Deploy by checksum (storage.md R-STOR-008, internal/files/deploy.go): the digests of the blob of a SHA-256 while it is live and its
-- content is ok, beside the live files that reference it, at most max_rows of them through items_blob in the index's order (a sort would
-- read every reference of a popular blob). No row when the blob is not stored, is being collected, is damaged or no live file holds
-- it. The caller decides which of the files it may read.
SELECT b.sha1, b.md5, b.sha512, b.size, i.repo_id, (i.path COLLATE "C")::text AS path
  FROM blobs b
  JOIN items i ON i.blob_sha256 = b.sha256
 WHERE b.sha256 = sqlc.arg(sha256)::bytea AND b.state = 'live' AND b.content_status = 'ok'
   AND i.kind = 'file' AND i.trashed_at IS NULL
 LIMIT sqlc.arg(max_rows)::int;
