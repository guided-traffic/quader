-- Queries of the Bastion registrations on the main installation (R-BAS-004, R-BAS-005; the statements of work
-- package 1, docs/developer/bastion.md). A registration is a principal of the kind 'bastion' plus the row of
-- the table bastion (00032); the principal row itself is written by the identity statements
-- (IdentityInsertPrincipal with kind 'bastion', IdentitySetPrincipalStatus, IdentityDeletePrincipal), the
-- tokens by IdentityInsertToken and the revocation statements, so that the Bastion token follows the same
-- storage, validation and revocation bound as every token (R-AUTH-022, R-AUTH-023, R-AUTH-029). This file holds
-- what is specific to registrations. Identifiers travel as text and are cast here, an optional value is the
-- empty string, and statements that return at most one row are :many (the pattern of identity.sql).

-- name: BastionInsert :exec
-- The subtype row of a registration whose principal row was just inserted. The kind guard (AI001) refuses a
-- principal of another kind; the name rule is the principal check principal_bastion_name.
INSERT INTO bastion (principal_id, description, egress)
VALUES (sqlc.arg(id)::text::uuid, sqlc.arg(description)::text, sqlc.arg(egress)::text[]::cidr[]);

-- name: BastionGet :many
-- A registration by name. revision is the ETag (R-API-012) and revision_at when it was raised last, NULL for not known; disabled is the way an administrator disabled it, soft or hard, and
-- disabled_at since when, empty and NULL while it works (R-BAS-133, 00158); handover is the switch of the
-- handover per blob (R-BAS-071, 00110); egress the networks the Bastion connects from (R-BAS-017, 00145), each in the text form of
-- cidr, which always names the prefix length; gui, docs, hide_repositories and the limits_* members the rest of its configuration
-- (R-BAS-093, 00147; R-BAS-131, 00157);
-- declared_at the mark of a registration the configuration declares (R-BAS-127, 00148), NULL otherwise; catalogue_* the builder's last
-- outcome for its public catalogue, read from the state the builder keeps (R-BAS-104, 00146): whether one is held, why it stopped, and
-- the times of its last run and of the last run that changed it.
SELECT p.id::text AS id, p.name, coalesce(b.disabled, '')::text AS disabled, b.disabled_at, p.created_at, p.revision, p.revision_at, b.description, b.handover,
       b.egress::text[] AS egress, b.gui, b.docs, b.hide_repositories, b.limits_mode, b.limits_preset, b.limits_flood, b.limits_slots,
       b.limits_throughput, b.limits_ceiling, b.declared_at, (s.bastion_id IS NOT NULL)::boolean AS catalogue_held,
       coalesce(s.stopped, '')::text AS catalogue_stopped, s.checked_at AS catalogue_checked_at, s.built_at AS catalogue_built_at
  FROM principal p JOIN bastion b ON b.principal_id = p.id
  LEFT JOIN bastion_catalogue_state s ON s.bastion_id = p.id
 WHERE p.kind = 'bastion' AND p.name = sqlc.arg(name)::text;

-- name: BastionLock :many
-- The registration by name, locking the principal row: an update or a delete compares If-Match with the
-- revision in the transaction that writes.
SELECT p.id::text AS id, p.name, coalesce(b.disabled, '')::text AS disabled, p.revision,
       (b.declared_at IS NOT NULL)::boolean AS declared, coalesce(b.declared_token::text, '')::text AS declared_token
  FROM principal p JOIN bastion b ON b.principal_id = p.id
 WHERE p.kind = 'bastion' AND p.name = sqlc.arg(name)::text
   FOR UPDATE OF p;

-- name: BastionList :many
-- Keyset order by name; there are at most bastions.max_registrations of them, so the caller may pass an empty
-- after and a generous max_rows. The members are BastionGet's.
SELECT p.id::text AS id, p.name, coalesce(b.disabled, '')::text AS disabled, b.disabled_at, p.created_at, p.revision, p.revision_at, b.description, b.handover,
       b.egress::text[] AS egress, b.gui, b.docs, b.hide_repositories, b.limits_mode, b.limits_preset, b.limits_flood, b.limits_slots,
       b.limits_throughput, b.limits_ceiling, b.declared_at, (s.bastion_id IS NOT NULL)::boolean AS catalogue_held,
       coalesce(s.stopped, '')::text AS catalogue_stopped, s.checked_at AS catalogue_checked_at, s.built_at AS catalogue_built_at
  FROM principal p JOIN bastion b ON b.principal_id = p.id
  LEFT JOIN bastion_catalogue_state s ON s.bastion_id = p.id
 WHERE p.kind = 'bastion' AND p.name > sqlc.arg(after)::text
 ORDER BY p.name
 LIMIT sqlc.arg(max_rows)::int;

