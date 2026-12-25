package signing

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"

	"github.com/youmark/pkcs8"
)

// maxKeyPEM bounds an imported key's PEM: an ECDSA key is a few hundred bytes, and a key of another type, up to RSA of 16,384 bits, is still
// read to be refused by its type.
const maxKeyPEM = 16 << 10

// ErrKeyFormat is a private key that cannot be read. Its text never holds key material.
var ErrKeyFormat = errors.New("signing: the private key cannot be read")

// ParseKey reads an imported private key (R-SIG-047): one PEM block of PKCS#8 ("PRIVATE KEY"), SEC 1 ("EC PRIVATE KEY") or encrypted PKCS#8
// ("ENCRYPTED PRIVATE KEY", PBES2 as openssl writes it), whose passphrase is used for this call alone. The key must be of a type of
// KeyTypes (R-SIG-045, Q-SIG-427); another is refused with the list of the accepted ones, and a PKCS#1 block ("RSA PRIVATE KEY"), which
// holds an RSA key alone, by its type and unread, encrypted or not. PKCS#12 and the legacy encrypted PEM of OpenSSL (Proc-Type headers) are
// refused; the refusal names the form, never the key.
func ParseKey(text, passphrase []byte) (crypto.Signer, error) {
	if len(text) > maxKeyPEM {
		return nil, refuse(CheckMalformed, "the private key is larger than 16 KiB; an ECDSA key in PEM is a few hundred bytes")
	}
	b, rest := pem.Decode(bytes.TrimSpace(text))
	if b == nil {
		return nil, refuse(CheckMalformed, "the private key is not PEM; convert a PKCS#12 file with openssl pkcs12 -in <file> -nodes")
	}
	if len(bytes.TrimSpace(rest)) > 0 {
		return nil, refuse(CheckMalformed, "the private key field holds more than one PEM block; give the key alone and the certificates in the chain")
	}
	if b.Type == "RSA PRIVATE KEY" {
		return nil, refuse(CheckKeyType, "the key is RSA (a PKCS#1 block); %s%s", acceptedText, caMayBeRSA)
	}
	if _, legacy := b.Headers["Proc-Type"]; legacy {
		return nil, refuse(CheckMalformed, "the key is encrypted in OpenSSL's legacy PEM form; convert it with openssl pkcs8 -topk8 to an encrypted PKCS#8 key")
	}
	var (
		k   any
		err error
	)
	switch b.Type {
	case "PRIVATE KEY":
		k, err = x509.ParsePKCS8PrivateKey(b.Bytes)
	case "EC PRIVATE KEY":
		k, err = x509.ParseECPrivateKey(b.Bytes)
	case "ENCRYPTED PRIVATE KEY":
		if len(passphrase) == 0 {
			return nil, refuse(CheckMalformed, "the key is encrypted: give its passphrase")
		}
		if err := checkDerivation(b.Bytes); err != nil {
			return nil, err
		}
		kdfGate <- struct{}{}
		k, _, err = pkcs8.ParsePrivateKey(b.Bytes, passphrase)
		<-kdfGate
		if err != nil {
			return nil, refuse(CheckMalformed, "the encrypted key does not open with the passphrase")
		}
	default:
		return nil, refuse(CheckMalformed, "the PEM block is %s; give a PRIVATE KEY, EC PRIVATE KEY or ENCRYPTED PRIVATE KEY block", b.Type)
	}
	if err != nil {
		return nil, refuse(CheckMalformed, "%s", ErrKeyFormat.Error())
	}
	s, ok := k.(crypto.Signer)
	if !ok {
		return nil, refuse(CheckKeyType, "the key is %T; %s", k, acceptedText)
	}
	if _, err := KeyTypeOf(s.Public()); err != nil {
		return nil, err
	}
	return s, nil
}

