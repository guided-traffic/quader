-- quader:phase expand
--
-- How long the last build of a RubyGems index took (formats/rubygems.md R-GEMS-020, Q-GEMS-38890): a build that a changed gem asks for
-- starts at the earliest as long after the last one as that one took.
ALTER TABLE rubygems_builds ADD COLUMN took_ms bigint NOT NULL DEFAULT 0 CHECK (took_ms >= 0);
