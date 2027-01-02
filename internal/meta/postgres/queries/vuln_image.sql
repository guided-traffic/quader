-- Statements of the scanning of container images (R-VULN-033 to R-VULN-037, internal/vuln/imagescan). Plain Go types only: a digest is
-- bytea, a time travels as microseconds since the epoch.

-- name: VulnImageDiscover :execrows
-- The image manifests of active local and remote repositories of the format that have no scan row yet: a push, a fill, an image stored
-- before the scanning was switched on and a restored installation all arrive here. The selection is what the format recorded at the
-- commit (oci_manifests.image, Q-VULN-269): an image manifest that is no attachment by R-SIG-063 and whose config is an image's or one of
-- whose layers a runtime unpacks. An index, a chart, a signature, an attestation and an SBOM are left out by what they hold, never by a
-- subject or an artifact type a runnable image could carry as well. VulnImageManifests and VulnImageGradeScans count the children of an
-- index by the same column, and VulnImageVerdict lets what it leaves out pass the missing-data rule of a pull. A remote that passes
-- artifacts through (remote.cache.storeArtifacts false) keeps no layer to scan and is left out (R-REPO-044, Q-REPO-617). A manifest that
-- waits for its layers (layers_unread, signatures.md R-SIG-063) is left out until they say what it is; its pull is held meanwhile.
INSERT INTO vuln_image_scan (repo_id, name, digest, not_before, tool)
SELECT m.repo_id, m.name, m.digest, now() + make_interval(secs => sqlc.arg(delay_seconds)::float8), sqlc.arg(tool)::text
  FROM oci_manifests m
  JOIN repositories r ON r.id = m.repo_id
 WHERE r.format = 'oci' AND r.class IN ('local', 'remote') AND r.lifecycle = 'active' AND m.image AND NOT m.layers_unread
   AND COALESCE((r.config -> 'remote' -> 'cache' ->> 'storeArtifacts')::boolean, true)
   AND NOT EXISTS (SELECT 1 FROM vuln_image_scan s WHERE s.repo_id = m.repo_id AND s.name = m.name AND s.digest = m.digest)
 LIMIT sqlc.arg(max_rows)::int
ON CONFLICT DO NOTHING;

-- name: VulnImageMoveTool :execrows
-- The scan rows of another tool than the one in use (R-VULN-057, Q-VULN-351): each is due again at once for the tool in use, its attempts
-- and its failure cleared, so that a change of the tool scans every image again. The findings a row had stay until the new tool's
-- detection replaces them, and the row says that it waits.
UPDATE vuln_image_scan
   SET tool = sqlc.arg(tool)::text, state = 'pending', not_before = now(), attempts = 0, error_code = NULL, error_detail = NULL,
       judged = NULL, started_at = NULL
 WHERE tool <> sqlc.arg(tool)::text;

-- name: VulnImageSBOMDropTool :execrows
-- The analyses another tool made (R-VULN-057): the tool in use does not read them.
DELETE FROM vuln_image_sbom WHERE tool <> sqlc.arg(tool)::text;

