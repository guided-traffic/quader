-- quader:phase expand
--
-- The signing identity's key may be ECDSA P-256 or P-384, or RSA of 2048, 3072 or 4096 bits (signatures.md R-SIG-045, Q-SIG-53 as
-- the development agent decided it after the owner's answer of 2026-12-09): public_key holds the DER of any of them, its type is read
-- from it. npm's keyid exists for a P-256 key alone, the one npm's client takes; a row of another type has none, and the npm documents
-- serve no signature while such an identity is current (R-SIG-050, Q-SIG-53).
ALTER TABLE signing_identities ALTER COLUMN npm_keyid DROP NOT NULL;
