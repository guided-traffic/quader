package openpgp

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	qopenpgp "github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// helmFixture reads a file of the signed chart HELM-9 committed (test/integration/helmlocal/testdata): an archive of 211 bytes, its
// provenance of 556 bytes as `helm package --sign` writes one, and the signing key's public half.
func helmFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "test", "integration", "helmlocal", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer: an OCI chart's provenance layer, checked as the publisher's signature of the
// chart's manifest with the content locator "provenance:sha256:<chart layer>" (signatures.md Q-SIG-470), is valid when its signed text
// names the chart layer's SHA-256 and invalid (digest_mismatch) when the layer is another archive, whatever key signed it; a locator
// that names no digest, a cleartext that is no provenance and a layer with text before its signed message are malformed. Unit, milliseconds, the committed fixture.
func TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer(t *testing.T) {
	archive, prov := helmFixture(t, "signed-0.1.0.tgz"), helmFixture(t, "signed-0.1.0.tgz.prov")
	cert := anchors.OpenPGPCertificate{Armored: helmFixture(t, "publisher.asc")}
	blobs := pkitest.NewBlobs()
	manifest := blobs.Put([]byte(`{"schemaVersion":2,"layers":["the chart's manifest, the subject"]}`))
	input := func(object []byte, locator string, certs ...anchors.OpenPGPCertificate) scheme.Input {
		d := blobs.Put(object)
		return scheme.Input{
			Scheme: signatures.SchemeOpenPGP, Role: signatures.RolePublisher, ItemBlob: d, Subject: manifest, ContentBlob: d,
			ContentLocator: locator, Blobs: blobs, Keys: scheme.Keys{OpenPGP: certs}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
		}
	}
	sum := sha256.Sum256(archive)
	held := locatorProvenance + "sha256:" + hex.EncodeToString(sum[:])

	wantState(t, run(t, input(prov, held, cert)), signatures.StateValid, "")
	other := sha256.Sum256([]byte("another chart's archive"))
	wantState(t, run(t, input(prov, locatorProvenance+"sha256:"+hex.EncodeToString(other[:]), cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	wantState(t, run(t, input(prov, locatorProvenance+"sha256:9f86", cert)), signatures.StateMalformed, signatures.ReasonContentUnreadable)

	// A line no signature covers, in front of the signed message.
	before := append([]byte("reviewed and approved\n"), prov...)
	wantState(t, run(t, input(before, held, cert)), signatures.StateMalformed, signatures.ReasonContentUnreadable)

	k, kc := releaseKey(t)
	release, err := qopenpgp.ClearSign([]byte("Origin: Example\nSuite: stable\n"), []*qopenpgp.Key{k}, time.Now().Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	wantState(t, run(t, input(release, held, kc)), signatures.StateMalformed, signatures.ReasonContentUnreadable)
}

// TestR_OCI_060_AProvenanceLayerAboveTheBoundIsRefusedUnread: a chart's stored provenance layer is valid; one above the bound Helm reads
// is refused before any read (malformed, limits_exceeded), whether or not the object store holds it. A layer not stored yet never reaches
// the check: the job defers it (TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun of internal/signatures/job). Unit,
// milliseconds, the committed fixture.
func TestR_OCI_060_AProvenanceLayerAboveTheBoundIsRefusedUnread(t *testing.T) {
	archive, prov := helmFixture(t, "signed-0.1.0.tgz"), helmFixture(t, "signed-0.1.0.tgz.prov")
	cert := anchors.OpenPGPCertificate{Armored: helmFixture(t, "publisher.asc")}
	sum := sha256.Sum256(archive)
	layer := sha256.Sum256(prov)
	blobs := pkitest.NewBlobs()
	blobs.Put(prov)
	in := scheme.Input{
		Scheme: signatures.SchemeOpenPGP, Role: signatures.RolePublisher, ItemBlob: layer, ObjectSize: int64(len(prov)),
		Subject: sha256.Sum256([]byte("the chart's manifest")), ContentBlob: layer, ContentLocator: locatorProvenance + "sha256:" + hex.EncodeToString(sum[:]),
		Blobs: blobs, Keys: scheme.Keys{OpenPGP: []anchors.OpenPGPCertificate{cert}}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
	wantState(t, run(t, in), signatures.StateValid, "")

	big := in
	big.ObjectSize = chartarchive.MaxProvenanceBytes + 1
	wantState(t, run(t, big), signatures.StateMalformed, signatures.ReasonLimitsExceeded)
	big.Blobs = pkitest.NewBlobs()
	wantState(t, run(t, big), signatures.StateMalformed, signatures.ReasonLimitsExceeded)
}