-- name: VulnImageDropAttachments :execrows
-- The scan rows of manifests that are no image to scan by VulnImageDiscover's selection (Q-VULN-269). A row of such a manifest was queued
-- before the selection left it out (Docker's attestation manifests, whose in-toto layer failed layer_format); it goes at the next run, and
-- the findings it had resolve as those of a manifest that is gone.
DELETE FROM vuln_image_scan s
 USING oci_manifests m
 WHERE m.repo_id = s.repo_id AND m.name = s.name AND m.digest = s.digest AND NOT m.image;

-- name: VulnImageLayersCame :execrows
-- The failed scans whose layers came after the failure (Q-VULN-3850): a row that ended layer_missing is due again at once, its attempts
-- back, when the repository holds every blob its manifest names and one of them was stored after the row failed. A row whose blobs were all
-- there before stays as it is and is due when its wait ends, so no row is made due again and again. updated_at is when a file was stored,
-- replaced or restored from the trash. Every blob of every such row is looked up, so the task's slot runs it and no run a push wakes.
UPDATE vuln_image_scan s
   SET state = 'pending', not_before = now(), attempts = 0, error_code = NULL, error_detail = NULL, started_at = NULL
 WHERE s.state = 'failed' AND s.error_code = 'layer_missing' AND s.judged IS NULL
   AND (SELECT bool_and(i.id IS NOT NULL) AND max(i.updated_at) > s.failed_at
          FROM oci_references r
          LEFT JOIN items i ON i.repo_id = r.repo_id AND i.path = r.name || '/_blobs/sha256:' || encode(r.target, 'hex') AND i.kind = 'file'
                           AND i.trashed_at IS NULL
         WHERE r.repo_id = s.repo_id AND r.name = s.name AND r.manifest = s.digest AND r.kind = 'blob');

-- name: VulnImageDue :many
-- The next manifests to work on: never scanned or to retry and due, or scanned against another database than the current one. The rows
-- of a repository that is disabled or being deleted are not due (R-VULN-042): the scanner's pull could not address it. The qualified
-- name of the repository is what the scan token and the call to the scanner name (R-VULN-041). The rows without a detection (pending, or
-- failed and due) come before the re-detections of scanned rows under a new database, each class by not_before (Q-VULN-200): a pushed
-- image waits for the slots, not for the cycle, and a scanned image keeps its findings while it waits. A failure that may pass is due when
-- its wait ends, whatever its attempts: after the quick ones the wait is a day, and the row comes behind every other due one, so that it
-- never stands before an image's first scan (Q-VULN-64160). A terminal failure is due when what it was judged under is none of the judges
-- the job names now (Q-VULN-270): the bounds, the release or the database changed.
SELECT s.repo_id::bigint AS repo_id, s.name::text AS name, s.digest AS digest, s.attempts::int AS attempts,
       p.key::text AS project_key, r.key::text AS repo_key
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
  JOIN project p ON p.id = r.project_id
 WHERE r.lifecycle = 'active' AND NOT COALESCE((r.config->>'disabled')::boolean, false)
   AND ((s.state = 'pending' AND s.not_before <= now())
     OR (s.state = 'failed' AND s.judged IS NULL AND s.not_before <= now())
     OR (s.state = 'failed' AND s.judged IS NOT NULL AND NOT (s.judged = ANY(sqlc.arg(judges)::text[])))
     OR (s.state = 'scanned' AND s.db_digest IS DISTINCT FROM sqlc.arg(db_digest)::text))
 ORDER BY (s.state = 'failed' AND s.judged IS NULL AND s.attempts >= sqlc.arg(quick_attempts)::int), (s.state = 'scanned'),
          s.not_before, s.repo_id, s.name, s.digest
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnImageNextNew :one
-- The seconds until the first discovered manifest becomes due, 0 when one is due already, or -1 when none waits (Q-VULN-268): a run that
-- finds nothing due runs again at that time instead of at the task's next slot. The rows are those VulnImageDue takes once their delay
-- ends, of repositories that are active and enabled (Q-VULN-367): one whose delay ended after the run's look at the due rows is due now
-- and wakes the next run at once, and a row VulnImageDue leaves out never sets a wait, which for a passed one would wake run after run.
-- A row that was put off keeps its code and is left to the schedule, so an outage of the scanners does not wake a run per deferral; a
-- row that waits for its blobs (blobs_pending, Q-VULN-282) is the image's own wait, like the scan delay, and wakes the run as a
-- discovered one does.
SELECT (CASE WHEN min(s.not_before) IS NULL THEN -1 ELSE GREATEST(EXTRACT(EPOCH FROM min(s.not_before) - now()), 0) END)::float8 AS wait_seconds
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
 WHERE r.lifecycle = 'active' AND NOT COALESCE((r.config->>'disabled')::boolean, false)
   AND s.state = 'pending' AND (s.error_code IS NULL OR s.error_code = 'blobs_pending');

-- name: VulnImageDueCount :one
SELECT count(*)::bigint
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
 WHERE r.lifecycle = 'active' AND NOT COALESCE((r.config->>'disabled')::boolean, false)
   AND (s.state IN ('pending', 'failed') OR (s.state = 'scanned' AND s.db_digest IS DISTINCT FROM sqlc.arg(db_digest)::text));

-- name: VulnImageUnanalysed :many
-- The due manifests that have no analysis yet (Q-VULN-168): without a database the job has the scanner analyse them and leaves the rows
-- pending, so the first database detects without reading a layer. A row whose analysis is stored is not taken again, whatever version
-- made it (Q-VULN-199: the detection's scanner says whether it is current), so the run ends. A terminal failure is due as in VulnImageDue,
-- and a scan past its quick attempts comes last as there.
SELECT s.repo_id::bigint AS repo_id, s.name::text AS name, s.digest AS digest, s.attempts::int AS attempts,
       p.key::text AS project_key, r.key::text AS repo_key
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
  JOIN project p ON p.id = r.project_id
 WHERE r.lifecycle = 'active' AND NOT COALESCE((r.config->>'disabled')::boolean, false)
   AND ((s.state = 'pending' AND s.not_before <= now())
     OR (s.state = 'failed' AND s.judged IS NULL AND s.not_before <= now())
     OR (s.state = 'failed' AND s.judged IS NOT NULL AND NOT (s.judged = ANY(sqlc.arg(judges)::text[]))))
   AND NOT EXISTS (SELECT 1 FROM vuln_image_sbom b WHERE b.digest = s.digest AND b.tool = s.tool)
 ORDER BY (s.state = 'failed' AND s.judged IS NULL AND s.attempts >= sqlc.arg(quick_attempts)::int), s.not_before, s.repo_id, s.name, s.digest
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnImageScanned :exec
-- The record of a finished detection, with the facts a grade names (R-VULN-051): the analyser's version the scanner's answer stated, and the
-- build time of the database the detection ran with, the watermark its run recorded beside the digest on the source row (null once the row
-- names another digest). detected is false for a row worked off without a detection, in a repository whose images are not scanned: db_digest
-- then says only that the row is not due under this database (Q-VULN-64580).
UPDATE vuln_image_scan
   SET state = 'scanned', detected = sqlc.arg(detected)::boolean, db_digest = sqlc.arg(db_digest)::text, scanned_at = now(), attempts = 0, error_code = NULL, error_detail = NULL, judged = NULL,
       started_at = NULL, tool_version = NULLIF(sqlc.arg(tool_version)::text, ''),
       db_built_at = (SELECT v.watermark FROM vuln_source_state v
                       WHERE v.source = vuln_image_scan.tool AND v.ecosystem = 'OCI' AND v.etag = sqlc.arg(db_digest)::text),
       os_family = NULLIF(sqlc.arg(os_family)::text, ''), os_name = NULLIF(sqlc.arg(os_name)::text, ''), os_eosl = sqlc.arg(os_eosl)::boolean,
       packages = sqlc.arg(packages)::int, java_archives = sqlc.arg(java_archives)::boolean
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest);

-- name: VulnImageFailed :exec
-- A scan that did not finish: the state says so, so that nobody reads the absence of findings as clean. A row that had a detection keeps
-- it. A failure that may pass is due again after the back-off (judged empty); a terminal one names what it was judged under and is due
-- again when that changes (Q-VULN-270). failed_at is when, for the last failure the image scanning's page names (R-VULN-053).
UPDATE vuln_image_scan
   SET state = 'failed', attempts = attempts + 1, not_before = now() + make_interval(secs => sqlc.arg(backoff_seconds)::float8),
       error_code = sqlc.arg(error_code)::text, error_detail = left(sqlc.arg(error_detail)::text, 1024),
       judged = NULLIF(sqlc.arg(judged)::text, ''), started_at = NULL, failed_at = now()
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest);

