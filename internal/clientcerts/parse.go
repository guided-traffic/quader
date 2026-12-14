// Package clientcerts is the administrator's named client certificates (repositories-and-proxy.md R-REPO-034): the store of the table
// client_certificates with its sealed private keys, the operations of the management API, and the replica's snapshot from which the TLS
// handshake of a remote repository takes the certificate its document names (remote.clientCertificate, outbound.CertificateSource).
// Each certificate names the hosts it may be presented to (Q-REPO-593). The expiry of every certificate is the gauge
// quader_client_certificate_expiry_timestamp_seconds{name}.
package clientcerts

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of an upload (api-and-ui.md R-API-017's key material).
const (
	// MaxPEMBytes bounds the PEM bundle of an upload, the chain and its key: the bound of a CA bundle.
	MaxPEMBytes = 64 << 10
	// MaxChain is the most certificates of one bundle: the leaf and its intermediates.
	MaxChain = 10
	// MaxHosts is the most host patterns of one certificate, the bound of a remote's extraHosts.
	MaxHosts = 20
)

// codeInvalidCertificate is the field code of a bundle that holds no readable chain and key.
const codeInvalidCertificate = "invalid_certificate"

var (
	nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	// hostRE is a host pattern in the spelling of a remote's extraHosts (R-REPO-024): a lower-case host name or address with the
	// wildcards * and ?, no port, no path.
	hostRE = regexp.MustCompile(`^[a-z0-9*?.\-_]{1,253}$`)
)

// Bundle is a parsed upload: the chain as PEM without the key, the key as one PEM block, and the facts of the leaf.
type Bundle struct {
	// ChainPEM holds the certificates of the upload in their order, the leaf first.
	ChainPEM []byte
	// KeyPEM is the private key's one PEM block as it was uploaded.
	KeyPEM []byte
	Leaf   Facts
}

// Facts are what the list shows of a leaf certificate.
type Facts struct {
	Subject   string
	Issuer    string
	NotBefore time.Time
	NotAfter  time.Time
	// Fingerprint is the SHA-256 of the leaf's DER form, lower-case hex.
	Fingerprint string
}

// factsOf reads the facts of a leaf.
func factsOf(c *x509.Certificate) Facts {
	sum := sha256.Sum256(c.Raw)
	return Facts{
		Subject: c.Subject.String(), Issuer: c.Issuer.String(),
		NotBefore: c.NotBefore.UTC(), NotAfter: c.NotAfter.UTC(), Fingerprint: hex.EncodeToString(sum[:]),
	}
}

// ParseBundle reads a PEM bundle of an upload: one or more CERTIFICATE blocks, the leaf first, and exactly one unencrypted private
// key (PKCS #8 "PRIVATE KEY", PKCS #1 "RSA PRIVATE KEY" or SEC 1 "EC PRIVATE KEY"). A password-protected key is the 422
// encrypted_key_unsupported, a key that is not the leaf's the 422 key_mismatch, anything else a field error at pointer.
func ParseBundle(raw []byte, pointer string) (Bundle, error) {
	if len(raw) > MaxPEMBytes {
		return Bundle{}, invalid(pointer, "is at most "+strconv.Itoa(MaxPEMBytes/1024)+" KiB")
	}
	var chain []*x509.Certificate
	var chainPEM bytes.Buffer
	var keyBlock *pem.Block
	rest := raw
	for {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			break
		}
		switch {
		case b.Type == "CERTIFICATE":
			c, err := x509.ParseCertificate(b.Bytes)
			if err != nil {
				return Bundle{}, invalid(pointer, "holds a certificate that does not parse: "+err.Error())
			}
			if len(chain) == MaxChain {
				return Bundle{}, invalid(pointer, "holds more than "+strconv.Itoa(MaxChain)+" certificates")
			}
			chain = append(chain, c)
			_ = pem.Encode(&chainPEM, &pem.Block{Type: "CERTIFICATE", Bytes: b.Bytes}) //nolint:errcheck // a bytes.Buffer does not fail
		case b.Type == "ENCRYPTED PRIVATE KEY" || encryptedLegacy(b):
			return Bundle{}, errs.E(errs.Unprocessable, errs.CodeEncryptedKeyUnsupported,
				"The private key is protected by a password; upload it unencrypted. Quader seals it at once.",
				errs.WithFields(errs.FieldError{
					Pointer: pointer, Code: errs.CodeEncryptedKeyUnsupported,
					Detail: "the key is encrypted; give it as PKCS #8, PKCS #1 or SEC 1 without a password",
				}))
		case b.Type == "PRIVATE KEY" || b.Type == "RSA PRIVATE KEY" || b.Type == "EC PRIVATE KEY":
			if keyBlock != nil {
				return Bundle{}, invalid(pointer, "holds more than one private key")
			}
			keyBlock = &pem.Block{Type: b.Type, Bytes: b.Bytes}
		default:
			return Bundle{}, invalid(pointer, "holds a PEM block of the type "+strconv.Quote(b.Type)+", which is neither a certificate nor a private key")
		}
	}
	switch {
	case len(chain) == 0:
		return Bundle{}, invalid(pointer, "holds no certificate: give the PEM blocks of the certificate chain, the leaf first, and of its private key")
	case keyBlock == nil:
		return Bundle{}, invalid(pointer, "holds no private key: give the key beside the certificate in the same bundle")
	}
	key, err := parseKey(keyBlock)
	if err != nil {
		return Bundle{}, invalid(pointer, "holds a private key that does not parse: "+err.Error())
	}
	if !publicMatches(chain[0].PublicKey, key) {
		return Bundle{}, errs.E(errs.Unprocessable, errs.CodeKeyMismatch,
			"The private key is not the key of the leaf certificate, the first certificate of the bundle.",
			errs.WithFields(errs.FieldError{
				Pointer: pointer, Code: errs.CodeKeyMismatch,
				Detail: "the private key does not match the first certificate; put the leaf certificate first",
			}))
	}
	return Bundle{ChainPEM: chainPEM.Bytes(), KeyPEM: pem.EncodeToMemory(keyBlock), Leaf: factsOf(chain[0])}, nil
}

