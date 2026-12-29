package pypi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// BlobReader opens a stored blob whole, verified against its digest; the composition root binds the blob store.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Runtimes reads the runtime a PyPI version declares (R-VULN-038, R-PYPI-023): its Requires-Python, a PEP 440 specifier set over
// Python's releases, as written. None declares none, and neither does a set PEP 440 does not read: pip ignores such a Requires-Python
// and installs the file on any Python.
func Runtimes(requiresPython string) []runtimes.Need {
	declared := strings.TrimSpace(requiresPython)
	if declared == "" {
		return nil
	}
	if _, err := pep440.ParseSpecifiers(declared); err != nil {
		return nil
	}
	return []runtimes.Need{{Product: runtimeeol.ProductPython, Declared: declared}}
}

// Dependencies reads the projects a PyPI version depends on from its Requires-Dist lines (R-API-086, R-PYPI-023): one row per line, the
// project by PEP 503's normalized name, the range the specifier set as written, "@ <url>" for a direct reference; the extras and the
// marker are not part of it. A line PEP 508 does not read is no dependency.
func Dependencies(requiresDist []string) []dependents.Dependency {
	var out []dependents.Dependency
	for _, line := range requiresDist {
		r, err := dist.ParseRequirement(line)
		if err != nil {
			continue
		}
		rng := r.Specifier
		if r.URL != "" {
			rng = "@ " + r.URL
		}
		out = append(out, dependents.Dependency{Name: names.Normalize(r.Name), Range: rng})
	}
	return out
}

// declared is the part of a version's attributes its runtime and its dependencies are read from (the format's versionAttributes).
type declared struct {
	RequiresPython string   `json:"requiresPython"`
	RequiresDist   []string `json:"requiresDist"`
}

// declaredOf reads the attributes of versions, for the task describe; attributes that do not parse declare nothing.
func declaredOf(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64]declared, error) {
	rs, err := qs.PyPIVersionAttributes(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]declared, len(rs))
	for _, r := range rs {
		var d declared
		_ = json.Unmarshal([]byte(r.Attributes), &d) // attributes that do not parse declare nothing
		out[r.ID] = d
	}
	return out, nil
}

// RuntimeSource reads the runtimes of PyPI versions from their stored attributes, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	ds, err := declaredOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(ds))
	for id, d := range ds {
		out[id] = Runtimes(d.RequiresPython)
	}
	return out, nil
}

// DependencySource reads the dependencies of PyPI versions from their stored attributes, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	ds, err := declaredOf(ctx, qs, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(ds))
	for id, d := range ds {
		out[id] = Dependencies(d.RequiresDist)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the runtime and the dependencies of a version, written by their extractors in the
// transaction of the upload that created the version.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, requiresPython string, requiresDist []string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := runtimes.Put(ctx, qs, versionID, Runtimes(requiresPython)); err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(requiresDist))
}

// VersionAttributes implements the port.
func (s *Store) VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(versionIDs))
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.PyPIVersionAttributes(ctx, versionIDs)
		if err != nil {
			return err
		}
		for _, r := range rs {
			out[r.ID] = []byte(r.Attributes)
		}
		return nil
	})
	return out, err
}

// readTimeout bounds the read of a source distribution up to its PKG-INFO for a version's page.
const readTimeout = 20 * time.Second

// CoreMetadata implements the port: the core metadata stored beside a live wheel of the version, read whole; else the PKG-INFO of a
// live source distribution in tar.gz, read through the format's reader within the default bounds of untrusted archives and readTimeout.
// A wheel of a remote whose .metadata no client fetched is no source, and neither is a zip source distribution, which would need ranged
// reads (the query's condition, the one VersionFiles asks). A file that cannot be read is skipped.
func (s *Store) CoreMetadata(ctx context.Context, versionID int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	var files []q.PyPICoreMetadataSourcesRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		files, err = qs.PyPICoreMetadataSources(ctx, q.PyPICoreMetadataSourcesParams{VersionID: versionID, MaxMetadata: dist.MaxMetadataBytes})
		return err
	})
	if err != nil {
		return nil, false, err
	}
	for _, f := range files {
		var raw []byte
		if f.Kind == rows.KindWheel {
			raw, err = s.companion(ctx, f)
		} else {
			raw, err = s.pkgInfo(ctx, f)
		}
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if err == nil && raw != nil {
			return raw, true, nil
		}
	}
	return nil, false, nil
}

// VersionFiles implements the port; on a replica without the blob store no file is one CoreMetadata reads.
func (s *Store) VersionFiles(ctx context.Context, versionIDs []int64) (map[int64]rows.VersionFiles, error) {
	out := make(map[int64]rows.VersionFiles, len(versionIDs))
	if len(versionIDs) == 0 {
		return out, nil
	}
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		held, err := qs.PyPIVersionFiles(ctx, q.PyPIVersionFilesParams{Ids: versionIDs, MaxMetadata: dist.MaxMetadataBytes})
		for _, v := range held {
			out[v.ID] = rows.VersionFiles{Wheel: v.Wheel, Sdist: v.Sdist, Readable: v.Readable && s.o.Blobs != nil}
		}
		return err
	})
	return out, err
}

// companion reads a wheel's stored core metadata whole, at most dist.MaxMetadataBytes.
func (s *Store) companion(ctx context.Context, f q.PyPICoreMetadataSourcesRow) ([]byte, error) {
	if len(f.CoreMetadataSha256) != 32 || f.CoreMetadataSize <= 0 || f.CoreMetadataSize > dist.MaxMetadataBytes {
		return nil, nil
	}
	body, err := s.o.Blobs.Open(ctx, digest(f.CoreMetadataSha256), f.CoreMetadataSize)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return io.ReadAll(io.LimitReader(body, dist.MaxMetadataBytes))
}

// pkgInfo reads the PKG-INFO of a stored tar.gz source distribution.
func (s *Store) pkgInfo(ctx context.Context, f q.PyPICoreMetadataSourcesRow) ([]byte, error) {
	file, err := dist.Parse(f.Filename)
	if err != nil || file.Extension != dist.ExtTarGz || len(f.Sha256) != 32 {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	m, err := dist.Read(ctx, blobSource{ctx: ctx, b: s.o.Blobs, sum: digest(f.Sha256), size: f.Size}, file, untrusted.DefaultLimits())
	if err != nil {
		return nil, err
	}
	return m.Raw, nil
}

// blobSource is a stored archive as dist.Read takes it: streamed from the blob store; a zip, which needs a ReaderAt, is not read.
type blobSource struct {
	ctx  context.Context //nolint:containedctx // dist.Source opens without a context; the read is bounded by its caller's
	b    BlobReader
	sum  [32]byte
	size int64
}

var errNoRanges = errors.New("pypi: the stored archive is read as a stream only")

func (s blobSource) Size() int64                    { return s.size }
func (s blobSource) Open() (io.ReadCloser, error)   { return s.b.Open(s.ctx, s.sum, s.size) }
func (s blobSource) ReaderAt() (io.ReaderAt, error) { return nil, errNoRanges }