-- name: VulnImageScanStates :many
-- The image scanning's state for its page of the admin area (R-VULN-053, Q-VULN-298): the scan rows of active repositories by state,
-- by the code a row carries (why a waiting row was put off, why a failed one failed), by whether a waiting row's call runs now (taken
-- within the call's bound, Q-VULN-276) and by whether a scanned row was detected against another database than the one in use; with the
-- earliest time a row of the group was queued. One pass over the table, grouped: no row is named.
SELECT s.state::text AS state, COALESCE(s.error_code, '')::text AS code,
       (s.state = 'pending' AND s.started_at IS NOT NULL
        AND s.started_at > now() - make_interval(secs => sqlc.arg(bound_seconds)::float8))::boolean AS running,
       (s.state = 'scanned' AND s.db_digest IS DISTINCT FROM sqlc.arg(db_digest)::text)::boolean AS outdated,
       count(*)::bigint AS n,
       (EXTRACT(EPOCH FROM min(s.created_at)) * 1000000)::bigint AS oldest_us
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
 WHERE r.lifecycle = 'active'
 GROUP BY 1, 2, 3, 4;

-- name: VulnImageLastFailure :many
-- The failed scan that failed last, with everything it carried (R-VULN-053): its repository, image and manifest, its code and text, its
-- attempts and when. A row that failed before failed_at was recorded comes after every row that has one.
SELECT s.repo_id::bigint AS repo_id, p.key::text AS project_key, r.key::text AS repo_key, s.name::text AS name, s.digest AS digest,
       COALESCE(s.error_code, '')::text AS code, COALESCE(s.error_detail, '')::text AS detail, s.attempts::int AS attempts,
       COALESCE((EXTRACT(EPOCH FROM s.failed_at) * 1000000)::bigint, 0)::bigint AS failed_us
  FROM vuln_image_scan s
  JOIN repositories r ON r.id = s.repo_id
  JOIN project p ON p.id = r.project_id
 WHERE s.state = 'failed' AND r.lifecycle = 'active'
 ORDER BY s.failed_at DESC NULLS LAST, s.repo_id, s.name, s.digest
 LIMIT 1;

-- name: VulnImageDeferred :exec
-- A scan that did not start because the spool of the worker had no room (Q-VULN-145): the row stays pending with the reason, is due again
-- after the wait, and its attempts are not spent, because nothing about the image failed. A row that had a detection is pending again, as after a failure, and keeps its findings until the next detection.
UPDATE vuln_image_scan
   SET state = 'pending', not_before = now() + make_interval(secs => sqlc.arg(wait_seconds)::float8),
       error_code = sqlc.arg(error_code)::text, error_detail = left(sqlc.arg(error_detail)::text, 1024), judged = NULL, started_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest);

-- name: VulnImageBlobsMissing :one
-- The blobs (config and layers) a manifest names that its repository does not hold yet, and the seconds since the manifest was stored
-- (Q-VULN-282): a fill commits a manifest before its blobs, so an analysis called before they are all there would end layer_missing.
SELECT (count(r.target) FILTER (WHERE i.id IS NULL))::int AS missing, EXTRACT(EPOCH FROM now() - m.created_at)::float8 AS age_seconds
  FROM oci_manifests m
  LEFT JOIN oci_references r ON r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'blob'
  LEFT JOIN items i ON i.repo_id = r.repo_id AND i.path = r.name || '/_blobs/sha256:' || encode(r.target, 'hex') AND i.kind = 'file'
                   AND i.trashed_at IS NULL
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)
 GROUP BY m.created_at;

-- name: VulnImageRearm :execrows
-- A rescan: every manifest of the repository is due again, and an analysis is not repeated (the document of the analysis stays).
UPDATE vuln_image_scan
   SET state = 'pending', not_before = now(), attempts = 0, judged = NULL, started_at = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: VulnImageUndetect :exec
-- The findings of a repository's images were resolved because they are no longer scanned: none of its rows stands for a finished detection
-- (R-VULN-015, Q-VULN-64580).
UPDATE vuln_image_scan SET detected = false WHERE repo_id = sqlc.arg(repo_id)::bigint AND detected;

-- name: VulnImageStarted :exec
-- The rows the job takes for calls to the scanner now (Q-VULN-276): a list says "Scanning" of them until the call's result clears the mark,
-- and only within the call's deadline, so that the mark of a lost worker's call does not stand for ever. One statement per batch.
UPDATE vuln_image_scan s
   SET started_at = now()
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(digests)::bytea[]) AS digest) t
 WHERE s.repo_id = t.repo_id AND s.name = t.name AND s.digest = t.digest;

