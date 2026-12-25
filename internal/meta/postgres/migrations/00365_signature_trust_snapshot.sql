-- quader:phase expand
--
-- signature_trust_roots also keeps the TUF snapshot the last refresh verified (signatures.md R-SIG-017), so that a refresh asks each kept
-- document, and not a number alone, whether it still verifies before it is held to its version.
ALTER TABLE signature_trust_roots DROP CONSTRAINT signature_trust_roots_name_check;
ALTER TABLE signature_trust_roots ADD CONSTRAINT signature_trust_roots_name_check CHECK (name IN (
    'trusted_root.json', 'registry.npmjs.org/keys.json', 'tuf/root.json', 'tuf/snapshot.json', 'tuf/targets.json',
    'tuf/registry.npmjs.org.json'));
