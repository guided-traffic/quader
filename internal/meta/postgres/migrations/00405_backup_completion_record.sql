-- quader:phase expand
--
-- A completed backup leaves a record in the revocation journal (R-BAK-014, R-HA-054), which a restore compares the backup's manifest
-- with (R-BAK-020 check 8). For system.backup.completed the function writes a row of revocation_outbox beside the audit row, with the
-- same id and time. The backup login has no other way to that table, so the function builds the entry itself: it takes three values
-- out of the details, checks the form of each and passes nothing else on. The other three events write the audit row alone, and
-- everything else is as in 00084: the four events, their outcomes, the actor system:backup, SECURITY DEFINER.
--
-- CREATE OR REPLACE keeps the owner and the grants of the function and resets its other properties, the fixed search_path among
-- them, so that is set again below.

CREATE OR REPLACE FUNCTION backup_record_event(p_action text, p_outcome text, p_replica text, p_reason text, p_details jsonb) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER AS $$
DECLARE
    event_id    uuid := gen_random_uuid();
    event_at    timestamptz := now();
    backup_id   text := p_details ->> 'backupId';
    snapshot_at text := p_details ->> 'snapshotAt';
    manifest    text := p_details ->> 'manifestSha256';
BEGIN
    IF p_action NOT IN ('system.backup.completed', 'system.backup.failed', 'system.backup.deleted', 'system.backup.target_adopted') THEN
        RAISE EXCEPTION 'backup_record_event writes backup events only, not %', p_action USING ERRCODE = '42501';
    END IF;
    IF p_outcome NOT IN ('success', 'failure') AND NOT (p_outcome = 'warning' AND p_action = 'system.backup.completed') THEN
        RAISE EXCEPTION 'backup_record_event: outcome % is not success or failure, nor warning for system.backup.completed', p_outcome
            USING ERRCODE = '42501';
    END IF;
    IF p_action = 'system.backup.completed' THEN
        -- IS NOT TRUE refuses a missing value as well, for which a match is NULL.
        IF (backup_id ~ '^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{4}$') IS NOT TRUE THEN
            RAISE EXCEPTION 'backup_record_event: backupId of a completed backup is missing or no backup ID' USING ERRCODE = '42501';
        END IF;
        IF (manifest ~ '^[0-9a-f]{64}$') IS NOT TRUE THEN
            RAISE EXCEPTION 'backup_record_event: manifestSha256 of a completed backup is missing or no SHA-256 in lowercase digits'
                USING ERRCODE = '42501';
        END IF;
        IF (snapshot_at ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?Z$') IS NOT TRUE THEN
            RAISE EXCEPTION 'backup_record_event: snapshotAt of a completed backup is missing or no UTC time' USING ERRCODE = '42501';
        END IF;
        BEGIN
            PERFORM snapshot_at::timestamptz;
        EXCEPTION WHEN data_exception THEN
            RAISE EXCEPTION 'backup_record_event: snapshotAt of a completed backup is a day that does not exist' USING ERRCODE = '42501';
        END;
    END IF;
    INSERT INTO audit_event (id, occurred_at, action, category, outcome, actor_type, actor_name, replica, reason, details)
    VALUES (event_id, event_at, p_action, 'system', p_outcome, 'system', 'backup', NULLIF(p_replica, ''), NULLIF(p_reason, ''),
            COALESCE(p_details, '{}'::jsonb));
    IF p_action = 'system.backup.completed' THEN
        INSERT INTO revocation_outbox (id, at, event, entry)
        VALUES (event_id, event_at, p_action,
                jsonb_build_object('backupId', backup_id, 'snapshotAt', snapshot_at, 'manifestSha256', manifest));
    END IF;
END $$;

DO $$
BEGIN
    EXECUTE format('ALTER FUNCTION %I.backup_record_event(text, text, text, text, jsonb) SET search_path = %I, pg_temp',
                   current_schema(), current_schema());
END $$;
