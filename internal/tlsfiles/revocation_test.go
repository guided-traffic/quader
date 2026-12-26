package tlsfiles_test

import (
	"bytes"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"log/slog"
	"math/big"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/tlsfiles"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// lists is a reloader of one file of revocation lists with the content.
func lists(t *testing.T, content []byte) (*tlsfiles.Reloader, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "ca.crl")
	tlstest.WriteFile(t, file, content)
	r, _ := listener(t, tlsfiles.Spec{CRLFiles: []string{file}})
	return r, file
}

// refuses reports whether the lists of the moment refuse the certificate that the CAs issued, the nearest first.
func refuses(t *testing.T, r *tlsfiles.Reloader, leaf *x509.Certificate, issuers ...*tlstest.CA) bool {
	t.Helper()
	err := r.Revocation().Check([][]*x509.Certificate{chain(leaf, issuers...)})
	var revoked *tlsfiles.RevokedError
	if err != nil && !errors.As(err, &revoked) {
		t.Fatalf("Check = %v", err)
	}
	return err != nil
}

func chain(leaf *x509.Certificate, issuers ...*tlstest.CA) []*x509.Certificate {
	out := []*x509.Certificate{leaf}
	for _, ca := range issuers {
		out = append(out, ca.Cert)
	}
	return out
}

