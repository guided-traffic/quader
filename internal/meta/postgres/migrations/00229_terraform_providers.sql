-- quader:phase expand
--
-- The provider versions and the signing keys of the Terraform format's local repositories (formats/terraform.md R-TF-006 to R-TF-008).
--
-- tf_signing_keys holds the OpenPGP key a local repository signs the SHA256SUMS of its provider versions with: one key per repository,
-- generated in the transaction that creates it (R-REPO-009, Q-REPO-520), RSA 3072 bits (Q-TF-9). private_key is sealed with the
-- stored-secret key ring (R-ARCH-021, registered in internal/secrets with the row key id), so a sealed key copied to another row does not
-- open. key_created is the key's own creation time, one hour before the creating transaction, so that every signature made with it is
-- later than the key on a client whose clock trails the database by less than that. The states next and retired are the rotation's
-- (R-TF-021); until it is built every key is primary. A retired key keeps its public half: a restored version names it.
CREATE TABLE tf_signing_keys (
    id          uuid        PRIMARY KEY,
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    fingerprint text        NOT NULL CHECK (fingerprint ~ '^[0-9A-F]{40}$'),
    algorithm   smallint    NOT NULL CHECK (algorithm = 1),
    bits        integer     NOT NULL CHECK (bits BETWEEN 2048 AND 16384),
    key_created timestamptz NOT NULL,
    state       text        NOT NULL CHECK (state IN ('primary', 'next', 'retired')),
    public_key  text        NOT NULL CHECK (octet_length(public_key) <= 65536),
    private_key text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  uuid,
    CHECK ((state = 'retired') = (private_key IS NULL))
);
CREATE UNIQUE INDEX tf_signing_keys_primary ON tf_signing_keys (repo_id) WHERE state = 'primary';
CREATE UNIQUE INDEX tf_signing_keys_fpr ON tf_signing_keys (repo_id, fingerprint);

-- A provider version records the protocols its manifest names and the fingerprint of the key that signed its SHA256SUMS; a module has
-- neither. A file of a provider version records the h1: hash Terraform writes into .terraform.lock.hcl (a zip only). The file of a
-- publisher's upload is named below "publisher/", so its SHA256SUMS and Quader's are two rows.
ALTER TABLE tf_versions
    ADD COLUMN protocols text[] NOT NULL DEFAULT '{}' CHECK (cardinality(protocols) <= 16),
    ADD COLUMN signed_by text CHECK (signed_by ~ '^[0-9A-F]{40}$'),
    ADD CHECK ((kind = 'provider') = (signed_by IS NOT NULL));

ALTER TABLE tf_files
    ADD COLUMN h1 text CHECK (h1 ~ '^h1:[A-Za-z0-9+/]{43}=$');