-- name: BastionCount :one
-- The registrations that exist, for bastions.max_registrations (R-BAS-004).
SELECT count(*) FROM principal WHERE kind = 'bastion';

-- name: BastionUpdateDescription :exec
UPDATE bastion SET description = sqlc.arg(description)::text WHERE principal_id = sqlc.arg(id)::text::uuid;

-- name: BastionSetHandover :many
-- Switch the handover per blob of a registration on or off (R-BAS-071). No row when the member already is the one asked for.
UPDATE bastion SET handover = sqlc.arg(handover)::boolean
 WHERE principal_id = sqlc.arg(id)::text::uuid AND handover <> sqlc.arg(handover)::boolean
RETURNING principal_id::text AS id;

-- name: BastionSetEgress :many
-- Replace the networks a registration's Bastion connects from (R-BAS-017, R-UI-243); the service validated and ordered them. No row
-- when the list already is the one asked for.
UPDATE bastion SET egress = sqlc.arg(egress)::text[]::cidr[]
 WHERE principal_id = sqlc.arg(id)::text::uuid AND egress IS DISTINCT FROM sqlc.arg(egress)::text[]::cidr[]
RETURNING principal_id::text AS id;

-- name: BastionSnapshot :many
-- What every replica's snapshot of the registrations holds (internal/bastionmain/snapshot.go): the switch of the handover per blob
-- (R-BAS-071), the networks the Bastion connects from (R-BAS-017) and the configuration the handshake sends (R-BAS-093) of each
-- registration, with its revision, when that was raised last (NULL for long ago) and the rules of its place (R-LIM-043), each rule's
-- profile figures as the API names them, in one statement, so that the revision and the rules it reads are of one moment (Q-BAS-320). At most bastions.max_registrations rows, read
-- at the start, on a change of the area bastion_handover, bastion_egress, bastion_configuration or limits and once a minute; never by a
-- request.
SELECT b.principal_id::text AS id, p.name, p.revision, p.revision_at, b.handover, b.egress::text[] AS egress, b.gui, b.docs, b.hide_repositories,
       coalesce(b.disabled, '')::text AS disabled, b.limits_mode, b.limits_preset, b.limits_flood, b.limits_slots, b.limits_throughput, b.limits_ceiling,
       COALESCE((SELECT jsonb_agg(jsonb_build_object(
                    'id', a.id::text, 'whoKind', a.who_kind, 'whoRef', a.who_ref, 'profile', lp.key, 'overrides', a.overrides,
                    'builtin', a.builtin,
                    'figures', jsonb_build_object(
                        'requestsPerSecond', lp.requests_per_second, 'requestsBurst', lp.requests_burst,
                        'requestsPerHour', lp.requests_per_hour, 'cachedBytesPerSecond', lp.cached_bytes_per_second,
                        'cachedBytesPerHour', lp.cached_bytes_per_hour, 'uncachedBytesPerSecond', lp.uncached_bytes_per_second,
                        'uncachedBytesPerHour', lp.uncached_bytes_per_hour, 'upstreamRequestsPerHour', lp.upstream_requests_per_hour,
                        'parallelTransfers', lp.parallel_transfers, 'bytesPerDay', lp.bytes_per_day, 'refusedPerHour', lp.refused_per_hour))
                    ORDER BY a.id)
                   FROM limit_assignment a JOIN limit_profile lp ON lp.id = a.profile_id
                  WHERE a.bastion_id = b.principal_id), '[]'::jsonb)::jsonb AS rules
  FROM bastion b JOIN principal p ON p.id = b.principal_id
 WHERE p.kind = 'bastion'
 ORDER BY b.principal_id;