// TestR_ARCH_035_WhatAFileOfRevocationListsMayHold: PEM with any number of lists or one list in DER, expired or not; everything else is
// refused with its cause, never loaded in part. Milliseconds, lists of a few hundred bytes and one file above the bound.
func TestR_ARCH_035_WhatAFileOfRevocationListsMayHold(t *testing.T) {
	a, b := tlstest.NewCA(t, "ca a"), tlstest.NewCA(t, "ca b")
	leafA, leafB := a.Issue(t, tlstest.Options{}).Cert, b.Issue(t, tlstest.Options{}).Cert
	listA, listB := a.Revoke(t, tlstest.List{Serials: []*big.Int{leafA.SerialNumber}}), b.Revoke(t, tlstest.List{Serials: []*big.Int{leafB.SerialNumber}})

	t.Run("R-ARCH-035 two lists in PEM, text and other blocks between them", func(t *testing.T) {
		content := append([]byte("Certificate Revocation List (CRL):\n    Version 2 (0x1)\n"), tlstest.ListPEM(listA)...)
		r, _ := lists(t, append(append(content, a.PEM...), tlstest.ListPEM(listB)...))
		if err := r.Loaded(); err != nil {
			t.Fatal(err)
		}
		if !refuses(t, r, leafA, a) || !refuses(t, r, leafB, b) || refuses(t, r, a.Issue(t, tlstest.Options{}).Cert, a) {
			t.Error("the lists do not refuse exactly what they name")
		}
	})

	t.Run("R-ARCH-035 one list in DER", func(t *testing.T) {
		if r, _ := lists(t, listA); r.Loaded() != nil || !refuses(t, r, leafA, a) || refuses(t, r, leafB, b) {
			t.Errorf("Loaded = %v", r.Loaded())
		}
	})

	t.Run("R-ARCH-035 a list with an issuing distribution point or a delta indicator is read as any other", func(t *testing.T) {
		number, _ := asn1.Marshal(1)
		for _, x := range []pkix.Extension{
			{Id: asn1.ObjectIdentifier{2, 5, 29, 28}, Critical: true, Value: []byte{0x30, 0x03, 0x81, 0x01, 0xff}}, // onlyContainsUserCerts
			{Id: asn1.ObjectIdentifier{2, 5, 29, 27}, Critical: true, Value: number},
		} {
			r, _ := lists(t, a.Revoke(t, tlstest.List{Serials: []*big.Int{leafA.SerialNumber}, Extensions: []pkix.Extension{x}}))
			if r.Loaded() != nil || !refuses(t, r, leafA, a) {
				t.Errorf("extension %s: Loaded = %v", x.Id, r.Loaded())
			}
		}
	})

	t.Run("R-ARCH-035 an entry that lifts a hold is no revocation", func(t *testing.T) {
		r, _ := lists(t, a.Revoke(t, tlstest.List{Entries: []x509.RevocationListEntry{
			{SerialNumber: leafA.SerialNumber, RevocationTime: time.Now(), ReasonCode: 8},
			{SerialNumber: big.NewInt(7), RevocationTime: time.Now(), ReasonCode: 1},
		}}))
		if refuses(t, r, leafA, a) || !refuses(t, r, a.Issue(t, tlstest.Options{Serial: big.NewInt(7)}).Cert, a) {
			t.Error("the reason of an entry is not read")
		}
	})

	pemA := tlstest.ListPEM(listA)
	broken := bytes.Replace(pemA, []byte("\nMI"), []byte("\n!!"), 1)
	other, _ := asn1.Marshal(pkix.Name{CommonName: "another ca"}.ToRDNSequence())
	for name, c := range map[string]struct {
		content []byte
		want    string
	}{
		"empty":                     {nil, "holds no revocation list"},
		"no list":                   {a.PEM, "no PEM block of the type X509 CRL"},
		"a cut block":               {append(bytes.Clone(pemA), pemA[:len(pemA)/2]...), "incomplete"},
		"a block that is no base64": {append(broken, tlstest.ListPEM(listB)...), "does not decode"},
		"a block that is no list":   {pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: a.Cert.Raw}), "list 1: holds no revocation list"},
		"cut DER":                   {listA[:len(listA)-10], "holds no revocation list"},
		"an indirect list": {a.Revoke(t, tlstest.List{Entries: []x509.RevocationListEntry{{
			SerialNumber: big.NewInt(9), RevocationTime: time.Now(),
			ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 29}, Critical: true, Value: other}},
		}}}), "is indirect"},
		"above the bound": {bytes.Repeat([]byte("\n"), tlsfiles.MaxCRLFile+1), "larger than 4 MiB"},
	} {
		t.Run("R-ARCH-035 refused: "+name, func(t *testing.T) {
			r, file := lists(t, c.content)
			err := r.Loaded()
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), file) {
				t.Fatalf("Loaded = %v, want %q and the file", err, c.want)
			}
			if err := r.Revocation().Check([][]*x509.Certificate{chain(leafB, b)}); !errors.Is(err, tlsfiles.ErrNoRevocationList) {
				t.Errorf("lists that never loaded: Check = %v", err)
			}
		})
	}
}

