package clientcerts

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/secrets"
)

func testRing(t *testing.T) *secrets.KeyRing {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(b)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{path}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// row is a stored certificate as the snapshot's query returns it; the timestamps go through JSON so the test needs no driver type.
func row(t *testing.T, name, chain, sealed, subject string, notAfter time.Time) q.ListClientCertificatesRow {
	t.Helper()
	var r q.ListClientCertificatesRow
	if err := json.Unmarshal([]byte(`{"NotAfter":"`+notAfter.Format(time.RFC3339)+`"}`), &r); err != nil {
		t.Fatal(err)
	}
	r.Name, r.CertificatePem, r.PrivateKey, r.Subject, r.Hosts = name, chain, sealed, subject, []string{"*.partner.example"}
	return r
}

// TestR_REPO_034_TheSnapshotPresentsTheCertificateAndExportsItsExpiry: a stored certificate whose key opens is the pair the handshake
// presents, with its hosts; one whose key does not open, and a name the replica does not hold, fail with 502 upstream_secret_unavailable; the gauge
// quader_client_certificate_expiry_timestamp_seconds holds every stored certificate's notAfter and loses a deleted one.
func TestR_REPO_034_TheSnapshotPresentsTheCertificateAndExportsItsExpiry(t *testing.T) {
	ring := testRing(t)
	ca := issue(t, "Test CA", ecKey(t), nil, true)
	leaf := issue(t, "quader-client", ecKey(t), &ca, false)
	b, err := ParseBundle([]byte(leaf.certPEM()+pkcs8(t, leaf.key)), "/pem/value")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal(KeyColumn, secrets.Row("partner"), b.KeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	misplaced, err := ring.Seal(KeyColumn, secrets.Row("partner"), b.KeyPEM) // sealed for the row partner, stored as copied: it does not open there
	if err != nil {
		t.Fatal(err)
	}
	metrics := observability.NewMetrics("all")
	gauge := NewExpiryGauge(metrics)
	x := NewSnapshot(SnapshotOptions{Ring: ring, Expiry: gauge})
	partnerEnd := time.Date(2027, 6, 30, 12, 0, 0, 0, time.UTC)
	x.apply([]q.ListClientCertificatesRow{
		row(t, "partner", string(b.ChainPEM), sealed, b.Leaf.Subject, partnerEnd),
		row(t, "copied", string(b.ChainPEM), misplaced, b.Leaf.Subject, partnerEnd.Add(time.Hour)),
	})

	nc, err := x.Certificate("partner")
	if err != nil || nc.Certificate == nil || nc.Subject != "CN=quader-client" || len(nc.Certificate.Certificate) != 1 ||
		len(nc.Hosts) != 1 || nc.Hosts[0] != "*.partner.example" {
		t.Fatalf("partner: %+v %v", nc, err)
	}
	for _, name := range []string{"copied", "missing"} {
		var e *errs.Error
		if _, err := x.Certificate(name); !errors.As(err, &e) || e.Code != errs.CodeUpstreamSecretUnavailable || e.Kind != errs.UpstreamFailed {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if got := expiries(t, metrics); len(got) != 2 || got["partner"] != float64(partnerEnd.Unix()) {
		t.Fatalf("expiries %v, want partner at %d", got, partnerEnd.Unix())
	}

	x.apply([]q.ListClientCertificatesRow{row(t, "partner", string(b.ChainPEM), sealed, b.Leaf.Subject, partnerEnd)})
	if got := expiries(t, metrics); len(got) != 1 {
		t.Fatalf("after the delete of copied the gauge holds %v, want partner alone", got)
	}
}

// expiries reads the gauge's series by name from the registry.
func expiries(t *testing.T, m *observability.Metrics) map[string]float64 {
	t.Helper()
	families, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, f := range families {
		if f.GetName() != ExpiryMetric {
			continue
		}
		for _, s := range f.GetMetric() {
			for _, l := range s.GetLabel() {
				if l.GetName() == "name" {
					out[l.GetValue()] = s.GetGauge().GetValue()
				}
			}
		}
	}
	return out
}
