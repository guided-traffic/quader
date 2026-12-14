-- quader:phase expand
--
-- A remote's documentation of a provider version, fetched from its upstream registry (formats/terraform.md R-TF-024, Q-TF-96): the job
-- terraform-provider-docs writes the set of 00236 with source 'registry', page by page, so that a run that ends early keeps what it
-- fetched and the next run goes on from there.
--
-- listed is the number of pages the source names: the archive's pages for a publish, the entries of the upstream's index for a
-- registry set, less the pages the upstream does not serve. A set holds fewer pages than it lists while it is fetched, after its
-- attempts ran out, and when its upstream lists more than the 5,000 pages a set holds (Q-TF-79); the screen says so. A registry set
-- starts with no page, so pages may be 0 there.
--
-- license and license_url are what the upstream says of the licence of the documentation's source: the SPDX identifiers, joined by
-- ", ", and the address of the licence file; both '' for a publish, whose publisher owns what it publishes (Q-TF-95).
ALTER TABLE tf_doc_sets
    DROP CONSTRAINT tf_doc_sets_pages_check,
    ADD COLUMN listed      integer,
    ADD COLUMN license     text NOT NULL DEFAULT '' CHECK (octet_length(license) <= 256),
    ADD COLUMN license_url text NOT NULL DEFAULT '' CHECK (octet_length(license_url) <= 2048);

UPDATE tf_doc_sets SET listed = pages;

ALTER TABLE tf_doc_sets
    ALTER COLUMN listed SET NOT NULL,
    ADD CONSTRAINT tf_doc_sets_pages_check CHECK (pages BETWEEN 0 AND 5000 AND (pages >= 1 OR source = 'registry')),
    ADD CONSTRAINT tf_doc_sets_listed_check CHECK (listed >= pages);