// TestR_ARCH_035_ALoadedRevocationListStaysInUse: a file that breaks and a next update that passes take no list out of use; the error is
// counted once and the gauge states the next update. A pass is called, nothing sleeps.
func TestR_ARCH_035_ALoadedRevocationListStaysInUse(t *testing.T) {
	ca := tlstest.NewCA(t, "ca")
	first, second := ca.Issue(t, tlstest.Options{}).Cert, ca.Issue(t, tlstest.Options{}).Cert
	file := filepath.Join(t.TempDir(), "ca.crl")
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	tlstest.WriteFile(t, file, ca.Revoke(t, tlstest.List{Serials: []*big.Int{first.SerialNumber}, NextUpdate: past}))
	r, reg := listener(t, tlsfiles.Spec{CRLFiles: []string{file}})
	if err := r.Loaded(); err != nil || !refuses(t, r, first, ca) {
		t.Fatalf("a list past its next update at start: %v", err)
	}
	if v, ok := metric(t, reg, tlsfiles.FamilyNextUpdate, file); !ok || v != float64(past.Unix()) {
		t.Errorf("next update = %v (%v), want %v", v, ok, past.Unix())
	}
	if _, ok := metric(t, reg, tlsfiles.FamilyExpiry, file); ok {
		t.Error("a list has a series of the certificate expiry, whose alert fires two weeks ahead")
	}

	tlstest.WriteFile(t, file, []byte("-----BEGIN X509 CRL-----\nMII"))
	for range 3 {
		if err := r.Reload(); err == nil {
			t.Fatal("the broken file is no problem of the pass")
		}
	}
	if r.Loaded() != nil || !refuses(t, r, first, ca) || refuses(t, r, second, ca) {
		t.Error("the broken file took the list out of use")
	}
	if v, _ := metric(t, reg, tlsfiles.FamilyReloadErrors, file); v != 1 {
		t.Errorf("reload errors = %v, want 1", v)
	}

	gen, next := r.Generation(), time.Now().Add(48*time.Hour).Truncate(time.Second)
	tlstest.WriteFile(t, file, tlstest.ListPEM(
		ca.Revoke(t, tlstest.List{Serials: []*big.Int{first.SerialNumber}, NextUpdate: next.Add(time.Hour)}),
		ca.Revoke(t, tlstest.List{Serials: []*big.Int{second.SerialNumber}, NextUpdate: next}),
	))
	if err := r.Reload(); err != nil || r.Generation() == gen {
		t.Fatalf("Reload = %v", err)
	}
	if !refuses(t, r, first, ca) || !refuses(t, r, second, ca) {
		t.Error("two lists of one issuer do not add up")
	}
	if v, _ := metric(t, reg, tlsfiles.FamilyNextUpdate, file); v != float64(next.Unix()) {
		t.Errorf("next update = %v, want the earlier one %v", v, next.Unix())
	}
}

// TestR_ARCH_035_WhichCertificatesAListIsAskedAbout: a chain is revoked by a list its own issuer signed, one clean chain admits, and the
// CA of the bundle is looked up in no list.
func TestR_ARCH_035_WhichCertificatesAListIsAskedAbout(t *testing.T) {
	root := tlstest.NewCA(t, "root")
	issuing := root.IssueCA(t, "issuing")
	leaf := issuing.Issue(t, tlstest.Options{}).Cert
	revokeIssuing := root.Revoke(t, tlstest.List{Serials: []*big.Int{issuing.Cert.SerialNumber}})

	r, _ := lists(t, revokeIssuing)
	if !refuses(t, r, leaf, issuing, root) {
		t.Error("a revoked intermediate is admitted")
	}
	if refuses(t, r, leaf, issuing) {
		t.Error("a CA of the bundle was looked up in a list")
	}
	if err := r.Revocation().Check([][]*x509.Certificate{chain(leaf, issuing, root), chain(leaf, issuing)}); err != nil {
		t.Errorf("one clean chain of two: %v", err)
	}
	if r.Revocation().Check(nil) == nil {
		t.Error("no verified chain was admitted")
	}

	// Another key under the issuer's name: the list is not used, and the log says so once.
	var out bytes.Buffer
	file := filepath.Join(t.TempDir(), "ca.crl")
	tlstest.WriteFile(t, file, tlstest.NewCA(t, "issuing").Revoke(t, tlstest.List{Serials: []*big.Int{leaf.SerialNumber}}))
	r = tlsfiles.New(tlsfiles.Spec{CRLFiles: []string{file}}, tlsfiles.Labels{Kind: tlsfiles.KindListener, Listener: "client"},
		tlsfiles.WithLogger(slog.New(slog.NewTextHandler(&out, nil))))
	for range 2 {
		if refuses(t, r, leaf, issuing) {
			t.Error("a list of another key was used")
		}
	}
	if n := strings.Count(out.String(), "is not signed by it"); n != 1 {
		t.Errorf("the unused list is logged %d times:\n%s", n, out.String())
	}
	if !strings.Contains(out.String(), "CN=issuing: 1 revoked, next update ") {
		t.Errorf("the load does not name the list:\n%s", out.String())
	}
}
