-- quader:phase expand
--
-- signature_trust_roots also keeps the TUF metadata the last refresh verified, as the repository served it (signatures.md R-SIG-017): the
-- newest TUF root, from which the next refresh starts its chain, and the targets metadata and npm's delegated role, below whose versions
-- (tuf_version_number, each row its own role's) a refresh fails.
ALTER TABLE signature_trust_roots DROP CONSTRAINT signature_trust_roots_name_check;
ALTER TABLE signature_trust_roots ADD CONSTRAINT signature_trust_roots_name_check CHECK (name IN (
    'trusted_root.json', 'registry.npmjs.org/keys.json', 'tuf/root.json', 'tuf/targets.json', 'tuf/registry.npmjs.org.json'));
