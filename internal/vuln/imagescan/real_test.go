package imagescan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// The proofs of the pinned analysers' command lines (R-VULN-041, R-VULN-057): the real program analyses an image of about a kilobyte
// (Alpine 3.12 with four packages, the image of the end-to-end case) into an analysis, and detects that analysis against the tool's
// fixture database, which names two of the four packages below their fix. They need the binary the unit tier does not ship, so each runs
// when its binary is named; `make test-analysers` builds or takes out both and runs them (CI: the job container-scan, which holds the
// pinned Trivy already).
//
//	QUADER_TEST_GRYPE_BIN   quader-grype, built from cmd/quader-grype
//	QUADER_TEST_TRIVY_BIN   the binary `make trivy` takes out of TRIVY_IMAGE (Linux)

// realAdvisories are the advisories both fixture databases name for the image: musl and busybox below their fix.
const realAdvisories = "CVE-2020-28928,CVE-2021-28831"

// realLimits are generous: the analysers run once, on a kilobyte.
var realLimits = Limits{Timeout: 2 * time.Minute, OutputBytes: 1 << 28, StderrBytes: 4096}

// alpineTar is the root file system of the Alpine image, an uncompressed tar.
func alpineTar(t *testing.T) []byte {
	t.Helper()
	apk := func(name, version, license string) string {
		return "P:" + name + "\nV:" + version + "\nA:x86_64\nL:" + license + "\no:" + name + "\nT:" + name + " of the fixture\n\n"
	}
	return tarOf(t, map[string]string{
		"etc/alpine-release": "3.12.0\n",
		"etc/os-release":     "NAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.12.0\nPRETTY_NAME=\"Alpine Linux v3.12\"\nHOME_URL=\"https://alpinelinux.org/\"\n",
		"lib/apk/db/installed": apk("musl", "1.1.24-r9", "MIT") + apk("busybox", "1.31.1-r19", "GPL-2.0-only") + apk("zlib", "1.2.11-r3", "Zlib") +
			apk("alpine-baselayout", "3.2.0-r7", "GPL-2.0-only"),
	}, false)
}

// layoutOf writes the OCI layout of an image through BuildLayout, as the scanner writes the layout of a stored image.
func layoutOf(t *testing.T, m memBlobs) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "layout")
	if _, err := BuildLayout(context.Background(), m, m.ref(), dir, lims(), nil); err != nil {
		t.Fatal(err)
	}
	return dir
}

// checkReadsEveryLayerType analyses one image of six layers, one per media type the scan admits, five of them empty archives and the
// package database in the last: a raised pin that drops a type or selects the layers another way finds no package (R-VULN-036).
func checkReadsEveryLayerType(t *testing.T, analyse func(layout, sbom, scratch string) error) {
	t.Helper()
	empty, alpine := make([]byte, 1024), alpineTar(t)
	m := imageOf(
		memLayer{ociTar, empty, digestStr(empty)},
		memLayer{ociGzip, gzipped(t, empty), digestStr(empty)},
		memLayer{ociZstd, zstdFrame(0x68, empty), digestStr(empty)},
		memLayer{dockerTar, empty, digestStr(empty)},
		memLayer{dockerGzip, gzipped(t, empty), digestStr(empty)},
		memLayer{dockerZstd, zstdFrame(0x68, alpine), digestStr(alpine)},
	)
	sbom := filepath.Join(t.TempDir(), "sbom.json")
	if err := analyse(layoutOf(t, m), sbom, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if packages, err := checkFile(t, sbom); err != nil || packages != 4 {
		t.Fatalf("the analysis counts %d packages (%v), want the image's four", packages, err)
	}
}

// checkFile is the worker's check of an analysis the analyser wrote.
func checkFile(t *testing.T, sbom string) (packages int, err error) {
	t.Helper()
	f, err := os.Open(sbom) //nolint:gosec // the test's own directory
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	_, packages, err = checkAnalysis(f, answerBounds)
	return packages, err
}

// checkRealDetection reads the report and the analysis the real analyser wrote and checks what both fixture databases make of the image.
func checkRealDetection(t *testing.T, tool, version, sbom, out string, parse func(io.Reader, int64) (Detection, error)) {
	t.Helper()
	f, err := os.Open(out) //nolint:gosec // the test's own directory
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	det, err := parse(f, 1<<28)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(det.Advisories))
	for _, a := range det.Advisories {
		ids = append(ids, a.ID)
	}
	sort.Strings(ids)
	if strings.Join(ids, ",") != realAdvisories || det.OSFamily != "alpine" || det.OSName != "3.12.0" {
		t.Fatalf("%s reported %v on %s %s, want %s on alpine 3.12.0", tool, ids, det.OSFamily, det.OSName, realAdvisories)
	}
	packages, err := checkFile(t, sbom)
	if err != nil {
		t.Fatalf("the analysis of %s fails the worker's check: %v", tool, err)
	}
	if packages != 4 {
		t.Errorf("the analysis of %s counts %d packages, want the image's four", tool, packages)
	}
	t.Logf("%s %s: %s %s, %v, %d packages", tool, version, det.OSFamily, det.OSName, ids, packages)
}

