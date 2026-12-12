-- quader:phase expand
--
-- The repository a remote's npm version names (signatures.md R-SIG-084): the version entry's `repository` of the stored package document,
-- normalized as a local version's is (an https URL, '' for a member that names no repository so read), written by every fill that
-- replaces the stored document. It is the publisher statement the version's provenance is held to when the remote records its
-- attestations. NULL: the entry names no repository, and the provenance is checked without a statement. A URL is at most 2048 bytes before
-- normalization adds a host.
ALTER TABLE npm_remote_versions ADD COLUMN repository text CHECK (octet_length(repository) <= 4096);
