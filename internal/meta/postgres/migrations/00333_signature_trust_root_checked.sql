-- The last time the task signature-trust-root confirmed that the public Sigstore root in use is current (signatures.md R-SIG-017,
-- R-SIG-039, Q-SIG-536): every successful refresh sets it, a newer root or not. The gauge quader_signatures_trust_root_age_seconds and the
-- alert QuaderSignatureTrustRootStale read it, so that a root Sigstore did not change for weeks is no stale root.
ALTER TABLE signature_settings ADD COLUMN trust_root_checked_at timestamptz NULL;
