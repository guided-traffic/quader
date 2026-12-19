package composer

import (
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1 (R-COMPOSER-011)
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The kit's remote of the class remote (R-COMPOSER-014 to R-COMPOSER-017): an upstream that holds one package with the version the
// delivery checks keep and the one they refuse, its two documents and each version's archive of a few hundred bytes on its own host, as a
// Satis repository serves them (archives on a second host are the integration tier's, test/integration/composerremote).

const (
	kitUpstream = "https://repo.kit.test/"
	kitPackage  = "kit/core"
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
	kitDev      = "dev-main"
)

// kitRoot is the upstream's packages.json, Packagist's form with a host-relative metadata-url.
var kitRoot = []byte(`{"packages":[],"metadata-url":"/p2/%package%.json","filter":{"metadata":true,"lists":{"malware":{"enabled":true}}}}`)

// kitArchive is the archive of a version of the kit's package.
func kitArchive(v string) []byte {
	return composertest.Archive(composertest.Spec{Name: kitPackage, Version: v})
}

// kitReference is the dist reference of a version: 40 hexadecimal digits, as a Git host's commit.
func kitReference(v string) string {
	sum := sha1.Sum([]byte("ref " + v)) //nolint:gosec // a commit-shaped token, no security
	return hex.EncodeToString(sum[:])
}

// kitEntry is the upstream's entry of a version: its dist on the second host, its source, and the archive's SHA-1.
func kitEntry(v string) string {
	n, _ := semver.Normalize(v)
	ref := kitReference(v)
	sum := sha1.Sum(kitArchive(v)) //nolint:gosec // Composer's shasum
	return `{"name":"` + kitPackage + `","version":"` + v + `","version_normalized":"` + n + `",` +
		`"dist":{"type":"zip","url":"https://repo.kit.test/zipball/kit/core/` + ref + `","reference":"` + ref + `","shasum":"` + hex.EncodeToString(sum[:]) + `"},` +
		`"source":{"type":"git","url":"https://git.kit.test/kit/core.git","reference":"` + ref + `"},"require":{"php":">=8.1"}}`
}

// kitDocument is the upstream's document of the versions, minified as Packagist serves it.
func kitDocument(versions ...string) []byte {
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = kitEntry(v)
	}
	return []byte(`{"minified":"composer/2.0","packages":{"` + kitPackage + `":[` + strings.Join(entries, ",") + `]}}`)
}

// kitDist is the remote's address of the archive of a version.
func kitDist(v string) string {
	return distPath(kitPackage, semver.ParseStability(v) == semver.Dev, kitReference(v), distZip)
}

// kitRemote is the fake upstream over the tagged versions, in the order the upstream lists them, and the dev version: both documents
// list them, and each has its archive.
func kitRemote(versions ...string) *formattest.MemRemote {
	m := &formattest.MemRemote{
		Docs: map[string][]byte{
			UpstreamDiscoveryPath:           kitRoot,
			documentPath(kitPackage, false): kitDocument(versions...),
			documentPath(kitPackage, true):  kitDocument(kitDev),
		},
		Artifacts: map[string][]byte{},
	}
	for _, v := range append(versions, kitDev) {
		m.Artifacts[kitDist(v)] = kitArchive(v)
	}
	return m
}

// storedDocuments stores the upstream's documents in the twin as the engine stores what it fetched, which an archive's fill and the
// version of a dist address read (commitFill, distVersion).
func storedDocuments(m *formattest.MemRemote) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		tw, ok := h.FormatData(ID).(*twin)
		if !ok {
			return errors.New("the host's data port is no twin")
		}
		for _, dev := range []bool{false, true} {
			p := documentPath(kitPackage, dev)
			tw.storeDocument(h.Ref().ID, p, m.Docs[p])
		}
		return nil
	}
}

