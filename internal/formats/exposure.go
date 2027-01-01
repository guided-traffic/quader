package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/qname"
)

// ExposureDimensions say what exposure rules may narrow for the format
// (R-EP-012, R-EP-018). Whole names the classes whose repositories an endpoint
// exposes whole or not at all, each with the reason: a rule on one narrows
// nothing, since what a client reads of it cannot be cut to a subset (an RPM
// remote's metadata are signed by its upstream's key, formats/rpm.md Q-RPM-92).
// Register refuses a class the format does not support and an empty reason.
// Documents says that every path of the format without a package is a document
// the format cuts to the endpoint's view, or one that names no package (a key):
// the decision point decides a read of such a path on the repository, which an
// enabled rule of it exposes, where it hides a path without a package of a
// format with package names otherwise (endpoints.md Q-EP-115). RepositoryPaths
// reports whether one path without a package is an answer for the repository as
// a whole that names nothing it holds, where the format cuts no document (Go's
// relayed checksum database: `supported`, `latest`, a tile): the decision point
// decides it on the repository, the ceiling as a cut document (Q-EP-118) and
// every grant as the repository-level coordinate (authorization.md Q-AUTHZ-460);
// nil for none. The grants decide a cut document on its path. VersionCanon is
// the form in which the format asks the rules about a version, where that is not
// the descriptor's (Cargo asks with the build metadata, which its delivery rules
// leave out): a rule names a version in it (endpoints.md Q-EP-69).
type ExposureDimensions struct {
	Packages, Versions, Tags bool
	Whole                    map[Class]string
	Documents                bool
	RepositoryPaths          func(path string) bool
	VersionCanon             catalog.VersionCanon
}

// ExposureView answers what an endpoint exposes of the addressed repository. It is
// the shared half of a view: the package and the version. A format whose rules also
// narrow tags (Dimensions.Tags) reads them from the same value through an interface
// of its own, because what a tag is belongs to the format (Q-ARCH-257).
type ExposureView interface {
	Package(name string) bool
	Version(name, version string) bool
}

// ExposureQuery is the question what an endpoint exposes of a repository, asked outside a request of the format's protocol
// ([PathExposer]) and inside one alike, so that both roads share an answer a format keeps.
type ExposureQuery struct {
	// Repo stores the content; Addressed is the repository whose rules decide: the same, or the virtual one the client named.
	Repo      RepoRef
	Addressed qname.Repo
	// Endpoint and Fingerprint name the endpoint and the state of its rules for Addressed; View answers for them and is never nil.
	Endpoint, Fingerprint string
	View                  ExposureView
}

// PathExposer is an optional interface of a [Format] whose layout holds content under a name the exposure rules cannot decide: a digest
// (an image's manifest or layer), which is exposed when an exposed version reaches it, or a file name without a part of the version (an
// RPM's epoch), whose file is exposed by the version its row gives. The raw view of the files and the management API
// ask it after the decision point admitted the paths of files, never for a folder (Q-EP-119). For a format without one whose rules cut
// versions the core hides a stored file whose path names no version (Q-EP-78360): such a format's Classify names the version of every file
// that is of one, whole and as its path writes it, or says that its row names it (PathInfo.VersionInRow); a format whose file names leave a
// part of the version out answers for its stored paths itself.
type PathExposer interface {
	// Unexposed says for each path whether the endpoint does not expose it: it then answers as a path that holds nothing. It answers for
	// every path or fails.
	Unexposed(ctx context.Context, h Host, q ExposureQuery, paths []string) ([]bool, error)
}

// ExposureAdapter is a format's part of endpoint exposure (R-EP-018): the range
// syntax the decision point compiles rules with and the dimensions the rules may
// narrow. Which version is a pre-release is not asked here: it is the format's
// [ViewAdapter.Prerelease], beside its order (api-and-ui.md Q-API-433), and a format
// whose rules narrow versions has a view adapter (Register checks). Register puts
// both halves into the catalog as one [catalog.Versioning], and authz reads them
// there, so no bridge between the two exists (C-13). What an endpoint hides from a
// document is the format's own filter over [Request.Endpoint]: no core code calls a
// filter, so the contract has none (Q-ARCH-257).
type ExposureAdapter interface {
	// ValidateRange checks one range in the format's native syntax.
	ValidateRange(expr string) error
	// InRange reports whether a normalized version lies in a validated range.
	InRange(version, expr string) bool
	Dimensions() ExposureDimensions
}

// versioning is the catalog's [catalog.Versioning] of a format whose exposure rules narrow versions: the range syntax of its exposure
// adapter and the pre-release answer of its view adapter, so that the decision point and the screens cannot disagree on a version
// (Q-API-433). A string the view adapter ranks is a version; one it does not rank is a version of the format when the format's
// [catalog.VersionCanon] takes it (an image tag that is no version, `latest`, formats/oci.md Q-OCI-331): no pre-release, in no range, so
// only a rule's globs admit it. Every other string is no version of the format.
type versioning struct {
	x     ExposureAdapter
	v     ViewAdapter
	canon catalog.VersionCanon
}

var _ catalog.Versioning = versioning{}

func (s versioning) ValidateRange(expr string) error { return s.x.ValidateRange(expr) }

func (s versioning) InRange(version, expr string) bool { return s.x.InRange(version, expr) }

func (s versioning) Prerelease(version string) (pre, ok bool) {
	if k := s.v.SortKey(version); len(k) > 0 && k[0] == versionkey.Version {
		return s.v.Prerelease(version), true
	}
	if s.canon != nil {
		if _, ok := s.canon.Canonical(version); ok {
			return false, true
		}
	}
	return false, false
}
