package cran

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The kit's remote of the class remote (R-CRAN-015 to R-CRAN-018): an upstream root whose source index lists tinystub in the version the
// delivery checks keep and the one they refuse (write_PACKAGES with latestOnly FALSE lists both) and a second name, each file a few
// hundred bytes and named by its MD5sum, and an archive.rds of one older version of tinystub.

const (
	kitUpstream = "https://cran.kit.test/"
	kitPackage  = "tinystub"
	kitOther    = "otherstub"
	kitKept     = "1.3.7"
	kitRefused  = "0.9.1"
	kitArchived = "0.5.0"
)

// kitFile is the path of a version's source package of kitPackage.
func kitFile(v string) string {
	return dirSources + "/" + crantest.SourceFile(crantest.Source(kitPackage, v))
}

// kitRemote is the fake upstream: the source index of kitPackage in the given versions and kitOther as PACKAGES.gz, archive.rds, and
// every file, the archived one below Archive/.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	other := crantest.Source(kitOther, "2.0.0")
	entries := []string{crantest.Entry(other, crantest.Build(other), "")}
	m.Artifacts[dirSources+"/"+crantest.SourceFile(other)] = crantest.Build(other)
	for _, v := range versions {
		s := crantest.Source(kitPackage, v)
		entries = append(entries, crantest.Entry(s, crantest.Build(s), kitOther))
		m.Artifacts[kitFile(v)] = crantest.Build(s)
	}
	m.Docs[dirSources+"/"+FilePackagesGz] = crantest.Gzip(crantest.Index(entries...))
	old := crantest.Source(kitPackage, kitArchived)
	m.Docs[archivePath] = crantest.ArchiveRDS(kitPackage, len(crantest.Build(old)), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		crantest.SourceFile(old))
	m.Artifacts[dirSources+"/"+segArchive+"/"+kitPackage+"/"+crantest.SourceFile(old)] = crantest.Build(old)
	return m
}

// indexLinks reads the Path and File values of an index, gzip-compressed or plain, that name an address with a scheme: what R would
// fetch from outside the root.
func indexLinks(doc []byte) []string {
	b := doc
	if zr, err := gzip.NewReader(bytes.NewReader(doc)); err == nil {
		if plain, err := io.ReadAll(zr); err == nil {
			b = plain
		}
	}
	var out []string
	r := dcf.NewReader(bytes.NewReader(b), dcf.Options{})
	for {
		rec, err := r.Next()
		if err != nil {
			return out
		}
		for _, f := range []string{fieldPath, fieldFile} {
			if v := rec.Value(f); strings.Contains(v, "://") {
				out = append(out, v)
			}
		}
	}
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (an entry whose Path is an address of the upstream dropped),
// 22 (the search and the lookup over the source index and archive.rds), 23, 24 and 28 (the delivery rules over the source index and the
// files, the version plan), and the documents a remote renders. A file is fetched by the engine's download, whose admission the kit
// checks on the local class; the address a file is fetched from (Archive/, a Path) is the integration area cranremote's.
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	outside := crantest.Source("faraway", "1.0.0")
	linked := crantest.Gzip(crantest.Index(
		crantest.Entry(crantest.Source(kitPackage, kitKept), crantest.Build(crantest.Source(kitPackage, kitKept)), ""),
		crantest.Entry(outside, crantest.Build(outside), "", "Path: https://cran.kit.test/elsewhere"),
	))
	fx.Remote = &formattest.RemoteFixture{
		Upstream:      "https://cran.kit.test",
		Docs:          []formattest.RemoteDoc{{Name: "a source index with an entry outside the root", Path: dirSources + "/" + FilePackagesGz, Body: linked}},
		DownloadLinks: indexLinks,
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a repository root", Base: kitUpstream, Limit: 1, Search: "stub", Package: kitPackage, Absent: "absentstub",
		Malformed: "tiny stub", Documents: map[string][]byte{dirSources + "/" + FilePackagesGz: up.Docs[dirSources+"/"+FilePackagesGz], archivePath: up.Docs[archivePath]},
	}}}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		// PACKAGES is text; PACKAGES.gz and PACKAGES.rds are the same entries compressed, and archive.rds an RDS stream, which the
		// integration area cranremote holds to the rules.
		Listings:     []string{dirSources + "/" + FilePackages},
		Artifact:     kitFile(kitRefused),
		KeptArtifact: kitFile(kitKept),
		NoHeld: "an index lists the versions a client installs from its directory: a version the upstream stopped listing stays in " +
			"Meta/archive.rds, an RDS stream, while the remote holds it, and a name the upstream stopped listing keeps its newest stored " +
			"version in the index (formats/cran.md R-CRAN-016, TestR_CRAN_016_ServedIndex)",
	}
	remote := func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }
	on := &formattest.ContentRemote{URL: kitUpstream, Upstream: remote}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's source index", Path: dirSources + "/" + FilePackages, Remote: on},
		formattest.ContentCase{Name: "a remote's source index, gzip", Path: dirSources + "/" + FilePackagesGz, Remote: on},
		formattest.ContentCase{Name: "a remote's source index, RDS", Path: dirSources + "/" + FilePackagesRDS, Remote: on},
		formattest.ContentCase{Name: "a remote's archived versions", Path: archivePath, Remote: on},
		formattest.ContentCase{Name: "a remote's directory without an index", Path: "bin/windows/contrib/4.6/" + FilePackages, Remote: on, Status: http.StatusNotFound},
	)
}