-- name: BastionPlaceRules :many
-- The rules of one registration's place (R-LIM-043) as the snapshot reads them, for the registration's own document and for an update
-- that derives its preset (R-LIM-046).
SELECT a.id::text AS id, a.who_kind, a.who_ref, lp.key AS profile, a.overrides, a.builtin,
       jsonb_build_object(
           'requestsPerSecond', lp.requests_per_second, 'requestsBurst', lp.requests_burst,
           'requestsPerHour', lp.requests_per_hour, 'cachedBytesPerSecond', lp.cached_bytes_per_second,
           'cachedBytesPerHour', lp.cached_bytes_per_hour, 'uncachedBytesPerSecond', lp.uncached_bytes_per_second,
           'uncachedBytesPerHour', lp.uncached_bytes_per_hour, 'upstreamRequestsPerHour', lp.upstream_requests_per_hour,
           'parallelTransfers', lp.parallel_transfers, 'bytesPerDay', lp.bytes_per_day, 'refusedPerHour', lp.refused_per_hour)::jsonb AS figures
  FROM limit_assignment a JOIN limit_profile lp ON lp.id = a.profile_id
 WHERE a.bastion_id = sqlc.arg(id)::text::uuid
 ORDER BY a.id;

-- name: BastionPlaceRulesOfAll :many
-- The kind rules of every registration's place, for the list of registrations and the preset each reads (R-LIM-046).
SELECT a.bastion_id::text AS bastion_id, a.who_ref, lp.key AS profile, a.overrides
  FROM limit_assignment a JOIN limit_profile lp ON lp.id = a.profile_id
 WHERE a.bastion_id IS NOT NULL AND a.who_kind = 'every'
 ORDER BY a.bastion_id, a.who_ref;

-- name: BastionSetConfiguration :many
-- Replace the switches gui, docs and hide_repositories and the limits of a registration (R-BAS-093, R-BAS-131); the service validated
-- the members as a Bastion does. No row when nothing differs.
UPDATE bastion SET gui = sqlc.arg(gui)::boolean, docs = sqlc.arg(docs)::boolean,
       hide_repositories = sqlc.arg(hide_repositories)::boolean, limits_mode = sqlc.arg(limits_mode)::text,
       limits_preset = sqlc.arg(limits_preset)::text, limits_flood = sqlc.arg(limits_flood)::text::jsonb,
       limits_slots = sqlc.arg(limits_slots)::text::jsonb, limits_throughput = sqlc.arg(limits_throughput)::text::jsonb,
       limits_ceiling = sqlc.arg(limits_ceiling)::text::jsonb
 WHERE principal_id = sqlc.arg(id)::text::uuid
   AND (gui, docs, hide_repositories, limits_mode, limits_preset, limits_flood, limits_slots, limits_throughput, limits_ceiling)
       IS DISTINCT FROM
       (sqlc.arg(gui)::boolean, sqlc.arg(docs)::boolean, sqlc.arg(hide_repositories)::boolean, sqlc.arg(limits_mode)::text,
        sqlc.arg(limits_preset)::text, sqlc.arg(limits_flood)::text::jsonb, sqlc.arg(limits_slots)::text::jsonb,
        sqlc.arg(limits_throughput)::text::jsonb, sqlc.arg(limits_ceiling)::text::jsonb)
RETURNING principal_id::text AS id;

-- name: BastionKindRulesInsert :exec
-- The five kind rules of a new registration's place (R-LIM-046), built-in at their place: who_refs[i] takes the profile profiles[i].
INSERT INTO limit_assignment (id, place_kind, bastion_id, who_kind, who_ref, profile_id, capped, builtin, note, created_by, updated_by)
SELECT gen_random_uuid(), 'bastion', sqlc.arg(id)::text::uuid, 'every', r.who, p.id, false, true, r.note,
       NULLIF(sqlc.arg(actor)::text, '')::uuid, NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM (SELECT unnest(sqlc.arg(who_refs)::text[]) AS who, unnest(sqlc.arg(profiles)::text[]) AS profile,
               unnest(sqlc.arg(notes)::text[]) AS note) r
  JOIN limit_profile p ON p.key = r.profile;

