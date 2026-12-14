-- quader:phase expand
--
-- The hosts of a client certificate (repositories-and-proxy.md R-REPO-034, Q-REPO-593): the host patterns, in the spelling of a
-- remote's extraHosts (lower case, * and ? as wildcards, no port), that the certificate may be presented to. A remote whose upstream
-- host is outside them is refused at save and in the upstream test, and the outbound client presents the certificate to no other host,
-- a redirect hop included. A create names at least one (internal/clientcerts); like the rest of a certificate they never change.
-- A certificate stored before this step has none and is presented to no host.
ALTER TABLE client_certificates
    ADD COLUMN hosts text[] NOT NULL DEFAULT '{}' CHECK (cardinality(hosts) <= 20);

ALTER TABLE client_certificates ALTER COLUMN hosts DROP DEFAULT;