// R-VULN-057: quader-grype analyses the image with Syft, its loader's import makes the fixture archive (testdata/grype/db, written by
// Grype's own writer and archiver) a database, and the detector the scanner keeps open finds the image's two advisories, with the
// distribution covered. Unit with the binary, about 2 s, a kilobyte and a 5 KB archive.
func TestR_VULN_057_ThePinnedGrypeAnalysesAndDetectsTheAlpineImageAgainstItsImportedFixture(t *testing.T) {
	bin := os.Getenv("QUADER_TEST_GRYPE_BIN")
	if bin == "" {
		t.Skip("QUADER_TEST_GRYPE_BIN names quader-grype (make test-analysers)")
	}
	ctx := context.Background()
	archives, err := filepath.Glob(filepath.Join("testdata", "grype", "db", "*.tar.zst"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("the fixture archive: %v %v", archives, err)
	}
	b, err := os.ReadFile(archives[0])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	db := filepath.Join(t.TempDir(), "db")
	if err := os.Mkdir(db, 0o700); err != nil {
		t.Fatal(err)
	}
	hold := func(int64) (func(), error) { return func() {}, nil }
	if _, err := (GrypeDatabase{Binary: bin}).Load(ctx, bytes.NewReader(b), "sha256:"+hex.EncodeToString(sum[:]), int64(len(b)), db, hold); err != nil {
		t.Fatal(err)
	}
	if _, ok := (GrypeDatabase{}).In(db); !ok {
		t.Fatal("the imported database has no marker")
	}

	scratch := t.TempDir()
	g, err := NewGrype(ctx, bin, scratch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Close)
	dir := t.TempDir()
	sbom, out := filepath.Join(dir, "sbom.json"), filepath.Join(dir, "report.json")
	if err := g.Analyse(ctx, layoutOf(t, imageWith(alpineTar(t))), sbom, scratch, realLimits); err != nil {
		t.Fatal(err)
	}
	facts, err := g.DetectFacts(ctx, sbom, out, scratch, db, realLimits)
	if err != nil {
		t.Fatal(err)
	}
	if facts.EOL {
		t.Error("the fixture database dates no end of life, but the detection says the distribution's has passed")
	}
	checkRealDetection(t, ToolGrype, g.Version(), sbom, out, ParseGrypeReport)
	t.Run("it reads every layer type the scan admits", func(t *testing.T) {
		checkReadsEveryLayerType(t, func(layout, sbom, scratch string) error { return g.Analyse(ctx, layout, sbom, scratch, realLimits) })
	})
}

// R-VULN-041, R-VULN-048: the pinned Trivy analyses the image into an analysis and detects it against the fixture database
// (testdata/analyser/db, written by internal/tools/trivydbfixture), in the cache directory its loader writes. Unit with the binary, about
// 2 s, a kilobyte and the 128 KiB database.
func TestR_VULN_041_ThePinnedTrivyAnalysesAndDetectsTheAlpineImageAgainstItsFixture(t *testing.T) {
	bin := os.Getenv("QUADER_TEST_TRIVY_BIN")
	if bin == "" {
		t.Skip("QUADER_TEST_TRIVY_BIN names the binary of TRIVY_IMAGE (make test-analysers, Linux)")
	}
	ctx := context.Background()
	tr, err := NewTrivy(ctx, bin)
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	if err := os.Mkdir(filepath.Join(cache, "db"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"trivy.db", "metadata.json"} {
		b, err := os.ReadFile(filepath.Join("testdata", "analyser", "db", name)) //nolint:gosec // the package's fixture
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cache, "db", name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scratch, dir := t.TempDir(), t.TempDir()
	sbom, out := filepath.Join(dir, "sbom.json"), filepath.Join(dir, "report.json")
	if err := tr.Analyse(ctx, layoutOf(t, imageWith(alpineTar(t))), sbom, scratch, realLimits); err != nil {
		t.Fatal(err)
	}
	if err := tr.Detect(ctx, sbom, out, scratch, cache, realLimits); err != nil {
		t.Fatal(err)
	}
	checkRealDetection(t, ToolTrivy, tr.Version(), sbom, out, ParseReport)
	t.Run("it reads every layer type the scan admits", func(t *testing.T) {
		checkReadsEveryLayerType(t, func(layout, sbom, scratch string) error { return tr.Analyse(ctx, layout, sbom, scratch, realLimits) })
	})
}