-- name: VulnImageOrphanFindings :many
-- The findings of images whose manifest is gone from the repository (the scan row went with it): they resolve with version_removed.
SELECT f.id::text AS id, f.revision::bigint AS revision
  FROM vuln_finding f
 WHERE f.ecosystem = 'OCI' AND f.status IN ('needs_triage', 'confirmed', 'blocked', 'dismissed')
   AND NOT EXISTS (SELECT 1 FROM vuln_image_scan s
                    WHERE s.repo_id = f.repo_id AND s.name = f.package_name AND encode(s.digest, 'hex') = substr(f.version, 8))
 ORDER BY f.id
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnImageSBOMGet :many
-- The analysis of a manifest digest (R-VULN-043, Q-VULN-199): one per digest, the gzip as the scanner answered it, the analyser version
-- that made it, the image's packages and whether its layers hold Java archives the analysis skipped (Q-VULN-303).
SELECT sbom, analyser::text AS analyser, packages::int AS packages, java_archives FROM vuln_image_sbom
 WHERE digest = sqlc.arg(digest) AND tool = sqlc.arg(tool)::text;

-- name: VulnImageSBOMPut :exec
-- A new analysis of the digest replaces the one before it, whatever version made that one (Q-VULN-199).
INSERT INTO vuln_image_sbom (digest, tool, analyser, sbom, packages, java_archives)
VALUES (sqlc.arg(digest), sqlc.arg(tool)::text, sqlc.arg(analyser)::text, sqlc.arg(sbom), sqlc.arg(packages)::int, sqlc.arg(java_archives)::boolean)
ON CONFLICT (digest, tool) DO UPDATE SET analyser = EXCLUDED.analyser, sbom = EXCLUDED.sbom, packages = EXCLUDED.packages,
                                   java_archives = EXCLUDED.java_archives, created_at = now();

-- name: VulnImageSBOMDelete :exec
-- A detection the analyser refused points at the analysis (Q-VULN-202): it goes, and the next attempt analyses the image again.
DELETE FROM vuln_image_sbom WHERE digest = sqlc.arg(digest) AND tool = sqlc.arg(tool)::text;

-- name: VulnImageSBOMPrune :execrows
-- The analyses no manifest refers to any more. Nothing is pruned by version: a scanner of another version asks for a new analysis.
DELETE FROM vuln_image_sbom b
 WHERE NOT EXISTS (SELECT 1 FROM vuln_image_scan s WHERE s.digest = b.digest AND s.tool = b.tool);

-- name: VulnImageDBGet :many
-- The database in use (R-VULN-044, Q-VULN-173): the row of the tool's source, trivy or grype (R-VULN-057), ecosystem OCI, once a run
-- recorded a database. etag is the digest "sha256:<hex>" of Trivy's layer or Grype's archive (archive_sha256 holds the same bytes); the
-- bytes are an item of the database's repository. The
-- watermark is the build time of its metadata.json, which the run records with it (Q-VULN-208); a row recorded before has none. synced_us
-- is when a run last confirmed it, the time today's database names (R-VULN-052).
SELECT s.etag::text AS digest, COALESCE((EXTRACT(EPOCH FROM s.watermark) * 1000000)::bigint, 0)::bigint AS built_us,
       COALESCE((EXTRACT(EPOCH FROM s.synced_at) * 1000000)::bigint, 0)::bigint AS synced_us
  FROM vuln_source_state s
 WHERE s.source = sqlc.arg(tool)::text AND s.ecosystem = 'OCI' AND s.state = 'complete' AND s.etag LIKE 'sha256:%';

-- name: VulnImageDatabaseStale :many
-- The files of the database's image in its repository that the retention of Q-VULN-175 drops (Q-VULN-194): the layers and the manifests
-- below <image>/_blobs/ and <image>/_manifests/ stored before the cut-off, other than the paths the run keeps (the manifest of the tag it
-- read) and other than content that is the database in use, in path order after a cursor.
SELECT i.path::text AS path
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL
   AND (left(i.path, length(sqlc.arg(blobs)::text)) = sqlc.arg(blobs)::text
        OR left(i.path, length(sqlc.arg(manifests)::text)) = sqlc.arg(manifests)::text)
   AND i.created_at < sqlc.arg(before)::text::timestamptz
   AND NOT (i.path = ANY(sqlc.arg(keep)::text[]))
   AND NOT vuln_image_database_in_use(i.blob_sha256)
   AND i.path > sqlc.arg(after_path)::text
 ORDER BY i.path
 LIMIT sqlc.arg(max_rows)::int;

-- name: VulnImageDatabaseInUse :one
-- The exemption of the remote-cache cleanup (storage.md R-STOR-045, Q-VULN-175): whether a stored file's content is the image
-- scanning's database in use. The cleanup's statement applies it through vuln_image_database_in_use (migrations 00089, 00238: either tool's database).
SELECT vuln_image_database_in_use(sqlc.arg(sha256)::bytea)::boolean AS in_use;

-- name: VulnImageUpsertAdvisory :exec
-- The advisory of an image finding, as the analyser reported it: the findings API, the detail and the filters read the same table as
-- for the package formats. No affected rows: nothing matches it by name. The aliases are the other identifiers Grype's report relates to
-- the advisory (R-VULN-057); Trivy's report names none.
INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, kind, summary, details, severity, severity_source, cvss_version, cvss_vector,
                           cvss_score, "references", cwe_ids, aliases, record_sha256)
