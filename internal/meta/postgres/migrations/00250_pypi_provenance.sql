-- quader:phase expand
--
-- The provenance of a PyPI file (formats/pypi.md R-PYPI-027, PEP 740): the SHA-256 of the provenance object Quader wrote beside the file
-- at packages/<project>/<file>.provenance from the attestations its upload carried, NULL for a file uploaded without attestations. The
-- object itself is an item, a companion of the file as a wheel's core metadata is (R-PYPI-008); the row names it so that the pages can
-- name it without a read of the items (R-PYPI-028).
ALTER TABLE pypi_files ADD COLUMN provenance_sha256 bytea CHECK (octet_length(provenance_sha256) = 32);
