package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ItemsCopier is the optional hook of a format with package names that takes a copy into its repositories (storage.md R-STOR-019,
// Q-STOR-741, ADR-480): OnItemsCopied runs in the copy's transaction, once per unit (a version with its closure), after the platform has
// linked the target items to the source's blobs, and writes the target's rows from the source's rows, deciding as the format's publish
// decides: its tombstones and immutability, ownership (PackageWriter.Claim) and what only the target writes itself.
//
// Ownership: a copier claims the version it creates, stating a first one (OwnershipWrite.FirstVersion). Of files that join a version the
// target holds it need not: when it returns without a Claim of the target package and an item arrived that is not Unchanged, the host
// asks Claim as a publish of a further file (Q-STOR-861). It therefore takes the package's lock (PackageWriter.EnsureLocked) on every way
// that returns nil and may leave such an item: the package's row is locked before its claim. A file that belongs to a stored one (a
// provenance, a zip of the same content hash) and replaced another is refused, where a publish could not replace it (Q-STOR-862).
//
// A refusal is an errs.Error whose code the copy reports for each item of the unit; the platform rolls the unit back. A format with
// package names and a local class without it declares [Descriptor.NoCopy] and answers a copy into it with 422 copy_not_supported.
// [CapabilitiesOf] finds it.
type ItemsCopier interface {
	OnItemsCopied(ctx context.Context, tx Tx, e CopyEvent) error
}

// PropertyUnread ends the property, below the format's [Descriptor.PropertyPrefix], by which a remote repository marks a stored file that
// its own read found an upload would refuse ("npm.unread", storage.md Q-STOR-2210): the reader refused it, or it names another package or
// version than its path. The value is the code of the upload's refusal ([untrusted.UnreadCode]). The remote keeps serving the file; the
// platform refuses to copy a version that holds it, once for every format, before the target's [ItemsCopier] runs.
const PropertyUnread = untrusted.PropertyUnread

// PropertyUnreadBy ends the property beside [PropertyUnread] that names the release and the limits that refused the file last. The platform
// writes it after a second read ([Descriptor.MarksUnread]); a format neither reads nor writes it.
const PropertyUnreadBy = untrusted.PropertyUnreadBy

// CopyEvent is one unit of a copy as the target's format meets it. Packages is bound to Target; Data is the format's data port, which
// reads the source's rows as well, since one port serves every repository of the format.
type CopyEvent struct {
	Source RepoRef
	Target RepoRef
	// Items are the unit's files: each source item with the target item the platform linked to the same blob. A file the target held
	// with the same bytes already is among them, with Unchanged set.
	Items []CopiedItem
	// Package and Version name the source's version (normalized), empty for a unit that is no version. TargetPackage and TargetVersion
	// name it in the target: equal to them unless the request renamed it, which only a [VersionCopier] allows.
	Package, Version             string
	TargetPackage, TargetVersion string
	// SourceVersion is the source's version row, its package's display name and attributes in SourcePackage; zero for a unit that is
	// no version and for a version the source keeps no row of (an OCI remote's tag).
	SourceVersion VersionRow
	SourcePackage PackageRow
	// Actor is the principal id behind the copy, "" for none.
	Actor string
	// TargetConfig is the target repository's configuration document, as [Request].Repo.Config holds it for a publish: a copier reads
	// the settings a publish into the target applies (npm's latestGuard) from it. nil reads as the format's defaults.
	TargetConfig []byte
	Packages     PackageWriter
	Data         any
	// Note takes what the copier says of the version it took ([CopyEvent.Say]); nil where nobody reads it.
	Note func(CopyNote)
}

// CopyNote is what a copier says of a version it took, or found unchanged: something the person who copies should know that is no refusal
// (a Go version no checksum database verified, formats/go.md Q-GO-16940). The copy's result carries it at the version, a dry run's as well.
// Code is an entry of the API's list CopyNoteCode, for which the copy dialog has a sentence; Text says it in English with the names.
type CopyNote struct{ Code, Text string }

// Say hands a note of the unit's version to the copy; the last one said stands, and a refused unit's is dropped.
func (e CopyEvent) Say(n CopyNote) {
	if e.Note != nil {
		e.Note(n)
	}
}

// CopiedItem is one file of a unit: the source item, the target item linked to the same blob, and whether the target held those bytes
// at the path already.
type CopiedItem struct {
	Source ItemRef
	Target ItemRef
	// Version is the source item's version, 0 for a closure item that belongs to no version (an OCI blob).
	Version VersionID
	SHA256  []byte
	Size    int64
	// Unchanged says the target held the same bytes at the path before the copy.
	Unchanged bool
	// Replaced is the SHA-256 of the content an overwrite replaced at the target path, nil when the copy replaced nothing: the commit's
	// ReplacedSHA256 of a copy (an OCI tag that moved records the image it named, R-OCI-058).
	Replaced []byte
	// Read is what the closure read for the copier ([ClosureItem.Read]).
	Read any
}

// VersionCopier is the optional interface of a format whose version is more than the items of its version row (an OCI tag with its
// manifests and blobs, R-STOR-119, Q-STOR-740): VersionClosure names the source items the version needs to be whole in the target and
// each one's target path, read through the format's data port, for the version v.Package at v.Version of repo copied as v.TargetPackage
// at v.TargetVersion. A format without it copies the items of the version's row at their own paths. Another name or version reaches
// VersionClosure only where the format states [Descriptor.CopyRenames]; the platform refuses it of every other format with 422
// rename_not_supported (Q-STOR-771). A version the source keeps no row of (an OCI
// remote's tag, a cached document) is asked of VersionClosure as well, which answers 404 for one the source does not hold.
// [CapabilitiesOf] finds it.
type VersionCopier interface {
	VersionClosure(ctx context.Context, ports DataPorts, repo RepoRef, v CopyVersion) ([]ClosureItem, error)
}

// MoveKeeper is the optional hook of a format with a [VersionCopier] whose versions share items (OCI's and Ollama's manifests and blobs,
// storage.md Q-STOR-778): KeptByMove runs in a move's transaction, in the unit's savepoint, before the platform removes a moved version's
// sources, and names those of paths that something the move keeps in repo still names (another tag, a manifest the move does not take).
// The platform leaves them in the source, reported at level info as kept_in_source, and removes the rest with the reason move, so the
// format's removal takes what a delete of the version would and refuses nothing the source still needs. A format without it has the
// whole closure removed. [CapabilitiesOf] finds it.
type MoveKeeper interface {
	KeptByMove(ctx context.Context, tx Tx, ports DataPorts, repo RepoRef, paths []string) ([]string, error)
}

// CopyFetcher is the optional interface of a format whose remote repositories hold a file of a version only once a client asked for it,
// and whose version is not whole in a copy's target without it (a Helm chart's provenance file, storage.md Q-STOR-808, formats/helm.md
// Q-HELM-41). CopyFetches names, beside the canonical paths a version unit copied out of the remote repository repo holds, what the copy
// fetches through the remote before its transaction, as the copying caller's read through the format's own route; none for a unit that is
// whole. It reads what the remote stores through the format's data port and asks no upstream itself. Where it names a [CopyFetch.Listing],
// the copy fetches the listings first and asks a second time. A fetch the upstream answers with 404 is no refusal: the version has no such
// file, and the copy goes on without it.
// CopyFetchFailed names what the copy lacks where path could not be fetched for any other reason: an errs.Error with the format's own code
// and one sentence, which the copy reports for each item of the unit. It is told no cause: why the fetch failed, whose it was and whether
// another copy can help are the platform's to say, once for every format, and stand behind the format's sentence (storage.md Q-STOR-21860).
// [CapabilitiesOf] finds it.
type CopyFetcher interface {
	CopyFetches(ctx context.Context, ports DataPorts, repo RepoRef, paths []string) ([]CopyFetch, error)
	CopyFetchFailed(path string) error
}

// CopyFetch is what a copy fetches through its source remote (storage.md Q-STOR-36070): a file of the version at its canonical path, read
// at [DownloadPather]'s path where the format has one.
//
//	            read at          the caller may not read it       the fetch failed
//	a file      DownloadPath     the version is refused           the version is refused (CopyFetchFailed)
//	Optional    DownloadPath     the version is refused           the version goes on without it
//	Listing     Path itself      the route's own decision         CopyFetches is asked again without it
type CopyFetch struct {
	Path string
	// Optional says that the version is whole without the file.
	Optional bool
	// Listing says that Path is the client's path of an upstream's document that no copy takes and that names the version's files.
	Listing bool
}

// CopyVersion is the version a [VersionCopier] names the closure of: normalized names and versions. Path is the source path the copy
// names, "" for a copy of the version itself: a format whose version holds parts that stand for themselves (Conan's revisions) names the
// parts at and below it, any other the whole version. Target is the repository the copy goes to, the zero value where none is known yet:
// a format leaves out of the closure what the target holds and a copy must not replace (Q-ARCH-1403).
type CopyVersion struct {
	Package, Version             string
	TargetPackage, TargetVersion string
	Path                         string
	Target                       RepoRef
}

// ClosureItem is one item of a version's closure: the canonical path of the source item and the path it takes in the target. A source
// item may stand in a closure more than once with other targets (an OCI remote's manifest is its tag's content as well). Refusal, when
// set, is the format's refusal of an item the version needs and the source cannot give (a remote's layer it has not cached:
// oci_not_cached): the platform reports it for Source with the error's code and text and copies nothing of the unit. Document says that
// Source is no item but a document a remote stores for a while (Q-STOR-36070): a file its upstream may change, which becomes an item of the
// target with the bytes the remote holds now.
type ClosureItem struct {
	Source   string
	Target   string
	Refusal  error
	Document bool
	// Read is what the closure read of the source's stored documents for the copier, a [DocumentRead], which the platform hands on as
	// [CopiedItem.Read]: a copier reads nothing from the object store in its transaction and compares the documents' digests instead
	// (architecture.md R-ARCH-019). Where one was replaced since, the platform plans the version again and repeats the copy. nil for none.
	Read any
}
