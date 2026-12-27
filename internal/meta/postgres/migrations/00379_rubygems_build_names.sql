-- quader:phase expand
--
-- The member each name of a virtual RubyGems repository's built index was taken from (formats/rubygems.md R-GEMS-019, Q-GEMS-19941):
-- info/<name>, the .rz and the .gem files of the name come from the member its versions line was made from. The job rubygems-index
-- writes the rows with the build's row in one transaction, the names whose member changed alone. A name is spelled as its versions line
-- spells it. Transient like the build (R-BAK-004): the rows go with it, and the next build writes them.
CREATE TABLE rubygems_build_names (
    repo_id   bigint NOT NULL REFERENCES rubygems_builds (repo_id) ON DELETE CASCADE,
    name      text   COLLATE "C" NOT NULL,
    member_id bigint NOT NULL,
    PRIMARY KEY (repo_id, name)
);
