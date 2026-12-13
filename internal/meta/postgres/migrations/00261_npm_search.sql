-- quader:phase expand
--
-- npm's search (formats/npm.md R-NPM-037, ADR-488): what `GET -/v1/search` matches of a local package and of a remote's stored document,
-- the folded words of the name, the keywords and the description of the version the latest tag names, Quader's fold (R-HA-013,
-- Q-HA-511), so the database compares bytes it is given and folds nothing.
--
-- search_vector is the full text: the name's words at weight A, the keywords' at B, the description's at C. search_scope is the folded
-- scope of a scoped name ('' for an unscoped one), which `scope:` compares; search_keywords the folded keywords, each whole, which
-- `keywords:` compares.
--
-- A local package's columns are written by every write of its dist-tags (NPMSetTags' caller, internal/formatdata/npm), in that
-- transaction: the publish, the unpublish, the tag writes, a restore and a replay. search_vector NULL is a package whose words were not
-- written yet; `quader migrate` fills them (internal/app/text_folds.go). A remote's columns are written with the record of the stored
-- document (ApplyFill); search_hit is what a hit shows of it (the version latest names, its description, keywords, date, publisher, the
-- maintainers), NULL for a document recorded before this step, which is found once a fill records it again.

ALTER TABLE npm_packages
    ADD COLUMN search_vector   tsvector,
    ADD COLUMN search_scope    text   NOT NULL DEFAULT '',
    ADD COLUMN search_keywords text[] NOT NULL DEFAULT '{}';

CREATE INDEX npm_packages_search ON npm_packages USING gin (search_vector);

ALTER TABLE npm_remote_packages
    ADD COLUMN search_vector   tsvector NOT NULL DEFAULT ''::tsvector,
    ADD COLUMN search_scope    text     NOT NULL DEFAULT '',
    ADD COLUMN search_keywords text[]   NOT NULL DEFAULT '{}',
    ADD COLUMN search_hit      jsonb;

CREATE INDEX npm_remote_packages_search ON npm_remote_packages USING gin (search_vector);
