package formats

import "context"

// VersionLiner is the optional interface of a [Format] whose versions have a reliable major and minor order, so that a cleanup rule
// may select by it (storage.md R-STOR-038: "not in the current major", "older patch of an older minor"; ADR-331). VersionLine reads a
// normalized version as the release numbers the format's ecosystem means by it and the line it belongs to:
//
//   - major, minor and patch are decimal digits without a leading zero ("0" for zero), so two numbers compare by their length and
//     then by their bytes; a number the version does not write is "0". Versions are grouped by line, major and minor; patch is the
//     third number as written and decides nothing on its own: the order within a group is the view adapter's Compare, so a fourth
//     number (NuGet's revision) or a pre-release sorts where the format sorts it.
//   - line is "" for a format whose versions form one line, and otherwise the name of the line the version belongs to: an OCI tag's
//     variant (`alpine` of `1.25-alpine`). The conditions compare a version only with the versions of its own line.
//   - A pre-release belongs to the line and the numbers of its release (`2.0.0-rc.1` is major 2, minor 0).
//   - ok is false for a string the format ranks as no release of a line (an OCI tag that is no version or does not look like one,
//     `latest`, `20240315`): the two conditions never select it, and it counts for no line's newest.
//
// It is a constant of the format: it reads nothing but the string, and it never changes its answer for a stored version. A format
// without it has no such order (Debian, whose upstream part is free text: [NoVersionLine] says why; generic files, which have no
// versions; the ClamAV definitions, a system repository): a rule that names either condition for one of its repositories is refused
// with 422 not_applicable and NoVersionLine, and the rule editor does not offer the two conditions for the format. [CapabilitiesOf]
// finds it; [Register] refuses it on a format without a package view, whose versions nothing orders.
type VersionLiner interface {
	VersionLine(version string) (major, minor, patch, line string, ok bool)
}

// NoVersionLine is the problem text of a cleanup rule that names a condition over the version line for a format without a
// [VersionLiner] (storage.md R-STOR-038, ADR-331): the same text for every such format, so that the editor hides the two conditions
// per format and the refusal reads alike.
const NoVersionLine = "The versions of this format have no reliable major and minor order: the conditions \"not in the current major\" and " +
	"\"older patch of an older minor\" are not available for it."

// CleanupProtector is the optional interface of a [Format] some of whose stored versions a cleanup rule never removes, beyond what
// the core keeps for every format (the package's newest release, a version the format withholds; storage.md R-STOR-038, ADR-331).
// CleanupProtected names, of the versions of the given packages of a repository (by their normalized names), those the format
// protects, by package and then by version, each with why; a package or version absent from the answer is not protected by the format.
// The engine asks it once for a page of packages (storage.md Q-STOR-829), so an implementation reads every named package in one
// statement, never one per package. It reads the format's own rows through its data port, outside a transaction: the engine asks it
// before it selects and again, for one package, after it has taken the package's row lock for a removal, when every writer of the
// package that could change the answer has committed or waits (the order of Q-OCI-71). A package the repository does not hold, and a
// class the format protects nothing in, is the empty answer, not an error; the answer for several packages is the union of the answers
// for each alone (formattest.CheckCleanupProtector). [CapabilitiesOf] finds it.
//
// npm protects every version a dist-tag names, Debian the newest version of a package that each suite, component and architecture
// lists, Hugging Face every commit a branch, a tag or a revision of a remote's stored documents names. An OCI rule removes the tag a
// version is, which is the only file linked to it: the manifest stays until the untagged retention removes it, so OCI needs no
// protector.
type CleanupProtector interface {
	CleanupProtected(ctx context.Context, ports DataPorts, repo RepoRef, pkgs []string) (map[string]map[string][]Protection, error)
}

// Protection is why a [CleanupProtector] keeps a version: Kind names the rule ([ProtectedDistTag], [ProtectedSuiteNewest],
// [ProtectedRef]), Detail the instance of it a person reads in a run's report (the dist-tag `next`; the suite, component and
// architecture `bookworm/main/amd64`; the branch `main`).
type Protection struct {
	Kind   string
	Detail string
}

// The kinds of a [Protection].
const (
	// ProtectedDistTag: an npm dist-tag names the version (formats/npm.md R-NPM-016); clients resolve the tag to it.
	ProtectedDistTag = "dist-tag"
	// ProtectedSuiteNewest: the version is the newest of its package that a Debian suite lists for a component and an architecture
	// (formats/deb.md R-DEB-009); APT installs it from there.
	ProtectedSuiteNewest = "suite-newest"
	// ProtectedRef: a branch, a tag or another named revision resolves to the version, a commit (formats/huggingface.md R-HF-004); a
	// client that names the ref downloads its files. The protection follows the ref: once the format learns that it moved, it protects
	// the commit it names then.
	ProtectedRef = "ref"
)
