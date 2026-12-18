-- quader:phase expand
--
-- The scheme apk-rsa (signatures.md R-SIG-006, formats/alpine.md R-APK-024): the RSA signature of a v2 apk package, read as the
-- signature member .SIGN.RSA*.<key> the package starts with, over the package's control member.

ALTER TABLE signature_objects DROP CONSTRAINT signature_objects_scheme_check;
ALTER TABLE signature_objects ADD CONSTRAINT signature_objects_scheme_check
    CHECK (scheme IN ('sigstore-bundle', 'cosign-legacy', 'notation-jws', 'notation-cose', 'nuget-cms', 'openpgp', 'npm-registry',
                      'public-key', 'pep740', 'apk-rsa', 'unknown'));
