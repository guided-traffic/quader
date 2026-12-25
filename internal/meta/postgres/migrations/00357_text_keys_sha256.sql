-- quader:phase expand
--
-- Where Quader chose the hash that decides whether two texts are the same, it is SHA-256 (storage.md R-STOR-003, Q-STOR-1381). MD5 has
-- published pairs of short texts with one sum: the second value of such a pair on one key of an item was dropped without an error.
--
-- text_sha256 is for an index: convert_to is only STABLE, since a conversion could be replaced. Quader's database is UTF8 (the preflight),
-- where the conversion changes nothing, so the result depends on the text alone. It calls functions of the system's schemas only, which
-- an index's expression finds.
CREATE FUNCTION text_sha256(text) RETURNS bytea
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT sha256(convert_to($1, 'UTF8'))
$$;

DROP INDEX item_properties_unique;
CREATE UNIQUE INDEX item_properties_unique ON item_properties (item_id, key, text_sha256(value));

-- The key of a row of the audit log (R-OPS-056) and its index, those of 00243 with the first 16 bytes of the SHA-256 in place of the MD5.
DROP INDEX audit_event_row_idx;
DROP FUNCTION audit_row_key(text, text, jsonb, text, uuid, text, uuid, inet);

CREATE FUNCTION audit_row_key(action text, repository text, details jsonb, actor_type text, actor_id uuid, actor_name text,
                              token_id uuid, source_ip inet)
    RETURNS uuid
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT encode(substring(sha256(convert_to(CASE
               WHEN action IN ('artifact.deployed', 'package.published', 'npm.publish') THEN 'upload'
               WHEN action IN ('artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                               'ansible.version.deleted', 'ollama.manifest.deleted') THEN 'delete'
               ELSE action
             END
             || E'\x1f' || COALESCE(repository, '') || E'\x1f' || COALESCE(details ->> 'job', details ->> 'unit') || E'\x1f' || actor_type
             || E'\x1f' || COALESCE(actor_id::text, '') || E'\x1f' || COALESCE(actor_name, '') || E'\x1f'
             || COALESCE(token_id::text, '') || E'\x1f' || COALESCE(host(source_ip), ''), 'UTF8')) FROM 1 FOR 16), 'hex')::uuid
$$;

CREATE INDEX audit_event_row_idx ON audit_event
    (audit_row_key(action, repository, details, actor_type, actor_id, actor_name, token_id, source_ip), occurred_at, id)
    WHERE action IN ('artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'package.published', 'npm.publish',
                     'artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                     'ansible.version.deleted', 'ollama.manifest.deleted', 'authz.write.allowed', 'authz.read.allowed')
      AND (details ->> 'unit') IS NOT NULL;
