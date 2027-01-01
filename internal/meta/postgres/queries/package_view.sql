-- The package view across repositories (R-API-029): internal/packages/view.
--
-- Every statement counts only the versions the caller may read, in the statement
-- that counts them. The caller's right is passed in as data, four ways:
--   whole        IDs of the repositories whose every package and version the caller
--                may read (authz.ReadAll);
--   readable     the caller's patterns per repository whose rows depend on the package or the version (authz.ReadRows), compiled
--                by the decision point (internal/rowfilter, Q-API-489, 00193): readable_packages decides the packages of the
--                filters without a version expression once per statement, row_readable the versions of a filter with one (v);
--   rows         one entry "<repository id>\x1f<package name>\x1f<version>" per
--                version the caller may read in the repositories whose rows the decision point decides one by one in Go (an
--                exposure rule with a version range, a system, certificate or link subject; view.Service.Scope);
--   withheld     ids of stored versions the format does not serve.
-- A statement of one package of one repository (holder_repo, holder_name) takes whole and allowed, the readable versions decided in
-- Go, as booleans and a list, and readable for the holder when its filter has a version expression (a package the filter decides
-- whole is whole or nothing).
-- The versions are those of package_version_listing: the rows of package_versions and the tags of a remote OCI or Ollama repository,
-- which are read from the repository's cache entries (R-OCI-036, formats/ollama.md R-OLL-018); the second kind has a negative id and no
-- lead item. The statements that read a remote's tag entries themselves restate the rules of oci_remote_tags and ollama_remote_tags per
-- entry: an Ollama tag's key is that of a string the format does not rank (00245), so it is read with the unranked part of the order.
--
-- A version's downloads and its last download are those of the items whose downloads are fetches of it (R-API-079), by the rule its
-- format declares (formats.VersionFetch), passed in as the formats of each rule: any_file names the formats whose every file of a
-- version is a fetch of it (Debian), lead_name those whose every file of a version under the lead file's name is (Conan: conanfile.py of
-- each recipe revision, Q-ARCH-1407), document those whose version is fetched as its document by its name or by its digest (OCI: the
-- items of the package that hold the same bytes and belong to no other version, the tag item and the manifest under its digest);
-- every other format counts the version's lead file.
-- A repository in neither list contributes no row. The scope parameters (formats,
-- repos) narrow the rows a request asks about and never widen them.

