-- quader:phase expand
--
-- A Bastion's usage report is counted once (bastion.md Q-BAS-30161, usage-and-limits.md R-LIM-045). A replica numbers the parts of its
-- usage within the stream of its process, sends one after the other, and sends a part again when no answer came; the intake holds the
-- last number it took of each stream and takes only a higher one. One row per start of a replica, kept until
-- bastions.downloads.max_age after its last report, when the rows of a part sent again are too old to be stored. Transient, as the usage
-- it guards: a restore brings neither back.
CREATE TABLE bastion_usage_report (
    bastion_id  uuid        NOT NULL REFERENCES bastion (principal_id) ON DELETE CASCADE,
    stream      uuid        NOT NULL,
    sequence    bigint      NOT NULL CHECK (sequence > 0),
    reported_at timestamptz NOT NULL,
    PRIMARY KEY (bastion_id, stream)
);