-- name: BastionKindRulesApply :many
-- A preset's kind rules (R-LIM-046): who_refs[i] takes the profile profiles[i] without overrides. A rule that already is the one
-- asked for is not written; the rules written are returned, so the caller records and announces only a change.
UPDATE limit_assignment a
   SET profile_id = p.id, overrides = '{}'::jsonb, version = a.version + 1, updated_at = now(),
       updated_by = NULLIF(sqlc.arg(actor)::text, '')::uuid
  FROM (SELECT unnest(sqlc.arg(who_refs)::text[]) AS who, unnest(sqlc.arg(profiles)::text[]) AS profile) r
  JOIN limit_profile p ON p.key = r.profile
 WHERE a.bastion_id = sqlc.arg(id)::text::uuid AND a.who_kind = 'every' AND a.who_ref = r.who
   AND (a.profile_id <> p.id OR a.overrides <> '{}'::jsonb)
RETURNING a.id::text AS id, a.who_ref;

-- name: BastionEgressRemove :many
-- The journal's replay of bastion.updated (R-BAS-017, R-HA-054): the networks the entry removed leave the registration's list again,
-- the others keep their order. No row when none of them is listed or the registration is not in the database.
UPDATE bastion SET egress = ARRAY(
         SELECT e FROM unnest(egress) WITH ORDINALITY AS t(e, n)
          WHERE e <> ALL (sqlc.arg(removed)::text[]::cidr[]) ORDER BY n)::cidr[]
 WHERE principal_id = sqlc.arg(id)::text::uuid AND egress && sqlc.arg(removed)::text[]::cidr[]
RETURNING principal_id::text AS id;

-- name: BastionHandoverOff :many
-- The journal's replay of bastion.handover.disabled (R-BAS-071, R-HA-054): the member off for the registration of the entry. No row
-- when it is off already or the registration is not in the database.
UPDATE bastion SET handover = false
 WHERE principal_id = sqlc.arg(id)::text::uuid AND handover
RETURNING principal_id::text AS id;

-- name: BastionSetDisabled :many
-- Disable a registration soft or hard, or enable it with the empty way (R-BAS-133): the way and the time it was set, which a change from
-- soft to hard sets again, since the replicas confirm the new way. The principal and its tokens are not touched. No row when the way
-- already is the one asked for.
UPDATE bastion
   SET disabled = NULLIF(sqlc.arg(disabled)::text, ''),
       disabled_at = CASE WHEN sqlc.arg(disabled)::text = '' THEN NULL ELSE now() END
 WHERE principal_id = sqlc.arg(id)::text::uuid AND disabled IS DISTINCT FROM NULLIF(sqlc.arg(disabled)::text, '')
RETURNING principal_id::text AS id;

-- name: BastionReplayDisable :many
-- The journal's replay of bastion.disabled and bastion.deleted (R-BAS-133, R-HA-054): the registration of the entry disabled in the
-- entry's way, never more lightly than it is: a hard disable stays hard. No row when it is disabled that way or harder already, or the
-- registration is not in the database.
UPDATE bastion
   SET disabled = sqlc.arg(disabled)::text, disabled_at = now()
 WHERE principal_id = sqlc.arg(id)::text::uuid
   AND (disabled IS NULL OR (disabled = 'soft' AND sqlc.arg(disabled)::text = 'hard'))
RETURNING principal_id::text AS id;

-- name: BastionCountActiveTokens :one
-- The unrevoked, unexpired tokens of a registration, against auth.tokens.max_active_per_principal.bst
-- (R-BAS-004). Taken under BastionLock, so two issuances cannot both pass the limit.
SELECT count(*) FROM api_token
 WHERE principal_id = sqlc.arg(id)::text::uuid AND type = 'bst'
   AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- name: BastionListTokens :many
-- The tokens of a registration for the registration's document (R-BAS-004, R-BAS-007): ID, hint, expiry,
-- creation and last use. Revoked tokens are listed only when include_revoked is set. Newest first.
SELECT t.id::text AS id, t.hint, t.description, t.created_at, t.expires_at, t.revoked_at, t.last_used_at,
       coalesce(host(t.last_used_addr), '')::text AS last_used_addr,
       coalesce(t.expires_at IS NOT NULL AND t.expires_at <= now(), false)::boolean AS expired,
       EXISTS (SELECT 1 FROM bastion b WHERE b.declared_token = t.id)::boolean AS declared
  FROM api_token t
 WHERE t.principal_id = sqlc.arg(id)::text::uuid AND t.type = 'bst'
   AND (sqlc.arg(include_revoked)::boolean OR t.revoked_at IS NULL)
 ORDER BY t.id DESC;

