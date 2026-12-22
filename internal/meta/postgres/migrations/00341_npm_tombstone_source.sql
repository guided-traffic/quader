-- quader:phase expand
--
-- A restore's replay sets an npm tombstone as the unpublish or the move it repeats set it (formats/npm.md R-NPM-047, Q-NPM-134), and the
-- version's files lie in the trash can. The source `journal`, and the entry it named for `quader admin npm reinstate`, go with that
-- command.
ALTER TABLE npm_tombstones DROP COLUMN journal_entry;
UPDATE npm_tombstones SET source = 'unpublish' WHERE source = 'journal';
ALTER TABLE npm_tombstones
    DROP CONSTRAINT npm_tombstones_source_check,
    ADD CONSTRAINT npm_tombstones_source_check CHECK (source IN ('unpublish', 'move'));
