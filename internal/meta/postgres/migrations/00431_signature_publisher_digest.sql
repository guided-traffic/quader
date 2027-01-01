-- quader:phase expand
--
-- A signature is one row per object, part, subject and publisher statement (signatures.md R-SIG-003, Q-SIG-457). The key holds the
-- SHA-256 of the statement's text, so it has one length whatever the statement's (Q-SIG-110100). The text is the one PostgreSQL writes of
-- the stored jsonb, which depends on the value alone and reads back to it; text_sha256 (00357) is STRICT, so a signature without a
-- statement stays NULL here and one row. Rows that differ under the constraint differ in their text, so the index meets no duplicate.
ALTER TABLE signatures DROP CONSTRAINT signatures_object_part_subject_publisher_key;
CREATE UNIQUE INDEX signatures_object_part_subject_publisher ON signatures
    (object_sha256, part, subject_sha256, subject_name, text_sha256(publisher::text)) NULLS NOT DISTINCT;
