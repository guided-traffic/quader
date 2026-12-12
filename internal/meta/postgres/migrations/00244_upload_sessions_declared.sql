-- quader:phase expand
--
-- A session's declared length (storage.md R-STOR-117, Q-STOR-712): the blob's length a client announced when it started the session
-- (Ollama's X-Content-Length on its tensor push). A start above the session's bound is refused before the row exists; the row keeps the
-- declaration, because the session's later requests reach any replica and each of them refuses a byte beyond it. NULL is a session whose
-- start declared nothing.

ALTER TABLE upload_sessions
    ADD COLUMN declared_size bigint CHECK (declared_size > 0);
