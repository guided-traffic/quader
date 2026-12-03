-- quader:phase expand
--
-- A browser sign-in's flow state lives in a sealed cookie the browser holds, one per flow (identity-and-authentication.md
-- R-AUTH-005, Q-AUTH-611): no start writes a row, so no number of addresses can fill a table or a cap of pending flows. The table
-- goes with no path from it (the owner's rule of no backward compatibility); a sign-in in progress during the upgrade starts again.
DROP TABLE oidc_login_flow;