VALUES ('OCI', sqlc.arg(id)::text, sqlc.arg(id)::text, to_timestamp(sqlc.arg(modified_us)::bigint / 1000000.0),
        CASE WHEN sqlc.arg(published_us)::bigint = 0 THEN NULL ELSE to_timestamp(sqlc.arg(published_us)::bigint / 1000000.0) END,
        'vulnerability', sqlc.arg(summary)::text, sqlc.arg(details)::text, sqlc.arg(severity)::text, sqlc.arg(severity_source)::text,
        NULLIF(sqlc.arg(cvss_version)::text, ''), NULLIF(sqlc.arg(cvss_vector)::text, ''), NULLIF(sqlc.arg(cvss_score)::float8, -1)::numeric(3,1),
        sqlc.arg(refs)::jsonb, sqlc.arg(cwe_ids)::text[], sqlc.arg(aliases)::text[], sqlc.arg(record_sha256))
ON CONFLICT (ecosystem, id) DO UPDATE
   SET modified = EXCLUDED.modified, published = EXCLUDED.published, summary = EXCLUDED.summary, details = EXCLUDED.details,
       severity = EXCLUDED.severity, severity_source = EXCLUDED.severity_source, cvss_version = EXCLUDED.cvss_version,
       cvss_vector = EXCLUDED.cvss_vector, cvss_score = EXCLUDED.cvss_score, "references" = EXCLUDED."references", cwe_ids = EXCLUDED.cwe_ids,
       aliases = EXCLUDED.aliases, record_sha256 = EXCLUDED.record_sha256
 WHERE vuln_advisory.record_sha256 <> EXCLUDED.record_sha256;

-- name: VulnImageKnownExploited :many
-- The identifiers among the advisories of a detection that the known-exploited catalog lists (R-VULN-008).
SELECT cve_id::text AS cve_id FROM vuln_kev WHERE cve_id = ANY(sqlc.arg(ids)::text[]);

-- name: VulnImageFindings :many
-- The findings of one manifest, resolved ones too, in the shape of the evaluation's reads.
SELECT f.id::text AS id, f.repo_id::bigint AS repo_id, f.package_name::text AS package_name, f.version::text AS version,
       f.advisory_id::text AS advisory_id, COALESCE(f.package_id, 0)::bigint AS package_id, COALESCE(f.version_id, 0)::bigint AS version_id,
       f.kind::text AS kind, f.severity::text AS severity, COALESCE(f.cvss_score, -1)::float8 AS cvss_score, f.known_exploited::boolean AS known_exploited,
       f.fix_available::boolean AS fix_available, f.fixed_versions::text[] AS fixed_versions, f.status::text AS status,
       COALESCE(f.status_before_resolution, '')::text AS status_before_resolution, COALESCE(f.resolved_reason, '')::text AS resolved_reason,
       (extract(epoch FROM f.advisory_modified) * 1000000)::bigint AS advisory_modified_us, f.revision::bigint AS revision,
       COALESCE(f.status_before_dismissal, '')::text AS status_before_dismissal,
       (f.dismissed_until IS NOT NULL AND f.dismissed_until <= now())::boolean AS dismissal_over
  FROM vuln_finding f
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.ecosystem = 'OCI' AND f.package_name = sqlc.arg(name)::text AND f.version = sqlc.arg(version)::text;

-- name: VulnImagePackageID :many
SELECT p.id::bigint AS id FROM packages p WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text;

-- name: VulnImageSetComponents :exec
UPDATE vuln_finding SET components = sqlc.arg(components)::jsonb
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND ecosystem = 'OCI' AND package_name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND advisory_id = sqlc.arg(advisory_id)::text AND components <> sqlc.arg(components)::jsonb;

-- name: VulnImageVerdict :one
-- What a pull of a manifest needs to know (R-VULN-015): the finding that blocks the manifest in the repository, if any, how far the
-- manifest has been scanned, and whether it is an image to scan at all. image is VulnImageDiscover's selection of the manifest's row
-- (oci_manifests.image): an index, an attachment, a chart and every other artifact that holds nothing a runtime runs are never scanned, so
-- the missing-data rule does not hold them (Q-VULN-271); the platform image a client fetches next is gated on its own. A manifest the
-- repository holds no row of (a remote's miss by digest, before its fetch) counts as an image: what it is is not known yet, and held is
-- false. error_code and judged say why a scan failed and whether it is tried again, attempts and retry_seconds (until the row is due)
-- whether that is soon, for the text of the refusal. One statement, the finding's unique index and the keys of the scan row and of the
-- manifest row.
SELECT COALESCE(blk.id::text, '')::text AS finding_id, COALESCE(blk.advisory_id, '')::text AS advisory_id,
       COALESCE(blk.kind, '')::text AS kind, COALESCE(blk.status, '')::text AS status, COALESCE(s.state, '')::text AS scan_state,
       COALESCE(s.detected, false)::boolean AS detected, COALESCE(s.error_code, '')::text AS error_code, COALESCE(s.judged, '')::text AS judged,
       COALESCE(s.attempts, 0)::int AS attempts, COALESCE(GREATEST(EXTRACT(EPOCH FROM s.not_before - now()), 0), 0)::float8 AS retry_seconds,
       (m.digest IS NULL OR m.image)::boolean AS image, (m.digest IS NOT NULL)::boolean AS held
  FROM (SELECT 1) AS one
  LEFT JOIN vuln_image_scan s ON s.repo_id = sqlc.arg(repo_id)::bigint AND s.name = sqlc.arg(name)::text AND s.digest = sqlc.arg(digest)
  LEFT JOIN oci_manifests m ON m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)
  LEFT JOIN LATERAL (
        SELECT f.id, f.advisory_id, f.kind, f.status
          FROM vuln_finding f
         WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.ecosystem = 'OCI' AND f.package_name = sqlc.arg(name)::text
           AND f.version = sqlc.arg(version)::text
           AND f.status IN ('needs_triage', 'confirmed', 'blocked')
           AND (f.status = 'blocked' OR (f.kind = 'malicious' AND sqlc.arg(block_malicious)::boolean))
         ORDER BY (f.kind = 'malicious' AND sqlc.arg(block_malicious)::boolean) DESC, f.severity_rank DESC, f.advisory_id
         LIMIT 1) AS blk ON true;

