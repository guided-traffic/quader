package rows

// The values below are what the reads of the package view return (R-API-029,
// R-EP-016): what the screens show of a NuGet version beyond the generic rows. Like
// every value of this leaf they hold plain data; the view adapter reads the JSON.

// ViewSummary is the description and the tags of one version.
type ViewSummary struct {
	VersionID int64
	// Description is the description of the .nuspec, the summary when it has none; Summary the summary.
	Description, Summary string
	// Tags are the tags of the .nuspec, split on white space.
	Tags []string
	// Deprecation is the member deprecation of the metadata as stored, nil for none (R-NUGET-036).
	Deprecation []byte
	// Listed is the listing state (R-NUGET-006).
	Listed bool
	// PackageTypes are the lowercased declared package types (nuget_version.package_types), which decide the version's kind
	// (R-NUGET-037).
	PackageTypes []string
	// Chocolatey says whether the metadata marks a Chocolatey package (rows.IsChocolatey, R-NUGET-048), which with the package types
	// and the tags decides the version's kind.
	Chocolatey bool
}

// ViewDetail is what the version screen reads of one version.
type ViewDetail struct {
	VersionID int64
	// Metadata is nuget_version.metadata, the JSON object of R-NUGET-005.
	Metadata []byte
	// Listed is the listing state.
	Listed bool
	// DeclaredID is the ID casing of this version's .nuspec.
	DeclaredID string
	// Readme is the text of the README file the .nuspec names, "" when there is none or
	// when it could not be read within the bounds of R-NUGET-024; ReadmeFile is the
	// package path of that file. Both are set only when the caller asked for the text.
	Readme, ReadmeFile string
	// Symbols is what became of the version's symbol package, nil without one.
	Symbols *SymbolState
}

// The states of a version's symbol package (R-NUGET-038).
const (
	// SymbolsWaiting: the indexing job has not finished.
	SymbolsWaiting = "waiting"
	// SymbolsServed: the symbol server answers its files.
	SymbolsServed = "served"
	// SymbolsRefused: it could not be indexed, for SymbolState.Reason.
	SymbolsRefused = "refused"
)

// SymbolState is what became of a stored symbol package, as the version's metadata carries it.
type SymbolState struct {
	State string `json:"state"`
	// Reason is the index_error of a refused one (R-NUGET-021).
	Reason string `json:"reason,omitempty"`
	// Files and Hidden are, of a served one, the number of its symbol files and of those that a symbol package of the same package, pushed
	// earlier, answers for.
	Files  int64 `json:"files,omitempty"`
	Hidden int64 `json:"hidden,omitempty"`
}
