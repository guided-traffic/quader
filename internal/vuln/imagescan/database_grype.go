package imagescan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/syncwrite"
)

// DatabaseFormat is what a pod's loader and its scanner know of the active tool's database (R-VULN-049, R-VULN-057): how one is
// loaded into its directory <images.database.dir>/<64 hex>, how a complete one is recognised, and when it was loaded.
type DatabaseFormat interface {
	// Tool is the tool whose database this is: trivy or grype.
	Tool() string
	// In reads the facts of the complete database whose directory is dir; found is false while the directory holds none.
	In(dir string) (DBMetadata, bool)
	// LoadedAt is when the loader wrote the database whose directory is dir (Q-VULN-213).
	LoadedAt(dir string) (time.Time, bool)
	// Load reads the database's bytes from r, size of them as the listing names them (0 when it names none), checks they are digest and
	// writes the database below dir, holding its room with hold before it writes. dir is the caller's, renamed into place afterwards.
	Load(ctx context.Context, r io.Reader, digest string, size int64, dir string, hold func(n int64) (func(), error)) (Unpacked, error)
}

// TrivyDatabase is Trivy's database: the layer of its OCI image, unpacked by Quader (UnpackDatabase).
type TrivyDatabase struct{}

var _ DatabaseFormat = TrivyDatabase{}

// Tool implements [DatabaseFormat].
func (TrivyDatabase) Tool() string { return ToolTrivy }

// In implements [DatabaseFormat].
func (TrivyDatabase) In(dir string) (DBMetadata, bool) { return DatabaseIn(dir) }

// LoadedAt implements [DatabaseFormat].
func (TrivyDatabase) LoadedAt(dir string) (time.Time, bool) { return LoadedAt(dir) }

// Load implements [DatabaseFormat].
func (TrivyDatabase) Load(ctx context.Context, r io.Reader, digest string, _ int64, dir string, hold func(n int64) (func(), error)) (Unpacked, error) {
	return UnpackDatabase(ctx, r, digest, dir, hold)
}

// The bounds of Grype's database (R-VULN-049, R-VULN-057).
const (
	// MaxGrypeArchiveBytes bounds the archive Grype's distribution publishes, tar.zst: 218 MB on 2026-12-11.
	MaxGrypeArchiveBytes = int64(2) << 30
	// GrypeExpansion is the room held for an import per byte of its archive, before it runs: the import of 2026-12-11 wrote 3,606 MiB of
	// a 208 MiB archive (17.3 times), with no temporary file beside it (R-VULN-046). Once the import is done, the room is what it wrote.
	GrypeExpansion = 20
	// GrypeSchema is the major schema version of Grype's database this release reads; the directory Grype opens below its root.
	GrypeSchema = "6"
	// grypeArchiveName is the archive while it is imported, removed afterwards; grypeMarkerName the facts the loader writes last.
	grypeArchiveName = "archive.tar.zst"
	grypeMarkerName  = "grype.json"
)

// grypeMarker is the file the loader writes into a complete Grype database's directory: the facts the import read of it. Its presence
// is the mark of a complete copy, as metadata.json is of Trivy's.
type grypeMarker struct {
	Built  time.Time `json:"built"`
	Schema string    `json:"schema"`
}

// GrypeDatabase is Grype's database: the archive of Grype's distribution, which Grype's own import turns into the directory a detector
// opens (<dir>/6/vulnerability.db and import.json).
type GrypeDatabase struct {
	// Binary is quader-grype, which imports.
	Binary string
}

var _ DatabaseFormat = GrypeDatabase{}

// Tool implements [DatabaseFormat].
func (GrypeDatabase) Tool() string { return ToolGrype }

// In implements [DatabaseFormat].
func (GrypeDatabase) In(dir string) (DBMetadata, bool) {
	b, err := os.ReadFile(filepath.Join(dir, grypeMarkerName)) //nolint:gosec // a path below the database directory, named by its digest
	if err != nil || len(b) > int(maxMetaBytes) {
		return DBMetadata{}, false
	}
	var m grypeMarker
	if err := json.Unmarshal(b, &m); err != nil || m.Built.IsZero() || !strings.HasPrefix(m.Schema, "v"+GrypeSchema+".") {
		return DBMetadata{}, false
	}
	return DBMetadata{UpdatedAt: m.Built}, true
}

