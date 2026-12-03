-- quader:phase expand
--
-- The IDs of the download events a Bastion spooled (bastion.md R-BAS-016, R-BAS-039, Q-BAS-546): a replica gives each event an ID when it
-- spools it, and a spool line can be delivered twice (two replicas without Valkey on a shared bucket, a crash between the rewrite of a
-- partly delivered file and the delete of the old one). The intake inserts the IDs of a batch here before it records anything and
-- records only the events whose ID it inserted. keep_until is the event's time plus bastions.downloads.max_age, when a delivery of it
-- again is dropped as expired anyway; a time ahead of the main installation's counts at most max_age ahead. The intake deletes the rows
-- past it. Data: a restore brings back the audit trail and with it the IDs it recorded.
CREATE TABLE bastion_spooled_event (
    id         uuid        PRIMARY KEY,
    keep_until timestamptz NOT NULL
);
CREATE INDEX bastion_spooled_event_keep_until ON bastion_spooled_event (keep_until);
