package q

// HelmIndexRowsSQL is the statement of HelmIndexRows for a caller that reads its rows as they arrive, in one transaction, instead of
// all of them at once (internal/formatdata/helm IndexRows, formats/helm.md R-HELM-006). Its one parameter is the repository's id. This
// file is written by hand: sqlc generates the statement and the method, not this name.
const HelmIndexRowsSQL = helmIndexRows
