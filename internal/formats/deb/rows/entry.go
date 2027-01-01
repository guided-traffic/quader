package rows

import "regexp"

// The rule of an upstream's entry (R-DEB-002, R-DEB-023). The lengths are those of a local package, so a name or a version the rows of a
// remote and a merged index hold fits every key of the database it stands in (R-STOR-003); the characters of a version are those of every
// archive, a first letter and a colon beyond the epoch's included.
var (
	entryName    = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]{1,127}$`)
	entryVersion = regexp.MustCompile(`^[0-9A-Za-z][A-Za-z0-9.+~:-]{0,127}$`)
	entryArch    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
)

// ValidEntry reports whether a paragraph of an upstream's index names a package, a version and an architecture as an entry does. The parse
// of a remote's index, a virtual repository's merge and what the merge holds skip every other paragraph, so they agree on what is listed.
func ValidEntry(name, version, arch string) bool {
	return ValidEntryName(name) && entryVersion.MatchString(version) && entryArch.MatchString(arch)
}

// ValidEntryName reports whether s is the name of a package in an upstream's index.
func ValidEntryName(s string) bool { return entryName.MatchString(s) }
