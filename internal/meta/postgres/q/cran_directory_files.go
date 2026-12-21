package q

// CranDirectoryFilesSQL is the statement of CranDirectoryFiles for a caller that reads its rows as they arrive, in one transaction,
// instead of all of them at once (internal/formatdata/cran Directory, formats/cran.md R-CRAN-008). Its parameters are the repository's
// id and the contrib directory. This file is written by hand: sqlc generates the statement and the method, not this name.
const CranDirectoryFilesSQL = cranDirectoryFiles
