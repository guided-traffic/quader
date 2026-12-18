package q

// ComposerEntriesSQL is the statement of ComposerEntries for a caller that reads its rows as they arrive, in one transaction, instead of
// all of them at once (internal/formatdata/composer Entries, formats/composer.md R-COMPOSER-005). Its parameters are the repository's id
// and the package's name. This file is written by hand: sqlc generates the statement and the method, not this name.
const ComposerEntriesSQL = composerEntries
