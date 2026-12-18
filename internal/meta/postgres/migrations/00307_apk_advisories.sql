-- quader:phase expand
--
-- What the vulnerability scanning reads of apk (formats/alpine.md R-APK-023, Q-APK-66). Alpine's advisories name a source package, the
-- origin of a package (`o:` of an index entry).
--
-- apk_remote_entries.origin is the origin the upstream's index names for a package, '' for none: the check of a remote miss keys the
-- version a client asks for before the fetch (vulnerability-scanning.md R-VULN-015), and a subpackage (libcrypto3 of openssl) is named
-- by its origin. A package whose entry names none is keyed by its name.
--
-- apk_packages_origin finds the stored packages of a source package an advisory names, what the evaluation of a changed advisory reads.
-- The table is written by uploads and fills only; it is built in the migration's transaction.
ALTER TABLE apk_remote_entries ADD COLUMN origin text COLLATE "C" NOT NULL DEFAULT '';

CREATE INDEX apk_packages_origin ON apk_packages (origin) WHERE origin <> '';
