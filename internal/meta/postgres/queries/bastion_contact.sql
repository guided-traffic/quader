-- Queries of the last contact of a Bastion replica (R-BAS-010, R-BAS-007; work package 2 writes, work package
-- 1 reads). The table bastion_contact (00032) holds one row per registration and replica.

-- name: BastionContactUpsert :one
-- Record the contact of a replica from the handshake, at most once a minute per replica: the row is written
-- when it is new, when its last write is a minute old, when a reported value differs, or when it came with another
-- token: the card says from the row which replicas use which token (R-BAS-006). written says whether a row was
-- written; changed says whether a reported value differs from the stored row (or there was none), which is the
-- condition of the asynchronous event bastion.contact (R-BAS-010); another token is no reported value, since the
-- token's own events tell it. edge_limit is the edge figure the replica reports ('' for none) and catalogue_kept whether
-- its catalogue survives a restart (NULL for none, R-BAS-093, 00147).
-- base_url_moved says whether the replica reports a base URL that none of the registration's replicas reported within the last 24
-- hours: a new deployment, or one back after a day's silence (R-BAS-135). Such a contact starts the builder of the public catalogue,
-- whose base URL is the lexically first listed one among the base URLs heard within 24 hours (BastionRecentBaseURLs, Q-BAS-524), so a new
-- deployment may move it (R-BAS-105, Q-BAS-499). It is false for a contact that reports none, for a new replica of a deployment that is
-- already heard, and for a pair of deployments whose replicas take turns, which would otherwise start a run at each of their writes.
-- deployments_before and deployments_after are the registration's live deployments (BastionLiveDeployments) before and after this
-- contact: after counts this replica's base URL in place of its old row. after above before is a deployment that joined, a base URL
-- without a contact within the window (R-BAS-138, Q-BAS-540); it is equal for a repeat, a new replica of a live deployment and a
-- replica that moved to another base URL alone. first_contact_at is set by the insert alone, so it stays the replica's first contact; the
-- goodbye and the confirmation of a disable are the status statement's and never touched here (R-BAS-133). While the registration lists
-- the networks its Bastion connects from (egress), a contact from any other address is written and shown but counts as no deployment,
-- before or after, and brings no base URL (Q-BAS-15531). It does not replace the row of a replica heard from a listed network within the
-- window: nothing is written then, and held says so.
WITH place AS (
    SELECT b.egress, (cardinality(b.egress) = 0
                      OR coalesce(NULLIF(sqlc.arg(client_address)::text, '')::inet <<= ANY (b.egress), false)) AS listed
      FROM bastion b
     WHERE b.principal_id = sqlc.arg(bastion_id)::text::uuid
), old AS (
    SELECT c.client_address, c.release, c.interface_version, c.base_url, c.edge_limit, c.catalogue_kept,
           (NOT p.listed AND c.contact_at > now() - make_interval(secs => sqlc.arg(window_secs)::float8)
            AND coalesce(c.client_address <<= ANY (p.egress), false)) AS held
      FROM bastion_contact c, place p
     WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid AND c.replica = sqlc.arg(replica)::text
), heard AS (
    SELECT DISTINCT c.base_url
      FROM bastion_contact c, place p
     WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid AND c.base_url <> '' AND c.contact_at > now() - interval '24 hours'
       AND (cardinality(p.egress) = 0 OR c.client_address <<= ANY (p.egress))
), live AS (
    SELECT c.replica, c.base_url
      FROM bastion_contact c, place p
     WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid AND c.base_url <> ''
       AND c.contact_at > now() - make_interval(secs => sqlc.arg(window_secs)::float8)
       AND (cardinality(p.egress) = 0 OR c.client_address <<= ANY (p.egress))
), live_after AS (
    SELECT base_url FROM live WHERE replica <> sqlc.arg(replica)::text OR EXISTS (SELECT 1 FROM old WHERE held)
    UNION
    SELECT sqlc.arg(base_url)::text FROM place p WHERE p.listed AND sqlc.arg(base_url)::text <> ''
), up AS (
    INSERT INTO bastion_contact AS c (bastion_id, replica, contact_at, client_address, release, interface_version, base_url, token_id,
                                      edge_limit, catalogue_kept, first_contact_at)
    VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(replica)::text, now(), NULLIF(sqlc.arg(client_address)::text, '')::inet,
            sqlc.arg(release)::text, sqlc.arg(interface_version)::int, sqlc.arg(base_url)::text,
            NULLIF(sqlc.arg(token_id)::text, '')::uuid, sqlc.arg(edge_limit)::text,
            NULLIF(sqlc.arg(catalogue_kept)::text, '')::boolean, now())
    ON CONFLICT (bastion_id, replica) DO UPDATE
       SET contact_at = excluded.contact_at, client_address = excluded.client_address, release = excluded.release,
           interface_version = excluded.interface_version, base_url = excluded.base_url, token_id = excluded.token_id,
           edge_limit = excluded.edge_limit, catalogue_kept = excluded.catalogue_kept
     WHERE (c.contact_at <= excluded.contact_at - interval '1 minute'
            OR c.client_address IS DISTINCT FROM excluded.client_address OR c.release <> excluded.release
            OR c.interface_version <> excluded.interface_version OR c.base_url <> excluded.base_url
            OR c.edge_limit <> excluded.edge_limit OR c.catalogue_kept IS DISTINCT FROM excluded.catalogue_kept
            OR c.token_id IS DISTINCT FROM excluded.token_id)
       AND NOT EXISTS (SELECT 1 FROM place p
                        WHERE NOT p.listed AND c.contact_at > now() - make_interval(secs => sqlc.arg(window_secs)::float8)
                          AND c.client_address <<= ANY (p.egress))
    RETURNING 1
)
SELECT (SELECT count(*) FROM up)::bigint AS written,
       (NOT EXISTS (SELECT 1 FROM old)
        OR EXISTS (SELECT 1 FROM old o
                    WHERE o.client_address IS DISTINCT FROM NULLIF(sqlc.arg(client_address)::text, '')::inet
                       OR o.release <> sqlc.arg(release)::text OR o.interface_version <> sqlc.arg(interface_version)::int
                       OR o.base_url <> sqlc.arg(base_url)::text OR o.edge_limit <> sqlc.arg(edge_limit)::text
                       OR o.catalogue_kept IS DISTINCT FROM NULLIF(sqlc.arg(catalogue_kept)::text, '')::boolean))::boolean AS changed,
       (sqlc.arg(base_url)::text <> '' AND EXISTS (SELECT 1 FROM place p WHERE p.listed)
        AND NOT EXISTS (SELECT 1 FROM heard h WHERE h.base_url = sqlc.arg(base_url)::text))::boolean AS base_url_moved,
       (SELECT count(DISTINCT base_url) FROM live)::bigint AS deployments_before,
       (SELECT count(*) FROM live_after)::bigint AS deployments_after,
       EXISTS (SELECT 1 FROM old WHERE held)::boolean AS held;

