-- quader:phase expand
--
-- A remote's fill larger than one part is staged as an upload session is (storage.md R-STOR-118, Q-STOR-711): origin says whose row it
-- is. A request's session ('request') is continued by its client's requests; a fill's ('fill') belongs to the fetch that writes it, has no
-- principal and is continued by no request, counts toward no caller's cap on open sessions or staged bytes, and is cleaned by the
-- collection run and the orphan sweep as a cut session when its fetch ends without removing it.

ALTER TABLE upload_sessions
    ADD COLUMN origin text NOT NULL DEFAULT 'request' CHECK (origin IN ('request', 'fill'));