-- name: PackageViewList :many
-- One row per package (format and normalized name) with at least one visible
-- version, aggregated over the visible versions, in keyset order. sort is name,
-- createdAt, updatedAt, relevance or grade; the tie-breakers are name and format, in the direction of
-- the sort. grade orders by grade_key (ranked): the worst stored rank of R-VULN-038 (00194) among the holders whose graded version is
-- the package's latest visible version, the latest by the rule of latest_vid; a package without one sorts last in both directions. q_ids and keyword_ids are the versions whose description or keywords the
-- format matched (a package matches when one of its visible versions is among them). The text matches the name and the display
-- name (an Ansible role's <owner>.<name> for its package role/<id>, R-ANS-056); q_ranks holds the rank the format gave each of q_ids
-- (0 to 999, a format that does not rank gives 0; -1 a version found by its wiki text alone, whose wiki the caller may read, Q-API-568).
-- The relevance of a package (R-ANS-057, Q-ANS-121, the ladder of R-API-062) is 5000
-- when its name or display name is q, 4000 when one starts with q, 3000 when a word of one starts with q (q_word, textfold.WordStart),
-- 2000 when one holds q, 1000 when one holds a word like q as a whole word (q_similar, textfold.WholeWords of the words
-- SearchSimilarWords found for a text of textfold.MinSimilar characters or more, '' for none), plus the highest rank of its matched versions
-- that is not below 0, and -1 for a package found by a version's wiki text alone; q and name_prefix are
-- folded by the caller and compared with the folded names (name_fold, display_fold, Q-HA-511). A text first takes the packages whose
-- name or display name holds it (q_like, textfold.Contains) or is like it, through packages_name_trgm (00214), and the packages of
-- the versions the format matched (q_ids), so vis reads the versions of the matching packages only (H-1683); relevance sorts the
-- highest first, and -relevance the lowest. deprecated keeps the packages whose latest visible version is among deprecated_ids, the
-- versions the formats call deprecated (R-API-085); signed those whose latest visible version carries a verified signature. Both read
-- one latest (latest_vid) by the rule of latestOf: a release before a pre-release before a version the format does not rank before an
-- image's commit tag (formats/oci.md Q-OCI-357: what OCI's ViewLatest names in place of one, the rule of commit_tag.go), the highest key
-- first, among equal keys (one version in two repositories) the first stored, and among unranked ones the newest; a row whose key is not
-- filled yet counts as unranked. The aggregate that picks
-- it reads nothing while neither filter is asked (FILTER). A build cache (formats/oci.md R-OCI-053: the row's artifact type, both forms;
-- vis.build_cache, joined only while a filter or the sort grade needs a latest) comes after every other version of its image, commit tags
-- included, and an image of caches alone keeps the order's own choice, as OCI's ViewLatest leaves it.
-- depends keeps the packages with a visible version among depends_ids, the versions that depend on the name the filter dependsOn asks
-- (R-API-086, PackageViewDependentVersions). A list of ids is a constant only in a custom plan, where "= ANY" is hashed and the clause of
-- a filter not asked is planned away; the caller plans the statement for its values whenever a list of ids is given (Q-API-459).
-- names, when not empty, keeps the packages of these normalized names (the filter name, R-API-029). exact_name, when set,
-- restricts the rows to one package. Names are ordered bytewise
-- (collation C), so the order does not depend on the database's locale and the keyset
-- comparison of a cursor means the same on every replica.
-- signed (R-ANS-057, Q-ANS-122): verified is the badge's rule of R-SIG-009 for verified_internal and verified_public: a valid signature
-- of the role publisher or provenance over one of its files (or its document), attached in its repository, whose trust row in the
-- repository's project (else the installation's) is internal or public. PackageViewVerified states the same rule for the page.
-- The count, the times and the filters read one cheap row per visible version of the scope (vis, no subplan per row). The downloads
-- are summed for the page's packages alone (dl, Q-API-429): of a format whose fetch is the lead file or any file of a version, by a
-- join of the page's visible versions with the download statistics; of a format whose fetch is its document (OCI), from the files of
-- the package that were downloaded, each counted once per visible version that holds its bytes, so a remote's tags are not read a
-- second time. The downloads of a package outside the page are never read.
-- walk, asked by the caller for the order of the name without a filter that needs the versions of every package (no q, keyword,
-- deprecated, signed, dependsOn, createdFrom, createdTo, name_prefix or names), reads the page's packages before their versions (H-1683): the
-- names of at most max_rows packages after the cursor in the order of packages_name_bytes (00162), each with a visible version by the
-- rule of vis, checked per name (OFFSET 0 keeps the check a check per row; flattened into a join, the planner reads every version to
-- find the packages that have one). walk_repos are the repositories of the scope, the filters repository and project and the formats.
-- A name two repositories or two formats hold is one row per format. vis then holds the versions of those names alone, a superset of
-- the page that the keyset and the limit of page cut to it, so the count and the times are read for the page's packages only. The
-- branch of the other direction and the walk when it is not asked read nothing; the caller plans the statement for its values while
-- walk is asked (Q-API-459).
WITH walk AS (
  (SELECT w.name, w.format
     FROM (SELECT (p.name COLLATE "C")::text AS name, r.format
             FROM packages p
             JOIN repositories r ON r.id = p.repo_id
            WHERE sqlc.arg(walk)::boolean AND NOT sqlc.arg(descending)::boolean
              AND p.repo_id = ANY(sqlc.arg(walk_repos)::bigint[])
              AND (p.name COLLATE "C") >= sqlc.arg(after_name)::text
              AND EXISTS (SELECT 1 FROM package_version_listing pv
                           WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
                             AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                                  OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                                  OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                                  OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                                      AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
                          OFFSET 0)) w
    WHERE (w.name, w.format) > (sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
    GROUP BY w.name, w.format
    ORDER BY w.name, w.format
    LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT w.name, w.format
     FROM (SELECT (p.name COLLATE "C")::text AS name, r.format
             FROM packages p
             JOIN repositories r ON r.id = p.repo_id
            WHERE sqlc.arg(walk)::boolean AND sqlc.arg(descending)::boolean
              AND p.repo_id = ANY(sqlc.arg(walk_repos)::bigint[])
              AND (NOT sqlc.arg(has_after)::boolean OR (p.name COLLATE "C") <= sqlc.arg(after_name)::text)
              AND EXISTS (SELECT 1 FROM package_version_listing pv
                           WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
                             AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                                  OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                                  OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                                  OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                                      AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
                          OFFSET 0)) w
    WHERE (NOT sqlc.arg(has_after)::boolean OR (w.name, w.format) < (sqlc.arg(after_name)::text, sqlc.arg(after_format)::text))
    GROUP BY w.name, w.format
    ORDER BY w.name DESC, w.format DESC
    LIMIT sqlc.arg(max_rows)::int)
), vis AS (
  SELECT pv.id AS vid, pv.version, pv.created_at, (p.name COLLATE "C")::text AS name, p.display_name, r.format, pv.sort_key,
         pv.prerelease, COALESCE(p.name_fold, '') AS name_fold, COALESCE(p.display_fold, '') AS display_fold,
         p.grade_rank, p.grade_version, bc.digest IS NOT NULL AS build_cache
    FROM package_version_listing pv
    JOIN packages p ON p.id = pv.package_id
    JOIN repositories r ON r.id = p.repo_id
    LEFT JOIN oci_manifests bc ON (sqlc.arg(signed)::boolean OR sqlc.arg(deprecated)::boolean OR sqlc.arg(sort)::text = 'grade')
          AND r.format = 'oci' AND bc.artifact_type = 'application/vnd.buildkit.cacheconfig.v0'
          AND bc.repo_id = p.repo_id AND bc.name = p.name AND bc.digest = pv.document_sha256
   WHERE pv.trashed_at IS NULL
     AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
     AND (cardinality(sqlc.arg(formats)::text[]) = 0 OR r.format = ANY(sqlc.arg(formats)::text[]))
     AND (NOT sqlc.arg(has_repos)::boolean OR p.repo_id = ANY(sqlc.arg(repos)::bigint[]))
     AND (sqlc.arg(name_prefix)::text = '' OR starts_with(p.name_fold, sqlc.arg(name_prefix)::text))
     AND (sqlc.arg(q)::text = '' OR p.id = ANY(ARRAY(
           SELECT m.id FROM packages m WHERE m.name_fold LIKE sqlc.arg(q_like)::text OR m.display_fold LIKE sqlc.arg(q_like)::text
           UNION
           SELECT m.id FROM packages m
            WHERE sqlc.arg(q_similar)::text <> '' AND (m.name_fold ~ sqlc.arg(q_similar)::text OR m.display_fold ~ sqlc.arg(q_similar)::text)
           UNION
           SELECT l.package_id FROM package_version_listing l WHERE l.id = ANY(sqlc.arg(q_ids)::bigint[]))))
     AND (sqlc.arg(exact_name)::text = '' OR (r.format = sqlc.arg(exact_format)::text AND (p.name COLLATE "C") = sqlc.arg(exact_name)::text))
     AND (cardinality(sqlc.arg(names)::text[]) = 0 OR (p.name COLLATE "C") = ANY(sqlc.arg(names)::text[]))
     AND (NOT sqlc.arg(walk)::boolean OR (p.name COLLATE "C") = ANY(ARRAY(SELECT w.name FROM walk w)))
     AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
          OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
          OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
          OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
              AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
), qr AS (
  -- The two lists side by side: unnest in the select list zips arrays of one length.
  SELECT unnest(sqlc.arg(q_ids)::bigint[]) AS id, unnest(sqlc.arg(q_ranks)::integer[]) AS rank
), grouped AS (
  SELECT v.format, v.name, min(v.display_name)::text AS display_name,
         min(v.created_at)::timestamptz AS created_at, max(v.created_at)::timestamptz AS updated_at,
         count(DISTINCT v.version)::bigint AS version_count,
         (CASE WHEN sqlc.arg(q)::text = '' THEN 0
               ELSE GREATEST((CASE WHEN min(v.name_fold) = sqlc.arg(q)::text THEN 5000
                                   WHEN starts_with(min(v.name_fold), sqlc.arg(q)::text) THEN 4000
                                   WHEN min(v.name_fold) ~ sqlc.arg(q_word)::text THEN 3000
                                   WHEN strpos(min(v.name_fold), sqlc.arg(q)::text) > 0 THEN 2000
                                   WHEN sqlc.arg(q_similar)::text <> '' AND min(v.name_fold) ~ sqlc.arg(q_similar)::text THEN 1000
                                   ELSE 0 END),
                             (CASE WHEN min(v.display_fold) = sqlc.arg(q)::text THEN 5000
                                   WHEN starts_with(min(v.display_fold), sqlc.arg(q)::text) THEN 4000
                                   WHEN min(v.display_fold) ~ sqlc.arg(q_word)::text THEN 3000
                                   WHEN strpos(min(v.display_fold), sqlc.arg(q)::text) > 0 THEN 2000
                                   WHEN sqlc.arg(q_similar)::text <> '' AND min(v.display_fold) ~ sqlc.arg(q_similar)::text THEN 1000
                                   ELSE 0 END)) END)::bigint AS name_rank,
         max(qr.rank)::integer AS q_rank,
         (array_agg(v.vid ORDER BY v.build_cache,
                                   CASE WHEN v.sort_key >= '\x01'::bytea AND NOT v.prerelease THEN 0
                                        WHEN v.sort_key >= '\x01'::bytea THEN 1
                                        WHEN v.format = 'oci' AND NOT v.build_cache AND (v.version ~ '^sha-[0-9a-f]{7,64}$' OR (v.version ~ '^[0-9a-f]{7,64}$'
                                             AND v.version ~ '[0-9]' AND v.version ~ '[a-f]')) THEN 3 ELSE 2 END,
                                   CASE WHEN v.sort_key >= '\x01'::bytea THEN v.sort_key END DESC NULLS LAST,
                                   CASE WHEN v.sort_key >= '\x01'::bytea THEN v.created_at END, CASE WHEN v.sort_key >= '\x01'::bytea THEN v.vid END,
                                   v.created_at DESC, v.version DESC)
            FILTER (WHERE sqlc.arg(signed)::boolean OR sqlc.arg(deprecated)::boolean))[1]::bigint AS latest_vid,
         (array_agg(v.version ORDER BY v.build_cache,
                                       CASE WHEN v.sort_key >= '\x01'::bytea AND NOT v.prerelease THEN 0
                                            WHEN v.sort_key >= '\x01'::bytea THEN 1
                                            WHEN v.format = 'oci' AND NOT v.build_cache AND (v.version ~ '^sha-[0-9a-f]{7,64}$' OR (v.version ~ '^[0-9a-f]{7,64}$'
                                                 AND v.version ~ '[0-9]' AND v.version ~ '[a-f]')) THEN 3 ELSE 2 END,
                                       CASE WHEN v.sort_key >= '\x01'::bytea THEN v.sort_key END DESC NULLS LAST,
                                       CASE WHEN v.sort_key >= '\x01'::bytea THEN v.created_at END, CASE WHEN v.sort_key >= '\x01'::bytea THEN v.vid END,
                                       v.created_at DESC, v.version DESC)
            FILTER (WHERE sqlc.arg(sort)::text = 'grade'))[1]::text AS latest_version,
         array_agg(v.version) FILTER (WHERE sqlc.arg(sort)::text = 'grade' AND v.version = v.grade_version) AS graded_versions,
         array_agg(v.grade_rank) FILTER (WHERE sqlc.arg(sort)::text = 'grade' AND v.version = v.grade_version) AS graded_ranks
    FROM vis v
    LEFT JOIN qr ON qr.id = v.vid
   GROUP BY v.format, v.name
  HAVING (sqlc.arg(q)::text = '' OR strpos(min(v.name_fold), sqlc.arg(q)::text) > 0
          OR strpos(min(v.display_fold), sqlc.arg(q)::text) > 0 OR bool_or(qr.id IS NOT NULL)
          OR (sqlc.arg(q_similar)::text <> '' AND (min(v.name_fold) ~ sqlc.arg(q_similar)::text OR min(v.display_fold) ~ sqlc.arg(q_similar)::text)))
     AND (sqlc.arg(keyword)::text = '' OR bool_or(v.vid = ANY(sqlc.arg(keyword_ids)::bigint[])))
     AND (NOT sqlc.arg(depends)::boolean OR bool_or(v.vid = ANY(sqlc.arg(depends_ids)::bigint[])))
     AND (NOT sqlc.arg(has_from)::boolean OR min(v.created_at) >= NULLIF(sqlc.arg(created_from)::text, '')::timestamptz)
     AND (NOT sqlc.arg(has_to)::boolean OR min(v.created_at) < NULLIF(sqlc.arg(created_to)::text, '')::timestamptz)
), ranked AS (
  -- The grade key of the sort grade (Q-UI-373): the worst stored rank of a holder whose graded version is the package's latest visible
  -- version, so a version the caller does not see never orders the row; a row without one sorts last in both directions. A package one
  -- repository holds reads its one entry without a subquery (0.40 s to 0.34 s for 100,000 packages, docs/developer/vulnerabilities.md).
  SELECT g.*,
         -- The relevance (Q-ANS-121, Q-API-568): the name's rung plus the best rank of a matched version; a version found by its wiki text
         -- alone ranks -1, which puts a package found only so below every other and adds nothing to one whose name matched.
         (CASE WHEN g.name_rank = 0 THEN COALESCE(g.q_rank, 0)
               ELSE g.name_rank + GREATEST(COALESCE(g.q_rank, 0), 0) END)::bigint AS relevance,
         (CASE WHEN sqlc.arg(sort)::text <> 'grade' THEN 0
               ELSE COALESCE(CASE WHEN cardinality(g.graded_versions) = 1
                                  THEN CASE WHEN g.graded_versions[1] = g.latest_version THEN g.graded_ranks[1] END
                                  ELSE (SELECT max(g.graded_ranks[i]) FROM generate_subscripts(g.graded_versions, 1) AS i
                                         WHERE g.graded_versions[i] = g.latest_version) END,
                             CASE WHEN sqlc.arg(descending)::boolean THEN -1 ELSE 9223372036854775807 END) END)::bigint AS grade_key
    FROM grouped g
), page AS (
  SELECT g.format, g.name, g.display_name, g.created_at, g.updated_at, g.version_count, g.relevance, g.grade_key,
         -- Only the similar rung found it (R-API-029): no version of it matched the text by what the format's search reads.
         g.name_rank = 1000 AND g.q_rank IS NULL AS similar_name
    FROM ranked g
   WHERE (NOT sqlc.arg(deprecated)::boolean OR g.latest_vid = ANY(sqlc.arg(deprecated_ids)::bigint[]))
     AND (NOT sqlc.arg(signed)::boolean OR EXISTS (
           SELECT 1
             FROM package_version_listing lv
             JOIN packages lp ON lp.id = lv.package_id
             JOIN repositories lr ON lr.id = lp.repo_id
             JOIN signatures s ON s.subject_sha256 = lv.document_sha256
                               OR s.subject_sha256 IN (SELECT i.blob_sha256 FROM items i
                                                        WHERE i.version_id = lv.id AND i.kind = 'file' AND i.trashed_at IS NULL)
            WHERE lv.id = g.latest_vid AND s.role IN ('publisher', 'provenance') AND s.state = 'valid' AND NOT signature_expired(s.signer)
              AND EXISTS (SELECT 1 FROM signature_attachments a WHERE NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                          AND a.signature_id = s.id AND a.repo_id = lp.repo_id)
              AND (SELECT t.state FROM signature_trust t
                    WHERE t.signature_id = s.id AND (t.project_id IS NULL OR t.project_id = lr.project_id)
                    ORDER BY t.project_id NULLS LAST LIMIT 1) IN ('internal', 'public')))
     AND (NOT sqlc.arg(has_after)::boolean
      OR CASE sqlc.arg(sort)::text
           WHEN 'createdAt' THEN CASE WHEN sqlc.arg(descending)::boolean
                THEN (g.created_at, g.name, g.format) < (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
                ELSE (g.created_at, g.name, g.format) > (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text) END
           WHEN 'updatedAt' THEN CASE WHEN sqlc.arg(descending)::boolean
                THEN (g.updated_at, g.name, g.format) < (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
                ELSE (g.updated_at, g.name, g.format) > (NULLIF(sqlc.arg(after_time)::text, '')::timestamptz, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text) END
           WHEN 'relevance' THEN CASE WHEN sqlc.arg(descending)::boolean
                THEN (-g.relevance, g.name, g.format) < (-sqlc.arg(after_relevance)::bigint, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
                ELSE (-g.relevance, g.name, g.format) > (-sqlc.arg(after_relevance)::bigint, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text) END
           WHEN 'grade' THEN CASE WHEN sqlc.arg(descending)::boolean
                THEN (g.grade_key, g.name, g.format) < (sqlc.arg(after_grade)::bigint, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
                ELSE (g.grade_key, g.name, g.format) > (sqlc.arg(after_grade)::bigint, sqlc.arg(after_name)::text, sqlc.arg(after_format)::text) END
           ELSE CASE WHEN sqlc.arg(descending)::boolean
                THEN (g.name, g.format) < (sqlc.arg(after_name)::text, sqlc.arg(after_format)::text)
                ELSE (g.name, g.format) > (sqlc.arg(after_name)::text, sqlc.arg(after_format)::text) END
         END)
   ORDER BY
   (CASE WHEN sqlc.arg(sort)::text = 'createdAt' AND NOT sqlc.arg(descending)::boolean THEN g.created_at END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'createdAt' AND sqlc.arg(descending)::boolean THEN g.created_at END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'updatedAt' AND NOT sqlc.arg(descending)::boolean THEN g.updated_at END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'updatedAt' AND sqlc.arg(descending)::boolean THEN g.updated_at END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'relevance' AND NOT sqlc.arg(descending)::boolean THEN g.relevance END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'relevance' AND sqlc.arg(descending)::boolean THEN g.relevance END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'grade' AND NOT sqlc.arg(descending)::boolean THEN g.grade_key END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'grade' AND sqlc.arg(descending)::boolean THEN g.grade_key END) DESC NULLS LAST,
   (CASE WHEN NOT sqlc.arg(descending)::boolean THEN g.name END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(descending)::boolean THEN g.name END) DESC NULLS LAST,
   (CASE WHEN NOT sqlc.arg(descending)::boolean THEN g.format END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(descending)::boolean THEN g.format END) DESC NULLS LAST
   LIMIT sqlc.arg(max_rows)::int
), holders AS (
  -- The package rows of the page's packages in the scope.
  SELECT g.format, g.name, p.id AS package_id, p.repo_id, p.name AS pname
    FROM page g
    JOIN repositories r ON r.format = g.format
    JOIN packages p ON p.repo_id = r.id AND p.name = g.name
   WHERE (NOT sqlc.arg(has_repos)::boolean OR p.repo_id = ANY(sqlc.arg(repos)::bigint[]))
     AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[]) OR cardinality(sqlc.arg(rows)::text[]) > 0
          OR sqlc.arg(readable)::jsonb -> p.repo_id::text IS NOT NULL)
), dl AS (
  SELECT f.format, f.name, sum(f.downloads)::bigint AS downloads
    FROM (-- the lead file of a visible version
          SELECT h.format, h.name, s.downloads
            FROM holders h
            JOIN package_versions pv ON pv.package_id = h.package_id AND pv.trashed_at IS NULL
            JOIN item_download_stats s ON s.item_id = pv.lead_item_id
           WHERE NOT (h.format = ANY(sqlc.arg(any_file)::text[]) OR h.format = ANY(sqlc.arg(document)::text[])
                      OR h.format = ANY(sqlc.arg(lead_name)::text[]))
             AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
             AND (h.repo_id = ANY(sqlc.arg(whole)::bigint[])
                  OR concat_ws(chr(31), h.repo_id::text, h.pname, pv.version) = ANY(sqlc.arg(rows)::text[])
                  OR h.package_id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                  OR (sqlc.arg(readable)::jsonb -> h.repo_id::text ->> 'v' IS NOT NULL
                      AND row_readable(h.repo_id, h.pname, pv.version, sqlc.arg(readable)::jsonb)))
          UNION ALL
          -- any file of a visible version, or any under its lead file's name
          SELECT h.format, h.name, s.downloads
            FROM holders h
            JOIN package_versions pv ON pv.package_id = h.package_id AND pv.trashed_at IS NULL
            JOIN items i ON i.version_id = pv.id AND i.kind = 'file'
            JOIN item_download_stats s ON s.item_id = i.id
           WHERE (h.format = ANY(sqlc.arg(any_file)::text[])
                  OR h.format = ANY(sqlc.arg(lead_name)::text[])
                     AND substring(i.path from '[^/]*$') = (SELECT substring(l.path from '[^/]*$') FROM items l WHERE l.id = pv.lead_item_id))
             AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
             AND (h.repo_id = ANY(sqlc.arg(whole)::bigint[])
                  OR concat_ws(chr(31), h.repo_id::text, h.pname, pv.version) = ANY(sqlc.arg(rows)::text[])
                  OR h.package_id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                  OR (sqlc.arg(readable)::jsonb -> h.repo_id::text ->> 'v' IS NOT NULL
                      AND row_readable(h.repo_id, h.pname, pv.version, sqlc.arg(readable)::jsonb)))
          UNION ALL
          -- a downloaded file of the package that holds the bytes of a visible version's document: the version's lead item (a stored
          -- tag) or a remote's tag entry, and that belongs to no other version
          SELECT h.format, h.name, s.downloads * (
                 (SELECT count(*) FROM items l JOIN package_versions pv ON pv.id = l.version_id AND pv.lead_item_id = l.id
                   WHERE l.blob_sha256 = i.blob_sha256 AND pv.package_id = h.package_id AND pv.trashed_at IS NULL
                     AND (i.version_id IS NULL OR i.version_id = pv.id)
                     AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
                     AND (h.repo_id = ANY(sqlc.arg(whole)::bigint[])
                          OR concat_ws(chr(31), h.repo_id::text, h.pname, pv.version) = ANY(sqlc.arg(rows)::text[])
                          OR h.package_id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                          OR (sqlc.arg(readable)::jsonb -> h.repo_id::text ->> 'v' IS NOT NULL
                              AND row_readable(h.repo_id, h.pname, pv.version, sqlc.arg(readable)::jsonb))))
               + (SELECT count(*)
                    FROM (SELECT o.id, o.package_id, o.version, o.manifest_sha256 FROM oci_remote_tags o
                          UNION ALL
                          SELECT o.id, o.package_id, o.version, o.manifest_sha256 FROM ollama_remote_tags o) t
                   WHERE t.package_id = h.package_id AND t.manifest_sha256 = i.blob_sha256
                     AND (i.version_id IS NULL OR i.version_id = t.id)
                     AND NOT (t.id = ANY(sqlc.arg(withheld)::bigint[]))
                     AND (h.repo_id = ANY(sqlc.arg(whole)::bigint[])
                          OR concat_ws(chr(31), h.repo_id::text, h.pname, t.version) = ANY(sqlc.arg(rows)::text[])
                          OR h.package_id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                          OR (sqlc.arg(readable)::jsonb -> h.repo_id::text ->> 'v' IS NOT NULL
                              AND row_readable(h.repo_id, h.pname, t.version, sqlc.arg(readable)::jsonb)))))
            FROM holders h
            JOIN items i ON i.repo_id = h.repo_id AND i.kind = 'file'
                        AND i.path >= h.pname || '/' AND i.path < h.pname || '0' AND starts_with(i.path, h.pname || '/')
            JOIN item_download_stats s ON s.item_id = i.id
           WHERE h.format = ANY(sqlc.arg(document)::text[])) f
   GROUP BY f.format, f.name
)
SELECT g.format, g.name, g.display_name, g.created_at, g.updated_at, g.version_count, COALESCE(d.downloads, 0)::bigint AS downloads,
       g.relevance, g.grade_key, g.similar_name::boolean AS similar_name
  FROM page g
  LEFT JOIN dl d ON d.format = g.format AND d.name = g.name
 ORDER BY
   (CASE WHEN sqlc.arg(sort)::text = 'createdAt' AND NOT sqlc.arg(descending)::boolean THEN g.created_at END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'createdAt' AND sqlc.arg(descending)::boolean THEN g.created_at END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'updatedAt' AND NOT sqlc.arg(descending)::boolean THEN g.updated_at END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'updatedAt' AND sqlc.arg(descending)::boolean THEN g.updated_at END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'relevance' AND NOT sqlc.arg(descending)::boolean THEN g.relevance END) DESC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'relevance' AND sqlc.arg(descending)::boolean THEN g.relevance END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'grade' AND NOT sqlc.arg(descending)::boolean THEN g.grade_key END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(sort)::text = 'grade' AND sqlc.arg(descending)::boolean THEN g.grade_key END) DESC NULLS LAST,
   (CASE WHEN NOT sqlc.arg(descending)::boolean THEN g.name END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(descending)::boolean THEN g.name END) DESC NULLS LAST,
   (CASE WHEN NOT sqlc.arg(descending)::boolean THEN g.format END) ASC NULLS LAST,
   (CASE WHEN sqlc.arg(descending)::boolean THEN g.format END) DESC NULLS LAST;

-- name: PackageViewVersions :many
-- The visible rows of the given packages (by id) and versions, one per version per repository, with the repository, the size of the
-- version's files (when asked), the downloads that are fetches of the version by its format's rule and when the latest of them was
-- (R-API-029, R-API-079). The caller names the versions of one page or one version, so the per-row subplans run for those rows alone
-- (Q-API-417); versions empty names every version, which no caller asks. The caller groups the rows per version. arrived_by is how the
-- version came to the repository, as its row stores it (storage.md Q-STOR-797); upstream_gone_at is when a remote learned that its
-- upstream no longer offers the version (repositories-and-proxy.md R-REPO-079), NULL while it offers it or the row is no remote's;
-- upstream_copy says that the version is a local repository's copy of an upstream's (package_versions.upstream, Q-REPO-233980).
SELECT pv.id AS version_id, r.format, p.name, p.display_name, pv.version, pv.created_at,
       r.id AS repo_id, pv.arrived_by,
       EXISTS (SELECT 1 FROM package_versions c WHERE c.id = pv.id AND c.package_id = pv.package_id AND c.upstream) AS upstream_copy,
       (SELECT g.gone_at FROM version_upstream_gone g WHERE g.package_id = pv.package_id AND g.version = pv.version) AS upstream_gone_at,
       CASE WHEN sqlc.arg(with_size)::boolean
            THEN COALESCE((SELECT sum(i.size) FROM items i WHERE i.version_id = pv.id AND i.kind = 'file' AND i.trashed_at IS NULL), 0)
            ELSE 0 END::bigint AS size_bytes,
       COALESCE(st.downloads, 0)::bigint AS downloads,
       st.last_download_at
  FROM package_version_listing pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
  LEFT JOIN LATERAL (
       SELECT sum(s.downloads) AS downloads, max(s.last_download_at)::timestamptz AS last_download_at
         FROM item_download_stats s
        WHERE s.item_id IN (
              SELECT pv.lead_item_id
               WHERE NOT (r.format = ANY(sqlc.arg(any_file)::text[]) OR r.format = ANY(sqlc.arg(document)::text[])
                          OR r.format = ANY(sqlc.arg(lead_name)::text[]))
              UNION
              SELECT i.id FROM items i
               WHERE r.format = ANY(sqlc.arg(any_file)::text[]) AND i.version_id = pv.id AND i.kind = 'file'
              UNION
              SELECT i.id FROM items i
               WHERE r.format = ANY(sqlc.arg(lead_name)::text[]) AND i.version_id = pv.id AND i.kind = 'file'
                 AND substring(i.path from '[^/]*$') = (SELECT substring(l.path from '[^/]*$') FROM items l WHERE l.id = pv.lead_item_id)
              UNION
              SELECT i.id FROM items i
               WHERE r.format = ANY(sqlc.arg(document)::text[]) AND i.repo_id = p.repo_id AND i.kind = 'file'
                 AND i.blob_sha256 = COALESCE(pv.document_sha256, (SELECT l.blob_sha256 FROM items l WHERE l.id = pv.lead_item_id))
                 AND starts_with(i.path, p.name || '/') AND (i.version_id IS NULL OR i.version_id = pv.id))
  ) st ON true
 WHERE pv.trashed_at IS NULL
   AND pv.package_id = ANY(sqlc.arg(package_ids)::bigint[])
   AND (cardinality(sqlc.arg(versions)::text[]) = 0 OR pv.version = ANY(sqlc.arg(versions)::text[]))
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at, pv.id;

-- name: PackageViewVersionNames :many
-- The visible versions of the given packages ("<format>\x1f<name>"), one row per version per repository, without the size and the
-- downloads: what the latest version of a listed package, the repositories that hold it and the visible versions a format's details
-- refer to are decided on. It reads every row of the packages, a cheap one each (no subplan per row).
SELECT pv.id AS version_id, r.format, p.name, pv.version, pv.created_at, r.id AS repo_id
  FROM package_version_listing pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.trashed_at IS NULL
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND concat_ws(chr(31), r.format, p.name) = ANY(sqlc.arg(packages)::text[])
   AND (NOT sqlc.arg(has_repos)::boolean OR p.repo_id = ANY(sqlc.arg(repos)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at, pv.id;

-- name: PackageViewHolders :many
-- The packages of one format and name in the given repositories, one per repository: the holders of a version list (R-API-029).
SELECT p.id AS package_id, p.repo_id
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE r.format = sqlc.arg(format)::text AND p.name = sqlc.arg(name)::text AND p.repo_id = ANY(sqlc.arg(repos)::bigint[])
 ORDER BY p.repo_id;

-- name: PackageViewVersionPageDesc :many
-- One page of the visible versions of one package of one repository, newest first (R-API-010, Q-API-417): the keyset (created_at,
-- version) below the cursor's, in the order of the index package_versions_listing, so the page reads the rows it returns and those the
-- scope or the withheld list drops on the way, and none past its limit. The first page passes the time 'infinity' and an empty
-- version. The time travels as text (RFC 3339 with nanoseconds, 'infinity', '-infinity'), so the service imports no driver
-- type (R-ARCH-002). A version is one row of a package: the caller uses it for a package that one repository of the scope holds. Versions compare
-- bytewise (collation C), as the cursor's do.
SELECT pv.version::text AS version, pv.created_at
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL
   AND (pv.created_at, (pv.version COLLATE "C")) < (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at DESC, (pv.version COLLATE "C") DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewVersionPageAsc :many
-- PackageViewVersionPageDesc oldest first: the keyset above the cursor's; the first page passes '-infinity' and an empty version.
SELECT pv.version::text AS version, pv.created_at
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL
   AND (pv.created_at, (pv.version COLLATE "C")) > (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at, (pv.version COLLATE "C")
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagPageDesc :many
-- PackageViewVersionPageDesc for the tags of a name in a remote OCI or Ollama repository (R-OCI-036, R-OLL-018), which are its cache
-- entries and no version rows: in the order of the index remote_cache_entries_tag_time, each entry kept by the rules of the view
-- oci_remote_tags (00113) or ollama_remote_tags (00245), written here as checks per entry, each one index lookup. Read through the view, or with the checks as joins, the planner starts from
-- the manifest's side and reads every tag entry of the name before it sorts (measured, Q-OCI-267); OFFSET 0 keeps each check a check per
-- entry. A change of the view's rules changes them here too; the listing tests of R-OCI-036 read both.
SELECT e.tag::text AS version, e.fetched_at AS created_at
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.kind = 'metadata' AND e.variant = ''
   AND (e.fetched_at, e.tag) < (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
   AND ((EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
         AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
         AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0))
        OR (EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'ollama' OFFSET 0)
            AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)))
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
 ORDER BY e.fetched_at DESC, e.tag DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagPageAsc :many
-- PackageViewTagPageDesc oldest first.
SELECT e.tag::text AS version, e.fetched_at AS created_at
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.kind = 'metadata' AND e.variant = ''
   AND (e.fetched_at, e.tag) > (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
   AND ((EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
         AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
         AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0))
        OR (EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'ollama' OFFSET 0)
            AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)))
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
 ORDER BY e.fetched_at, e.tag
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewLatest :many
-- The latest visible version of each package row of the given packages ("<format>\x1f<name>") in the scope, as candidates: the highest
-- release of its version rows by the format's sort key, its highest pre-release when it has no visible release, and for a remote OCI
-- repository its highest tag that is no pre-release and its highest pre-release tag (Q-API-433, migration 00126), each one walk of an
-- index of its kind (package_versions_latest_release, package_versions_latest_prerelease, remote_cache_entries_tag_latest_release,
-- remote_cache_entries_tag_latest_prerelease) that stops at the first visible row (Q-API-429). A ranked version's
-- key is above every unranked one's, so the first entry of a walk is ranked whenever the package has a ranked version of its kind; a
-- pre-release counts only while no ranked release is visible. Beside them the newest visible version the format does not rank (a key of
-- the class 0x00: an image tag such as latest or sha-5ccfd1a), by its time, of the version rows and of a remote's tags, one walk of
-- package_versions_unranked and remote_cache_entries_tag_unranked each (Q-API-431): the latest of a package that has no ranked version;
-- of a remote Ollama repository, whose every tag is unranked (00245), its newest tag, one walk of remote_cache_entries_tag_time.
-- The walks carry no bound of the class: the planner read every ranked tag by a bitmap scan and sorted them when they had one.
-- The caller picks the latest of a package among its rows' candidates (latestOf: a release, else a pre-release, else the newest
-- unranked one), and a package row with a candidate is a repository that holds a visible version. It reads no version past the ones it
-- returns and those the scope or the withheld list drops on the way.
-- The package rows are found by their names, taken out of packages, in the index packages_repo_id_name_key; the comparison of
-- "<format>\x1f<name>" alone serves no index and read every package of the installation (H-1683).
SELECT p.id AS package_id, r.format, (p.name COLLATE "C")::text AS name, p.repo_id, l.version_id, l.version, l.created_at
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
  CROSS JOIN LATERAL (
       (SELECT pv.id AS version_id, pv.version::text AS version, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT pv.prerelease
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
         ORDER BY pv.sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT pv.id, pv.version::text, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND pv.prerelease
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
           AND NOT EXISTS (SELECT 1 FROM package_versions rv
                            WHERE rv.package_id = p.id AND rv.trashed_at IS NULL AND NOT rv.prerelease AND rv.sort_key >= '\x01'::bytea
                              AND NOT (rv.id = ANY(sqlc.arg(withheld)::bigint[]))
                              AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                                   OR concat_ws(chr(31), p.repo_id::text, p.name, rv.version) = ANY(sqlc.arg(rows)::text[])
                                   OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                                   OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                                       AND row_readable(p.repo_id, p.name, rv.version, sqlc.arg(readable)::jsonb))))
         ORDER BY pv.sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT pv.id, pv.version::text, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND pv.sort_key < '\x01'::bytea
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
         ORDER BY pv.created_at DESC, (pv.version COLLATE "C") DESC
         LIMIT 1)
       UNION ALL
       (SELECT -e.id, e.tag::text, e.fetched_at
          FROM remote_cache_entries e
         WHERE r.class = 'remote' AND r.format = 'oci'
           AND e.repo_id = p.repo_id AND e.tag_name = p.name
           AND e.kind = 'metadata' AND e.variant = ''
           AND NOT e.tag_prerelease
           AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                OR e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
         ORDER BY e.tag_sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT -e.id, e.tag::text, e.fetched_at
          FROM remote_cache_entries e
         WHERE r.class = 'remote' AND r.format = 'oci'
           AND e.repo_id = p.repo_id AND e.tag_name = p.name
           AND e.kind = 'metadata' AND e.variant = ''
           AND e.tag_prerelease
           AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                OR e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
         ORDER BY e.tag_sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT -e.id, e.tag::text, e.fetched_at
          FROM remote_cache_entries e
         WHERE r.class = 'remote' AND r.format = 'oci'
           AND e.repo_id = p.repo_id AND e.tag_name = p.name
           AND e.kind = 'metadata' AND e.variant = ''
           AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
           AND e.tag_sort_key < '\x01'::bytea
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                OR e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
         ORDER BY e.fetched_at DESC, e.tag DESC
         LIMIT 1)
       UNION ALL
       -- the newest tag of a remote Ollama repository, every one of which its format does not rank (00245)
       (SELECT -e.id, e.tag::text, e.fetched_at
          FROM remote_cache_entries e
         WHERE r.class = 'remote' AND r.format = 'ollama'
           AND e.repo_id = p.repo_id AND e.tag_name = p.name
           AND e.kind = 'metadata' AND e.variant = ''
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
         ORDER BY e.fetched_at DESC, e.tag DESC
         LIMIT 1)
  ) l
 WHERE concat_ws(chr(31), r.format, p.name) = ANY(sqlc.arg(packages)::text[])
   AND p.name = ANY(ARRAY(SELECT substr(k, strpos(k, chr(31)) + 1) FROM unnest(sqlc.arg(packages)::text[]) k))
   AND p.repo_id = ANY(sqlc.arg(scope)::bigint[])
   AND (NOT sqlc.arg(has_repos)::boolean OR p.repo_id = ANY(sqlc.arg(repos)::bigint[]))
 ORDER BY p.repo_id, l.version;

