-- quader:phase expand
--
-- The scheme gem-x509 (signatures.md R-SIG-006, formats/rubygems.md R-GEMS-027): the signatures a signed .gem carries as <entry>.sig
-- beside its entries, by the key of the last certificate of its specification's cert_chain.

ALTER TABLE signature_objects DROP CONSTRAINT signature_objects_scheme_check;
ALTER TABLE signature_objects ADD CONSTRAINT signature_objects_scheme_check
    CHECK (scheme IN ('sigstore-bundle', 'cosign-legacy', 'notation-jws', 'notation-cose', 'nuget-cms', 'openpgp', 'npm-registry',
                      'public-key', 'pep740', 'apk-rsa', 'gem-x509', 'unknown'));
