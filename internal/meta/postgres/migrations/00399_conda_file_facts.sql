-- quader:phase expand
--
-- The facts a Conda package file gives its version (formats/conda.md R-CONDA-023, Q-CONDA-52490): the version's attributes as the file's
-- about.json and index.json make them, kept as the bytes the format wrote; NULL for a file whose about.json has no fact. A version has the
-- facts of the file stored last among its live files that have any, so a removal and a restore read them here.
ALTER TABLE conda_records ADD COLUMN facts bytea CHECK (octet_length(facts) BETWEEN 2 AND 262144);
