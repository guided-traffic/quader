-- An image whose layers hold Java archives says that the analysis did not read them (vulnerability-scanning.md R-VULN-043, Q-VULN-303,
-- H-810): the scanner states it with the analysis, the worker keeps it with the stored analysis and records it with every detection, as
-- it records the count of packages. The stored analyses go, as in 00099: none of them states the fact, so each image is analysed afresh
-- by the scanner at its next detection, one pull per image; the scan rows keep their findings and their state until then. The lock holds
-- to the end of the step, so the table is empty when the column without a default is added.
LOCK TABLE vuln_image_sbom IN ACCESS EXCLUSIVE MODE;
DELETE FROM vuln_image_sbom;
ALTER TABLE vuln_image_sbom ADD COLUMN java_archives boolean NOT NULL;
ALTER TABLE vuln_image_scan ADD COLUMN java_archives boolean NOT NULL DEFAULT false;
