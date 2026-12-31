-- quader:phase expand
--
-- receipt says that Quader wrote the manifest: its own attestation of an image, stored as a referrer (signatures.md R-SIG-054). The
-- transaction that stores the manifest sets it. Its signed statement names the repository that holds the image, so an endpoint with
-- exposure rules serves it through a virtual repository only where a rule is on that repository (formats/oci.md R-OCI-057, endpoints.md
-- R-EP-018). A manifest a client pushed has false.
ALTER TABLE oci_manifests
    ADD COLUMN receipt boolean NOT NULL DEFAULT false;
