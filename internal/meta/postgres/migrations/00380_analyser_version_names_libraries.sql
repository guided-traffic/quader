-- quader:phase expand
--
-- The version of the analyser of the tool grype names every library that makes an analysis (vulnerability-scanning.md Q-VULN-16600), each of
-- which may be a pseudo-version: at most 192 characters wherever a version is kept.
ALTER TABLE vuln_image_sbom
    DROP CONSTRAINT vuln_image_sbom_analyser,
    ADD CONSTRAINT vuln_image_sbom_analyser CHECK (length(analyser) BETWEEN 1 AND 192);
ALTER TABLE vuln_image_scan
    DROP CONSTRAINT vuln_image_scan_tool_version_check,
    ADD CONSTRAINT vuln_image_scan_tool_version_check CHECK (length(tool_version) <= 192);
ALTER TABLE scanner_replica
    DROP CONSTRAINT scanner_replica_tool_version_check,
    ADD CONSTRAINT scanner_replica_tool_version_check CHECK (length(tool_version) BETWEEN 1 AND 192);
