-- quader:phase expand
--
-- The earlier images of a tag (formats/oci.md R-OCI-058, Q-OCI-318): a push that moves a tag of a local repository, and a removal of a
-- tag, record the manifest the tag named, written by the storage hook in the commit's transaction. One row per tag and digest: a tag that
-- returns to a digest and leaves it again renews the row. The key to oci_manifests removes the row with its manifest, so the untagged
-- retention (R-OCI-018) bounds what is kept and no row names a manifest that is gone. No blob column: a row holds nothing against garbage
-- collection. replaced_by is the principal of the push or the removal, NULL for none (a job); like package_versions.created_by it is no
-- key, so a principal that is removed leaves the row.
CREATE TABLE oci_tag_history (
    repo_id     bigint      NOT NULL,
    name        text        COLLATE "C" NOT NULL,
    tag         text        COLLATE "C" NOT NULL CHECK (length(tag) BETWEEN 1 AND 128),
    digest      bytea       NOT NULL,
    replaced_at timestamptz NOT NULL DEFAULT now(),
    replaced_by uuid,
    PRIMARY KEY (repo_id, name, tag, digest),
    FOREIGN KEY (repo_id, name, digest) REFERENCES oci_manifests (repo_id, name, digest) ON DELETE CASCADE
);
-- The version page reads a tag's newest rows; the removal of a manifest finds its rows by the digest.
CREATE INDEX oci_tag_history_newest ON oci_tag_history (repo_id, name, tag, replaced_at DESC);
CREATE INDEX oci_tag_history_manifest ON oci_tag_history (repo_id, name, digest);
