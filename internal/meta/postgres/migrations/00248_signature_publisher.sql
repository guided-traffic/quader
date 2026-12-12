-- quader:phase expand
--
-- A publisher statement holds a Sigstore attestation to its publisher (signatures.md R-SIG-080, Q-SIG-450, Q-SIG-454, Q-SIG-457): the
-- scheme pep740 (a PEP 740 attestation object, converted into a Sigstore bundle for the check), and the statement a format hands with a
-- signature (PyPI's provenance `publisher`, npm's version `repository`) on the signature's row. The statement decides the verdict, so it
-- is part of what makes a row: the same attestation under two statements (a local upload's CI job and a remote's upstream) is two rows,
-- each held to its own. The store keeps at most 4 KiB of compact JSON (internal/formathost); jsonb's text form adds a space after each
-- colon and comma, so the bound here is twice that.

ALTER TABLE signature_objects DROP CONSTRAINT signature_objects_scheme_check;
ALTER TABLE signature_objects ADD CONSTRAINT signature_objects_scheme_check
    CHECK (scheme IN ('sigstore-bundle', 'cosign-legacy', 'notation-jws', 'notation-cose', 'nuget-cms', 'openpgp', 'npm-registry',
                      'public-key', 'pep740', 'unknown'));

ALTER TABLE signatures ADD COLUMN publisher jsonb NULL
    CHECK (jsonb_typeof(publisher) = 'object' AND octet_length(publisher::text) <= 8192);

ALTER TABLE signatures DROP CONSTRAINT signatures_object_sha256_part_subject_sha256_subject_name_key;
ALTER TABLE signatures ADD CONSTRAINT signatures_object_part_subject_publisher_key
    UNIQUE NULLS NOT DISTINCT (object_sha256, part, subject_sha256, subject_name, publisher);