-- name: BastionListTokensOfAll :many
-- The same for the list of registrations: one read for all of them.
SELECT t.principal_id::text AS bastion_id, t.id::text AS id, t.hint, t.description, t.created_at, t.expires_at,
       t.last_used_at, coalesce(t.expires_at IS NOT NULL AND t.expires_at <= now(), false)::boolean AS expired,
       EXISTS (SELECT 1 FROM bastion b WHERE b.declared_token = t.id)::boolean AS declared
  FROM api_token t
 WHERE t.type = 'bst' AND t.revoked_at IS NULL
 ORDER BY t.principal_id, t.id DESC;

-- name: BastionTokenOwner :many
-- The registration a token belongs to, for the revocation of one token by ID (R-BAS-004): no row when the
-- token is not a Bastion token of that registration. declared says it is the token the registration's configuration declares
-- (R-BAS-127), which the API does not revoke: the values file rules it (Q-BAS-517).
SELECT t.id::text AS id, t.principal_id::text AS bastion_id, t.revoked_at,
       EXISTS (SELECT 1 FROM bastion b WHERE b.declared_token = t.id)::boolean AS declared
  FROM api_token t JOIN principal p ON p.id = t.principal_id
 WHERE t.id = sqlc.arg(id)::text::uuid AND t.type = 'bst' AND p.kind = 'bastion' AND p.name = sqlc.arg(name)::text;

-- name: BastionTokenBySecret :many
-- The lookup of the Bastion authenticator (internal/bastionmain.TokenAuthenticator): one indexed read by the
-- secret hash, joined with the registration; a row of another type is never returned here. rejection_due says
-- whether token.rejected is due for this token (at most once an hour, as for every token, R-AUTH-023 step 4); declared whether it
-- is the token its registration's configuration declares (R-BAS-127), the one Bastion token that may have no expiry.
SELECT t.id::text AS token_id, t.principal_id::text AS bastion_id, p.name, t.expires_at, coalesce(t.expires_at IS NOT NULL AND t.expires_at <= now(), false)::boolean AS expired,
       (t.revoked_at IS NOT NULL)::boolean AS revoked, t.hint,
       coalesce(t.rejection_logged_at IS NULL OR t.rejection_logged_at < now() - interval '1 hour', true)::boolean AS rejection_due,
       coalesce(b.declared_token = t.id, false)::boolean AS declared
  FROM api_token t JOIN principal p ON p.id = t.principal_id JOIN bastion b ON b.principal_id = p.id
 WHERE t.secret_sha256 = sqlc.arg(secret_sha256)::bytea AND t.type = 'bst' AND p.kind = 'bastion';

-- name: BastionDeletedTokensKeep :exec
-- Before a registration is deleted: its tokens stay known as revoked in bastion_deleted_token (00373, Q-BAS-15533), each with the time
-- it ended, from which its retention counts. The value of a token kept already, declared a second time since, takes the newer token's
-- row.
INSERT INTO bastion_deleted_token AS d (token_id, secret_sha256, hint, bastion_id, bastion_name, ended_at, rejection_logged_at)
SELECT t.id, t.secret_sha256, t.hint, p.id, p.name, least(coalesce(t.revoked_at, now()), coalesce(t.expires_at, 'infinity'::timestamptz)),
       t.rejection_logged_at
  FROM api_token t JOIN principal p ON p.id = t.principal_id
 WHERE p.id = sqlc.arg(bastion_id)::text::uuid AND p.kind = 'bastion' AND t.type = 'bst'
ON CONFLICT (secret_sha256) DO UPDATE
   SET token_id = excluded.token_id, hint = excluded.hint, bastion_id = excluded.bastion_id, bastion_name = excluded.bastion_name,
       ended_at = excluded.ended_at, rejection_logged_at = excluded.rejection_logged_at;

-- name: BastionDeletedTokenBySecret :many
-- The token of a deleted registration with the hash, for the rejection's log alone; asked only when BastionTokenBySecret finds no row.
SELECT token_id::text AS token_id, hint, bastion_name,
       coalesce(rejection_logged_at IS NULL OR rejection_logged_at < now() - interval '1 hour', true)::boolean AS rejection_due
  FROM bastion_deleted_token
 WHERE secret_sha256 = sqlc.arg(secret_sha256)::bytea;

