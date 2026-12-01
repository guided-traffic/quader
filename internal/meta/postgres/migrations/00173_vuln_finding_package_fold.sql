-- quader:phase expand
--
-- The package filters of the vulnerability lists fold case in Go (vulnerability-scanning.md R-VULN-020, ha-and-helm.md Q-HA-511): the
-- prefix filter compares the folded prefix with package_fold, the package name folded by its writer (textfold.Fold), through the index
-- below, as it read vuln_finding_package with the lower-cased prefix before. The column starts empty: `quader migrate` fills every row
-- without it after the steps (the fill of TextFolds), and a finding is written with it.
ALTER TABLE vuln_finding ADD COLUMN package_fold text COLLATE "C";
CREATE INDEX vuln_finding_package_fold ON vuln_finding (package_fold, id);
