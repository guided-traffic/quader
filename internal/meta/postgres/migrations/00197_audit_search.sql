-- quader:phase expand
--
-- The audit log's search finds the events of one token and of one address or network (operations-and-observability.md R-OPS-017,
-- api-and-ui.md R-UI-037): the filters token (token_id =) and address (source_ip <<=) of the list, of the export and of the strip's
-- counts. Each gets an index of its own, newest first within it, as the actor's of 00006 and 00144: the list reads the newest events of
-- the token or the network and stops at its page, the counts read the token's or the network's events of the range and no other. A
-- network is a range of the B-tree over inet (PostgreSQL turns <<= into the bounds of the network), so one index serves an address and
-- a network of either family. An event without a token or an address is in neither.
--
-- The name of the resource an event is about (resource_name): an event kept the identifier alone where its producer named both (a
-- user's principal ID, not its username), so the log could not link a user, a group or a service account by the name its page takes.
-- A column with no default changes the catalog only; an event written before has none.
ALTER TABLE audit_event ADD COLUMN resource_name text;

CREATE INDEX audit_event_token_idx   ON audit_event (token_id, occurred_at DESC)  WHERE token_id IS NOT NULL;
CREATE INDEX audit_event_address_idx ON audit_event (source_ip, occurred_at DESC) WHERE source_ip IS NOT NULL;
