-- quader:phase expand
--
-- A claim's pattern has at most 1,024 bytes, as every pattern has (repositories-and-proxy.md R-REPO-023, Q-REPO-746): the automatic
-- claim of a first publish is the whole name, and Go module paths, VS Code extension IDs and Maven names may pass the 256 characters
-- allowed before. The owners of a reservation follow by their foreign key. A row of 256 characters has at most 1,024 bytes.
ALTER TABLE namespace_claims DROP CONSTRAINT namespace_claims_pattern_check;
ALTER TABLE namespace_claims ADD CONSTRAINT namespace_claims_pattern_check CHECK (octet_length(pattern) BETWEEN 1 AND 1024);
