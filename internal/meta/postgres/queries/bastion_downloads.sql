-- name: BastionSpooledEventsInsert :many
-- Keep the IDs of spooled download events once (R-BAS-039, 00184): returns the IDs that were not held, whose events the intake records;
-- an ID that was held is an event already recorded. ids and keep_until are parallel arrays.
INSERT INTO bastion_spooled_event (id, keep_until)
SELECT e.id::uuid, e.keep_until::timestamptz
  FROM (SELECT unnest(sqlc.arg(ids)::text[]) AS id, unnest(sqlc.arg(keep_until)::text[]) AS keep_until) AS e
ON CONFLICT (id) DO NOTHING
RETURNING id::text AS id;

-- name: BastionSpooledEventsPrune :execrows
-- Drop the IDs whose events a delivery again would find expired (00184).
DELETE FROM bastion_spooled_event WHERE keep_until < now();
