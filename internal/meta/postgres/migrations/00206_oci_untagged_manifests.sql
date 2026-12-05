-- quader:phase expand
--
-- The retention of untagged manifests (formats/oci.md R-OCI-018, R-OCI-019; W-82): the task oci-sweep marks a manifest of a local
-- repository the first time it finds it reachable from no tag (no tag item names it, no index reachable from a tag lists it, it is no
-- referrer of a reachable manifest), and clears the mark when it finds it reachable again. A manifest whose mark and whose last pull by
-- digest (or creation) are both older than the repository's untagged-manifest retention is removed through the item store. The mark is
-- written by the sweep alone, never by a push: at most one sweep interval late, and no cost on the push path. NULL is reachable or not
-- yet seen. A remote repository's manifests are never marked.
ALTER TABLE oci_manifests ADD COLUMN unreachable_since timestamptz;