-- name: VulnImageManifests :many
-- The manifests a tag stands for in the repositories, with how far each is scanned (detected and judged as the gate of a pull reads them,
-- R-VULN-015): the version views of the report (R-VULN-020). The tag
-- item's blob is the manifest it points at (R-OCI-007); the tag of a remote repository is its cache entry (R-OCI-036). For an index these
-- are its platform images (Q-VULN-269): the children the repository stores that VulnImageDiscover's selection scans. A child that is an
-- attachment (Docker's attestation manifest, platform unknown/unknown) is no image of the tag, nor is one that waits for its layers
-- (layers_unread, signatures.md R-SIG-063), and a child a remote has not fetched is not in the repository and has nothing to check. An
-- index has no scan row of its own and stands alone only while no platform image is stored.
-- The times, the code and the kind are those of VulnImageGradeScans: the version page and the lists read one state (Q-VULN-274).
WITH tagged AS (
    SELECT p.repo_id, p.name, i.blob_sha256 AS digest, ''::text AS platform
      FROM packages p
      JOIN package_versions pv ON pv.package_id = p.id
      JOIN items i ON i.id = pv.lead_item_id
     WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND p.name = sqlc.arg(name)::text AND pv.version = sqlc.arg(tag)::text AND pv.trashed_at IS NULL
    UNION ALL
    SELECT t.repo_id, t.name, t.manifest_sha256, ''::text
      FROM oci_remote_tags t
     WHERE t.repo_id = ANY(sqlc.arg(repos)::bigint[]) AND t.name = sqlc.arg(name)::text AND t.version = sqlc.arg(tag)::text
), images AS (
    SELECT tagged.*, false AS child FROM tagged
    UNION
    SELECT t.repo_id, t.name, r.target, COALESCE(r.platform, ''), true
      FROM tagged t
      JOIN oci_references r ON r.repo_id = t.repo_id AND r.name = t.name AND r.manifest = t.digest AND r.kind = 'manifest'
      JOIN oci_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
     WHERE c.image AND NOT c.layers_unread
)
SELECT g.repo_id::bigint AS repo_id, ('sha256:' || encode(g.digest, 'hex'))::text AS digest, g.platform::text AS platform,
       COALESCE(s.state, '')::text AS state, COALESCE(s.error_code, '')::text AS error_code,
       COALESCE((extract(epoch FROM s.scanned_at) * 1000000)::bigint, 0)::bigint AS scanned_us,
       COALESCE((extract(epoch FROM s.created_at) * 1000000)::bigint, 0)::bigint AS created_us,
       COALESCE((extract(epoch FROM s.started_at) * 1000000)::bigint, 0)::bigint AS started_us,
       COALESCE(s.os_family, '')::text AS os_family, COALESCE(s.os_name, '')::text AS os_name, COALESCE(s.os_eosl, false)::boolean AS os_eosl,
       COALESCE(s.packages, 0)::int AS packages, COALESCE(s.java_archives, false)::boolean AS java_archives,
       COALESCE(s.detected, false)::boolean AS detected, COALESCE(s.judged, '')::text AS judged,
       COALESCE(s.db_digest, '')::text AS db_digest, COALESCE((extract(epoch FROM s.db_built_at) * 1000000)::bigint, 0)::bigint AS db_built_us,
       COALESCE(s.tool_version, '')::text AS tool_version, COALESCE(s.tool, '')::text AS tool,
       (CASE WHEN g.child OR m.digest IS NULL THEN 'image'
             WHEN m.media_type IN ('application/vnd.oci.image.index.v1+json', 'application/vnd.docker.distribution.manifest.list.v2+json') THEN 'index'
             WHEN m.image THEN 'image'
             ELSE 'other' END)::text AS kind
  FROM images g
  LEFT JOIN vuln_image_scan s ON s.repo_id = g.repo_id AND s.name = g.name AND s.digest = g.digest
  LEFT JOIN oci_manifests m ON NOT g.child AND m.repo_id = g.repo_id AND m.name = g.name AND m.digest = g.digest
 WHERE g.child OR NOT EXISTS (SELECT 1 FROM images c WHERE c.repo_id = g.repo_id AND c.child)
 ORDER BY g.repo_id, g.platform, g.digest;

-- name: VulnImageGradeCounts :many
-- The open findings of the given (name, tag) pairs of images that the caller can read, per repository, tag and severity: a finding
-- counts for the tag whose manifest it names or whose index names that manifest (R-VULN-037), the counts behind the grades of R-VULN-039,
-- with how many of them have a fixed version (fixable). names and tags are parallel arrays. images holds a manifest once per tag and a
-- finding names one manifest, so no finding is counted twice. tagged reads as VulnImageGradeScans', in the same order.
WITH wanted AS (
    SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(tags)::text[]) AS tag
), tagged AS (
    SELECT p.repo_id, p.name, pv.version AS tag, i.blob_sha256 AS digest
      FROM wanted w
      JOIN packages p ON p.name = w.name
      JOIN repositories r ON r.id = p.repo_id
      CROSS JOIN LATERAL (SELECT v.version, v.lead_item_id FROM package_versions v
                           WHERE v.package_id = p.id AND v.version = w.tag AND v.trashed_at IS NULL OFFSET 0) pv
      JOIN items i ON i.id = pv.lead_item_id
     WHERE r.format = 'oci'
    UNION ALL
    SELECT p.repo_id, p.name, e.tag::text, e.blob_sha256
      FROM wanted w
      JOIN packages p ON p.name = w.name
      JOIN repositories r ON r.id = p.repo_id
      CROSS JOIN LATERAL (SELECT c.tag, c.tag_name, c.kind, c.blob_sha256, c.background_sha256 FROM remote_cache_entries c
                           WHERE c.repo_id = p.repo_id AND c.path = p.name || '/_tags/' || w.tag AND c.variant = '' OFFSET 0) e
     WHERE r.class = 'remote' AND r.format = 'oci'
       AND e.kind = 'metadata' AND e.tag_name = p.name AND e.tag = w.tag AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
       AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = p.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
       AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = p.repo_id OFFSET 0)
            OR e.background_sha256 = e.blob_sha256
            OR EXISTS (SELECT 1 FROM items d JOIN item_download_stats s ON s.item_id = d.id
                        WHERE d.repo_id = p.repo_id AND d.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                          AND d.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
), images AS (
    SELECT repo_id, name, tag, digest FROM tagged
    UNION
    SELECT t.repo_id, t.name, t.tag, c.target
      FROM tagged t
      CROSS JOIN LATERAL (SELECT r.target FROM oci_references r
                           WHERE r.repo_id = t.repo_id AND r.name = t.name AND r.manifest = t.digest AND r.kind = 'manifest' OFFSET 0) c
)
SELECT g.repo_id::bigint AS repo_id, g.name::text AS name, g.tag::text AS version, f.severity::text AS severity, count(*)::bigint AS n,
       (count(*) FILTER (WHERE f.fix_available))::bigint AS fixable
  FROM images g
  JOIN vuln_finding f ON f.repo_id = g.repo_id AND f.ecosystem = 'OCI' AND f.package_name = g.name AND f.version = ('sha256:' || encode(g.digest, 'hex'))
 WHERE f.status IN ('needs_triage', 'confirmed', 'blocked')
   AND (NOT sqlc.arg(has_repos)::boolean OR f.repo_id = ANY(sqlc.arg(repos)::bigint[]))
   AND (f.repo_id = ANY(sqlc.arg(whole)::bigint[])
          OR concat_ws(chr(31), f.repo_id::text, f.package_name, g.tag) = ANY(sqlc.arg(rows)::text[])
          OR concat_ws(chr(31), f.repo_id::text, f.package_name) = ANY(sqlc.arg(package_rows)::text[]))
   AND NOT concat_ws(chr(31), f.repo_id::text, f.package_name, g.tag) = ANY(sqlc.arg(withheld_rows)::text[])
   AND NOT concat_ws(chr(31), f.repo_id::text, f.package_name) = ANY(sqlc.arg(withheld_packages)::text[])
 GROUP BY g.repo_id, g.name, g.tag, f.severity
 ORDER BY g.repo_id, g.name, g.tag, f.severity;

