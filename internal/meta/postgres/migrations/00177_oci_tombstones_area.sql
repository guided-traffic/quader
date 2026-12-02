-- quader:phase expand
--
-- The change area oci_tombstones (formats/oci.md R-OCI-033, Q-OCI-278): the journal replay that withholds an OCI manifest and the reinstate
-- command notify it, and every replica reads its set of image names with a withheld mark again. A blob of such a name is served only while
-- a manifest of the name that is not withheld references it; the blob of every other name is served without a lookup.
INSERT INTO cluster_epoch (area) VALUES ('oci_tombstones');
