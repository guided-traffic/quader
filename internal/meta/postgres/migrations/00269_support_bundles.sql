-- quader:phase expand
--
-- Support bundles (operations-and-observability.md R-OPS-027): the diagnostics of every live replica and of the cluster in one
-- downloadable archive. The request writes the bundle's row, the collection job and a change of the area support in one transaction;
-- expected_parts names one replica/<name> for every replica the registry showed live in it, so a collection job that a drain hands to
-- another worker knows the set too (INV-18). Every replica of the set writes its own part, the job the part cluster; collect_until is
-- the one deadline every replica and the job use, written from support.collect_timeout at the creation. internal/support is the one door
-- to both tables.
--
-- A part is a content-addressed blob (INV-4) referenced from support_bundle_part, which follows the reference rules of R-STOR-003:
-- the column blob_sha256 with its foreign key and index, the guard and the two release triggers, and the id column the update trigger
-- joins old and new rows on. An upsert of a part a released job writes again releases the blob it replaced; deleting or expiring a
-- bundle cascades to its parts, and the release trigger queues their blobs for collection (R-STOR-024). items lists what the part holds,
-- for the manifest and the part list of the API.
--
-- Export class transient (backup-and-restore.md R-BAK-004, tables_support.go): a bundle describes the replicas of one moment and is
-- not restored. The cluster_epoch row of the change area support is seeded here.

CREATE TABLE support_bundle (
    id             uuid        PRIMARY KEY,
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    description    text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
    parameters     jsonb       NOT NULL,
    expected_parts text[]      NOT NULL,
    state          text        NOT NULL DEFAULT 'collecting' CHECK (state IN ('collecting', 'ready', 'partial', 'failed')),
    created_by     uuid        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    collect_until  timestamptz NOT NULL,
    completed_at   timestamptz,
    expires_at     timestamptz NOT NULL
);
CREATE INDEX support_bundle_expires ON support_bundle (expires_at);

CREATE TABLE support_bundle_part (
    id           bigint      GENERATED ALWAYS AS IDENTITY UNIQUE,
    bundle_id    uuid        NOT NULL REFERENCES support_bundle (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (name = 'cluster' OR name ~ '^replica/[^/]{1,253}$'),
    blob_sha256  bytea       NOT NULL REFERENCES blobs (sha256),
    size_bytes   bigint      NOT NULL CHECK (size_bytes > 0),
    items        jsonb       NOT NULL DEFAULT '[]',
    collected_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (bundle_id, name)
);
CREATE INDEX support_bundle_part_blob ON support_bundle_part (blob_sha256);

CREATE TRIGGER support_bundle_part_blob_guard BEFORE INSERT OR UPDATE OF blob_sha256 ON support_bundle_part
    FOR EACH ROW EXECUTE FUNCTION blob_ref_guard();
CREATE TRIGGER support_bundle_part_blob_release_del AFTER DELETE ON support_bundle_part
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release();
CREATE TRIGGER support_bundle_part_blob_release_upd AFTER UPDATE ON support_bundle_part
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release_update();

INSERT INTO cluster_epoch (area) VALUES ('support');
