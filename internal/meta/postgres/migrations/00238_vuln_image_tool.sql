-- quader:phase expand
--
-- One tool scans the container images of an installation, Grype or Trivy (vulnerability-scanning.md R-VULN-057, Q-VULN-350). A scan row
-- and a stored analysis carry the tool that made them: the analysis is the tool's own document, which the other tool's detection does not
-- read, and the job moves every row of another tool to the one in use, pending, so that a change of the tool scans every image again with
-- the new one while the findings stay until its detection replaces them (Q-VULN-351). The rows there are Trivy's, the only tool before.
-- The source row of Grype's database is the source grype, ecosystem OCI, as Trivy's is (Q-VULN-354); vuln_source_state takes any source.

ALTER TABLE vuln_image_scan ADD COLUMN tool text NOT NULL DEFAULT 'trivy' CHECK (tool IN ('trivy', 'grype'));
ALTER TABLE vuln_image_scan ALTER COLUMN tool DROP DEFAULT;

ALTER TABLE vuln_image_sbom ADD COLUMN tool text NOT NULL DEFAULT 'trivy' CHECK (tool IN ('trivy', 'grype'));
ALTER TABLE vuln_image_sbom ALTER COLUMN tool DROP DEFAULT;
ALTER TABLE vuln_image_sbom DROP CONSTRAINT vuln_image_sbom_pkey;
ALTER TABLE vuln_image_sbom ADD PRIMARY KEY (digest, tool);

-- A scanner of Grype reports itself as the kind grype, with its database by the 64 hexadecimal digits of the archive's digest and the
-- build time Grype's import read (R-OPS-048).
ALTER TABLE scanner_replica DROP CONSTRAINT scanner_replica_kind_check;
ALTER TABLE scanner_replica ADD CONSTRAINT scanner_replica_kind_check CHECK (kind IN ('trivy', 'grype', 'clamav', 'freshclam'));
ALTER TABLE scanner_replica DROP CONSTRAINT scanner_replica_db_version_kind;
ALTER TABLE scanner_replica ADD CONSTRAINT scanner_replica_db_version_kind
    CHECK (kind IN ('clamav', 'freshclam') OR (kind IN ('trivy', 'grype') AND (db_version IS NULL OR db_version ~ '^[0-9a-f]{64}$')));
ALTER TABLE scanner_replica DROP CONSTRAINT scanner_replica_db_built_at_kind;
ALTER TABLE scanner_replica ADD CONSTRAINT scanner_replica_db_built_at_kind
    CHECK (db_built_at IS NULL OR (kind IN ('freshclam', 'trivy', 'grype') AND db_version IS NOT NULL));

-- The exemption of the cleanups (storage.md R-STOR-045, Q-VULN-190) is the database in use of the installation's tool, Grype's archive or
-- Trivy's layer (R-VULN-057): the function reads the row of either source. The row of the tool not in use keeps its last database from the
-- cleanups too, which is one archive at most and the one a change back to that tool starts from.
CREATE OR REPLACE FUNCTION vuln_image_database_in_use(sha256 bytea) RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE AS $$
    SELECT EXISTS (SELECT 1 FROM vuln_source_state s
                   WHERE s.source IN ('grype', 'trivy') AND s.ecosystem = 'OCI' AND s.archive_sha256 = sha256)
$$;
