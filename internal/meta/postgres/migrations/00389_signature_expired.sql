-- quader:phase expand
--
-- Whether a signature is past the end date its signer signed (signatures.md R-SIG-007, Q-SIG-28240): Notation's expiry, which the check
-- stores with the signer in UTC and RFC 3339. No trust row holds it, because no write comes when the date passes: every statement that
-- answers a signature's trust, a repository's gate among them, asks here. The two times are compared as text of one form, to the second:
-- the signer chose the date, and a cast of it could fail the statement that reads it. No end date never passes.
CREATE FUNCTION signature_expired(signer jsonb) RETURNS boolean LANGUAGE sql STABLE PARALLEL SAFE AS $$
    SELECT COALESCE(left(signer ->> 'expiry', 19) COLLATE "C" <= to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS') COLLATE "C", false)
$$;
