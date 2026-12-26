package maven

import (
	"context"
	"crypto/sha1" //nolint:gosec // the upstream's checksum files of the kit's remote (R-MVN-014)
	"encoding/hex"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
)

// The kit's remote of the class remote (R-MVN-014): an upstream in the Maven 2 layout that holds one artifact with the version the
// delivery checks keep and the one they refuse, its document, and each version's POM and JAR of a few hundred bytes with their `.sha1`.

const (
	kitUpstream = "https://maven.kit.test/"
	kitGroup    = "org.acme"
	kitArtifact = "kit"
	kitPackage  = kitGroup + ":" + kitArtifact
	kitKept     = "1.2.0"
	kitRefused  = "1.9.7"
	kitDocument = "org/acme/kit/maven-metadata.xml"
)

// kitFile is the path of a version's file of the kit's artifact with the extension.
func kitFile(v, ext string) string { return "org/acme/kit/" + v + "/kit-" + v + "." + ext }

// kitDocumentOf is the artifact's document an upstream writes over the versions.
func kitDocumentOf(versions ...string) []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<metadata>\n  <groupId>org.acme</groupId>\n  <artifactId>kit</artifactId>\n  <versioning>\n")
	if len(versions) > 0 {
		b.WriteString("    <latest>" + versions[len(versions)-1] + "</latest>\n")
	}
	b.WriteString("    <versions>\n")
	for _, v := range versions {
		b.WriteString("      <version>" + v + "</version>\n")
	}
	b.WriteString("    </versions>\n    <lastUpdated>20261201100000</lastUpdated>\n  </versioning>\n</metadata>\n")
	return []byte(b.String())
}

// sha1Of is a file's `.sha1` as Maven Central writes it: the hex alone.
func sha1Of(b []byte) []byte {
	s := sha1.Sum(b) //nolint:gosec // see the import
	return []byte(hex.EncodeToString(s[:]))
}

// kitRemote is the fake upstream over the versions, the newest last: the document and the archetype catalogue list them and
// each has its POM and JAR with their `.sha1`.
func kitRemote(versions ...string) *formattest.MemRemote {
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = kitPackage + ":" + v
	}
	m := &formattest.MemRemote{
		Docs:      map[string][]byte{kitDocument: kitDocumentOf(versions...), archetypes.Name: catalogueOf("an archetype", entries...)},
		Artifacts: map[string][]byte{},
	}
	for _, v := range versions {
		for ext, body := range map[string][]byte{"pom": pomOf(kitGroup, kitArtifact, v), "jar": jarOf(kitPackage + ":" + v)} {
			m.Artifacts[kitFile(v, ext)] = body
			m.Docs[kitFile(v, ext)+".sha1"] = sha1Of(body)
		}
	}
	return m
}

// holdRefused stores what the remote holds of the refused version once its POM was cached: the version's row.
func holdRefused(h *formattest.Host) error {
	ctx := context.Background()
	return h.Write(ctx, nil, func(_ formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, h.Ref(), kitPackage, kitPackage)
		if err != nil {
			return err
		}
		_, err = w.InsertVersion(ctx, pkg, formats.NewVersion{Version: kitRefused, DisplayVersion: kitRefused})
		return err
	})
}

// remoteConformance adds the class remote's fixtures to the kit's: check 4 (Rewrite is the identity), 22 (the lookup over the artifact's
// document), 23 and 24 (the delivery rules and the held version over the artifact's document), 28 (the version plan: the POM) and 35 (the
// archetype catalogue on an endpoint with rules).
func remoteConformance(fx *formattest.Fixture) {
	up := kitRemote(kitKept, kitRefused)
	fx.Remote = &formattest.RemoteFixture{
		Upstream: strings.TrimSuffix(kitUpstream, "/"),
		Docs: []formattest.RemoteDoc{
			{Name: "an artifact's document", Path: kitDocument, Body: up.Docs[kitDocument]},
			{Name: "the archetype catalogue", Path: archetypes.Name, Body: up.Docs[archetypes.Name]},
		},
		Identity: "a maven-metadata.xml names versions, builds and plugin prefixes, never an address: a remote stores it as the upstream sent it",
	}
	fx.Catalogue = &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
		Name: "an upstream in the Maven 2 layout", Base: kitUpstream, Limit: 1, Package: kitPackage, Absent: "org.acme:absent", Malformed: "commons-lang3",
		Documents: map[string][]byte{kitDocument: kitDocumentOf("1.0.0", kitKept, kitRefused)},
	}}}
	fx.Exposure.Remote = &formattest.ExposedRemote{
		Upstream: kitUpstream, Remote: func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Package: kitPackage, Versions: []string{kitKept, kitRefused}, Hidden: kitRefused,
		Documents: []string{archetypes.Name, archetypes.Name + ".sha1"},
	}
	fx.Delivery = &formattest.DeliveryFixture{
		Remote:   func() *formattest.MemRemote { return kitRemote(kitKept, kitRefused) },
		Upstream: kitUpstream,
		Package:  kitPackage, Refused: kitRefused, Kept: kitKept,
		// The archetype catalogue lists every package and is no Listing: one with nothing to list is 404 (R-MVN-4900), where the check
		// wants an empty list. TestR_MVN_4900_ARemoteListsWhatItsCallerCanFetch holds it to the rules, the Exposure's Remote below to check 35.
		Documents: []string{kitDocument},
		// The POM is the version (Q-MVN-24): what a download ahead plans and a client's resolve reads first.
		Artifact:     kitFile(kitRefused, "pom"),
		KeptArtifact: kitFile(kitKept, "pom"),
		Held: &formattest.HeldFixture{
			Dropped: func() *formattest.MemRemote { return kitRemote(kitKept) },
			Hold:    holdRefused,
			Lists:   []string{kitDocument},
		},
	}
}
