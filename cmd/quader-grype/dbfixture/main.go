// Command dbfixture writes the fixture database of Grype for the image scanning's tests (vulnerability-scanning.md R-VULN-057, Q-VULN-353):
// a database of Grype's schema v6 with the two advisories for Alpine 3.12 of the end-to-end case's image (CVE-2020-28928 in musl,
// CVE-2021-28831 in busybox, the advisories trivydbfixture writes for Trivy), packed with Grype's own archiver beside its listing
// latest.json, a few kilobytes. It is run once and its output committed:
//
//	cd cmd/quader-grype && go run ./dbfixture -out ../../internal/vuln/imagescan/testdata/grype/db
//
// Grype's own writer builds the SQLite file and Grype's own archiver the archive and the listing, so the fixture is what the tool
// writes, not a copy of its layout. It is a developer tool of the module of quader-grype, never part of the release image.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/anchore/grype/grype/db/data"
	"github.com/anchore/grype/grype/db/provider"
	db "github.com/anchore/grype/grype/db/v6"
	build "github.com/anchore/grype/grype/db/v6/build"
	"github.com/anchore/grype/grype/db/v6/build/transformers"
)

// advisory is one advisory of the fixture: the package of Alpine 3.12 it affects, the version that fixes it, and its details.
type advisory struct {
	id, pkg, fixed, severity, description string
}

// advisories name two of the four packages of the test's image below their fixed version, so the detection reports two findings.
var advisories = []advisory{
	{
		id: "CVE-2020-28928", pkg: "musl", fixed: "1.1.24-r10", severity: "medium",
		description: "In musl libc through 1.2.1, wcsnrtombs mishandles particular combinations of destination buffer size and source character limit.",
	},
	{
		id: "CVE-2021-28831", pkg: "busybox", fixed: "1.31.1-r20", severity: "high",
		description: "decompress_gunzip.c in BusyBox through 1.32.1 mishandles the error bit on the huft_build result pointer.",
	},
}

func main() {
	out := flag.String("out", "", "the directory the database, its archive and latest.json are written to")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "dbfixture: -out names the directory")
		os.Exit(2)
	}
	if err := write(*out); err != nil {
		fmt.Fprintln(os.Stderr, "dbfixture:", err)
		os.Exit(1)
	}
}

func write(out string) error {
	work, err := os.MkdirTemp("", "grype-dbfixture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	// The capture time of the provider names the archive; a fixed one keeps the name stable across runs of the generator.
	captured := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	states := provider.States{{Provider: "alpine", Version: 1, Processor: "quader-dbfixture", Timestamp: captured}}
	w, err := build.NewWriter(work, states, false, 0)
	if err != nil {
		return err
	}
	prov := &db.Provider{ID: "alpine", Version: "1", Processor: "quader-dbfixture", DateCaptured: &captured}
	alpine := &db.OperatingSystem{Name: "alpine", MajorVersion: "3", MinorVersion: "12"}
	for _, a := range advisories {
		vuln := &db.VulnerabilityHandle{
			Name: a.id, Status: db.VulnerabilityActive, ProviderID: prov.ID, Provider: prov,
			BlobValue: &db.VulnerabilityBlob{
				ID: a.id, Description: a.description,
				Severities: []db.Severity{{Scheme: db.SeveritySchemeCHMLN, Value: a.severity, Source: "alpine", Rank: 1}},
			},
		}
		pkg := db.AffectedPackageHandle{
			OperatingSystem: alpine,
			Package:         &db.Package{Name: a.pkg, Ecosystem: "apk"},
			BlobValue: &db.PackageBlob{CVEs: []string{a.id}, Ranges: []db.Range{{
				Version: db.Version{Type: "apk", Constraint: "< " + a.fixed},
				Fix:     &db.Fix{Version: a.fixed, State: db.FixedStatus},
			}}},
		}
		entry := data.Entry{DBSchemaVersion: db.ModelVersion, Data: transformers.RelatedEntries{VulnerabilityHandle: vuln, Provider: prov, Related: []any{pkg}}}
		if err := w.Write(entry); err != nil {
			_ = w.Close()
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := build.CreateArchive(work, "", nil); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}
	archives, err := filepath.Glob(filepath.Join(work, "*.tar.zst"))
	if err != nil || len(archives) != 1 {
		return errors.Join(err, fmt.Errorf("the archiver wrote %d archives", len(archives)))
	}
	for _, f := range []string{archives[0], filepath.Join(work, "latest.json")} {
		b, err := os.ReadFile(f) //nolint:gosec // the generator's own directory
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, filepath.Base(f)), b, 0o644); err != nil { //nolint:gosec // a committed fixture
			return err
		}
	}
	return nil
}