-- name: PackageViewVersionKeyDesc :many
-- One page of the visible versions of one package of one repository in the order of the versions, highest first (R-API-010, Q-API-429):
-- the keyset on the format's sort key below the cursor's, in the order of the index package_versions_by_key, so the page reads the rows
-- it returns and those the scope or the withheld list drops on the way, and none past its limit. The first page passes '\x02', above
-- every key (a key starts with 0x00 or 0x01). It reads the versions the format ranks (a key of the class 0x01), the first part of the
-- order of the versions; the versions it does not rank follow by their time (PackageViewVersionUnranked*, Q-API-431). Every version row
-- carries its key (Q-API-430).
SELECT pv.version::text AS version, pv.created_at, pv.sort_key, pv.document_sha256 AS digest
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL
   AND pv.sort_key < sqlc.arg(after_key)::bytea AND pv.sort_key >= '\x01'::bytea
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.sort_key DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewVersionKeyAsc :many
-- PackageViewVersionKeyDesc lowest first: the keyset above the cursor's; the first page passes the empty key, below every key.
SELECT pv.version::text AS version, pv.created_at, pv.sort_key, pv.document_sha256 AS digest
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL
   AND pv.sort_key > sqlc.arg(after_key)::bytea AND pv.sort_key >= '\x01'::bytea
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.sort_key
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagKeyDesc :many
-- PackageViewVersionKeyDesc for the tags of a name in a remote OCI repository (R-OCI-036): in the order of the index
-- remote_cache_entries_tag_key, each entry kept by the rules of the view oci_remote_tags as checks per entry, as PackageViewTagPageDesc
-- writes them.
SELECT e.tag::text AS version, e.fetched_at AS created_at, e.tag_sort_key AS sort_key, e.blob_sha256 AS digest
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.kind = 'metadata' AND e.variant = ''
   AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
   AND e.tag_sort_key < sqlc.arg(after_key)::bytea AND e.tag_sort_key >= '\x01'::bytea
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
   AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
   AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
 ORDER BY e.tag_sort_key DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagKeyAsc :many