// encryptedLegacy reports a key block encrypted the way of RFC 1421 (Proc-Type: 4,ENCRYPTED), which OpenSSL's traditional format
// writes.
func encryptedLegacy(b *pem.Block) bool {
	return b.Headers["Proc-Type"] == "4,ENCRYPTED"
}

// parseKey reads a key block of the three accepted forms.
func parseKey(b *pem.Block) (crypto.Signer, error) {
	var k any
	var err error
	switch b.Type {
	case "RSA PRIVATE KEY":
		k, err = x509.ParsePKCS1PrivateKey(b.Bytes)
	case "EC PRIVATE KEY":
		k, err = x509.ParseECPrivateKey(b.Bytes)
	default:
		k, err = x509.ParsePKCS8PrivateKey(b.Bytes)
	}
	if err != nil {
		return nil, err
	}
	s, ok := k.(crypto.Signer)
	if !ok {
		return nil, errors.New("the key cannot sign")
	}
	return s, nil
}

// publicMatches reports whether key is the private key of pub.
func publicMatches(pub any, key crypto.Signer) bool {
	type equaler interface{ Equal(crypto.PublicKey) bool }
	switch key.(type) {
	case *rsa.PrivateKey, *ecdsa.PrivateKey, ed25519.PrivateKey:
	default:
		return false
	}
	e, ok := key.Public().(equaler)
	return ok && e.Equal(pub)
}

// validateName checks a new certificate's name.
func validateName(name string) error {
	if nameRE.MatchString(name) {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "The client certificate breaks one or more rules.", errs.WithFields(errs.FieldError{
		Pointer: "/name", Code: "invalid_value",
		Detail: "is 1 to 64 lower-case letters, digits, dots, hyphens and underscores, starting with a letter or digit",
	}))
}

// checkHosts returns the host patterns of a new certificate in lower case, once each, in the order given: at least one and at most
// MaxHosts, each in the spelling of extraHosts. There is no default: a certificate is presented to no host its creator did not name.
func checkHosts(in []string) ([]string, error) {
	var fields []errs.FieldError
	switch {
	case len(in) == 0:
		fields = append(fields, errs.FieldError{
			Pointer: "/hosts", Code: "required",
			Detail: "names at least one host the certificate may be presented to, such as registry.partner.example or *.partner.example",
		})
	case len(in) > MaxHosts:
		fields = append(fields, errs.FieldError{Pointer: "/hosts", Code: "too_many", Detail: "at most " + strconv.Itoa(MaxHosts) + " patterns"})
	}
	out := make([]string, 0, len(in))
	for i, raw := range in {
		p := strings.ToLower(strings.TrimSpace(raw))
		if _, err := path.Match(p, ""); err != nil || !hostRE.MatchString(p) {
			fields = append(fields, errs.FieldError{
				Pointer: "/hosts/" + strconv.Itoa(i), Code: "invalid_pattern",
				Detail: "is a host name in lower case: letters, digits, '.', '-', '_', with * and ? as wildcards (*.partner.example), without port or path",
			})
			continue
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if len(fields) > 0 {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The client certificate breaks one or more rules.", errs.WithFields(fields...))
	}
	return out, nil
}

func invalid(pointer, detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "The client certificate breaks one or more rules.",
		errs.WithFields(errs.FieldError{Pointer: pointer, Code: codeInvalidCertificate, Detail: detail}))
}
