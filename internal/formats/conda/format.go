// Package conda is the format of conda channels (formats/conda.md R-CONDA-001 to R-CONDA-025): a repository is one channel with its
// subdirs, the sharded index of CEP-16 and the classic repodata.json of CEP-36 that conda, mamba and pixi read, and the publish of a
// .conda or .tar.bz2 file by PUT, which a pipeline sends with curl (Q-CONDA-4).
//
//	curl -T f.conda  ─▶ PUT <repo>/<subdir>/<file>                     ─▶ the file read, its record and its name's shard written (R-CONDA-008)
//	curl -T f.conda  ─▶ PUT /files/<p>/<r>/<subdir>/<file>             ─▶ the same publish
//	conda install    ─▶ GET <repo>/<subdir>/repodata_shards.msgpack.zst ─▶ the names and their shards' hashes, rendered (R-CONDA-006)
//	                    GET <repo>/<subdir>/<hex>.msgpack.zst           ─▶ a name's shard, written at the commit (R-CONDA-010)
//	                    GET <repo>/<subdir>/repodata.json[.zst]         ─▶ the classic index, rendered (R-CONDA-007)
//	                    GET <repo>/<subdir>/<file>                      ─▶ the stored item
//	items API, /files/ ─▶ DELETE of a file or a subdir                 ─▶ its record to the trash, its name's shard rewritten (R-CONDA-011)
//	copy, move         ─▶ a version from another Conda repository      ─▶ its records and its name's shards, as its upload's (copy.go)
//	remote             ─▶ the upstream's indexes stored, its shards and files fetched once and checked (R-CONDA-012 to R-CONDA-014)
//	virtual            ─▶ each name of a subdir from one member, its shards and files from that member (R-CONDA-017)
//
// The leaves version, condapkg and repodata order a version, read a package file and write the indexes. This package holds the routes,
// the publish, the storage hooks (hooks.go, delete.go, copy.go) over the data port (store.go) that internal/formatdata/conda implements, the
// indexes of a local repository (index.go, index_classic.go), the caller's filter (filter.go), the remote class (remote.go, remote_fill.go,
// handlers_remote.go) and the virtual class (virtual.go, handlers_virtual.go).
package conda

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-CONDA-1).
const ID formats.ID = "conda"

// Layout is the name of the format's one layout: `<subdir>/<file>` (R-CONDA-002).
const Layout = "conda"

// knownSubdirs returns the subdirs conda knows (conda 26.11.0's `KNOWN_SUBDIRS`): conda strips one of them from the end of a channel URL,
// so a repository keyed so cannot be read as a channel (Q-CONDA-18).
func knownSubdirs() []string {
	return []string{
		"emscripten-wasm32", "freebsd-64", "linux-32", "linux-64", "linux-aarch64", "linux-armv6l", "linux-armv7l", "linux-ppc64",
		"linux-ppc64le", "linux-riscv64", "linux-s390x", "noarch", "osx-64", "osx-arm64", "wasi-wasm32", "win-32", "win-64", "win-arm64",
		"zos-z",
	}
}

// Format implements formats.Format for conda channels.
type Format struct {
	formats.Base
	routes []formats.Route

	// relations is where the classic indexes this replica served last name other channels (relations.go).
	relations *relationsCache
	// pending is what the gate of a remote read for the fetches it let through (remote.go).
	pending *pendingFetches
	// refused are the forms of a subdir's index the upstreams refuse while they serve another (remote.go, Q-CONDA-69390).
	refused formats.RefusedForms
	// bounds are the bounds of a local repository's indexes ([Format.SetBounds]).
	bounds Bounds
	// maxListed bounds the files of one reading of a classic index (maxListedFiles), maxNames the names of one choice of a virtual
	// repository and those a caller's filter decides (repodata.MaxMergedNames), filterBatch the files it decides at once; a test lowers them.
	maxListed, maxNames, filterBatch int
	// merges holds a place for each filtered classic index that is made to be held (kept.go). The format is one value of the process, whose
	// heap the places are for.
	merges chan struct{}
	// now is the clock the seven days of a replaced shard are counted on (shardsSince); a test sets it to its twin's.
	now func() time.Time
}

var _ formats.Format = (*Format)(nil)

// Bounds are the bounds of a local repository's indexes.
type Bounds struct {
	// HeldIndex is what a request holds at most of a classic index, and of its compressed form (index_classic.go).
	HeldIndex int
	// KeptIndex is what the replica's rendition cache keeps at most of one document, 0 for nothing: a filtered index past it is not held
	// (kept.go). The composition root sets it ([Format.SetKeptIndex]).
	KeptIndex int
	// Shard is what an upload or a restore lets a name's shard hold at most: what Quader reads of one (Q-CONDA-1591).
	Shard untrusted.Limits
}

