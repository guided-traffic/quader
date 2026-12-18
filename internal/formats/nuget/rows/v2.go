package rows

// The values of the reads of the v2 feed (R-NUGET-041, R-NUGET-042): the versions a query selects from, and the rows its entries
// are written from. Like every value of this leaf they arrive computed: the format decides which versions a request may see, what
// a $filter matches and how the answer is ordered.

// V2Query names the IDs whose versions a v2 answer reads.
type V2Query struct {
	RepoID int64
	// LowerIDs are the IDs to read. Empty, the read takes the IDs of the repository in ID order after After that hold a version, at
	// most Limit of them, so that a scan of the repository reads it a batch at a time.
	LowerIDs []string
	After    string
	Limit    int
}

// V2Version is a stored version as a v2 answer selects it: its list form, whose Downloads is the version's download count, and the
// texts of its metadata a $filter compares.
type V2Version struct {
	LowerID string
	VersionEntry
	// Title and Description are "" when the .nuspec has none; Tags are the tags in the order of the .nuspec.
	Title, Description string
	Tags               []string
}

// V2Entry is a stored version as a v2 entry writes it: the row of the registration, whose Downloads is the version's download
// count, and the SHA-512 and the size of its stored .nupkg (the blob of the version's lead item), nil and 0 for a version that holds
// none.
type V2Entry struct {
	LowerID string
	RegistrationVersion
	SHA512 []byte
	Size   int64
}
