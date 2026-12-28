-- quader:phase expand
--
-- Why a remote's root did not take the upstream's newest metadata, for the list of its roots (formats/rpm.md R-RPM-017): beside the
-- sentence, the code of the refusal and the keys the refused signature names, each a fingerprint or a key ID. A row refused before has
-- neither until the next request of its root records the refusal again.
ALTER TABLE rpm_remote_roots
    ADD COLUMN refusal_code text   NOT NULL DEFAULT '' CHECK (length(refusal_code) <= 64),
    ADD COLUMN refused_keys text[] NOT NULL DEFAULT '{}' CHECK (cardinality(refused_keys) <= 8);