// LoadedAt implements [DatabaseFormat].
func (GrypeDatabase) LoadedAt(dir string) (time.Time, bool) {
	fi, err := os.Stat(filepath.Join(dir, grypeMarkerName))
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}

// Load implements [DatabaseFormat]: the archive is hashed while it is written to dir, within its size, and imported by Grype only once
// its bytes are digest; the room of the import is held before it runs, GrypeExpansion times the archive. The import's own files stay
// below dir, and the archive goes once it is imported.
func (g GrypeDatabase) Load(ctx context.Context, r io.Reader, digest string, size int64, dir string, hold func(n int64) (func(), error)) (Unpacked, error) {
	if !ValidDigest(digest) {
		return Unpacked{}, fmt.Errorf("the database names %q, which is no sha256 digest", digest)
	}
	if size <= 0 || size > MaxGrypeArchiveBytes {
		return Unpacked{}, fmt.Errorf("the database's archive is %d bytes; its size must be named and at most %d", size, MaxGrypeArchiveBytes)
	}
	var releases []func()
	keep := false
	release := func() {
		for _, f := range releases {
			f()
		}
	}
	defer func() {
		if !keep {
			release()
		}
	}()
	held, err := hold(size)
	if err != nil {
		return Unpacked{}, fmt.Errorf("room for the archive (%d bytes): %w", size, err)
	}
	releases = append(releases, held)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Unpacked{}, err
	}
	archive := filepath.Join(dir, grypeArchiveName)
	if err := writeArchive(ctx, r, archive, digest, size); err != nil {
		return Unpacked{}, err
	}
	held, err = hold(size * GrypeExpansion)
	if err != nil {
		return Unpacked{}, fmt.Errorf("room for the import (%d bytes): %w", size*GrypeExpansion, err)
	}
	releases = append(releases, held)
	out, err := runTool(ctx, g.Binary, dir, Limits{StderrBytes: 4096}, []string{"import", "--archive", archive, "--db", dir})
	if err != nil {
		var se *ScanError
		if errors.As(err, &se) {
			return Unpacked{}, fmt.Errorf("the import of the database: %s", se.Detail)
		}
		return Unpacked{}, err
	}
	if err := os.Remove(archive); err != nil {
		return Unpacked{}, err
	}
	var facts struct {
		Built  string `json:"built"`
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(out, &facts); err != nil {
		return Unpacked{}, fmt.Errorf("the import's facts: %w", err)
	}
	built, err := time.Parse(time.RFC3339, facts.Built)
	if err != nil || !strings.HasPrefix(facts.Schema, "v"+GrypeSchema+".") {
		return Unpacked{}, fmt.Errorf("the imported database names the build time %q and the schema %q, not one of schema v%s", cut(facts.Built, 40), cut(facts.Schema, 16), GrypeSchema)
	}
	marker, err := json.Marshal(grypeMarker{Built: built.UTC(), Schema: facts.Schema})
	if err != nil {
		return Unpacked{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, grypeMarkerName), marker, 0o600); err != nil { //nolint:gosec // the caller's directory
		return Unpacked{}, err
	}
	// The room the database holds from now on is what the import wrote; the holds of the load go with Release.
	keep = true
	return Unpacked{Bytes: DirBytes(dir), Release: release, Metadata: DBMetadata{UpdatedAt: built.UTC()}}, nil
}

// writeArchive copies r to path within size bytes while hashing it; the bytes must be size long and digest.
func writeArchive(ctx context.Context, r io.Reader, path, digest string, size int64) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // a path below the caller's directory
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	n, err := syncwrite.Copy(f, io.TeeReader(io.LimitReader(contextReader{ctx, r}, size+1), sum), syncwrite.Every)
	if err != nil {
		return fmt.Errorf("the database's archive: %w", err)
	}
	if n != size {
		return fmt.Errorf("the database's archive is %d bytes, the listing names %d", n, size)
	}
	if got := "sha256:" + hex.EncodeToString(sum.Sum(nil)); got != digest {
		return fmt.Errorf("%w: the bytes read are %s, the database is %s", errLayerDigest, got, digest)
	}
	return f.Close()
}

// FormatOf is the database format of the tool; binary is quader-grype for Grype's.
func FormatOf(tool, binary string) DatabaseFormat {
	if tool == ToolGrype {
		return GrypeDatabase{Binary: binary}
	}
	return TrivyDatabase{}
}
