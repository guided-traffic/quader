-- quader:phase expand
--
-- A Helm chart's README and values.yaml are kept with the chart's row (formats/oci.md R-OCI-042, Q-OCI-348; formats/helm.md R-HELM-021,
-- Q-HELM-42): read once from the stored archive, at the push or by the data port's job once the archive is stored, so that a version's
-- page reads the row and never inflates the archive. chart_files is the JSON of chartarchive.Docs (the README with its file's name, the
-- values, what was cut, why the archive was not read to its end); NULL while the archive was not read. Each text is at most 64 KiB of the
-- archive's bytes, so the escaped document stays below the CHECK's 1 MiB. The rows stay derived data of the archive's bytes: a copy
-- takes them over, and a chart with the same archive another row of the name read already takes them over at its push.
--
-- oci_manifests.chart_layer is the digest of a Helm chart's content layer (application/vnd.cncf.helm.chart.content.v1.tar+gzip), NULL for
-- every other manifest: the commit of that blob asks whether a chart waits for it, as the commit of a config asks (oci-describe).
ALTER TABLE helm_versions
    ADD COLUMN chart_files jsonb CHECK (chart_files IS NULL OR octet_length(chart_files::text) <= 1048576);

ALTER TABLE oci_manifests
    ADD COLUMN chart_layer bytea CHECK (chart_layer IS NULL OR octet_length(chart_layer) = 32),
    ADD COLUMN chart_files jsonb CHECK (chart_files IS NULL OR octet_length(chart_files::text) <= 1048576);

-- The charts stored before: their content layer is named in the manifest's blobs; the task describe reads them (Q-OCI-349).
UPDATE oci_manifests m
   SET chart_layer = (SELECT decode(substr(x ->> 'digest', 8), 'hex')
                        FROM jsonb_array_elements(m.blobs -> 'layers') x
                       WHERE x ->> 'mediaType' = 'application/vnd.cncf.helm.chart.content.v1.tar+gzip'
                         AND x ->> 'digest' ~ '^sha256:[0-9a-f]{64}$'
                       LIMIT 1)
 WHERE m.blobs -> 'config' ->> 'mediaType' = 'application/vnd.cncf.helm.config.v1+json'
   AND jsonb_typeof(m.blobs -> 'layers') = 'array';

-- The charts whose files are still to be read: the commit of a blob asks whether it is one's content layer, and the task describe walks
-- them. Once read, a row leaves the index.
CREATE INDEX oci_manifests_chart_unread ON oci_manifests (repo_id, name, chart_layer)
    WHERE chart_layer IS NOT NULL AND chart_files IS NULL;

-- The live chart versions whose files are still to be read: the task describe walks them (Q-HELM-42); empty once every archive is read.
CREATE INDEX helm_versions_files_unread ON helm_versions (repo_id, name, version)
    WHERE state = 'live' AND chart_files IS NULL;
