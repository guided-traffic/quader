-- quader:phase expand
--
-- A version of a local NuGet repository can hold several symbol packages: one live and older ones in the trash can (formats/nuget.md
-- R-NUGET-020, Q-NUGET-262). The row of a symbol package belongs to its .snupkg item instead of the version, and the row of an extracted
-- PDB to its symbol package, so each goes to the trash can, comes back and is purged with its own files. Which one is the version's is
-- the item's state: a path holds one live item.
ALTER TABLE nuget_symbol_file ADD COLUMN package_item_id bigint;
UPDATE nuget_symbol_file f SET package_item_id = sp.item_id FROM nuget_symbol_package sp WHERE sp.version_id = f.version_id;
-- With the column go the primary key, the foreign key and the index over it.
ALTER TABLE nuget_symbol_file DROP COLUMN version_id;

ALTER TABLE nuget_symbol_package DROP CONSTRAINT nuget_symbol_package_pkey;
DROP INDEX nuget_symbol_package_item;
DROP INDEX nuget_symbol_package_pending;
ALTER TABLE nuget_symbol_package ADD PRIMARY KEY (item_id);
ALTER TABLE nuget_symbol_package ALTER COLUMN version_id SET NOT NULL;
CREATE INDEX nuget_symbol_package_version ON nuget_symbol_package (version_id);
CREATE INDEX nuget_symbol_package_pending ON nuget_symbol_package (item_id) WHERE indexed_at IS NULL;

ALTER TABLE nuget_symbol_file
    ALTER COLUMN package_item_id SET NOT NULL,
    ADD PRIMARY KEY (repository_id, symbol_key, package_item_id),
    ADD FOREIGN KEY (package_item_id) REFERENCES nuget_symbol_package (item_id) ON DELETE CASCADE;
CREATE INDEX nuget_symbol_file_package ON nuget_symbol_file (package_item_id);
