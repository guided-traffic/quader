-- quader:phase expand
--
-- What a stored .vsix says of itself (formats/vsx.md R-VSX-013, R-VSX-030, Q-VSX-85): contents holds the facts of its package.json and its
-- extension.vsixmanifest (the ID as written, the names and texts, the engine, the dependencies), assets the kinds of its documents the
-- archive holds (readme, changelog, license, icon, vsixmanifest). A local repository's answers list the documents a version has and take
-- the extension's facts from its newest version without opening a .vsix; a copy into a local repository writes its rows from them. A
-- remote's stored .vsix has them too.
ALTER TABLE vsx_files ADD COLUMN contents jsonb NOT NULL DEFAULT '{}'
    CHECK (jsonb_typeof(contents) = 'object' AND octet_length(contents::text) <= 2097152);
ALTER TABLE vsx_files ADD COLUMN assets text[] NOT NULL DEFAULT '{}' CHECK (cardinality(assets) <= 16);