-- name: VulnImageGradeScans :many
-- The manifests the given (name, tag) pairs stand for in the repositories, with how far each is scanned, its OS and whether that OS is at
-- its end of life, the database it was scanned against and the analyser's version (R-VULN-051): the scan facts of the grades of R-VULN-038
-- and of the list's grade (R-VULN-039). As VulnImageManifests, for many tags at
-- once: for an index its platform images, the children the repository stores that VulnImageDiscover's selection scans (Q-VULN-269), and
-- the index alone only while no platform image is stored. created_us, started_us, detected, error_code and judged say why a manifest is not scanned
-- (R-VULN-039, Q-VULN-274), and kind what the tag's own manifest is when it stands alone: an image (or one the repository holds no row of
-- yet), an index without a stored platform image, or another artifact (a chart, a signature), which is never scanned (Q-VULN-275).
-- The cost follows the tags asked for, whatever the planner knows of the image (Q-VULN-94670): each step is a LATERAL that OFFSET 0 keeps
-- a lookup per row by a whole key: the tag's version, or a remote's cache entry by its path, the manifests its index names, and their
-- rows. A join by the image's name lets the planner read every tag of the name per tag asked. A remote's tag counts by the rules of the
-- view oci_remote_tags (00190), written here, in VulnImageGradeCounts and in VulnChartRuntimeNeeds as checks per entry: a change of the
-- view's rules changes them here too. has_child says in one sort whether a tag has a platform image.
WITH wanted AS (
    SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(tags)::text[]) AS tag
), tagged AS (
    SELECT p.repo_id, p.name, pv.version AS tag, i.blob_sha256 AS digest
      FROM wanted w
      JOIN packages p ON p.name = w.name
      CROSS JOIN LATERAL (SELECT v.version, v.lead_item_id FROM package_versions v
                           WHERE v.package_id = p.id AND v.version = w.tag AND v.trashed_at IS NULL OFFSET 0) pv
      JOIN items i ON i.id = pv.lead_item_id
     WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[])
    UNION ALL
    SELECT p.repo_id, p.name, e.tag::text, e.blob_sha256
      FROM wanted w
      JOIN packages p ON p.name = w.name
      JOIN repositories r ON r.id = p.repo_id
      CROSS JOIN LATERAL (SELECT c.tag, c.tag_name, c.kind, c.blob_sha256, c.background_sha256 FROM remote_cache_entries c
                           WHERE c.repo_id = p.repo_id AND c.path = p.name || '/_tags/' || w.tag AND c.variant = '' OFFSET 0) e
     WHERE r.class = 'remote' AND r.format = 'oci' AND p.repo_id = ANY(sqlc.arg(repos)::bigint[])
       AND e.kind = 'metadata' AND e.tag_name = p.name AND e.tag = w.tag AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
       AND EXISTS (SELECT 1 FROM oci_manifests om WHERE om.repo_id = p.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256 OFFSET 0)
       AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = p.repo_id OFFSET 0)
            OR e.background_sha256 = e.blob_sha256
            OR EXISTS (SELECT 1 FROM items d JOIN item_download_stats s ON s.item_id = d.id
                        WHERE d.repo_id = p.repo_id AND d.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                          AND d.trashed_at IS NULL AND s.downloads > 0 OFFSET 0))
), manifests AS (
    SELECT repo_id, name, tag, digest, ''::text AS platform, false AS child FROM tagged
    UNION
    SELECT t.repo_id, t.name, t.tag, c.target, COALESCE(c.platform, ''), true
      FROM tagged t
      CROSS JOIN LATERAL (SELECT r.target, r.platform FROM oci_references r
                           WHERE r.repo_id = t.repo_id AND r.name = t.name AND r.manifest = t.digest AND r.kind = 'manifest' OFFSET 0) c
      CROSS JOIN LATERAL (SELECT 1 FROM oci_manifests o
                           WHERE o.repo_id = t.repo_id AND o.name = t.name AND o.digest = c.target AND o.image AND NOT o.layers_unread OFFSET 0) o
), images AS (
    SELECT repo_id, name, tag, digest, platform, child, bool_or(child) OVER (PARTITION BY repo_id, name, tag) AS has_child FROM manifests
)
SELECT g.repo_id::bigint AS repo_id, g.name::text AS name, g.tag::text AS version, ('sha256:' || encode(g.digest, 'hex'))::text AS digest,
       g.platform::text AS platform, COALESCE(s.state, '')::text AS state,
       COALESCE((extract(epoch FROM s.scanned_at) * 1000000)::bigint, 0)::bigint AS scanned_us,
       COALESCE((extract(epoch FROM s.created_at) * 1000000)::bigint, 0)::bigint AS created_us,
       COALESCE((extract(epoch FROM s.started_at) * 1000000)::bigint, 0)::bigint AS started_us,
       COALESCE(s.error_code, '')::text AS error_code, COALESCE(s.judged, '')::text AS judged,
       COALESCE(s.os_family, '')::text AS os_family, COALESCE(s.os_name, '')::text AS os_name, COALESCE(s.os_eosl, false)::boolean AS os_eosl,
       COALESCE(s.packages, 0)::int AS packages, COALESCE(s.java_archives, false)::boolean AS java_archives, COALESCE(s.detected, false)::boolean AS detected,
       COALESCE(s.db_digest, '')::text AS db_digest, COALESCE((extract(epoch FROM s.db_built_at) * 1000000)::bigint, 0)::bigint AS db_built_us,
       COALESCE(s.tool_version, '')::text AS tool_version, COALESCE(s.tool, '')::text AS tool,
       (CASE WHEN g.child OR m.digest IS NULL THEN 'image'
             WHEN m.media_type IN ('application/vnd.oci.image.index.v1+json', 'application/vnd.docker.distribution.manifest.list.v2+json') THEN 'index'
             WHEN m.image THEN 'image'
             ELSE 'other' END)::text AS kind
  FROM images g
  LEFT JOIN vuln_image_scan s ON s.repo_id = g.repo_id AND s.name = g.name AND s.digest = g.digest
  LEFT JOIN oci_manifests m ON NOT g.child AND m.repo_id = g.repo_id AND m.name = g.name AND m.digest = g.digest
 WHERE g.child OR NOT g.has_child
 ORDER BY g.repo_id, g.name, g.tag, g.platform, g.digest;

-- name: VulnImageComponentsOf :many
-- The packages inside the image that findings name, for the findings of an image in a page of the report (R-VULN-012).
SELECT f.id::text AS id, f.components AS components FROM vuln_finding f WHERE f.id = ANY(sqlc.arg(ids)::text[]::uuid[]) AND f.ecosystem = 'OCI';

-- name: VulnOCIRepositoryImages :many
-- Whether the repositories of images hold a manifest, and whether one of them is a container image or an index (R-VULN-021, Q-VULN-346): a
-- repository that holds only other artifacts (charts, signatures) has nothing to scan. One probe per repository and question.
SELECT r.id::bigint AS repo_id,
       EXISTS (SELECT 1 FROM oci_manifests m WHERE m.repo_id = r.id)::boolean AS holds,
       EXISTS (SELECT 1 FROM oci_manifests m WHERE m.repo_id = r.id
                  AND (m.image OR m.media_type IN ('application/vnd.oci.image.index.v1+json',
                                                   'application/vnd.docker.distribution.manifest.list.v2+json')))::boolean AS images
  FROM unnest(sqlc.arg(repo_ids)::bigint[]) AS r(id)
 ORDER BY 1;
