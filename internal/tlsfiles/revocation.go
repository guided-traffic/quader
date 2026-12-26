package tlsfiles

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"time"
)

const (
	// MaxCRLFile bounds a file of revocation lists, in bytes.
	MaxCRLFile = 4 << 20
	// maxSignatureAnswers bounds what a list remembers of which issuer certificates signed it; a further one is computed each time.
	maxSignatureAnswers = 256
	// maxLoggedLists bounds the lists the record of a load describes one by one.
	maxLoggedLists = 10
	// reasonRemoveFromCRL is the reason code of an entry that lifts a hold (RFC 5280 section 5.3.1): no revocation.
	reasonRemoveFromCRL = 8
)

// ErrNoRevocationList is the answer of a [Revocation] whose file never loaded: nothing is known about any certificate.
var ErrNoRevocationList = errors.New("the revocation lists have not loaded")

// RevokedError names the certificate a revocation list of its issuer lists.
type RevokedError struct {
	// Certificate is the client's certificate or an intermediate of its chain; nil when there was no verified chain to look at.
	Certificate *x509.Certificate
}

func (e *RevokedError) Error() string {
	if e.Certificate == nil {
		return "there is no verified certificate chain"
	}
	return "a revocation list of its issuer lists the certificate with the serial " + e.Certificate.SerialNumber.Text(16)
}

// Revocation is the revocation lists of one generation of the material (R-ARCH-035): signed lists of certificates to refuse. It is no
// proof that a certificate is not revoked: a list past its next update stays in use until a newer one loads. Safe for concurrent use.
type Revocation struct {
	lists   []*revocationList
	missing error // a configured file never loaded
	log     *slog.Logger
}

// Check admits a certificate when one of its verified chains, leaf first, holds no revoked certificate. A certificate of a chain is
// revoked when a list of the certificate after it names its serial number; the last one, a CA of the bundle, is looked up in no list.
// The error is a [*RevokedError], or wraps [ErrNoRevocationList] when a configured file never loaded.
func (v *Revocation) Check(chains [][]*x509.Certificate) error {
	if v == nil {
		return nil
	}
	if v.missing != nil {
		return fmt.Errorf("%w: %w", ErrNoRevocationList, v.missing)
	}
	revoked := &RevokedError{}
	for _, chain := range chains {
		c := v.revokedIn(chain)
		if c == nil && len(chain) > 0 {
			return nil
		}
		if revoked.Certificate == nil {
			revoked.Certificate = c
		}
	}
	return revoked
}

// revokedIn is the first certificate of the chain that a list of its issuer names, or nil.
func (v *Revocation) revokedIn(chain []*x509.Certificate) *x509.Certificate {
	for i := 0; i+1 < len(chain); i++ {
		for _, l := range v.lists {
			if l.signedBy(chain[i+1], v.log) && l.lists(chain[i].SerialNumber) {
				return chain[i]
			}
		}
	}
	return nil
}

// revocationList is what is kept of one list: its issuer, what its signature is checked with, its next update and its serial numbers.
type revocationList struct {
	issuer     string // for the log
	rawIssuer  []byte
	signed     x509.RevocationList // the three fields CheckSignatureFrom reads
	nextUpdate time.Time           // zero when the list states none
	serials    map[string]struct{}

	mu      sync.Mutex
	answers map[[sha256.Size]byte]bool // by the issuer certificate
}

func serialKey(n *big.Int) string { return string(n.Bytes()) }

func (l *revocationList) lists(serial *big.Int) bool {
	_, ok := l.serials[serialKey(serial)]
	return ok
}

// signedBy reports whether the list is one of the issuer: it carries the issuer's name and a signature the issuer's certificate
// verifies. A list that carries the name alone is not used, which is logged once per issuer certificate.
func (l *revocationList) signedBy(issuer *x509.Certificate, log *slog.Logger) bool {
	if !bytes.Equal(l.rawIssuer, issuer.RawSubject) {
		return false
	}
	key := sha256.Sum256(issuer.Raw)
	l.mu.Lock()
	answer, known := l.answers[key]
	l.mu.Unlock()
	if known {
		return answer
	}
	err := l.signed.CheckSignatureFrom(issuer)
	l.mu.Lock()
	_, known = l.answers[key]
	remember := !known && len(l.answers) < maxSignatureAnswers
	if remember {
		l.answers[key] = err == nil
	}
	l.mu.Unlock()
	if err != nil && remember {
		log.Warn("a revocation list names the issuer of a client certificate and is not signed by it; the list is not used for this issuer",
			"list_issuer", l.issuer, "issuer_serial", issuer.SerialNumber.Text(16), "error", err.Error())
	}
	return err == nil
}

