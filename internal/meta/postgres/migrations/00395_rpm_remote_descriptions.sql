-- quader:phase expand
--
-- What the version screens show of a package file a remote rpm repository cached (formats/rpm.md R-RPM-026, Q-RPM-43190): a row per file,
-- written by the job rpm-remote-describe from the header of the stored file. sha256 names the bytes that were read: a row of other bytes
-- than the item holds describes nothing. reader is the version of the reader (rpm.DescribeReader): a raised one reads the file again.
-- primary_xml and other_xml are its entries of primary and other, one zstd frame each, as rpm_packages holds a local file's; both are NULL
-- for a file whose header Quader does not read, which is so read once. It carries no blob reference (storage.md R-STOR-003 rule 1); the
-- item does. The repository is reached through the item, which cascades from it: the table needs no statement in the purge of a retired
-- repository.
CREATE TABLE rpm_remote_descriptions (
    item_id     bigint  PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id     bigint  NOT NULL,
    sha256      bytea   NOT NULL CHECK (octet_length(sha256) = 32),
    reader      integer NOT NULL CHECK (reader >= 1),
    arch        text    COLLATE "C" NOT NULL CHECK (length(arch) <= 255),
    source      boolean NOT NULL,
    primary_xml bytea,
    other_xml   bytea,
    CHECK ((primary_xml IS NULL) = (other_xml IS NULL))
);
