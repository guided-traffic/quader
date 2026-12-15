-- quader:phase expand
--
-- The item lookup of every download route (architecture.md R-ARCH-027, ADR-604): the one statement of a download, as a function
-- whose plan a server connection keeps. As a statement of the request pool it was planned for every request: a transaction-mode
-- pooler runs that pool in pgx's Exec mode (Q-ARCH-14), which parses and plans each statement anew, and a prepared one chose a custom
-- plan every time too. Planning its joins took 1.3 to 2.5 ms of the server's statement time a download and running it 0.1 to 0.2 ms
-- (Q-HA-565). PL/pgSQL keeps the plan of RETURN QUERY for the session, through any pooler, and force_generic_plan makes it one plan
-- for every parameter: the part of a kind of facts that is not asked is cut by a one-time filter or a CASE when it runs.
-- The Go side is q.GetLiveItem (internal/meta/postgres/q/live_item.go, written by hand: sqlc reads no column of a function that
-- returns a table); a change of the columns drops and creates the function in a new migration and changes that file with it.
--
-- version_id names the stored version the item belongs to (0: none) and the lateral join blk is the block of the vulnerability
-- scanning (R-VULN-015): the finding that blocks the version in this repository, read with the repository's policy as parameters.
-- p_enforce is false for a repository that is not scanned and for every caller that is no download; the join then reads nothing.
--
-- The rows the serve-time check of the format decides on are read here too, for the key the caller names (internal/servefacts):
-- p_facts_kind is '' for a caller that needs none, and the part of another kind reads nothing. The tombstone of npm and NuGet, the
-- NuGet version row and the facts of an npm remote version are the statements NPMTombstoned, NuGetServeState and
-- NPMRemoteTarballFacts, which the check still runs itself when the facts were not read for its key. For an OCI repository
-- (oci_local) the tombstone and the manifest row are those of the image name p_facts_package and of the digest the item's blob is.
-- For a blob (oci_local_blob, R-OCI-033) fact_oci_blob_served says whether it is served: the name carries no withheld mark, or a
-- manifest of the name that is not withheld references the blob (index oci_references_target); the format names this kind only for
-- a name its replica knows to carry a mark, or before it read which do. p_entry_probe asks whether the cache entry of a remote
-- repository's artifact exists at the item's path (variant p_entry_variant), also one marked gone (R-REPO-029): the remote hit is
-- the item and its entry. For a Debian repository deb_local reads the withheld mark of the item's path (deb_tombstones, R-DEB-032)
-- and deb_remote the SHA-256 and size that the newest parsed index lists for the item's path (deb_remote_entries, R-DEB-022) and
-- the version the delivery rules decide the file by, with its epoch (R-DEB-036): the one of the item's version row, which the fill
-- took from the file's own control data, else the one the newest parsed index lists; both ignore p_facts_package.
--
-- The verdict of the malware scanning (malware-scanning.md R-MAL-013, Q-MAL-23) is read here as well: the row of malware_scan and
-- the release of the item's blob, both keyed by the digest. A blob without a row is pending.
--
-- blob_copies is the copy rows of the item's blob as one JSON array (storage.md R-STOR-055, Q-STOR-275), so that the read of the
-- stored bytes takes its copies from this statement and asks PostgreSQL nothing more (blob.ParseCopies reads the array; its keys
-- are those of the statement BlobCopies). A folder has none: '[]'.
--
-- The output columns are also the names of PL/pgSQL variables; use_column makes an unqualified name in the query the column.
CREATE FUNCTION live_item(p_repo_id bigint, p_path text, p_enforce boolean, p_block_malicious boolean, p_facts_kind text,
                          p_facts_package text, p_facts_version text, p_entry_probe boolean, p_entry_variant text)