-- PackageViewTagKeyDesc lowest first.
SELECT e.tag::text AS version, e.fetched_at AS created_at, e.tag_sort_key AS sort_key, e.blob_sha256 AS digest
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
   AND e.kind = 'metadata' AND e.variant = ''
   AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
   AND e.tag_sort_key > sqlc.arg(after_key)::bytea AND e.tag_sort_key >= '\x01'::bytea
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
   AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
   AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
 ORDER BY e.tag_sort_key
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewVersionUnrankedDesc :many
-- The second part of the order of the versions, newest first (R-API-029, Q-API-431): one page of the visible versions of one package of one
-- repository that the format does not rank (a key of the class 0x00, an image tag such as latest or sha-5ccfd1a), by their time and then
-- their name compared bytewise below the cursor's, in the order of the index package_versions_unranked, so the page reads the rows it
-- returns and those the scope or the withheld list drops on the way. The first page passes the time 'infinity' and an empty version.
SELECT pv.version::text AS version, pv.created_at, pv.sort_key, pv.document_sha256 AS digest
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL AND pv.sort_key < '\x01'::bytea
   AND (pv.created_at, (pv.version COLLATE "C")) < (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at DESC, (pv.version COLLATE "C") DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewVersionUnrankedAsc :many
-- PackageViewVersionUnrankedDesc oldest first: the keyset above the cursor's; the first page passes '-infinity' and an empty version.
SELECT pv.version::text AS version, pv.created_at, pv.sort_key, pv.document_sha256 AS digest
  FROM package_versions pv
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL AND pv.sort_key < '\x01'::bytea
   AND (pv.created_at, (pv.version COLLATE "C")) > (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (sqlc.arg(whole)::boolean OR pv.version = ANY(sqlc.arg(allowed)::text[])
        OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
            AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY pv.created_at, (pv.version COLLATE "C")
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagUnrankedDesc :many
-- PackageViewVersionUnrankedDesc for the tags of a name in a remote OCI repository (R-OCI-036): the tags that are no version, by their
-- fetch time, in the order of the index remote_cache_entries_tag_unranked, each entry kept by the rules of the view oci_remote_tags as
-- checks per entry, as PackageViewTagPageDesc writes them; and of a remote Ollama repository every tag (00245: its format ranks none),
-- in the order of remote_cache_entries_tag_time, by the rules of ollama_remote_tags, with the key the format gives a tag. Each branch
-- reads nothing for a repository of the other format: the Ollama branch's check of the repository is a one-time filter.
SELECT u.version, u.created_at, u.sort_key, u.digest FROM (
  (SELECT e.tag::text AS version, e.fetched_at AS created_at, e.tag_sort_key AS sort_key, e.blob_sha256 AS digest
     FROM remote_cache_entries e
    WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
      AND e.kind = 'metadata' AND e.variant = '' AND e.tag_sort_key < '\x01'::bytea
      AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
      AND (e.fetched_at, e.tag) < (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
      AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
      AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
           OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
               AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
      AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
      AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
      AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
           OR e.background_sha256 = e.blob_sha256
           OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                       WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                         AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
    ORDER BY e.fetched_at DESC, e.tag DESC
    LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT e.tag::text, e.fetched_at, ('\x00'::bytea || convert_to(e.tag, 'UTF8') || '\x0001'::bytea), e.blob_sha256
     FROM remote_cache_entries e
    WHERE EXISTS (SELECT 1 FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint AND r.class = 'remote' AND r.format = 'ollama')
      AND e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
      AND e.kind = 'metadata' AND e.variant = ''
      AND (e.fetched_at, e.tag) < (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
      AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
      AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
           OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
               AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
      AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
      AND (e.background_sha256 = e.blob_sha256
           OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                       WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                         AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
    ORDER BY e.fetched_at DESC, e.tag DESC
    LIMIT sqlc.arg(max_rows)::int)
) u
 ORDER BY u.created_at DESC, (u.version COLLATE "C") DESC
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewTagUnrankedAsc :many
-- PackageViewTagUnrankedDesc oldest first.
SELECT u.version, u.created_at, u.sort_key, u.digest FROM (
  (SELECT e.tag::text AS version, e.fetched_at AS created_at, e.tag_sort_key AS sort_key, e.blob_sha256 AS digest
     FROM remote_cache_entries e
    WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
      AND e.kind = 'metadata' AND e.variant = '' AND e.tag_sort_key < '\x01'::bytea
      AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
      AND (e.fetched_at, e.tag) > (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
      AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
      AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
           OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
               AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
      AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
      AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
      AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
           OR e.background_sha256 = e.blob_sha256
           OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                       WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                         AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
    ORDER BY e.fetched_at, e.tag
    LIMIT sqlc.arg(max_rows)::int)
  UNION ALL
  (SELECT e.tag::text, e.fetched_at, ('\x00'::bytea || convert_to(e.tag, 'UTF8') || '\x0001'::bytea), e.blob_sha256
     FROM remote_cache_entries e
    WHERE EXISTS (SELECT 1 FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint AND r.class = 'remote' AND r.format = 'ollama')
      AND e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text
      AND e.kind = 'metadata' AND e.variant = ''
      AND (e.fetched_at, e.tag) > (sqlc.arg(after_at)::text::timestamptz, (sqlc.arg(after_version)::text COLLATE "C"))
      AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
      AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
           OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
               AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
      AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
      AND (e.background_sha256 = e.blob_sha256
           OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                       WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                         AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
    ORDER BY e.fetched_at, e.tag
    LIMIT sqlc.arg(max_rows)::int)
) u
 ORDER BY u.created_at, (u.version COLLATE "C")
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewUnrankedNames :many
-- The visible versions of the given packages (by id) that their format does not rank, one row per version per repository, with their
-- time: the second part of the order of the versions of a package that several repositories of the scope hold, which the caller groups
-- per version (a version by its oldest row) and sorts (R-API-029, Q-API-431, H-1901). Each part reads a partial index of the versions it
-- returns; a remote Ollama repository's part, every tag of the name (00245), the index remote_cache_entries_tag_time.
SELECT pv.version::text AS version, pv.created_at, p.repo_id, pv.sort_key, pv.document_sha256 AS digest
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 WHERE pv.package_id = ANY(sqlc.arg(package_ids)::bigint[]) AND pv.trashed_at IS NULL AND pv.sort_key < '\x01'::bytea
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
UNION ALL
SELECT e.tag::text, e.fetched_at, e.repo_id, e.tag_sort_key, e.blob_sha256
  FROM packages p
  JOIN remote_cache_entries e ON e.repo_id = p.repo_id AND e.tag_name = p.name
   AND e.kind = 'metadata' AND e.variant = '' AND e.tag_sort_key < '\x01'::bytea
 WHERE p.id = ANY(sqlc.arg(package_ids)::bigint[])
   AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
   AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci' OFFSET 0)
   AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
UNION ALL
SELECT e.tag::text, e.fetched_at, e.repo_id, ('\x00'::bytea || convert_to(e.tag, 'UTF8') || '\x0001'::bytea), e.blob_sha256
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id AND r.class = 'remote' AND r.format = 'ollama'
  JOIN remote_cache_entries e ON e.repo_id = p.repo_id AND e.tag_name = p.name AND e.kind = 'metadata' AND e.variant = ''
 WHERE p.id = ANY(sqlc.arg(package_ids)::bigint[])
   AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, e.tag) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, e.tag, sqlc.arg(readable)::jsonb)))
   AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
   AND (e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
;

-- name: PackageViewImageSeen :many
-- The list by content (R-API-029, Q-API-432): of the candidates of one batch of the walk, the ones whose content a visible version of this
-- holder that comes earlier in the order of the versions names already, so that the candidate leads no image: for a ranked candidate a
-- version of a higher key; for an unranked one a ranked version or, with by_time (one holder), an unranked one of a later time and
-- version. Of the holder's version rows (package_id) and, with remote, its tag entries (repo_id, name) under the listing rules of
-- oci_remote_tags as checks per entry, or of ollama_remote_tags, whose every tag is unranked (00245), behind a one-time check of the
-- repository's format. Each check is the first visible entry of a range of package_versions_by_document,
-- package_versions_document_unranked, remote_cache_entries_tag_digest or remote_cache_entries_tag_digest_unranked; OFFSET 0 keeps each a
-- check per candidate, which the planner otherwise turns into a semi-join that reads every tag of the name (measured: 1,001 entries for 64
-- candidates). The candidates come as one row each from the joined ordinalities of the arrays: subscripting the arrays per row cost 55 ms
-- for 64 candidates (measured on 2026-11-25). The answer is the candidates' positions in the arrays, from 1.
WITH c AS MATERIALIZED (
  SELECT v.i, v.version, d.digest, k.key, a.at::timestamptz AS at
    FROM unnest(sqlc.arg(versions)::text[]) WITH ORDINALITY AS v(version, i)
    JOIN unnest(sqlc.arg(digests)::bytea[]) WITH ORDINALITY AS d(digest, i) ON d.i = v.i
    JOIN unnest(sqlc.arg(keys)::bytea[]) WITH ORDINALITY AS k(key, i) ON k.i = v.i
    JOIN unnest(sqlc.arg(ats)::text[]) WITH ORDINALITY AS a(at, i) ON a.i = v.i
)
SELECT c.i::int AS idx
  FROM c
 WHERE (c.key >= '\x01'::bytea
        AND (EXISTS (SELECT 1 FROM package_versions s
                      WHERE s.package_id = sqlc.arg(package_id)::bigint AND s.trashed_at IS NULL AND s.document_sha256 = c.digest
                        AND s.sort_key > c.key
                        AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb))) OFFSET 0)
             OR (sqlc.arg(remote)::boolean AND EXISTS (SELECT 1 FROM remote_cache_entries e
                      WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = c.digest
                       AND e.kind = 'metadata' AND e.variant = ''
                        AND e.tag_sort_key > c.key
                        AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
                        AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
                        AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
                        AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                             OR e.background_sha256 = e.blob_sha256
                             OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                                         WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                                           AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0)) OFFSET 0))))
    OR (c.key < '\x01'::bytea
        AND (EXISTS (SELECT 1 FROM package_versions s
                      WHERE s.package_id = sqlc.arg(package_id)::bigint AND s.trashed_at IS NULL AND s.document_sha256 = c.digest
                        AND s.sort_key >= '\x01'::bytea
                        AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb))) OFFSET 0)
             OR (sqlc.arg(by_time)::boolean AND EXISTS (SELECT 1 FROM package_versions s
                      WHERE s.package_id = sqlc.arg(package_id)::bigint AND s.trashed_at IS NULL AND s.document_sha256 = c.digest
                        AND s.sort_key < '\x01'::bytea
                        AND (s.created_at, (s.version COLLATE "C")) > (c.at, (c.version COLLATE "C"))
                        AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb))) OFFSET 0))
             OR (sqlc.arg(remote)::boolean AND EXISTS (SELECT 1 FROM remote_cache_entries e
                      WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = c.digest
                       AND e.kind = 'metadata' AND e.variant = ''
                        AND e.tag_sort_key >= '\x01'::bytea
                        AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
                        AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
                        AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
                        AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                             OR e.background_sha256 = e.blob_sha256
                             OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                                         WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                                           AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0)) OFFSET 0))
             OR (sqlc.arg(remote)::boolean AND sqlc.arg(by_time)::boolean AND EXISTS (SELECT 1 FROM remote_cache_entries e
                      WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = c.digest
                       AND e.kind = 'metadata' AND e.variant = ''
                        AND e.tag_sort_key < '\x01'::bytea
                        AND (e.fetched_at, e.tag) > (c.at, (c.version COLLATE "C"))
                        AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
                        AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
                        AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
                        AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                             OR e.background_sha256 = e.blob_sha256
                             OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                                         WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                                           AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0)) OFFSET 0))
             OR (sqlc.arg(remote)::boolean AND sqlc.arg(by_time)::boolean AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint AND r.class = 'remote' AND r.format = 'ollama')
                 AND EXISTS (SELECT 1 FROM remote_cache_entries e
                      WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = c.digest
                        AND e.kind = 'metadata' AND e.variant = ''
                        AND (e.fetched_at, e.tag) > (c.at, (c.version COLLATE "C"))
                        AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
                        AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                             OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                                 AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
                        AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
                        AND (e.background_sha256 = e.blob_sha256
                             OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                                         WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                                           AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0)) OFFSET 0))));

