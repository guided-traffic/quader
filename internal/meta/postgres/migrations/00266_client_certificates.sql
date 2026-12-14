-- quader:phase expand
--
-- Named client certificates (repositories-and-proxy.md R-REPO-034): a certificate chain with its private key that an administrator
-- stores under Settings and a remote repository names (remote.clientCertificate, stored in its document); the outbound client of that
-- repository presents it on its connections to the upstream origin and the hosts that receive its credentials. Every replica reads the
-- table into a snapshot that the change area client_certificates refreshes, and the TLS handshake picks the certificate from it, so a
-- certificate stored a moment ago is presented without building a client again. The store internal/clientcerts is the one door to the
-- table. There is no update: a certificate is replaced by a new name, and a name a remote repository names is not deleted.
--
-- private_key holds the key sealed (R-ARCH-021, row key the name); certificate_pem the chain as PEM, public. The facts of the leaf
-- (subject, issuer, validity, the SHA-256 fingerprint of its DER form) are read once at the upload and kept for the list and the
-- expiry metric.
CREATE TABLE client_certificates (
    name               text        PRIMARY KEY CHECK (name ~ '^[a-z0-9][a-z0-9._-]{0,63}$'),
    certificate_pem    text        NOT NULL CHECK (char_length(certificate_pem) BETWEEN 1 AND 65536),
    private_key        text        NOT NULL,
    subject            text        NOT NULL,
    issuer             text        NOT NULL,
    not_before         timestamptz NOT NULL,
    not_after          timestamptz NOT NULL,
    sha256_fingerprint text        NOT NULL CHECK (sha256_fingerprint ~ '^[0-9a-f]{64}$'),
    created_at         timestamptz NOT NULL DEFAULT now(),
    created_by         uuid        NULL REFERENCES principal (id) ON DELETE SET NULL
);

INSERT INTO cluster_epoch (area) VALUES ('client_certificates');
