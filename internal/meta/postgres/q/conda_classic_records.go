package q

// CondaClassicRecordsSQL is the statement of CondaClassicRecords for a caller that reads its rows as they arrive, in one transaction,
// instead of all of them at once (internal/formatdata/conda ClassicRecords, formats/conda.md R-CONDA-007). Its parameters are the
// repository's id and the subdir. This file is written by hand: sqlc generates the statement and the method, not this name.
const CondaClassicRecordsSQL = condaClassicRecords
