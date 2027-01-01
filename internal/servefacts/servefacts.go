// Package servefacts holds what the serve-time check of a format decides on, so that the item lookup of a download can read it in
// its own statement (R-ARCH-027: a download costs one PostgreSQL statement).
//
// A format whose check needs rows besides the item (the tombstone of an npm or NuGet version, the NuGet version row, the
// facts of an npm remote version) names them with a [Key]; the lookup of the item reads the rows of that key in the same
// statement and returns them as [Facts]. The facts carry the key they were read for, so a check uses them only when the key
// is the one it would query itself ([Facts.For]) and reads the rows itself otherwise. Nothing here keeps state: the facts live
// as long as the item of the request that read them (R-ARCH-032).
//
// The package imports nothing; the item store, the format contract and the remote engine all spell their types.
package servefacts

// Kind names the rows a lookup reads for a key; each value has its own part of the lookup's statement.
type Kind string

const (
	// None reads nothing.
	None Kind = ""
	// NPMLocal is the tombstone of a version in a local npm repository (R-NPM-047).
	NPMLocal Kind = "npm_local"
	// NPMRemote is what the serving of a tarball of a remote npm repository decides on (R-NPM-025, R-NPM-026).
	NPMRemote Kind = "npm_remote"
	// NuGetLocal is the version row and the tombstone of a version in a local NuGet repository (R-NUGET-007).
	NuGetLocal Kind = "nuget_local"
	// OCILocal is the manifest row of a manifest or a tag in a local OCI repository (R-OCI-033, Q-OCI-33). The key
	// names the image name (Package); the digest is the item's own blob, so a tag item and a manifest item of one digest read the
	// same rows.
	OCILocal Kind = "oci_local"
	// IndexUnit is whether an index a job builds is withheld until its next build, because a restore's replay took a file out that it
	// names (index_holds, R-REPO-081, Q-ARCH-1534). The key's Package is the format's unit: a Debian suite, an apk directory, an rpm root.
	IndexUnit Kind = "index_unit"
	// DebRemote is the SHA-256 and the size that the newest parsed index of a remote Debian repository lists for the item's path
	// (deb_remote_entries, R-DEB-022, Q-ARCH-381).
	DebRemote Kind = "deb_remote"
	// RPMRemote is what a remote RPM repository knows of the package file at the item's path: the checksum its parsed row names, and the
	// package and version, with its epoch, the file is decided by (R-RPM-016). The item's own path is the key.
	RPMRemote Kind = "rpm_remote"
)

// Key names the rows to read: a kind and the package and version, in the spelling the format's own queries use.
type Key struct {
	Kind    Kind
	Package string
	Version string
}

// Zero reports a key that reads nothing.
func (k Key) Zero() bool { return k.Kind == None }

// NPMRemoteFacts are the columns of the npm remote kind: the record of the version, the state of the package document's cache
// entry and the repository's serveRemovedVersions.
type NPMRemoteFacts struct {
	Known, Listed bool
	Integrity     string
	Shasum        string
	// DocStored, DocCurrent: the package document's cache entry exists, and is not expired and validated after the last restore.
	DocStored, DocCurrent bool
	// DocGoneUs is the instant the upstream withdrew the package in microseconds since the epoch, 0 when it did not.
	DocGoneUs int64
	// RefuseRemoved is npm.serveRemovedVersions set to false on the repository; the zero value is the default, which serves
	// removed versions (Q-REPO-494).
	RefuseRemoved bool
}

// DebRemoteFacts are the columns of the Debian remote kind: whether a parsed index lists the path and, when it does, the digest and
// size the newest parsed index gives it. The remote adapter's [formats.FactsGate] decides on them (R-DEB-022). Package and Version, with
// its epoch, are what the delivery rules decide the file by (R-DEB-036): for a stored file those of its version row, which the fill took
// from the file's own control data, else those the newest parsed index lists for the path, for a stored file only where it lists the file's
// digest; "" when neither is known and for a source package's file.
type DebRemoteFacts struct {
	Known   bool
	Package string
	SHA256  [32]byte
	Size    int64
	Version string
}

// RPMRemoteFacts are the columns of the RPM remote kind (R-RPM-016): whether a parsed row names the path and, when it does, its checksum,
// the type as the metadata write it and the digest in hex. Package and Version, with its epoch, are for a stored file those of its version
// row, which the fill took from the parsed row or the file's own header, else those of the parsed row, for a stored file only where the row's
// checksum is the file's; "" when nothing names them: a file nothing lists that is not stored, or whose header does not read.
type RPMRemoteFacts struct {
	Listed                 bool
	ChecksumType, Checksum string
	Package, Version       string
}

