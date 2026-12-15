-- quader:phase expand
--
-- Why a request's examination did not start is a code, which the decider's screen words in the reader's language (remote-curation.md
-- R-CUR-015, Q-CUR-284): guarded, budget, upstreamLimit, blocked, queueFull. The English sentences stored before are cleared, not
-- converted (no data migration before the first stable release); such an entry reads as not examined without a reason.
UPDATE remote_delivery_requests SET examination_refused = NULL WHERE examination_refused IS NOT NULL;
ALTER TABLE remote_delivery_requests DROP CONSTRAINT remote_delivery_requests_examination_refused_check;
ALTER TABLE remote_delivery_requests ADD CONSTRAINT remote_delivery_requests_examination_refused_check
    CHECK (examination_refused IN ('guarded', 'budget', 'upstreamLimit', 'blocked', 'queueFull'));
