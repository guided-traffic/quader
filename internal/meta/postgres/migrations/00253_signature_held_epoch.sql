-- quader:phase expand
--
-- The anchor epoch under which the trust step last followed the held provenances (signatures.md R-SIG-028, R-SIG-084): a provenance
-- invalid by publisher_mismatch alone has no trust row, and the attestations endpoint matches the blocks and reads the switch of
-- sigstore-public when it answers, so the trust step raises the revisions of their local npm packages once per epoch, as it raises those
-- of the provenances whose trust rows it recomputes. 0: never followed.
ALTER TABLE signature_settings ADD COLUMN held_epoch bigint NOT NULL DEFAULT 0 CHECK (held_epoch >= 0);
