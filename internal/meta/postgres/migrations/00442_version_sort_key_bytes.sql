-- quader:phase expand
--
-- The sort key of a version has at most 2,600 bytes (versionkey.MaxBytes, api-and-ui.md Q-API-109820), so that every index that holds it
-- beside the package and a digest takes it. Every format bounds its versions so that their keys fit, and the contract's kit holds it to
-- that; a row with a longer key is no version a format stores and goes, with the rows that cascade from it.
DELETE FROM package_versions WHERE octet_length(sort_key) > 2600;
ALTER TABLE package_versions
    DROP CONSTRAINT package_versions_sort_key_check,
    ADD CONSTRAINT package_versions_sort_key_check CHECK (octet_length(sort_key) BETWEEN 1 AND 2600);
