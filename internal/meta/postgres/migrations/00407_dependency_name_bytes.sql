-- quader:phase expand
--
-- A dependency's name has at most 1,024 bytes, the longest name a package has (api-and-ui.md R-API-086, Q-API-69930), instead of 256
-- characters. The widest row still fits the primary key: a name of 1,024 bytes, a kind of 64 and a range of 256 characters of four bytes,
-- 1,024 + 256 + 1,024 bytes, and about 25 for version_id, provides and the headers are about 2,330 of the 2,704 a B-tree entry may have.
-- An entry of package_dependencies_by_name holds the name alone and is smaller.
ALTER TABLE package_dependencies
    DROP CONSTRAINT package_dependencies_name_check,
    ADD CONSTRAINT package_dependencies_name_check CHECK (octet_length(name) BETWEEN 1 AND 1024);