-- name: PackageViewImageTags :many
-- The list by content (R-API-029, Q-API-432): the visible versions of one holder that name the given contents, the leader and the aliases
-- of a page's images. Per content at most 101 ranked ones by key, highest first, and at most 101 unranked ones by time, newest first; of
-- the version rows and, with remote, of the tag entries under the listing rules (of a remote Ollama repository every tag unranked, 00245). Each part is the first entries of a range of the indexes
-- by document. With a needle, a pattern of textfold, only those that match it (Q-API-51940); with names_only the unranked ones that are a name and no
-- hash, by the rule of a commit's tag of PackageViewList (Q-OCI-356): a ranked one is always a name.
SELECT d.digest::bytea AS digest, t.version::text AS version, t.created_at::timestamptz AS created_at, t.sort_key::bytea AS sort_key
  FROM unnest(sqlc.arg(digests)::bytea[]) AS d(digest)
  CROSS JOIN LATERAL (
       (SELECT s.version::text AS version, s.created_at, s.sort_key FROM package_versions s
         WHERE s.package_id = sqlc.arg(package_id)::bigint AND s.trashed_at IS NULL AND s.document_sha256 = d.digest
           AND s.sort_key >= '\x01'::bytea
           AND (sqlc.arg(needle)::text = '' OR s.version ~ sqlc.arg(needle)::text)
           AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                    AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb)))
         ORDER BY s.sort_key DESC LIMIT 101)
       UNION ALL
       (SELECT s.version::text, s.created_at, s.sort_key FROM package_versions s
         WHERE s.package_id = sqlc.arg(package_id)::bigint AND s.trashed_at IS NULL AND s.document_sha256 = d.digest
           AND s.sort_key < '\x01'::bytea
           AND (sqlc.arg(needle)::text = '' OR s.version ~ sqlc.arg(needle)::text)
           AND NOT (sqlc.arg(names_only)::boolean AND (s.version ~ '^sha-[0-9a-f]{7,64}$' OR (s.version ~ '^[0-9a-f]{7,64}$' AND s.version ~ '[0-9]' AND s.version ~ '[a-f]')))
           AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                    AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb)))
         ORDER BY s.created_at DESC, (s.version COLLATE "C") DESC LIMIT 101)
       UNION ALL
       (SELECT e.tag::text, e.fetched_at, e.tag_sort_key FROM remote_cache_entries e
         WHERE sqlc.arg(remote)::boolean AND e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = d.digest
           AND e.kind = 'metadata' AND e.variant = ''
           AND e.tag_sort_key >= '\x01'::bytea
           AND (sqlc.arg(needle)::text = '' OR e.tag ~ sqlc.arg(needle)::text)
           AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                    AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                OR e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0))
         ORDER BY e.tag_sort_key DESC LIMIT 101)
       UNION ALL
       (SELECT e.tag::text, e.fetched_at, e.tag_sort_key FROM remote_cache_entries e
         WHERE sqlc.arg(remote)::boolean AND e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = d.digest
           AND e.kind = 'metadata' AND e.variant = ''
           AND e.tag_sort_key < '\x01'::bytea
           AND (sqlc.arg(needle)::text = '' OR e.tag ~ sqlc.arg(needle)::text)
           AND NOT (sqlc.arg(names_only)::boolean AND (e.tag ~ '^sha-[0-9a-f]{7,64}$' OR (e.tag ~ '^[0-9a-f]{7,64}$' AND e.tag ~ '[0-9]' AND e.tag ~ '[a-f]')))
           AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                    AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id OFFSET 0)
                OR e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0))
         ORDER BY e.fetched_at DESC, e.tag DESC LIMIT 101)
       UNION ALL
       (SELECT e.tag::text, e.fetched_at, ('\x00'::bytea || convert_to(e.tag, 'UTF8') || '\x0001'::bytea) FROM remote_cache_entries e
         WHERE sqlc.arg(remote)::boolean AND EXISTS (SELECT 1 FROM repositories r WHERE r.id = sqlc.arg(repo_id)::bigint AND r.class = 'remote' AND r.format = 'ollama')
           AND e.repo_id = sqlc.arg(repo_id)::bigint AND e.tag_name = sqlc.arg(name)::text AND e.blob_sha256 = d.digest
           AND e.kind = 'metadata' AND e.variant = ''
           AND (sqlc.arg(needle)::text = '' OR e.tag ~ sqlc.arg(needle)::text)
           AND NOT (sqlc.arg(names_only)::boolean AND (e.tag ~ '^sha-[0-9a-f]{7,64}$' OR (e.tag ~ '^[0-9a-f]{7,64}$' AND e.tag ~ '[0-9]' AND e.tag ~ '[a-f]')))
           AND NOT (-e.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (sqlc.arg(whole)::boolean OR e.tag = ANY(sqlc.arg(allowed)::text[])
                OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                    AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, e.tag, sqlc.arg(readable)::jsonb)))
           AND EXISTS (SELECT 1 FROM ollama_manifests om WHERE om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
           AND (e.background_sha256 = e.blob_sha256
                OR EXISTS (SELECT 1 FROM items i JOIN item_download_stats st ON st.item_id = i.id
                            WHERE i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                              AND i.trashed_at IS NULL AND st.downloads > 0 OFFSET 0))
         ORDER BY e.fetched_at DESC, e.tag DESC LIMIT 101)
  ) t;

