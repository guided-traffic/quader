-- quader:phase expand
--
-- A version a remote repository holds that its upstream no longer offers (repositories-and-proxy.md R-REPO-079, Q-REPO-620): learned only
-- from what the remote fetches anyway, a revalidated document that no longer names a held version or the upstream's 404 or 410 for the
-- document of a held package or version, and cleared when a stored document names the version again. One row per package and version,
-- whatever row the version is: a package_versions row, or a remote's image tag that owns none (oci_remote_tags, ollama_remote_tags). The
-- package's row goes with its marks; a version row written anew clears its mark (InsertPackageVersion), since the remote fetched it from
-- an upstream that had it. gone_at is when Quader learned it, on the database clock.
CREATE TABLE version_upstream_gone (
    package_id  bigint NOT NULL REFERENCES packages (id) ON DELETE CASCADE,
    version     text NOT NULL,
    gone_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (package_id, version)
);