// holdRefused stores what the remote holds of the refused version once its archive was cached: the version and its row with the entry.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	archive := kitArchive(kitRefused)
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitPackage, kitPackage)
		if err != nil {
			return err
		}
		if _, err := w.InsertVersion(ctx, pkg, formats.NewVersion{Version: kitRefused, DisplayVersion: kitRefused}); err != nil {
			return err
		}
		st, err := portOf(h.FormatData(ID))
		if err != nil {
			return err
		}
		n, _ := semver.Normalize(kitRefused)
		row := rows.Version{
			RepoID: h.Ref().ID, Name: kitPackage, Normalized: n, Version: kitRefused, SortKey: semver.Key(kitRefused),
			Entry: []byte(kitEntry(kitRefused)), State: rows.StateLive, SHA1: sha1.Sum(archive), SHA256: sha256.Sum256(archive), //nolint:gosec
		}
		return st.PutRemoteVersion(ctx, tx, row)
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (the rewrite of a document's dist), 6 (the upstream's
// packages.json), 22 (the lookup over the documents), 23 and 24 (the delivery rules and the held version over the documents) and 28 (the
// version plan: a version's archive).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	tagged, dev := documentPath(kitPackage, false), documentPath(kitPackage, true)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: strings.TrimSuffix(kitUpstream, "/"),
		Docs: []formattest.RemoteDoc{
			{Name: "the tagged versions' document", Path: tagged, Body: up.Docs[tagged]},
			{Name: "the dev versions' document", Path: dev, Body: up.Docs[dev]},
		},
		DownloadLinks: distURLs,
	}
	fx.Discovery = []formattest.DiscoveryCase{
		{Name: "Packagist's packages.json", Valid: true, Doc: []byte(`{"packages":[],"metadata-url":"https://repo.packagist.org/p2/%package%.json","providers-url":"/p/%package%$%hash%.json"}`)},
		{Name: "a host-relative metadata-url", Valid: true, Doc: kitRoot},
		{Name: "a Composer 1 repository", Doc: []byte(`{"packages":[],"providers-url":"/p/%package%$%hash%.json"}`)},
		{Name: "a metadata-url without %package%", Doc: []byte(`{"metadata-url":"/p2/all.json"}`)},
		{Name: "a metadata-url of another scheme", Doc: []byte(`{"metadata-url":"file:///etc/%package%"}`)},
		{Name: "a protocol-relative metadata-url", Doc: []byte(`{"metadata-url":"//evil.test/%package%.json"}`)},
		{Name: "a JSON array", Doc: []byte(`["metadata-url"]`)},
	}
	fx.Catalogue = catalogueFixture()
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		Documents:    []string{tagged},
		Seed:         storedDocuments(up),
		Artifact:     kitDist(kitRefused),
		KeptArtifact: kitDist(kitKept),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{tagged},
		},
	}
	fx.Probes = []string{kitDist(kitRefused)}
	remote := &formattest.ContentRemote{URL: kitUpstream, Upstream: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) }}
	fx.Content = append(fx.Content,
		formattest.ContentCase{Name: "a remote's packages.json", Path: FileRoot, Remote: remote},
		formattest.ContentCase{Name: "a remote's document", Path: tagged, Remote: remote},
		formattest.ContentCase{Name: "a remote's document, HEAD", Method: http.MethodHead, Path: tagged, Remote: remote},
		formattest.ContentCase{Name: "a remote's document of dev versions", Path: dev, Remote: remote},
		formattest.ContentCase{
			Name: "a remote's archive its documents do not name", Path: distPath(kitPackage, false, kitReference("9.9.9"), distZip),
			Seed: storedDocuments(up), Remote: remote, Status: http.StatusNotFound,
		},
	)
}

// distURLs are the dist urls of a document's entries, rewritten or not.
func distURLs(doc []byte) []string {
	var in struct {
		Packages map[string][]struct {
			Dist *struct {
				URL string `json:"url"`
			} `json:"dist"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(doc, &in); err != nil {
		return nil
	}
	var out []string
	for _, entries := range in.Packages {
		for _, e := range entries {
			if e.Dist != nil && e.Dist.URL != "" {
				out = append(out, e.Dist.URL)
			}
		}
	}
	return out
}

// catalogueFixture is check 22's case (R-COMPOSER-018): a Composer repository's documents, which the lookup reads by the package's name;
// the search is package COMPOSER-5's.
func catalogueFixture() *formattest.CatalogueFixture {
	docs := map[string][]byte{
		UpstreamDiscoveryPath:           kitRoot,
		documentPath(kitPackage, false): kitDocument("1.0.0", kitKept, kitRefused),
		documentPath(kitPackage, true):  kitDocument(kitDev),
	}
	return &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "a Composer repository's documents", Base: kitUpstream, Documents: docs, Limit: 1,
		Package: kitPackage, Absent: "kit/absent", Malformed: "kit core",
	}}}
}
