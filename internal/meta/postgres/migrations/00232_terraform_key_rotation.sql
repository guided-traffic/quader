-- quader:phase expand
--
-- The rotation of a local Terraform repository's signing key (formats/terraform.md R-TF-021, Q-TF-55, Q-TF-56).
--
-- A repository holds at most one next key beside its primary. A key records whether Quader generated it or an administrator imported
-- it, when it was promoted and when and by whom it was retired; a retired key keeps its public half (the CHECK of 00230), because a
-- version signed by it alone is still served with it.
CREATE UNIQUE INDEX tf_signing_keys_next ON tf_signing_keys (repo_id) WHERE state = 'next';

ALTER TABLE tf_signing_keys
    ADD COLUMN origin      text NOT NULL DEFAULT 'generated' CHECK (origin IN ('generated', 'imported')),
    ADD COLUMN promoted_at timestamptz,
    ADD COLUMN retired_at  timestamptz,
    ADD COLUMN retired_by  uuid,
    ADD CHECK ((state = 'retired') = (retired_at IS NOT NULL));

-- tf_signatures holds the signatures of a provider version's SHA256SUMS that the publish did not store as the version's file: those of
-- the next key, made by the publish during a rotation, by the job terraform-resign and by the reindex, and those of the primary key that
-- a version signed by a key retired since has got. The SHA256SUMS they sign is the version's stored one; the file the publish stored
-- (its signature, by tf_versions.signed_by) stays as it is. The download answer names the primary key with its signature from here when
-- there is one, else the key of the publish (Q-TF-55). A row goes with its version's row and with its key; a promotion deletes the rows
-- of every key but the new primary.
CREATE TABLE tf_signatures (
    repo_id     bigint      NOT NULL,
    name        text        COLLATE "C" NOT NULL,
    version     text        COLLATE "C" NOT NULL,
    fingerprint text        NOT NULL CHECK (fingerprint ~ '^[0-9A-F]{40}$'),
    signature   bytea       NOT NULL CHECK (octet_length(signature) BETWEEN 1 AND 4096),
    signed_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name, version, fingerprint),
    FOREIGN KEY (repo_id, name, version) REFERENCES tf_versions (repo_id, name, version) ON DELETE CASCADE,
    FOREIGN KEY (repo_id, fingerprint) REFERENCES tf_signing_keys (repo_id, fingerprint) ON DELETE CASCADE
);

-- The signatures of one key, for the promotion's count and its deletion.
CREATE INDEX tf_signatures_by_key ON tf_signatures (repo_id, fingerprint);
