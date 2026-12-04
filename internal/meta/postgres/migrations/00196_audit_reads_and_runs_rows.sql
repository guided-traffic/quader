-- quader:phase expand
--
-- The audit log joins the allowed reads and the removals of one run of the system as it joins the writes (operations-and-observability.md
-- R-OPS-056, Q-OPS-446): from this step on an allowed read (authz.read.allowed, recorded with authz.audit.reads: all) names its unit
-- (details.unit) as an allowed write does, so the reads of one pull are one row beside its download (H-2269); and a removal that a job of
-- the system made (a retention run, the cleanup of a remote's examined versions, the sweep of a registry) names the job (details.job), so
-- the removals of one run are one row however many packages it removed (H-2343).
--
-- audit_row_key takes the event's details instead of its unit: the part of the key that 00144 took from the unit is the job where the
-- event names one, else the unit. A run's row is then one per repository, act and caller, and two runs of one system actor within a minute
-- are two rows. The act of an allowed read is its action, as an allowed write's is (the CASE's ELSE). The index of 00144 gives way to one
-- over the new key that holds the allowed reads besides; the reads written before name no unit and are not in it.
DROP INDEX audit_event_row_idx;
DROP FUNCTION audit_row_key(text, text, text, text, uuid, text, uuid, inet);

-- The act is the CASE at the key's start: the actions of a push and of a delete each name one act, every other action is its own. It is
-- written into the key's function rather than a function of its own: PostgreSQL builds and maintains an index with a search path of the
-- system's schemas alone, where an unqualified call of another function of this schema is not found.
CREATE FUNCTION audit_row_key(action text, repository text, details jsonb, actor_type text, actor_id uuid, actor_name text,
                              token_id uuid, source_ip inet)
    RETURNS uuid
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT md5(CASE
               WHEN action IN ('artifact.deployed', 'package.published', 'npm.publish') THEN 'upload'
               WHEN action IN ('artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                               'ansible.version.deleted') THEN 'delete'
               ELSE action
             END
             || E'\x1f' || COALESCE(repository, '') || E'\x1f' || COALESCE(details ->> 'job', details ->> 'unit') || E'\x1f' || actor_type
             || E'\x1f' || COALESCE(actor_id::text, '') || E'\x1f' || COALESCE(actor_name, '') || E'\x1f'
             || COALESCE(token_id::text, '') || E'\x1f' || COALESCE(host(source_ip), ''))::uuid
$$;

-- The walk of a row, as in 00144, over the grouped actions with the allowed reads among them.
CREATE INDEX audit_event_row_idx ON audit_event
    (audit_row_key(action, repository, details, actor_type, actor_id, actor_name, token_id, source_ip), occurred_at, id)
    WHERE action IN ('artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'package.published', 'npm.publish',
                     'artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                     'ansible.version.deleted', 'authz.write.allowed', 'authz.read.allowed')
      AND (details ->> 'unit') IS NOT NULL;