-- name: PackageViewImageDownloads :many
-- The list by content (R-API-029, Q-API-432, R-API-079): the downloads of each of the given contents in one holder: the files of the
-- package that hold the content's bytes, each counted once, a file linked to a version only while that version is visible (a local image's
-- manifest under its digest and each of its tag items; a remote image's manifest). PackageViewList's rule of a document, per content.
SELECT i.blob_sha256::bytea AS digest, COALESCE(sum(st.downloads), 0)::bigint AS downloads, max(st.last_download_at)::timestamptz AS last_download_at
  FROM items i
  JOIN item_download_stats st ON st.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.blob_sha256 = ANY(sqlc.arg(digests)::bytea[])
   AND starts_with(i.path, sqlc.arg(name)::text || '/')
   AND (i.version_id IS NULL
        OR EXISTS (SELECT 1 FROM package_versions s
                    WHERE s.id = i.version_id AND s.trashed_at IS NULL
                      AND NOT (s.id = ANY(sqlc.arg(withheld)::bigint[]))
                      AND (sqlc.arg(whole)::boolean OR s.version = ANY(sqlc.arg(allowed)::text[])
                           OR (sqlc.arg(readable)::jsonb -> sqlc.arg(holder_repo)::bigint::text IS NOT NULL
                               AND row_readable(sqlc.arg(holder_repo)::bigint, sqlc.arg(holder_name)::text, s.version, sqlc.arg(readable)::jsonb)))))
 GROUP BY i.blob_sha256;