RETURNS TABLE (
    id                       bigint,
    repo_id                  bigint,
    path                     text,
    parent_path              text,
    kind                     text,
    blob_sha256              bytea,
    size                     bigint,
    media_type               text,
    declared_sha256          bytea,
    declared_sha512          bytea,
    declared_sha1            bytea,
    declared_md5             bytea,
    explicit_folder          boolean,
    generated                boolean,
    upstream_url             text,
    created_at               timestamptz,
    modified_at              timestamptz,
    updated_at               timestamptz,
    created_by_name          text,
    modified_by_name         text,
    blob_sha1                bytea,
    blob_md5                 bytea,
    blob_sha512              bytea,
    content_status           text,
    version_id               bigint,
    block_finding_id         text,
    block_advisory_id        text,
    block_kind               text,
    block_status             text,
    fact_kind                text,
    fact_tombstoned          boolean,
    fact_oci_manifest        boolean,
    fact_oci_blob_served     boolean,
    fact_deb_remote_known    boolean,
    fact_deb_remote_sha256   bytea,
    fact_deb_remote_size     bigint,
    fact_deb_remote_version  text,
    fact_nuget_stored        boolean,
    fact_nuget_listed        boolean,
    fact_npm_known           boolean,
    fact_npm_listed          boolean,
    fact_npm_integrity       text,
    fact_npm_shasum          text,
    fact_npm_doc_stored      boolean,
    fact_npm_doc_current     boolean,
    fact_npm_gone_us         bigint,
    fact_npm_refuse_removed  boolean,
    entry_stored             boolean,
    malware_known            boolean,
    malware_state            text,
    malware_reason           text,
    malware_signature        text,
    malware_part             text,
    malware_exceeded_limit   text,
    malware_limits           text,
    malware_db_version       text,
    malware_db_built_at      timestamptz,
    malware_scanned_at       timestamptz,
    malware_first_found_at   timestamptz,
    malware_due              boolean,
    malware_created_at       timestamptz,
    malware_scanner          text,
    malware_engine_version   text,
    malware_scanner_instance text,
    malware_model_check      text,
    malware_model_format     text,
    malware_model_finding    text,
    malware_model_imports    text[],
    malware_rank_base        timestamptz,
    malware_downloads_since  bigint,
    malware_requested        text,
    malware_engine_behind    boolean,
    malware_released         boolean,
    malware_release_reason   text,
    malware_release_state    text,
    malware_released_by      text,
    malware_released_by_name text,
    malware_released_at      timestamptz,
    blob_copies              text
) LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan AS $fn$
#variable_conflict use_column
BEGIN
    RETURN QUERY
    SELECT i.id, i.repo_id, i.path, i.parent_path, i.kind, i.blob_sha256, i.size, i.media_type,
           i.declared_sha256, i.declared_sha512, i.declared_sha1, i.declared_md5,
           i.explicit_folder, i.generated, i.upstream_url,
           i.created_at, i.modified_at, i.updated_at,
           COALESCE(CASE cp.kind WHEN 'ci_mapping' THEN 'ci' ELSE cp.kind END || ':' || cp.name, '')::text AS created_by_name,
           COALESCE(CASE mp.kind WHEN 'ci_mapping' THEN 'ci' ELSE mp.kind END || ':' || mp.name, '')::text AS modified_by_name,
           b.sha1 AS blob_sha1, b.md5 AS blob_md5, b.sha512 AS blob_sha512, b.content_status AS content_status,
           COALESCE(i.version_id, 0)::bigint AS version_id,
           COALESCE(blk.id::text, '')::text AS block_finding_id,
           COALESCE(blk.advisory_id, '')::text AS block_advisory_id,
           COALESCE(blk.kind, '')::text AS block_kind,
           COALESCE(blk.status, '')::text AS block_status,
           (CASE WHEN p_facts_kind IN ('npm_local', 'npm_remote', 'nuget_local', 'oci_local', 'oci_local_blob', 'deb_local', 'deb_remote') THEN p_facts_kind ELSE '' END)::text AS fact_kind,
           (CASE p_facts_kind
                WHEN 'npm_local' THEN EXISTS (
                    SELECT 1 FROM npm_tombstones t
                     WHERE t.repo_id = i.repo_id AND t.name = p_facts_package AND t.version = p_facts_version)
                WHEN 'nuget_local' THEN EXISTS (
                    SELECT 1 FROM nuget_tombstone t
                     WHERE t.repository_id = i.repo_id AND t.lower_id = p_facts_package AND t.lower_version = p_facts_version)
                WHEN 'oci_local' THEN EXISTS (
                    SELECT 1 FROM oci_tombstones t
                     WHERE t.repo_id = i.repo_id AND t.name = p_facts_package AND t.digest = i.blob_sha256)
                WHEN 'deb_local' THEN EXISTS (
                    SELECT 1 FROM deb_tombstones t
                     WHERE t.repo_id = i.repo_id AND t.path = i.path)
                ELSE false END)::boolean AS fact_tombstoned,
           (p_facts_kind = 'oci_local' AND EXISTS (
                SELECT 1 FROM oci_manifests m
                 WHERE m.repo_id = i.repo_id AND m.name = p_facts_package AND m.digest = i.blob_sha256))::boolean AS fact_oci_manifest,
           (p_facts_kind = 'oci_local_blob' AND (
                NOT EXISTS (SELECT 1 FROM oci_tombstones t WHERE t.repo_id = i.repo_id AND t.name = p_facts_package)
                OR EXISTS (
                    SELECT 1 FROM oci_references r
                     WHERE r.repo_id = i.repo_id AND r.name = p_facts_package AND r.target = i.blob_sha256
                       AND NOT EXISTS (SELECT 1 FROM oci_tombstones t
                                        WHERE t.repo_id = r.repo_id AND t.name = r.name AND t.digest = r.manifest))))::boolean AS fact_oci_blob_served,
           (dbr.size IS NOT NULL)::boolean AS fact_deb_remote_known,
           COALESCE(dbr.sha256, ''::bytea)::bytea AS fact_deb_remote_sha256,
           COALESCE(dbr.size, 0)::bigint AS fact_deb_remote_size,
           COALESCE(dpv.version, dbr.version, '')::text AS fact_deb_remote_version,
           (ngv.listed IS NOT NULL)::boolean AS fact_nuget_stored,
           COALESCE(ngv.listed, false)::boolean AS fact_nuget_listed,
           COALESCE(nf.known, false)::boolean AS fact_npm_known,
           COALESCE(nf.listed, false)::boolean AS fact_npm_listed,
           COALESCE(nf.integrity, '')::text AS fact_npm_integrity,
           COALESCE(nf.shasum, '')::text AS fact_npm_shasum,
           COALESCE(nf.doc_stored, false)::boolean AS fact_npm_doc_stored,
           COALESCE(nf.doc_current, false)::boolean AS fact_npm_doc_current,
           COALESCE(nf.gone_us, 0)::bigint AS fact_npm_gone_us,
           COALESCE(nf.refuse_removed, false)::boolean AS fact_npm_refuse_removed,
           (CASE WHEN p_entry_probe THEN EXISTS (
                SELECT 1 FROM remote_cache_entries e JOIN blobs eb ON eb.sha256 = e.blob_sha256
                 WHERE e.repo_id = i.repo_id AND e.path = i.path AND e.variant = p_entry_variant)
                ELSE false END)::boolean AS entry_stored,
           (ms.sha256 IS NOT NULL)::boolean AS malware_known,
           COALESCE(ms.state, '')::text AS malware_state,
           COALESCE(ms.reason, '')::text AS malware_reason,
           COALESCE(ms.signature, '')::text AS malware_signature,
           COALESCE(ms.part, '')::text AS malware_part,
           COALESCE(ms.exceeded_limit, '')::text AS malware_exceeded_limit,
           COALESCE(ms.limits, '')::text AS malware_limits,
           COALESCE(ms.db_version, '')::text AS malware_db_version,
           ms.db_built_at AS malware_db_built_at,
           ms.scanned_at AS malware_scanned_at,
           ms.first_found_at AS malware_first_found_at,
           COALESCE(ms.due, false)::boolean AS malware_due,
           ms.created_at AS malware_created_at,
           COALESCE(ms.scanner, '')::text AS malware_scanner,
           COALESCE(ms.engine_version, '')::text AS malware_engine_version,
           COALESCE(ms.scanner_instance, '')::text AS malware_scanner_instance,
           COALESCE(ms.model_check, '')::text AS malware_model_check,
           COALESCE(ms.model_format, '')::text AS malware_model_format,
           COALESCE(ms.model_finding, '')::text AS malware_model_finding,
           COALESCE(ms.model_imports, '{}')::text[] AS malware_model_imports,
           ms.rank_base AS malware_rank_base,
           COALESCE(ms.downloads_since, 0)::bigint AS malware_downloads_since,
           COALESCE(ms.requested, '')::text AS malware_requested,
           COALESCE(ms.engine_behind, false)::boolean AS malware_engine_behind,
           (mr.sha256 IS NOT NULL)::boolean AS malware_released,
           COALESCE(mr.reason, '')::text AS malware_release_reason,
           COALESCE(mr.state, '')::text AS malware_release_state,
           COALESCE(mr.released_by::text, '')::text AS malware_released_by,
           COALESCE(CASE mp2.kind WHEN 'ci_mapping' THEN 'ci' ELSE mp2.kind END || ':' || mp2.name, '')::text AS malware_released_by_name,
           mr.released_at AS malware_released_at,
           COALESCE(bc.copies, '[]')::text AS blob_copies
      FROM items i
      LEFT JOIN blobs b ON b.sha256 = i.blob_sha256
      LEFT JOIN LATERAL (
            SELECT jsonb_agg(jsonb_build_object(
                       'connection', c.connection_id, 'objectKey', c.object_key, 'storedSize', c.stored_size,
                       'storageKeyId', COALESCE(c.storage_key_id, ''), 'state', c.state,
                       'verifiedAt', c.verified_at, 'checkedAt', c.checked_at, 'retired', sc.retired_at IS NOT NULL)
                     ORDER BY c.connection_id) AS copies
              FROM blob_copies c
              JOIN storage_connections sc ON sc.id = c.connection_id
             WHERE c.sha256 = i.blob_sha256) AS bc ON true
      LEFT JOIN malware_scan ms ON ms.sha256 = i.blob_sha256
      LEFT JOIN malware_release mr ON mr.sha256 = i.blob_sha256
      LEFT JOIN principal mp2 ON mp2.id = mr.released_by
      LEFT JOIN principal cp ON cp.id = i.created_by
      LEFT JOIN principal mp ON mp.id = i.modified_by
      LEFT JOIN LATERAL (
            SELECT f.id, f.advisory_id, f.kind, f.status
              FROM vuln_finding f
             WHERE p_enforce AND f.version_id = i.version_id
               AND f.status IN ('needs_triage', 'confirmed', 'blocked')
               AND (f.status = 'blocked' OR (f.kind = 'malicious' AND p_block_malicious))
             ORDER BY (f.kind = 'malicious' AND p_block_malicious) DESC, f.severity_rank DESC, f.advisory_id
             LIMIT 1) AS blk ON true
      LEFT JOIN LATERAL (
            SELECT e.sha256, e.size, e.version
              FROM deb_remote_entries e
              JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path
             WHERE p_facts_kind = 'deb_remote' AND e.repo_id = i.repo_id AND e.path = i.path
             ORDER BY x.parsed_at DESC, x.dir, x.path
             LIMIT 1) AS dbr ON true
      LEFT JOIN LATERAL (
            SELECT pv.version
              FROM package_versions pv
             WHERE p_facts_kind = 'deb_remote' AND pv.id = i.version_id) AS dpv ON true
      LEFT JOIN LATERAL (
            SELECT nv.listed
              FROM packages p
              JOIN package_versions pv ON pv.package_id = p.id
              JOIN nuget_version nv ON nv.version_id = pv.id
             WHERE p_facts_kind = 'nuget_local' AND p.repo_id = i.repo_id AND p.name = p_facts_package
               AND pv.version = p_facts_version AND pv.trashed_at IS NULL
             LIMIT 1) AS ngv ON true
      LEFT JOIN LATERAL (
            SELECT (v.version IS NOT NULL) AS known,
                   COALESCE(v.listed, false) AS listed,
                   COALESCE(v.integrity, '') AS integrity,
                   COALESCE(v.shasum, '') AS shasum,
                   (e.repo_id IS NOT NULL) AS doc_stored,
                   COALESCE((extract(epoch FROM e.upstream_gone_at) * 1000000)::bigint, 0) AS gone_us,
                   COALESCE(e.expires_at > clock_timestamp()
                            AND e.validated_at > COALESCE((SELECT (s.value #>> '{}')::timestamptz FROM system_state s WHERE s.key = 'restored_at'), '-infinity'::timestamptz),
                            false) AS doc_current,
                   COALESCE(r.config #>> '{npm,serveRemovedVersions}', '') = 'false' AS refuse_removed
              FROM repositories r
              LEFT JOIN remote_cache_entries e
                     ON e.repo_id = r.id AND e.path = p_facts_package COLLATE "C" AND e.variant = 'full' AND e.kind = 'metadata'
              LEFT JOIN npm_remote_versions v
                     ON v.repo_id = r.id AND v.name = p_facts_package AND v.version = p_facts_version
             WHERE p_facts_kind = 'npm_remote' AND r.id = i.repo_id) AS nf ON true
     WHERE i.repo_id = p_repo_id AND i.path = p_path AND i.trashed_at IS NULL;
END
$fn$;
