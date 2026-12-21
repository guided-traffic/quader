-- quader:phase expand
--
-- A parse of a Debian remote's index that was cut (a drain, a killed worker) is continued from the cursor of its pending generation
-- (formats/debian.md R-DEB-023, Q-DEB-179). `writer` names who writes the generation: '' once its writer let it go, else the kind of the
-- parse ('job' the job deb-remote-parse, 'pass' a mirror's pass, 'read' a person's read of the index) with a token of the one run
-- ("pass:<token>"). A batch and the swap carry the token, so a run whose generation another run took over writes nothing more. It
-- replaces `job`, whose ID said only whether a job wrote.
--
-- mirror_state counts the indexes the pass in progress reads before it takes names from them (repositories-and-proxy.md R-REPO-056,
-- Q-ARCH-1483): pass_indexes_total is 0 while no pass reads indexes.
ALTER TABLE deb_remote_index_generations DROP COLUMN job;
ALTER TABLE deb_remote_index_generations
    ADD COLUMN writer text COLLATE "C" NOT NULL DEFAULT '' CHECK (writer ~ '^((job|pass|read):[0-9a-f]+)?$');

ALTER TABLE mirror_state
    ADD COLUMN pass_indexes_read  integer NOT NULL DEFAULT 0 CHECK (pass_indexes_read >= 0),
    ADD COLUMN pass_indexes_total integer NOT NULL DEFAULT 0 CHECK (pass_indexes_total >= pass_indexes_read);
