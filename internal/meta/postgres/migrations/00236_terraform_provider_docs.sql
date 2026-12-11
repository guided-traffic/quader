-- quader:phase expand
--
-- The documentation of a Terraform provider version (formats/terraform.md R-TF-023, R-TF-024, Q-TF-78): one set per version and a row
-- per page. A local repository writes the set of the archive a publish carries, in the publish's transaction; a remote will write the
-- set its upstream registry serves for a provider version it filled (R-TF-024, not built). Nothing of a row depends on where the set
-- came from but source. A set goes with its version's row: a version in the trash keeps both, so that a restore brings it back as it was,
-- and the purge of a retired repository of upstream deletes them with tf_versions (00228).
--
-- kind is a category of the public registries' documentation (overview, guides, resources, data-sources, ephemeral-resources,
-- list-resources, actions, functions) and slug the page's name within it, the file name without the provider's prefix and the extension.
-- title, subcategory and description are the front matter's page_title, subcategory and description; body is the Markdown after the
-- front matter, cut at the registries' 500 KB (truncated). ignored counts the files of the source that are no page.
CREATE TABLE tf_doc_sets (
    repo_id  bigint      NOT NULL,
    name     text        COLLATE "C" NOT NULL,
    version  text        COLLATE "C" NOT NULL,
    source   text        NOT NULL CHECK (source IN ('publish', 'registry')),
    pages    integer     NOT NULL CHECK (pages BETWEEN 1 AND 5000),
    ignored  integer     NOT NULL DEFAULT 0 CHECK (ignored >= 0),
    built_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name, version),
    FOREIGN KEY (repo_id, name, version) REFERENCES tf_versions (repo_id, name, version) ON DELETE CASCADE
);

CREATE TABLE tf_doc_pages (
    repo_id     bigint  NOT NULL,
    name        text    COLLATE "C" NOT NULL,
    version     text    COLLATE "C" NOT NULL,
    kind        text    NOT NULL CHECK (kind IN ('overview', 'guides', 'resources', 'data-sources', 'ephemeral-resources',
                                                 'list-resources', 'actions', 'functions')),
    slug        text    COLLATE "C" NOT NULL CHECK (slug ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$'),
    title       text    NOT NULL DEFAULT '' CHECK (octet_length(title) <= 512),
    subcategory text    NOT NULL DEFAULT '' CHECK (octet_length(subcategory) <= 256),
    description text    NOT NULL DEFAULT '' CHECK (octet_length(description) <= 4096),
    body        text    NOT NULL CHECK (octet_length(body) <= 500000),
    truncated   boolean NOT NULL DEFAULT false,
    PRIMARY KEY (repo_id, name, version, kind, slug),
    FOREIGN KEY (repo_id, name, version) REFERENCES tf_doc_sets (repo_id, name, version) ON DELETE CASCADE
);
