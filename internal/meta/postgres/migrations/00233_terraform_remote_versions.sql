-- quader:phase expand
--
-- The versions of a remote Terraform repository (formats/terraform.md R-TF-016, Q-TF-14): a remote records a version of its upstream in
-- tf_versions once its check passed, a provider's with the key whose signature verified its SHA256SUMS, and the files it stored in
-- tf_files. An upstream that returns no keys (registry.opentofu.org for some providers) has its SHA256SUMS taken as it is, and the
-- version carries no signature: signed_by is NULL for such a provider version. A module version still names no key.
--
-- The check of 00230 required a key for every provider version, so it is replaced. The step only loosens: every row that was valid stays
-- valid. DROP and ADD in one statement keep the table free of a window without a check. The phase rules are off until the first stable
-- release (Q-ARCH-340), as for 00161.

ALTER TABLE tf_versions
    DROP CONSTRAINT tf_versions_check,
    ADD CONSTRAINT tf_versions_signer CHECK (kind = 'provider' OR signed_by IS NULL);