// The bounds of the derivation that opens an encrypted PKCS#8 key (R-SIG-047). PBES2 names its own cost, and the derivation runs with
// it before the passphrase is judged: PBKDF2 with up to 2^31 iterations, scrypt with memory of 128·N·r bytes. OpenSSL writes PBKDF2
// with 2,048 iterations (OWASP asks 600,000 for SHA-256) and scrypt with N 16,384, r 8 and p 1, 16 MiB; the bounds leave room far
// above both.
const (
	maxPBKDF2Iterations = 10_000_000
	maxScryptMemory     = 256 << 20 // 128·N·r bytes
	maxScryptLanes      = 4
)

// kdfGate lets one passphrase derivation run at a time in the process, so that concurrent imports hold one bound's memory.
var kdfGate = make(chan struct{}, 1)

// The object identifiers of PBES2, PBKDF2 and scrypt, in dotted form.
const (
	oidPBES2  = "1.2.840.113549.1.5.13"
	oidPBKDF2 = "1.2.840.113549.1.5.12"
	oidScrypt = "1.3.6.1.4.1.11591.4.11"
)

// The ASN.1 of an encrypted PKCS#8 key as far as its cost is named (RFC 5958, RFC 8018, RFC 7914), in the shapes the library reads it
// in, so that what does not read here does not read there either.
type (
	encryptedKeyInfo struct {
		Algorithm pkix.AlgorithmIdentifier
		Data      []byte
	}
	pbes2Params struct {
		KDF    pkix.AlgorithmIdentifier
		Scheme pkix.AlgorithmIdentifier
	}
	pbkdf2Params struct {
		Salt       []byte
		Iterations int
		PRF        pkix.AlgorithmIdentifier `asn1:"optional"`
	}
	scryptParams struct {
		Salt []byte
		N    int
		R    int
		P    int
	}
)

// checkDerivation reads the key derivation an encrypted PKCS#8 key names and refuses one above the bounds before it runs. A key whose
// encryption does not read in the library's shapes is refused here as the library would refuse it, before anything derives.
func checkDerivation(der []byte) error {
	unreadable := refuse(CheckMalformed, "the encrypted key does not read as PKCS#8 encrypted with PBES2")
	var info encryptedKeyInfo
	if _, err := asn1.Unmarshal(der, &info); err != nil {
		return unreadable
	}
	if info.Algorithm.Algorithm.String() != oidPBES2 {
		return nil // the library takes PBES2 alone and refuses the rest without deriving
	}
	var p pbes2Params
	if _, err := asn1.Unmarshal(info.Algorithm.Parameters.FullBytes, &p); err != nil {
		return unreadable
	}
	switch {
	case p.KDF.Algorithm.String() == oidPBKDF2:
		var k pbkdf2Params
		if _, err := asn1.Unmarshal(p.KDF.Parameters.FullBytes, &k); err != nil {
			return unreadable
		}
		if k.Iterations > maxPBKDF2Iterations {
			return refuse(CheckMalformed, "the key's encryption asks for %d PBKDF2 iterations; a key is opened with at most %d (OpenSSL writes 2,048): encrypt it again with fewer",
				k.Iterations, maxPBKDF2Iterations)
		}
	case p.KDF.Algorithm.String() == oidScrypt:
		var k scryptParams
		if _, err := asn1.Unmarshal(p.KDF.Parameters.FullBytes, &k); err != nil {
			return unreadable
		}
		if k.N > maxScryptMemory/128 || k.R > maxScryptMemory/128 || int64(k.N)*int64(k.R)*128 > maxScryptMemory || k.P > maxScryptLanes {
			return refuse(CheckMalformed, "the key's encryption asks for scrypt with N %d, r %d and p %d; a key is opened with at most %d MiB (128·N·r bytes) and p %d (OpenSSL writes N 16384, r 8, p 1): encrypt it again with a smaller setting",
				k.N, k.R, k.P, maxScryptMemory>>20, maxScryptLanes)
		}
	}
	return nil
}
