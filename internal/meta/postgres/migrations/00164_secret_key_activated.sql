-- quader:phase expand
--
-- When a key of the stored-secret ring became the active one (R-API-049, R-UI-264): the first start of a replica that held the key
-- as its active key sets it, and it stays. A key that was never active, or that was active before this column existed, has none.
ALTER TABLE secret_key_canary ADD COLUMN activated_at timestamptz;
