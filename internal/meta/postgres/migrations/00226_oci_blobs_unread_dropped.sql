-- quader:phase expand
--
-- Every image manifest is stored with its blobs (formats/oci.md R-OCI-040, Q-OCI-271): the commit of a manifest writes them with its
-- row, so the job oci-describe reads only a configuration that is stored and not read. The index of the image manifests stored without
-- their blobs (00133) served the walk of rows an earlier release stored; until the first stable release no such walk is kept (CLAUDE.md,
-- Q-ARCH-340), and the index goes.
DROP INDEX oci_manifests_blobs_unread;
