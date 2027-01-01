-- The bound on the contact rows of one registration (R-BAS-010; work package 2). The name of a replica is what the
-- Bastion reports, so a holder of the Bastion token could create a row per name; the writer keeps the newest rows of
-- a registration and deletes the rest after every write; while the registration lists networks, the rows of contacts from any other
-- address go first (Q-BAS-15531). A real registration has a row per replica and one per pod a rollout
-- replaced within the last 7 days.

-- name: BastionContactTrim :execrows
DELETE FROM bastion_contact
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid
   AND replica IN (SELECT c.replica FROM bastion_contact c JOIN bastion b ON b.principal_id = c.bastion_id
                    WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid
                    ORDER BY (cardinality(b.egress) = 0 OR coalesce(c.client_address <<= ANY (b.egress), false)) DESC,
                             c.contact_at DESC, c.replica
                   OFFSET sqlc.arg(keep)::int);