-- name: PackageViewFiles :many
-- The files of a version: the live file items linked to it. A remote repository's image tag is a version of oci_remote_tags (a model's
-- tag of ollama_remote_tags), whose id is the negative id of its cache entry (00067, 00245), and owns no item: its file is the live item of the manifest document the tag names, as
-- a local tag's file is the tag item whose content is that document, so that its malware scan and its signature stand where a local
-- image's do (malware-scanning.md R-MAL-024, Q-MAL-111; formats/oci.md R-OCI-036). `lead` marks the version's lead item, whose
-- properties are the version's (storage.md R-STOR-020, Q-STOR-621): a remote tag's is that manifest's item, so its properties are its
-- manifest's, which every tag of the same digest shares (Q-STOR-799). `created_at` is when the item was
-- stored, the upload time of a PyPI file's row (formats/pypi.md Q-UI-2017). `sha1` is the blob's, computed at ingest for every file
-- (storage.md R-STOR-002), never over the bytes at this read. `unread` is the value of the property unread_key (formats.PropertyUnread of
-- the format, '' for a format without one), the code of a file the remote could not read (storage.md Q-STOR-2210), '' for every other.
SELECT i.path, i.size, encode(i.blob_sha256, 'hex')::text AS sha256, encode(b.sha1, 'hex')::text AS sha1,
       COALESCE(i.id = (SELECT pv.lead_item_id FROM package_versions pv WHERE pv.id = sqlc.arg(version_id)::bigint), false)::boolean AS lead,
       i.created_at,
       COALESCE((SELECT m.value FROM item_properties m WHERE m.item_id = i.id AND m.key = sqlc.arg(unread_key)::text LIMIT 1), '')::text AS unread
  FROM items i
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.version_id = sqlc.arg(version_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
UNION ALL
SELECT i.path, i.size, encode(i.blob_sha256, 'hex')::text AS sha256, encode(b.sha1, 'hex')::text AS sha1, true AS lead, i.created_at, '' AS unread
  FROM remote_cache_entries e
  JOIN items i ON i.repo_id = e.repo_id AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
              AND i.kind = 'file' AND i.trashed_at IS NULL
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE sqlc.arg(version_id)::bigint < 0 AND e.id = -sqlc.arg(version_id)::bigint AND e.tag_name IS NOT NULL
 ORDER BY path;

-- name: PackageViewVersionsByID :many
-- The live versions among the given ones (package_version_listing ids) with their repository, package and format: the one lookup of
-- the versions a format found by their wiki text, whose wiki the caller's read scope decides per (repository, name, version)
-- (R-API-029, Q-API-568).
SELECT pv.id, p.repo_id, (p.name COLLATE "C")::text AS name, p.display_name, r.format, pv.version
  FROM package_version_listing pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]) AND pv.trashed_at IS NULL;

-- name: PackageViewFlaggedVersions :many
-- The versions of the given package rows whose stored flag says they are pre-releases (architecture.md Q-ARCH-1507): the answer the
-- lists, the version's page and the latest version read for a format whose data marks a pre-release beside its number
-- (catalog.Facts.PrereleaseFlag, Open VSX's flag). One walk of the index package_versions_latest_prerelease per package row.
SELECT pv.package_id, pv.version::text AS version
  FROM package_versions pv
 WHERE pv.package_id = ANY(sqlc.arg(package_ids)::bigint[]) AND pv.trashed_at IS NULL AND pv.prerelease;

-- name: PackageViewCandidates :many
-- The (repository, package, version) triples of the given repositories, for the
-- repositories whose rows the decision point decides one by one. At most max_rows;
-- the caller asks for one more than it accepts.
SELECT p.repo_id, p.name, pv.version
  FROM package_version_listing pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.trashed_at IS NULL
   AND p.repo_id = ANY(sqlc.arg(keys)::bigint[])
   AND (cardinality(sqlc.arg(formats)::text[]) = 0 OR r.format = ANY(sqlc.arg(formats)::text[]))
   AND (sqlc.arg(name_prefix)::text = '' OR starts_with(p.name_fold, sqlc.arg(name_prefix)::text))
   AND (sqlc.arg(exact_name)::text = '' OR p.name = sqlc.arg(exact_name)::text)
 ORDER BY p.repo_id, p.name, pv.version
 LIMIT sqlc.arg(max_rows)::int;

-- name: PackageViewStoresRefused :many
-- The remote repositories among those asked that hold a package a global claim may refuse them (repositories-and-proxy.md R-REPO-023,
-- Q-REPO-18850): one of the exact names, or one from a low bound up to and without its high bound, each side by side with its
-- repository. A remote it does not answer is read as before, whole; for one it does, the refused names join the row decision.
SELECT e.repo_id::bigint AS repo_id
  FROM (SELECT unnest(sqlc.arg(exact_repos)::bigint[]) AS repo_id, unnest(sqlc.arg(exact_names)::text[]) AS name) e
  JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.name
UNION
SELECT x.repo_id::bigint
  FROM (SELECT unnest(sqlc.arg(range_repos)::bigint[]) AS repo_id, unnest(sqlc.arg(lows)::text[]) AS low,
               unnest(sqlc.arg(highs)::text[]) AS high) x
 WHERE EXISTS (SELECT 1 FROM packages p
                WHERE p.repo_id = x.repo_id AND p.name COLLATE "C" >= x.low AND p.name COLLATE "C" < x.high);

-- name: PackageViewVerified :many
-- The versions among the given ones (package_version_listing ids) that carry a verified signature, with the best trust: internal before
-- public (R-ANS-057, Q-ANS-122). The rule of R-SIG-009 for verified_internal and verified_public as PackageViewList's filter signed
-- states it: a valid signature of the role publisher or provenance over one of the version's files (or its document), attached in its
-- repository and not past the end date its signer set (Q-SIG-28240), whose trust row in the repository's project (else the installation's)
-- is internal or public. One statement for the page's
-- latest versions; a version without one is not answered.
SELECT lv.id AS version_id,
       (CASE WHEN bool_or(x.trust = 'internal') THEN 'verified_internal' ELSE 'verified_public' END)::text AS state
  FROM package_version_listing lv
  JOIN packages lp ON lp.id = lv.package_id
  JOIN repositories lr ON lr.id = lp.repo_id
  JOIN signatures s ON s.subject_sha256 = lv.document_sha256
                    OR s.subject_sha256 IN (SELECT i.blob_sha256 FROM items i
                                             WHERE i.version_id = lv.id AND i.kind = 'file' AND i.trashed_at IS NULL)
  CROSS JOIN LATERAL (SELECT t.state AS trust FROM signature_trust t
                       WHERE t.signature_id = s.id AND (t.project_id IS NULL OR t.project_id = lr.project_id)
                       ORDER BY t.project_id NULLS LAST LIMIT 1) x
 WHERE lv.id = ANY(sqlc.arg(version_ids)::bigint[])
   AND s.role IN ('publisher', 'provenance') AND s.state = 'valid' AND NOT signature_expired(s.signer)
   AND EXISTS (SELECT 1 FROM signature_attachments a WHERE NOT EXISTS (SELECT 1 FROM items tc WHERE tc.id = a.item_id AND tc.trashed_at IS NOT NULL)
                AND a.signature_id = s.id AND a.repo_id = lp.repo_id)
   AND x.trust IN ('internal', 'public')
 GROUP BY lv.id
 ORDER BY lv.id;

