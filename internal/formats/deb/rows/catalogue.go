package rows

// The values of the upstream catalogue's part of the data port (remote-curation.md R-CUR-007, formats/debian.md R-DEB-036): what a
// Debian remote's parsed indexes answer to a search, a level and a lookup. Quader searches the indexes it read, as apt search does
// (Q-CUR-16), so the catalogue reads rows and no file.

// CatalogueSuite is a release directory the remote holds a release of, with the binary indexes it has parsed below it.
type CatalogueSuite struct {
	// Dir is the release directory ("dists/trixie").
	Dir string
	// Indexes are the parsed binary indexes relative to Dir ("main/binary-amd64/Packages"), in byte order.
	Indexes []string
}

// CatalogueQuery asks the parsed binary indexes for names.
type CatalogueQuery struct {
	RepoID int64
	// Patterns are the query's words as patterns that find them in any case (CataloguePattern); every one must match.
	// None lists every name.
	Patterns []string
	// NamesOnly matches the name and Provides only (apt-cache --names-only).
	NamesOnly bool
	// Dir and IndexPath restrict the names to one parsed index; "" for every one.
	Dir, IndexPath string
	// After is the last name of the previous page, "" for the first.
	After string
	Limit int
}

// CatalogueHit is a name that a query matched: the versions its rows list and the short description of one of them.
type CatalogueHit struct {
	Name        string
	Versions    []string
	Description string
}

// IndexRead is what **Read the index** reads of a remote (R-DEB-036, Q-CUR-270): the release of a directory, verified as a client's
// apt update verifies it, and the Packages indexes of the components and architectures named (the architecture all with every one), with
// the English translation of each component.
type IndexRead struct {
	RepoID int64
	// Dir is the release directory ("dists/trixie").
	Dir string
	// Components and Architectures are the scope of the Packages indexes read.
	Components, Architectures []string
}

// IndexReadResult is what a read of the index did: the indexes of the scope the release lists, how many of them it parsed anew (the
// others were parsed at the hash the release names already), and the bytes of the index files it fetched to parse them.
type IndexReadResult struct {
	Indexes, Parsed int
	Bytes           int64
}