-- name: BastionLiveDeployments :one
-- The deployments of a registration the main installation heard within the last window_secs seconds (3 minutes): the distinct base
-- URLs its replicas' contacts reported (R-BAS-138, Q-BAS-540), from the networks the registration lists once it lists any
-- (Q-BAS-15531). The handshake sends it as the configuration's member deployments, at least 1, since the calling replica is live
-- whatever its row says.
SELECT count(DISTINCT c.base_url)::bigint AS deployments
  FROM bastion_contact c JOIN bastion b ON b.principal_id = c.bastion_id
 WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid AND c.base_url <> ''
   AND c.contact_at > now() - make_interval(secs => sqlc.arg(window_secs)::float8)
   AND (cardinality(b.egress) = 0 OR c.client_address <<= ANY (b.egress));

-- name: BastionContactList :many
-- The contacts of one registration, the most recent first (the registration's document, R-BAS-004), with the three times a replica's
-- presence is judged by (R-BAS-133).
SELECT replica, contact_at, coalesce(host(client_address), '')::text AS client_address, release, interface_version,
       base_url, coalesce(token_id::text, '')::text AS token_id, edge_limit, coalesce(catalogue_kept::text, '')::text AS catalogue_kept,
       first_contact_at, left_at, disable_confirmed_at
  FROM bastion_contact
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid
 ORDER BY contact_at DESC, replica;

-- name: BastionContactListAll :many
-- The contacts of every registration, for the list.
SELECT bastion_id::text AS bastion_id, replica, contact_at, coalesce(host(client_address), '')::text AS client_address,
       release, interface_version, base_url, coalesce(token_id::text, '')::text AS token_id, edge_limit,
       coalesce(catalogue_kept::text, '')::text AS catalogue_kept, first_contact_at, left_at, disable_confirmed_at
  FROM bastion_contact
 ORDER BY bastion_id, contact_at DESC, replica;

-- name: BastionRecentBaseURLs :many
-- The distinct base URLs a registration's replicas reported within the last 24 hours, one per deployment, in lexical order: what
-- client-setup with bastion=<name> and the builder of the public catalogue hold to server.additional_base_urls (R-BAS-007, R-BAS-135).
-- While the registration lists networks, only those of contacts from them (Q-BAS-15531). No row before the first such contact or after a
-- day without one.
SELECT DISTINCT c.base_url
  FROM bastion_contact c JOIN principal p ON p.id = c.bastion_id JOIN bastion b ON b.principal_id = c.bastion_id
 WHERE p.kind = 'bastion' AND p.name = sqlc.arg(name)::text AND c.base_url <> '' AND c.contact_at > now() - interval '24 hours'
   AND (cardinality(b.egress) = 0 OR c.client_address <<= ANY (b.egress))
 ORDER BY c.base_url;

-- name: BastionContactPrune :execrows
-- Drop the contacts of replicas not heard for older_than_secs seconds (7 days, R-BAS-010): the pod names of old rollouts and the
-- replicas that fell silent. Two kinds of row stay whatever their age: the newest of each registration, so a Bastion silent for longer
-- reads as contact lost and not as never heard, and, while the registration is disabled, that of a replica that neither said goodbye
-- nor confirmed the disable in force (Q-BAS-78241); once the registration is enabled the next run takes it by its age. Run by the writer
-- after an upsert that wrote a row.
DELETE FROM bastion_contact c USING bastion b
 WHERE b.principal_id = c.bastion_id AND c.contact_at < now() - make_interval(secs => sqlc.arg(older_than_secs)::float8)
   AND EXISTS (SELECT 1 FROM bastion_contact n WHERE n.bastion_id = c.bastion_id AND (n.contact_at, n.replica) > (c.contact_at, c.replica))
   AND NOT (b.disabled IS NOT NULL AND c.left_at IS NULL AND (c.disable_confirmed_at IS NULL OR c.disable_confirmed_at <= b.disabled_at));

-- name: BastionStatusUpsert :execrows
-- Replace the state a replica reported with its batch (R-LIM-045, 00147). A replica without a contact row writes nothing: the row
-- goes with the contact, and a replica reports only after its handshake. The statement also keeps on the contact's row what the status
-- says of the replica's end and of a disable, and writes that row only when one of the two changes (R-BAS-133): left_at is the time of
-- the goodbye (leaving) and NULL again with the next ordinary status; disable_confirmed_at is the first status after disabled_at that
-- names the way in force (disabled, '' for none), and NULL again with a status that does not name it. While the registration works the
-- confirmation stays as it is: a later disable has a later disabled_at. While the registration lists networks, a status from any other
-- address (client_address) is stored for a row whose own address lies outside them, and for no other (Q-BAS-15531).
WITH taken AS (
    SELECT c.bastion_id, c.replica, c.left_at, c.disable_confirmed_at, b.disabled, b.disabled_at
      FROM bastion_contact c JOIN bastion b ON b.principal_id = c.bastion_id
     WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid AND c.replica = sqlc.arg(replica)::text
       AND (cardinality(b.egress) = 0
            OR coalesce(NULLIF(sqlc.arg(client_address)::text, '')::inet <<= ANY (b.egress), false)
            OR NOT coalesce(c.client_address <<= ANY (b.egress), false))
), told AS (
    SELECT o.bastion_id, o.replica,
           CASE WHEN sqlc.arg(leaving)::boolean THEN coalesce(o.left_at, now()) END AS left_at,
           CASE WHEN o.disabled IS NULL THEN o.disable_confirmed_at
                WHEN o.disabled <> sqlc.arg(disabled)::text THEN NULL
                WHEN o.disable_confirmed_at > o.disabled_at THEN o.disable_confirmed_at
                ELSE now() END AS confirmed_at
      FROM taken o
), kept AS (
    UPDATE bastion_contact c SET left_at = t.left_at, disable_confirmed_at = t.confirmed_at
      FROM told t
     WHERE c.bastion_id = t.bastion_id AND c.replica = t.replica
       AND (c.left_at IS DISTINCT FROM t.left_at OR c.disable_confirmed_at IS DISTINCT FROM t.confirmed_at)
)
INSERT INTO bastion_status AS s (bastion_id, replica, reported_at, status)
SELECT o.bastion_id, o.replica, now(), sqlc.arg(status)::text::jsonb FROM taken o
ON CONFLICT (bastion_id, replica) DO UPDATE SET reported_at = excluded.reported_at, status = excluded.status;

-- name: BastionStatusList :many
-- The states of one registration's replicas, reported within older_than_secs seconds, the newest first (R-UI-240).
SELECT replica, reported_at, status
  FROM bastion_status
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid
   AND reported_at >= now() - make_interval(secs => sqlc.arg(within_secs)::float8)
 ORDER BY reported_at DESC, replica;

-- name: BastionStatusListAll :many
-- The same for the list of registrations.
SELECT bastion_id::text AS bastion_id, replica, reported_at, status
  FROM bastion_status
 WHERE reported_at >= now() - make_interval(secs => sqlc.arg(within_secs)::float8)
 ORDER BY bastion_id, reported_at DESC, replica;

-- name: BastionStatusPrune :execrows
-- Drop the states not reported again for older_than_secs seconds (an hour, Q-BAS-443): with them go the addresses of their blocks.
DELETE FROM bastion_status WHERE reported_at < now() - make_interval(secs => sqlc.arg(older_than_secs)::float8);

-- name: BastionContactKnown :many
-- Which of the names made a handshake with the registration (R-BAS-9350).
SELECT replica FROM bastion_contact
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND replica = ANY (sqlc.arg(names)::text[]);