// DefaultBounds are the bounds of [New].
func DefaultBounds() Bounds {
	return Bounds{HeldIndex: heldIndexBytes, KeptIndex: heldIndexBytes, Shard: shardLimits()}
}

// SetBounds replaces the bounds before the format serves, so that a test crosses them with a few bytes.
func (f *Format) SetBounds(b Bounds) { f.bounds = b }

// SetKeptIndex sets [Bounds].KeptIndex before the format serves. Replicas of one process share the format, so the value it has is not
// written again.
func (f *Format) SetKeptIndex(n int) {
	if f.bounds.KeptIndex != n {
		f.bounds.KeptIndex = n
	}
}

// Bounds are the bounds the format serves with.
func (f *Format) Bounds() Bounds { return f.bounds }

// heldFiltered is what a request holds at most of a filtered index: no more than the cache keeps of it, so that no index is made to be held
// at every request (Q-CONDA-78090).
func (f *Format) heldFiltered() int { return min(f.bounds.HeldIndex, f.bounds.KeptIndex) }

// New creates the format.
func New() *Format {
	f := &Format{
		relations: &relationsCache{}, pending: &pendingFetches{}, bounds: DefaultBounds(), maxListed: maxListedFiles, maxNames: repodata.MaxMergedNames,
		filterBatch: filterBatch, merges: make(chan struct{}, maxMerges),
	}
	f.routes = f.buildRoutes()
	f.now = time.Now
	return f
}

// Descriptor returns the catalog entry of R-CONDA-001: the class local here, the class remote and its rows from remoteFacts (remote.go),
// the class virtual from virtualFacts (virtual.go).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Conda",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/conda/{project}/{key}/",
			PatternSubject:   formats.SubjectName,
			PackageNames:     true,
			// PackageDocumentPath reports ok false for every name, so a path pattern narrows no package (Q-AUTHZ-343).
			NoPackageDocument: "a conda channel has no document per package at a path of its name: a subdir's indexes list every package, and a name's shard is named by its hash",
			PriorityMembers:   true,
			PinsAndClaims:     true,
			// A local package name keeps remotes away from it: a write passes the ownership check with the name as the package
			// (R-CONDA-017).
			OwnershipDefault:  catalog.OwnershipEnforce,
			RefusedKeys:       knownSubdirs(),
			RefusedKeysReason: "conda reads a channel URL that ends in one of its subdirs as that subdir of the channel before it: a Conda repository's key is none of noarch, linux-64 and conda's other subdirs.",
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(), // conda, mamba and pixi read; a publish is curl's PUT (setup.go, R-CONDA-021)
		Names:           names{},
		PropertyPrefix:  "conda.",
		// The subdir, the build and the build number are the file's: one version has a file per subdir and build (Q-CONDA-33).
		FileProperties: []string{"conda.subdir", "conda.build", "conda.buildNumber", "conda.noarch"},
		// Any package file of a version: each is the whole version for its subdir and build (Q-CONDA-33).
		VersionFetch: formats.FetchAnyFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-CONDA-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// IngestOptions gives a stored package file its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: MediaType}
}

// Inspect reads the identity of a package file that reached the repository by a path of its layout (R-CONDA-004): the file is read as
// R-CONDA-004 says and must be the file its path names, in its subdir. A refusal is 422 content_refused; the publish answers the same
// refusals with 400 conda_invalid_package (upload.go).
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	cp, ok := parsePath(in.Path.Path)
	if !ok || cp.kind != kindFile {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no package file of the layout <subdir>/<name>-<version>-<build>.conda or .tar.bz2.")
	}
	p, err := condapkg.Read(ctx, in.Body, cp.file, cp.subdir, in.Limits)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	return &formats.Inspection{Package: p.Index.Name, Version: p.Index.Version, Properties: propertiesOf(p.Index)}, nil
}

// propertiesOf are a file's properties (R-CONDA-005) as its index.json names them.
func propertiesOf(ix condapkg.Index) map[string]string {
	return condapkg.Record{Index: ix}.Properties()
}

// names is the format's name rule (R-CONDA-003): CEP-26 allows no capital letter, so a name is compared as written and nothing is
// folded; a string that is no package name is refused unless it holds a pattern character, which passes through as it stands.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if condapkg.ValidName(name) || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}
