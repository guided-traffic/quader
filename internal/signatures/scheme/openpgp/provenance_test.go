package openpgp

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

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
// that names no digest and a cleartext that is no provenance are malformed. Unit, milliseconds, the committed fixture.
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

	k, kc := releaseKey(t)
	release, err := qopenpgp.ClearSign([]byte("Origin: Example\nSuite: stable\n"), []*qopenpgp.Key{k}, time.Now().Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	wantState(t, run(t, input(release, held, kc)), signatures.StateMalformed, signatures.ReasonContentUnreadable)
}
