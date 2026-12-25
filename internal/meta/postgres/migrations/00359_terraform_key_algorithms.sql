-- quader:phase expand
--
-- A signing key of a Terraform repository is ECDSA on P-256, P-384 or P-521 (algorithm 19), what Quader generates since Q-TF-9 was
-- amended, or RSA (algorithm 1), which an import may bring (formats/terraform.md R-TF-008, Q-TF-58). bits is the size of the curve or of
-- the modulus. An RSA key that exists stays valid.
ALTER TABLE tf_signing_keys DROP CONSTRAINT tf_signing_keys_algorithm_check;
ALTER TABLE tf_signing_keys DROP CONSTRAINT tf_signing_keys_bits_check;
ALTER TABLE tf_signing_keys ADD CONSTRAINT tf_signing_keys_algorithm_check
    CHECK ((algorithm = 19 AND bits IN (256, 384, 521)) OR (algorithm = 1 AND bits BETWEEN 2048 AND 16384));