-- name: BastionDeletedTokenMarkRejectionLogged :many
-- IdentityMarkRejectionLogged for a token of a deleted registration: a row when token.rejected is due, at most once an hour.
UPDATE bastion_deleted_token SET rejection_logged_at = now()
 WHERE token_id = sqlc.arg(id)::text::uuid AND (rejection_logged_at IS NULL OR rejection_logged_at < now() - interval '1 hour')
RETURNING token_id::text AS id;

-- name: BastionDeletedTokenPrune :one
-- The retention of the tokens of deleted registrations, as IdentityDeleteExpiredTokens' of the others.
WITH d AS (
    DELETE FROM bastion_deleted_token WHERE token_id IN (
        SELECT token_id FROM bastion_deleted_token
         WHERE ended_at < now() - make_interval(secs => sqlc.arg(retention_secs)::float8)
         ORDER BY token_id LIMIT sqlc.arg(max_rows)::int)
    RETURNING 1)
SELECT count(*) FROM d;

-- name: BastionDeclaredList :many
-- The registrations the configuration declares (R-BAS-127) with the hash of their declared token, for the run of quader migrate that
-- applies bastions.declared: the ones it no longer declares lose the mark and their token. Taken under the configuration lock.
SELECT p.id::text AS id, p.name, coalesce(b.declared_token::text, '')::text AS declared_token,
       coalesce(t.secret_sha256, ''::bytea)::bytea AS declared_sha256, (t.revoked_at IS NOT NULL)::boolean AS declared_revoked
  FROM principal p JOIN bastion b ON b.principal_id = p.id LEFT JOIN api_token t ON t.id = b.declared_token
 WHERE p.kind = 'bastion' AND b.declared_at IS NOT NULL
 ORDER BY p.name;

-- name: BastionSetDeclared :many
-- Set the mark of a registration the configuration declares, keeping the time of its first declaration, or clear it with its token
-- pointer (R-BAS-127). No row when the mark already is the one asked for.
UPDATE bastion
   SET declared_at = CASE WHEN sqlc.arg(declared)::boolean THEN coalesce(declared_at, now()) END,
       declared_token = CASE WHEN sqlc.arg(declared)::boolean THEN declared_token END
 WHERE principal_id = sqlc.arg(id)::text::uuid AND (declared_at IS NOT NULL) <> sqlc.arg(declared)::boolean
RETURNING principal_id::text AS id;

-- name: BastionSetDeclaredToken :exec
-- Point a declared registration at the token its configuration declares (R-BAS-127), or at none.
UPDATE bastion SET declared_token = NULLIF(sqlc.arg(token_id)::text, '')::uuid WHERE principal_id = sqlc.arg(id)::text::uuid;

-- name: BastionTokenByHash :many
-- A token whose value has the hash, whatever its state: quader migrate takes a value the configuration declares that is a token of the
-- registration as the declared token, valid again when it was revoked or had expired, and refuses one of another principal (R-BAS-127,
-- Q-AUTHZ-235). At most one row (secret_sha256 is unique).
SELECT t.id::text AS id, t.principal_id::text AS principal_id, t.type, (t.revoked_at IS NOT NULL)::boolean AS revoked,
       coalesce(t.expires_at IS NOT NULL AND t.expires_at <= now(), false)::boolean AS expired, coalesce(p.name, '')::text AS owner_name
  FROM api_token t LEFT JOIN principal p ON p.id = t.principal_id
 WHERE t.secret_sha256 = sqlc.arg(secret_sha256)::bytea;

-- name: BastionTokenDeclare :exec
-- A token of the registration whose value the configuration declares becomes the declared token: it no longer expires, its lifetime
-- is its declaration's, and the row is the configuration's (created_via configuration, which the check api_token_check requires of a
-- Bastion token without an expiry; token.created keeps how it was issued) (R-BAS-127, Q-BAS-466). A revocation is lifted: a value the
-- values file writes back is valid again, the values file ruling what it declares (Q-AUTHZ-235).
UPDATE api_token SET expires_at = NULL, created_via = 'configuration', revoked_at = NULL, revoked_by = NULL, revocation_reason = NULL
 WHERE id = sqlc.arg(id)::text::uuid AND type = 'bst';
