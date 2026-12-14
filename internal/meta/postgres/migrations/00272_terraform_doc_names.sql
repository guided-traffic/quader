-- quader:phase expand
-- quader:no-transaction
--
-- The package search finds a Terraform provider version by the name a configuration writes a resource or a data source of its
-- documentation by (api-and-ui.md R-API-029, formats/terraform.md Q-TF-82): <type>_<slug>, or the slug that carries the prefix itself.
-- The statement asks for the few slugs a text can end in, so the index is the pages' slug, partial to the two kinds the search reads,
-- and the primary key (repo_id, name, version, kind, slug) cannot answer it without reading every page of the repositories. Built beside
-- the table without blocking writes.
CREATE INDEX CONCURRENTLY IF NOT EXISTS tf_doc_pages_names ON tf_doc_pages (slug) WHERE kind IN ('resources', 'data-sources');
