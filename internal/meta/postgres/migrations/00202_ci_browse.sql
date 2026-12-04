-- quader:phase expand
--
-- The pipeline picker (ci-federation.md R-CI-038, api-and-ui.md R-UI-281):
--
--   - ci_issuers.browse_provider names the provider connection (R-CI-037) whose accounts browse the issuer's CI system in the
--     mapping editor. A connection removed from the values leaves the issuer without one.
--   - ci_mappings.labels are the picker's display texts of the values its pins compare (a repository's or a tenant's ID → its
--     path), shown beside the ID in the lists and never evaluated (Q-CI-84): at most 16 entries, a key and a text of at most 256
--     characters each.
ALTER TABLE ci_issuers
    ADD COLUMN browse_provider text REFERENCES ci_provider_connections (name) ON DELETE SET NULL;

CREATE FUNCTION ci_labels_bounded(labels jsonb) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_typeof(labels) = 'object'
       AND (SELECT count(*) FROM jsonb_object_keys(labels)) <= 16
       AND NOT EXISTS (SELECT 1 FROM jsonb_each(labels) e
                        WHERE length(e.key) NOT BETWEEN 1 AND 256 OR jsonb_typeof(e.value) <> 'string'
                           OR length(e.value #>> '{}') NOT BETWEEN 1 AND 256)
$$;

ALTER TABLE ci_mappings
    ADD COLUMN labels jsonb NOT NULL DEFAULT '{}' CHECK (ci_labels_bounded(labels));