// parsing lets one file of revocation lists be parsed at a time in the process: a parsed list takes several times its size, and many
// listeners may name one file.
var parsing sync.Mutex

// certificateIssuer is the OID of the extension of an entry of an indirect list: the entry names a certificate of another CA than the list's.
const certificateIssuer = "2.5.29.29"

// parseLists reads the revocation lists of a file: every "X509 CRL" block of a PEM file, or one list in DER. Text outside the blocks and
// other blocks are passed over; a block that does not decode is refused, because a list left out would admit what it lists.
func parseLists(data []byte) ([]*revocationList, error) {
	parsing.Lock()
	defer parsing.Unlock()
	begin := []byte("-----BEGIN ")
	if !bytes.Contains(data, begin) {
		l, err := parseList(data)
		if err != nil {
			return nil, err
		}
		return []*revocationList{l}, nil
	}
	if err := complete(data); err != nil {
		return nil, err
	}
	var out []*revocationList
	blocks := 0
	for rest := data; ; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			break
		}
		blocks++
		if b.Type != "X509 CRL" {
			continue
		}
		l, err := parseList(b.Bytes)
		if err != nil {
			return nil, fmt.Errorf("list %d: %w", len(out)+1, err)
		}
		out = append(out, l)
	}
	if blocks != bytes.Count(data, begin) {
		return nil, errors.New("a PEM block does not decode")
	}
	if len(out) == 0 {
		return nil, errors.New("holds no PEM block of the type X509 CRL")
	}
	return out, nil
}

// parseList reads one list and keeps what a check needs. Its next update is no reason to refuse it.
func parseList(der []byte) (*revocationList, error) {
	rl, err := x509.ParseRevocationList(der)
	if err != nil {
		return nil, fmt.Errorf("holds no revocation list that can be read: %w", err)
	}
	l := &revocationList{
		issuer: rl.Issuer.String(), rawIssuer: rl.RawIssuer, nextUpdate: rl.NextUpdate,
		signed:  x509.RevocationList{RawTBSRevocationList: rl.RawTBSRevocationList, Signature: rl.Signature, SignatureAlgorithm: rl.SignatureAlgorithm},
		serials: make(map[string]struct{}, len(rl.RevokedCertificateEntries)), answers: map[[sha256.Size]byte]bool{},
	}
	for _, e := range rl.RevokedCertificateEntries {
		for _, x := range e.Extensions {
			if x.Id.String() == certificateIssuer {
				return nil, fmt.Errorf("the list of %q is indirect: its entry %s names a certificate of another CA; each CA's own list is needed", l.issuer, e.SerialNumber.Text(16))
			}
		}
		if e.ReasonCode != reasonRemoveFromCRL && e.SerialNumber.Sign() >= 0 { // no certificate Go reads has a negative serial number
			l.serials[serialKey(e.SerialNumber)] = struct{}{}
		}
	}
	return l, nil
}

// earliestUpdate is the earliest next update the lists state; zero when none states one.
func earliestUpdate(lists []*revocationList) time.Time {
	var first time.Time
	for _, l := range lists {
		if !l.nextUpdate.IsZero() && (first.IsZero() || l.nextUpdate.Before(first)) {
			first = l.nextUpdate
		}
	}
	return first
}

// listAttrs describes the lists of a load for its log record.
func listAttrs(lists []*revocationList) []any {
	var each []string
	for _, l := range lists[:min(len(lists), maxLoggedLists)] {
		next := "none"
		if !l.nextUpdate.IsZero() {
			next = l.nextUpdate.UTC().Format(time.RFC3339)
		}
		each = append(each, fmt.Sprintf("%s: %d revoked, next update %s", l.issuer, len(l.serials), next))
	}
	return []any{"lists", len(lists), "content", each}
}