// Facts are the rows read for a key. Key is zero when nothing was read.
type Facts struct {
	Key Key
	// Tombstoned: the version has a tombstone (NPMLocal, NuGetLocal), or the index is withheld (IndexUnit).
	Tombstoned bool
	// OCIManifest: the repository holds the row of the manifest the item's blob is, under the key's image name (OCILocal).
	OCIManifest bool
	// Stored and Listed: the repository holds a live NuGet row for the version, and it is listed (NuGetLocal).
	Stored, Listed bool
	NPMRemote      NPMRemoteFacts
	// DebRemote is what the newest parsed index of a remote Debian repository lists for the path (DebRemote).
	DebRemote DebRemoteFacts
	// RPMRemote is what a remote RPM repository knows of the package file at the path (RPMRemote).
	RPMRemote RPMRemoteFacts
	// RowVersion is the version the item's row names, for a file whose path does not say its version (formats.PathInfo.VersionInRow) and a
	// repository whose rules may ask for it; "" for a row of no version and where it was not read. For a file that is not stored it is the
	// version the row will name, where the format's gate read it (formats.FactsGate). It belongs to the item, not to Key.
	RowVersion string
	// Refreshed is set by an artifact gate that asked the upstream after the item was looked up (a revalidation of the package
	// document): everything read with the item, the item, its cache entry and the scanning's verdict, is older than the answer
	// and the caller reads it again before it serves.
	Refreshed bool
}

// For reports whether the facts were read for the key, so that a check may decide on them.
func (f Facts) For(k Key) bool { return !k.Zero() && f.Key == k }

// VersionInFacts reports whether the delivery rules decide a file of the kind by the package and the version its facts name, never by the
// version its path classifies as: a Debian pool file's name has no epoch (`hello_2.0_amd64.deb` is the file of `1:2.0`), while the rules,
// the catalogue and the index rows hold the version with it, and it need not name the package at all (R-DEB-036). An RPM package file is
// decided the same way (R-RPM-016).
func (k Kind) VersionInFacts() bool { return k == DebRemote || k == RPMRemote }

// VersionAtPath reports whether the repository's rows name the version of a file of the kind by its path, so that the file is compared with
// the advisory data before its fetch also where its name says no version (R-VULN-015, R-RPM-027).
func (k Kind) VersionAtPath() bool { return k == RPMRemote }

// NameVersion spells a version as the file names of the kind spell it: without its epoch for a Debian or an RPM package file, as it is
// otherwise.
func (k Kind) NameVersion(version string) string {
	if !k.VersionInFacts() {
		return version
	}
	for i := 0; i < len(version); i++ {
		if version[i] == ':' {
			return version[i+1:]
		}
	}
	return version
}

// Subject is what the delivery rules decide a file by (remote-curation.md R-CUR-003 points 1 and 2).
type Subject struct {
	Package, Version string
	// Known is false when the version is not known although the rules decide such a file by one.
	Known bool
	// Read is false when the facts were not read for the file, so their silence says nothing: step 5a before the format's gate read them.
	Read bool
	// Unnamed marks a package's file of which neither the path nor the facts name the package.
	Unnamed bool
	// ByName marks a file nothing read names yet, whose Package is what its name says, "" where it says none: that may refuse the file with
	// the package whole, and delivers nothing (an RPM package file, R-RPM-016).
	ByName bool
}

// FileSubject is the subject of a file: the package and the version its path classifies as, or for a file whose key's kind is
// VersionInFacts what the facts name. unnamed says that the path is a package's file whose name does not say whose
// (formats.PathInfo.Unnamed), inRow that it is the file of one version which its row alone names (formats.PathInfo.VersionInRow).
func FileSubject(key Key, pkg, version string, unnamed, inRow bool, f Facts) Subject {
	if inRow {
		return Subject{Package: pkg, Version: f.RowVersion, Known: f.RowVersion != "", Read: true}
	}
	if key.Kind == RPMRemote {
		if r := f.RPMRemote; f.For(key) && r.Package != "" && r.Version != "" {
			return Subject{Package: r.Package, Version: r.Version, Known: true, Read: true}
		}
		return Subject{Package: pkg, Read: f.For(key), ByName: true}
	}
	if !key.Kind.VersionInFacts() || version == "" && !unnamed {
		return Subject{Package: pkg, Version: version, Known: true, Read: true}
	}
	s := Subject{Package: pkg, Read: f.For(key)}
	if s.Read {
		if f.DebRemote.Package != "" {
			s.Package = f.DebRemote.Package
		}
		s.Version, s.Known = f.DebRemote.Version, f.DebRemote.Version != ""
	}
	s.Unnamed = s.Package == ""
	return s
}
