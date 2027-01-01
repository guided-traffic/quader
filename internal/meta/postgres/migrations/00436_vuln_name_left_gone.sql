-- quader:phase expand
--
-- No statement reads when the advisories of a package changed: advisoriesUpdated of a pub listing is the start of the current hour
-- (formats/pub.md R-PUB-020, Q-PUB-43620). The times of 00420 go, one row per name and the ecosystem's own.
DROP TABLE vuln_name_left;
ALTER TABLE vuln_source_state DROP COLUMN read_anew_at;
