-- quader:phase expand
--
-- A rollback floor of a Debian remote belongs to the address its release was verified from (formats/debian.md R-DEB-019, Q-DEB-45090):
-- remote.url as the request of the release was built from it. A release is compared with a floor of its own address only. The floors
-- without an address go; the next verified release of a directory sets its floor again.
DELETE FROM deb_remote_floors;
ALTER TABLE deb_remote_floors ADD COLUMN upstream text NOT NULL;

-- The address a stored release document was fetched from, NULL for an absent suite and where it is not known: a release that is verified
-- after it was stored sets a floor only for that address.
ALTER TABLE deb_remote_releases ADD COLUMN upstream text;
