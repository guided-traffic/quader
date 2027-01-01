-- quader:phase expand
--
-- remote_url is the address of the repository (remote.url, as its configuration holds it) the upstream was asked at for a stored metadata
-- document (repositories-and-proxy.md R-REPO-027, Q-REPO-206370). Under another address of the repository, and for a row without one, the
-- document counts as expired and is asked for whole. Null for an artifact, whose entry has no period.
ALTER TABLE remote_cache_entries
    ADD COLUMN remote_url text NULL,
    -- gone_remote_url is the address that answered 404 or 410 for the document, of which upstream_gone_at is the time. The mark counts under
    -- that address of the repository alone; remote_url stays the one the stored copy came from.
    ADD COLUMN gone_remote_url text NULL;

-- remote_url is the address of the repository the document that named upstream_url was asked at (R-REPO-043). Under another one, and for a
-- row without one, the address counts as not recorded.
ALTER TABLE remote_url_map
    ADD COLUMN remote_url text NULL;

-- remote_url is the address of the repository the facts of a role were read at (formats/ansible.md Q-ANS-30180). A role's number is its
-- upstream's own, so under another address of the repository, and for a row without one, the facts count as outdated.
ALTER TABLE ansible_roles
    ADD COLUMN remote_url text NULL;

-- The item lookup: the function of 00427, in which the document of a remote npm repository is current, and is gone, only by an answer of the
-- address the repository has.
CREATE OR REPLACE FUNCTION live_item(p_repo_id bigint, p_path text, p_enforce boolean, p_block_malicious boolean, p_facts_kind text,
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
    upstream_public          boolean,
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
    fact_deb_remote_known    boolean,
    fact_deb_remote_sha256   bytea,
    fact_deb_remote_size     bigint,
    fact_deb_remote_package  text,
    fact_deb_remote_version  text,
    fact_rpm_remote_listed   boolean,
    fact_rpm_remote_checksum_type text,
    fact_rpm_remote_checksum bytea,
    fact_rpm_remote_package  text,
    fact_rpm_remote_version  text,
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
    malware_model_by_name    text,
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
DECLARE
    v_blob    bytea;
    v_version bigint;
    v_item    bigint;
BEGIN
    SELECT i.id, i.repo_id, i.path, i.parent_path, i.kind, i.blob_sha256, i.size, i.media_type,
           i.declared_sha256, i.declared_sha512, i.declared_sha1, i.declared_md5,
           i.explicit_folder, i.generated, i.upstream_url, i.upstream_public,
           i.created_at, i.modified_at, i.updated_at,
           COALESCE(CASE cp.kind WHEN 'ci_mapping' THEN 'ci' ELSE cp.kind END || ':' || cp.name, ''),
           COALESCE(CASE mp.kind WHEN 'ci_mapping' THEN 'ci' ELSE mp.kind END || ':' || mp.name, ''),
           b.sha1, b.md5, b.sha512, b.content_status,
           COALESCE(i.version_id, 0), i.version_id,
           (ms.sha256 IS NOT NULL),
           COALESCE(ms.state, ''), COALESCE(ms.reason, ''), COALESCE(ms.signature, ''), COALESCE(ms.part, ''),
           COALESCE(ms.exceeded_limit, ''), COALESCE(ms.limits, ''), COALESCE(ms.db_version, ''),
           ms.db_built_at, ms.scanned_at, ms.first_found_at, COALESCE(ms.due, false), ms.created_at,
           COALESCE(ms.scanner, ''), COALESCE(ms.engine_version, ''), COALESCE(ms.scanner_instance, ''),
           COALESCE(ms.model_check, ''), COALESCE(ms.model_format, ''), COALESCE(ms.model_finding, ''),
           COALESCE(ms.model_imports, '{}'), COALESCE(ms.model_by_name, ''), ms.rank_base, COALESCE(ms.downloads_since, 0), COALESCE(ms.requested, ''),
           COALESCE(ms.engine_behind, false),
           (mr.sha256 IS NOT NULL), COALESCE(mr.reason, ''), COALESCE(mr.state, ''), COALESCE(mr.released_by::text, ''),
           COALESCE(CASE mp2.kind WHEN 'ci_mapping' THEN 'ci' ELSE mp2.kind END || ':' || mp2.name, ''),
           mr.released_at,
           COALESCE(bc.copies, '[]')
      INTO id, repo_id, path, parent_path, kind, blob_sha256, size, media_type,
           declared_sha256, declared_sha512, declared_sha1, declared_md5,
           explicit_folder, generated, upstream_url, upstream_public,
           created_at, modified_at, updated_at,
           created_by_name, modified_by_name,
           blob_sha1, blob_md5, blob_sha512, content_status,
           version_id, v_version,
           malware_known,
           malware_state, malware_reason, malware_signature, malware_part,
           malware_exceeded_limit, malware_limits, malware_db_version,
           malware_db_built_at, malware_scanned_at, malware_first_found_at, malware_due, malware_created_at,
           malware_scanner, malware_engine_version, malware_scanner_instance,
           malware_model_check, malware_model_format, malware_model_finding,
           malware_model_imports, malware_model_by_name, malware_rank_base, malware_downloads_since, malware_requested,
           malware_engine_behind,
           malware_released, malware_release_reason, malware_release_state, malware_released_by,
           malware_released_by_name,
           malware_released_at,
           blob_copies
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
     WHERE i.repo_id = p_repo_id AND i.path = p_path AND i.trashed_at IS NULL;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    v_blob := blob_sha256;
    v_item := id;

    block_finding_id := ''; block_advisory_id := ''; block_kind := ''; block_status := '';
    IF p_enforce AND v_version IS NOT NULL THEN
        SELECT f.id::text, f.advisory_id, f.kind, f.status
          INTO block_finding_id, block_advisory_id, block_kind, block_status
          FROM vuln_finding f
         WHERE f.version_id = v_version
           AND f.status IN ('needs_triage', 'confirmed', 'blocked')
           AND (f.status = 'blocked' OR (f.kind = 'malicious' AND p_block_malicious))
         ORDER BY (f.kind = 'malicious' AND p_block_malicious) DESC, f.severity_rank DESC, f.advisory_id
         LIMIT 1;
        IF NOT FOUND THEN
            block_finding_id := ''; block_advisory_id := ''; block_kind := ''; block_status := '';
        END IF;
    END IF;

    entry_stored := false;
    IF p_entry_probe THEN
        entry_stored := EXISTS (
            SELECT 1 FROM remote_cache_entries e JOIN blobs eb ON eb.sha256 = e.blob_sha256
             WHERE e.repo_id = p_repo_id AND e.path = p_path AND e.variant = p_entry_variant);
    END IF;

    fact_kind := '';
    fact_tombstoned := false; fact_oci_manifest := false;
    fact_deb_remote_known := false; fact_deb_remote_sha256 := ''::bytea; fact_deb_remote_size := 0;
    fact_deb_remote_package := ''; fact_deb_remote_version := '';
    fact_rpm_remote_listed := false; fact_rpm_remote_checksum_type := ''; fact_rpm_remote_checksum := ''::bytea;
    fact_rpm_remote_package := ''; fact_rpm_remote_version := '';
    fact_nuget_stored := false; fact_nuget_listed := false;
    fact_npm_known := false; fact_npm_listed := false; fact_npm_integrity := ''; fact_npm_shasum := '';
    fact_npm_doc_stored := false; fact_npm_doc_current := false; fact_npm_gone_us := 0; fact_npm_refuse_removed := false;
    CASE p_facts_kind
    WHEN 'npm_local' THEN
        fact_kind := p_facts_kind;
        fact_tombstoned := EXISTS (
            SELECT 1 FROM npm_tombstones t
             WHERE t.repo_id = p_repo_id AND t.name = p_facts_package AND t.version = p_facts_version);
    WHEN 'nuget_local' THEN
        fact_kind := p_facts_kind;
        fact_tombstoned := EXISTS (
            SELECT 1 FROM nuget_tombstone t
             WHERE t.repository_id = p_repo_id AND t.lower_id = p_facts_package AND t.lower_version = p_facts_version);
        SELECT true, nv.listed INTO fact_nuget_stored, fact_nuget_listed
          FROM packages p
          JOIN package_versions pv ON pv.package_id = p.id
          JOIN nuget_version nv ON nv.version_id = pv.id
         WHERE p.repo_id = p_repo_id AND p.name = p_facts_package
           AND pv.version = p_facts_version AND pv.trashed_at IS NULL
         LIMIT 1;
        IF NOT FOUND THEN
            fact_nuget_stored := false; fact_nuget_listed := false;
        END IF;
    WHEN 'oci_local' THEN
        fact_kind := p_facts_kind;
        fact_oci_manifest := EXISTS (
            SELECT 1 FROM oci_manifests m
             WHERE m.repo_id = p_repo_id AND m.name = p_facts_package AND m.digest = v_blob);
    WHEN 'index_unit' THEN
        fact_kind := p_facts_kind;
        fact_tombstoned := EXISTS (
            SELECT 1 FROM index_holds h WHERE h.repo_id = p_repo_id AND h.unit = p_facts_package);
    WHEN 'deb_remote' THEN
        fact_kind := p_facts_kind;
        SELECT true, e.sha256, e.size, CASE WHEN e.architecture = 'source' THEN '' ELSE e.package END, e.version
          INTO fact_deb_remote_known, fact_deb_remote_sha256, fact_deb_remote_size, fact_deb_remote_package, fact_deb_remote_version
          FROM deb_remote_entries e
          JOIN deb_remote_indexes x ON x.repo_id = e.repo_id AND x.dir = e.dir AND x.path = e.index_path AND x.generation = e.generation
         WHERE e.repo_id = p_repo_id AND e.path = p_path
         ORDER BY x.parsed_at DESC, x.dir, x.path
         LIMIT 1;
        IF NOT FOUND THEN
            fact_deb_remote_known := false; fact_deb_remote_sha256 := ''::bytea; fact_deb_remote_size := 0;
            fact_deb_remote_package := ''; fact_deb_remote_version := '';
        ELSIF fact_deb_remote_sha256 IS DISTINCT FROM v_blob THEN
            fact_deb_remote_package := ''; fact_deb_remote_version := '';
        END IF;
        IF v_version IS NOT NULL THEN
            SELECT p.name, pv.version INTO fact_deb_remote_package, fact_deb_remote_version
              FROM package_versions pv JOIN packages p ON p.id = pv.package_id
             WHERE pv.id = v_version;
        END IF;
    WHEN 'rpm_remote' THEN
        fact_kind := p_facts_kind;
        SELECT true, r.checksum_type, r.checksum, r.name, r.evr
          INTO fact_rpm_remote_listed, fact_rpm_remote_checksum_type, fact_rpm_remote_checksum, fact_rpm_remote_package, fact_rpm_remote_version
          FROM rpm_remote_packages r
         WHERE r.repo_id = p_repo_id AND r.path = p_path
         ORDER BY r.root
         LIMIT 1;
        IF NOT FOUND THEN
            fact_rpm_remote_listed := false; fact_rpm_remote_checksum_type := ''; fact_rpm_remote_checksum := ''::bytea;
            fact_rpm_remote_package := ''; fact_rpm_remote_version := '';
        ELSIF fact_rpm_remote_checksum IS DISTINCT FROM
              (CASE fact_rpm_remote_checksum_type WHEN 'sha512' THEN blob_sha512 WHEN 'sha1' THEN blob_sha1 ELSE v_blob END) THEN
            fact_rpm_remote_package := ''; fact_rpm_remote_version := '';
        END IF;
        -- A file marked rpm.unread has the version its name says, which decides nothing.
        IF v_version IS NOT NULL
           AND NOT EXISTS (SELECT 1 FROM item_properties ip WHERE ip.item_id = v_item AND ip.key = 'rpm.unread') THEN
            SELECT p.name, pv.version INTO fact_rpm_remote_package, fact_rpm_remote_version
              FROM package_versions pv JOIN packages p ON p.id = pv.package_id
             WHERE pv.id = v_version;
        END IF;
    WHEN 'npm_remote' THEN
        fact_kind := p_facts_kind;
        SELECT (v.version IS NOT NULL),
               COALESCE(v.listed, false),
               COALESCE(v.integrity, ''),
               COALESCE(v.shasum, ''),
               (e.repo_id IS NOT NULL),
               COALESCE((extract(epoch FROM CASE WHEN e.gone_remote_url = r.config #>> '{remote,url}' THEN e.upstream_gone_at END) * 1000000)::bigint, 0),
               COALESCE(e.expires_at > clock_timestamp()
                        AND e.remote_url = r.config #>> '{remote,url}'
                        AND e.validated_at > COALESCE((SELECT (s.value #>> '{}')::timestamptz FROM system_state s WHERE s.key = 'restored_at'), '-infinity'::timestamptz),
                        false),
               COALESCE(r.config #>> '{npm,serveRemovedVersions}', '') = 'false'
          INTO fact_npm_known, fact_npm_listed, fact_npm_integrity, fact_npm_shasum,
               fact_npm_doc_stored, fact_npm_gone_us, fact_npm_doc_current, fact_npm_refuse_removed
          FROM repositories r
          LEFT JOIN remote_cache_entries e
                 ON e.repo_id = r.id AND e.path = p_facts_package COLLATE "C" AND e.variant = 'full' AND e.kind = 'metadata'
          LEFT JOIN npm_remote_versions v
                 ON v.repo_id = r.id AND v.name = p_facts_package AND v.version = p_facts_version
         WHERE r.id = p_repo_id;
        IF NOT FOUND THEN
            fact_npm_known := false; fact_npm_listed := false; fact_npm_integrity := ''; fact_npm_shasum := '';
            fact_npm_doc_stored := false; fact_npm_gone_us := 0; fact_npm_doc_current := false; fact_npm_refuse_removed := false;
        END IF;
    ELSE
        NULL;
    END CASE;
    RETURN NEXT;
END
$fn$;