-- name: PackageViewLatestOfPackages :many
-- The candidates of the latest visible version of the named package rows (repo_ids and names side by side) in the repositories of the
-- scope: the rule of PackageViewLatest for formats whose versions are rows of package_versions (no remote OCI tags), each package row
-- reached by its key (packages_repo_id_name_key) instead of every package of a format. The documentation search across collections
-- reads it for the collections whose documentation matched (R-ANS-058, Q-ANS-127): the newest version of each, per repository. One
-- index walk per package row and kind; the caller picks per row (latestOf).
SELECT p.id AS package_id, r.format, (p.name COLLATE "C")::text AS name, p.repo_id, l.version_id, l.version, l.created_at
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name) k
  JOIN packages p ON p.repo_id = k.repo_id AND p.name = k.name
  JOIN repositories r ON r.id = p.repo_id
  CROSS JOIN LATERAL (
       (SELECT pv.id AS version_id, pv.version::text AS version, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT pv.prerelease
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
         ORDER BY pv.sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT pv.id, pv.version::text, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND pv.prerelease
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
         ORDER BY pv.sort_key DESC
         LIMIT 1)
       UNION ALL
       (SELECT pv.id, pv.version::text, pv.created_at
          FROM package_versions pv
         WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND pv.sort_key < '\x01'::bytea
           AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
           AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
                OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
                OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
                OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                    AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
         ORDER BY pv.created_at DESC, (pv.version COLLATE "C") DESC
         LIMIT 1)
  ) l
 WHERE p.repo_id = ANY(sqlc.arg(scope)::bigint[])
 ORDER BY p.repo_id, p.name, l.version;

-- name: PackageViewReferenced :many
-- The visible version each reference of another format's document stands for (formats/helm.md R-HELM-022, ADR-938): places, repo_ids,
-- names, versions and digests side by side, one entry per place a reference may be held at. A reference with a digest is the version
-- whose document has it, the one of the reference's version first, then the highest by the format's order; one without is the version of
-- its name. Each package row is reached by its key (packages_repo_id_name_key) and at most one version is read of it; the visibility is
-- the list's, a remote's tags included. An entry whose version is not held or not readable has no row, one like the other.
SELECT k.place::int AS place, l.id AS version_id, p.repo_id, r.format, (p.name COLLATE "C")::text AS name, p.display_name,
       l.version::text AS version
  FROM (SELECT unnest(sqlc.arg(places)::int[]) AS place, unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id,
               unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(versions)::text[]) AS version,
               unnest(sqlc.arg(digests)::bytea[]) AS digest) k
  JOIN packages p ON p.repo_id = k.repo_id AND p.name = k.name
  JOIN repositories r ON r.id = p.repo_id
  CROSS JOIN LATERAL (
       SELECT pv.id, pv.version
         FROM package_version_listing pv
        WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
          AND ((octet_length(k.digest) = 0 AND pv.version = k.version) OR pv.document_sha256 = k.digest)
          AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
          AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
               OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
               OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
               OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
                   AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
        ORDER BY (pv.version = k.version) DESC, pv.sort_key DESC, (pv.version COLLATE "C") DESC
        LIMIT 1
  ) l
 WHERE p.repo_id = ANY(sqlc.arg(scope)::bigint[])
 ORDER BY k.place;

-- name: PackageViewProvided :many
-- The names the visible versions of a package provide (Debian's Provides, R-API-086, Q-API-457): a package that depends on one of them
-- uses this package as well. repos are the repositories of the package's format the caller may read (the scope's, never more), so that
-- the walk touches no package of another repository.
SELECT DISTINCT d.name::text AS name
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN package_dependencies d ON d.version_id = pv.id AND d.provides
 WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND p.name = sqlc.arg(name)::text
   AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
   AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
        OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
        OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
        OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
            AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
 ORDER BY 1
 LIMIT 64;

-- name: PackageViewDependents :many
-- The packages that depend on one of names (the package's own name and the names it provides), each by its newest visible version that
-- does (R-API-086, Q-API-456): a release before a pre-release, the highest key first, then the newest. repos are the repositories of the
-- format the caller may read: the index package_dependencies_by_name is walked for each of them alone, so a dependent in a repository
-- the caller may not read is neither read nor counted, and its existence costs the walk nothing (Q-API-458). The visibility of each row
-- is then the list's (whole, rows, withheld). self is the package's own name, which is no dependent of itself. total counts the
-- dependent packages, each once, whatever max_rows returns; each answered package carries its version's relations side by side (the
-- kind as the format names it, the range as written, and the name matched: the package's or a name it provides), and the version's row
-- and repository, whose malware state the answer carries (malware-scanning.md R-MAL-039).
WITH vis AS (
  SELECT d.version_id, d.name AS via, d.kind, d.range, pv.version, pv.sort_key, pv.created_at, pv.prerelease,
         (p.name COLLATE "C")::text AS name, p.display_name, p.repo_id
    FROM package_dependencies d
    JOIN package_versions pv ON pv.id = d.version_id AND pv.trashed_at IS NULL
    JOIN packages p ON p.id = pv.package_id
   WHERE d.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND d.name = ANY(sqlc.arg(names)::text[]) AND NOT d.provides
     AND p.name <> sqlc.arg(self)::text
     AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
     AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
          OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
          OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
          OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
              AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
), newest AS (
  SELECT DISTINCT ON (v.name) v.name, v.display_name, v.version, v.version_id, v.repo_id
    FROM vis v
   ORDER BY v.name, v.prerelease, v.sort_key DESC, v.created_at DESC, v.version_id DESC
), page AS (
  SELECT n.name, n.display_name, n.version, n.version_id, n.repo_id, count(*) OVER ()::bigint AS total
    FROM newest n
   ORDER BY n.name
   LIMIT sqlc.arg(max_rows)::int
)
SELECT pg.name, pg.display_name, pg.version::text AS version, pg.version_id, pg.repo_id, pg.total,
       array_agg(v.kind::text ORDER BY v.kind, v.via, v.range)::text[] AS kinds,
       array_agg(v.range::text ORDER BY v.kind, v.via, v.range)::text[] AS ranges,
       array_agg(v.via::text ORDER BY v.kind, v.via, v.range)::text[] AS vias
  FROM page pg
  JOIN vis v ON v.version_id = pg.version_id
 GROUP BY pg.name, pg.display_name, pg.version, pg.version_id, pg.repo_id, pg.total
 ORDER BY pg.name;

-- name: PackageViewProvidedBy :many
-- The names the rows of one version provide, with the version each names (Debian's versioned Provides keeps it alone, "" for a name
-- provided without one): the marks of "Used by" hold a dependent's constraint on a provided name against it (R-API-086, Q-API-490).
-- version_ids are the rows of the version on the page the caller may read; the primary key is walked by them.
SELECT d.name::text AS name, d.range::text AS version
  FROM package_dependencies d
 WHERE d.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND d.provides
 ORDER BY 1, 2
 LIMIT 256;

-- name: PackageViewDependentRanges :many
-- The versions of the dependents on a page of "Used by" that the marks choose from (R-API-086, Q-API-456 as revised, Q-API-490): for
-- each dependent package of dependents and each distinct relation (kind, name asked for, range) its visible versions carry, the newest
-- version that carries it, and every relation of those versions to names, newest version first per package (a release before a
-- pre-release, the highest key, then the newest). The newest version whose range holds the version on the page is among them: a newer one
-- with the same relation would hold it too. repos are the repositories of the format the caller may read; each dependent's package is
-- found by the unique index (repo_id, name), its versions by package, their relations by the primary key, so the walk reads the
-- versions of the ≤ 50 dependents of the page and nothing of a package the page does not show. The visibility is the list's.
WITH vis AS (
  SELECT d.version_id, d.name AS via, d.kind, d.range, pv.version, pv.sort_key, pv.created_at, pv.prerelease,
         (p.name COLLATE "C")::text AS name, p.repo_id
    FROM packages p
    JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
    JOIN package_dependencies d ON d.version_id = pv.id AND NOT d.provides AND d.name = ANY(sqlc.arg(names)::text[])
   WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND p.name = ANY(sqlc.arg(dependents)::text[])
     AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[]))
     AND (p.repo_id = ANY(sqlc.arg(whole)::bigint[])
          OR concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])
          OR p.id IN (SELECT readable_packages(sqlc.arg(readable)::jsonb))
          OR (sqlc.arg(readable)::jsonb -> p.repo_id::text ->> 'v' IS NOT NULL
              AND row_readable(p.repo_id, p.name, pv.version, sqlc.arg(readable)::jsonb)))
), carriers AS (
  SELECT DISTINCT ON (v.name, v.kind, v.via, v.range) v.version_id
    FROM vis v
   ORDER BY v.name, v.kind, v.via, v.range, v.prerelease, v.sort_key DESC, v.created_at DESC, v.version_id DESC
)
SELECT v.name, v.version::text AS version, v.version_id, v.repo_id, v.kind::text AS kind, v.range::text AS range, v.via::text AS via
  FROM vis v
 WHERE v.version_id IN (SELECT c.version_id FROM carriers c)
 ORDER BY v.name, v.prerelease, v.sort_key DESC, v.created_at DESC, v.version_id DESC, v.kind, v.via, v.range;

-- name: PackageViewDependentVersions :many
-- The versions in the repositories repos that depend on one of names, a package's own version excepted: the filter dependsOn of the
-- package list (R-API-086) keeps a package with a visible version among them, as the filter keyword does. The same walk as
-- PackageViewDependents, at most max_rows ids; the caller asks for one more than it accepts.
SELECT DISTINCT d.version_id
  FROM package_dependencies d
  JOIN package_versions pv ON pv.id = d.version_id AND pv.trashed_at IS NULL
  JOIN packages p ON p.id = pv.package_id
 WHERE d.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND d.name = ANY(sqlc.arg(names)::text[]) AND NOT d.provides
   AND p.name <> sqlc.arg(self)::text
 LIMIT sqlc.arg(max_rows)::int;
