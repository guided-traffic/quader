-- The break-glass rotation hold is gone (identity-and-authentication.md R-AUTH-014, Q-AUTH-610): a replica whose file holds a
-- replaced password refuses the local login, and a session of a replaced password does not authenticate, so the two minutes in
-- which every replica refused after a rotation protected nothing. password_changed_at, the start of the hold, goes with it.
ALTER TABLE auth_lockout DROP COLUMN password_changed_at;
