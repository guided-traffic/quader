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
	// OCILocal is the manifest row and the withheld mark of a manifest in a local OCI repository (R-OCI-033, Q-OCI-33). The key
	// names the image name (Package); the digest is the item's own blob, so a tag item and a manifest item of one digest read the
	// same rows.
	OCILocal Kind = "oci_local"
	// OCILocalBlob is whether a blob of the key's image name in a local OCI repository is served: the name carries no withheld mark, or
	// a manifest of it that the journal replay did not withhold references the blob (R-OCI-033, Q-OCI-278). The format names it only
	// for a name its replica knows to carry a mark, or before the replica read which do, so every other blob read reads nothing here.
	OCILocalBlob Kind = "oci_local_blob"
	// DebSuite is whether the index files of a suite of a local or virtual Debian repository are withheld until the suite's next build,
	// because a restore's replay took a file out that they name (deb_suites.serve_from, R-DEB-032, Q-ARCH-1526). The key's Package is
	// the suite.
	DebSuite Kind = "deb_suite"
	// DebRemote is the SHA-256 and the size that the newest parsed index of a remote Debian repository lists for the item's path
	// (deb_remote_entries, R-DEB-022, Q-ARCH-381).
	DebRemote Kind = "deb_remote"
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
// size the newest parsed index gives it. The remote adapter's [formats.FactsGate] decides on them (R-DEB-022). Version is the version
// with its epoch: for a stored file the one of its version row, which the fill took from the file's own control data, else the one the
// newest parsed index lists for the path, "" when neither is known: the delivery rules decide the file by it, never by its file name,
// which has no epoch (R-DEB-036).
type DebRemoteFacts struct {
	Known   bool
	SHA256  [32]byte
	Size    int64
	Version string
}

// Facts are the rows read for a key. Key is zero when nothing was read.
type Facts struct {
	Key Key
	// Tombstoned: the version has a tombstone (NPMLocal, NuGetLocal), the manifest of the item is withheld (OCILocal), or the index files of the suite are withheld
	// (DebSuite).
	Tombstoned bool
	// OCIManifest: the repository holds the row of the manifest the item's blob is, under the key's image name (OCILocal).
	OCIManifest bool
	// OCIBlobServed: the key's image name carries no withheld mark, or a manifest of it that is not withheld references the item's blob
	// (OCILocalBlob).
	OCIBlobServed bool
	// Stored and Listed: the repository holds a live NuGet row for the version, and it is listed (NuGetLocal).
	Stored, Listed bool
	NPMRemote      NPMRemoteFacts
	// DebRemote is what the newest parsed index of a remote Debian repository lists for the path (DebRemote).
	DebRemote DebRemoteFacts
	// Refreshed is set by an artifact gate that asked the upstream after the item was looked up (a revalidation of the package
	// document): everything read with the item, the item, its cache entry and the scanning's verdict, is older than the answer
	// and the caller reads it again before it serves.
	Refreshed bool
}

// For reports whether the facts were read for the key, so that a check may decide on them.
func (f Facts) For(k Key) bool { return !k.Zero() && f.Key == k }

// VersionInFacts reports whether the delivery rules decide a file of the kind by the version its facts name, never by the version its
// path classifies as: a Debian pool file's name has no epoch (`hello_2.0_amd64.deb` is the file of `1:2.0`), while the rules, the
// catalogue and the index rows hold the version with it (R-DEB-036).
func (k Kind) VersionInFacts() bool { return k == DebRemote }

// NameVersion spells a version as the file names of the kind spell it: without its epoch for a Debian pool file, as it is otherwise.
func (k Kind) NameVersion(version string) string {
	if k != DebRemote {
		return version
	}
	for i := 0; i < len(version); i++ {
		if version[i] == ':' {
			return version[i+1:]
		}
	}
	return version
}

// FileVersion is the version the delivery rules decide a file by (remote-curation.md R-CUR-003 points 1 and 2): the version its path
// classifies as, or for a file whose key's kind is VersionInFacts the one the facts name. known is false when they name none; read is
// false when the facts were not read for the key at all, so their silence says nothing (step 5a before the format's gate read them).
func FileVersion(key Key, classified string, f Facts) (version string, known, read bool) {
	if !key.Kind.VersionInFacts() || classified == "" {
		return classified, true, true
	}
	version, known = f.DeliveryVersion()
	return version, known, f.For(key)
}

// DeliveryVersion is the version the facts name for the file, for a kind whose files the rules decide by it (VersionInFacts): the
// version with its epoch of the stored file's version row, else the one the newest parsed index lists for the path. known is false when
// the facts were read for such a kind and name none.
func (f Facts) DeliveryVersion() (version string, known bool) {
	if f.Key.Kind == DebRemote && f.DebRemote.Version != "" {
		return f.DebRemote.Version, true
	}
	return "", false
}
