-- quader:phase expand
--
-- A Bastion's cache hits count as downloads at the main installation (bastion.md R-BAS-140, Q-BAS-561, closing H-2576). Every replica
-- reports about every minute what it served from its cache per repository and content; the intake adds the counts to item_download_stats
-- of the items that hold the content, and notes here when the registration last reported and when it last lost a download it served.
--
-- bastion_served is one row per registration, written by every report: reported_at is the main installation's time of receipt of the last
-- report of any replica; lost_at the main installation's judgement of the latest download a replica served but could not count or report
-- (its own time of that download measured back from the report's time of sending, so a replica's clock that is off moves nothing). The
-- cleanup condition "not downloaded for N days" (storage.md R-STOR-038) reads both: a repository a registration distributes is not judged
-- while the registration's reported_at is older than fifteen minutes (iface.ServedOverdue) or its lost_at lies within the rule's N days.
-- A registration without a row has never reported, so it has served nothing from a cache; a disabled one serves nothing and is left out
-- by the reader. Data: a restore brings the row back with the statistics of its point, and the next report replaces reported_at.
CREATE TABLE bastion_served (
    bastion_id  uuid        PRIMARY KEY REFERENCES bastion (principal_id) ON DELETE CASCADE,
    reported_at timestamptz NOT NULL,
    lost_at     timestamptz NULL
);

-- The IDs of the reports are kept once in bastion_spooled_event (00184) beside the IDs of the spooled events: both are UUIDs a replica
-- made, delivered more than once at most by a resend or a spool line, and kept until bastions.downloads.max_age after their receipt.

-- A run of a cleanup rule notes a repository it did not judge (R-STOR-042): the status skipped, with the reason in the message.
ALTER TABLE cleanup_run_items DROP CONSTRAINT cleanup_run_items_status_check;
ALTER TABLE cleanup_run_items ADD CONSTRAINT cleanup_run_items_status_check
    CHECK (status IN ('selected', 'marked', 'unmarked', 'removed', 'unmatched', 'failed', 'skipped'));
