package adb

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/x509"
	"errors"
)

// hashSHA512 is the hash algorithm of a version 0 signature block over SHA-512, the one apk-tools writes [V-doc] and the one Quader
// verifies.
const hashSHA512 = 4

// ErrUnsupportedKey is the error of a key that is neither RSA nor ECDSA P-256.
var ErrUnsupportedKey = errors.New("the key is neither RSA nor ECDSA P-256")

// ErrNoTrustedSignature is the error of a file none of whose signature blocks names a key of the set, or whose first block that
// names one does not verify.
var ErrNoTrustedSignature = errors.New("no signature block verifies with a key of the set")

// KeyID is the key id a signature block names: the first 16 bytes of SHA-512 over the PKCS#1 RSAPublicKey of an RSA key, over the
// uncompressed point of an ECDSA key (R-APK-008, R-APK-010). The kinds are a switch: a key of another kind is ErrUnsupportedKey.
func KeyID(pub crypto.PublicKey) ([16]byte, error) {
	var der []byte
	switch k := pub.(type) {
	case *rsa.PublicKey:
		der = x509.MarshalPKCS1PublicKey(k)
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return [16]byte{}, ErrUnsupportedKey
		}
		b, err := k.Bytes()
		if err != nil {
			return [16]byte{}, err
		}
		der = b
	default:
		return [16]byte{}, ErrUnsupportedKey
	}
	sum := sha512.Sum512(der)
	var id [16]byte
	copy(id[:], sum[:16])
	return id, nil
}

// message is what a version 0 signature signs: the schema, the block's version, hash algorithm and key id, and the SHA-512 of the
// ADB block's payload. The signature is over the SHA-512 of this message, as observed in the files of apk mkndx and of OpenWrt.
func message(schema string, version, alg uint8, id [16]byte, adbSHA512 []byte) []byte {
	m := make([]byte, 0, 4+2+16+len(adbSHA512))
	m = append(m, schema...)
	m = append(m, version, alg)
	m = append(m, id[:]...)
	return append(m, adbSHA512...)
}

// verify checks one signature with one key.
func verify(pub crypto.PublicKey, schema string, s Signature, adbSHA512 []byte) bool {
	if s.Version != 0 || s.HashAlg != hashSHA512 {
		return false
	}
	digest := sha512.Sum512(message(schema, s.Version, s.HashAlg, s.KeyID, adbSHA512))
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA512, digest[:], s.Value) == nil
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(k, digest[:], s.Value)
	}
	return false
}

// Verify finds the first signature block whose key id names a key of keys and checks it with that key, as apk does: of several
// signatures the first by a trusted key decides (R-APK-012). It returns the index in keys of the key that verified.
func (f *file) verify(keys []crypto.PublicKey) (int, error) {
	ids := make([][16]byte, len(keys))
	for i, k := range keys {
		id, err := KeyID(k)
		if err != nil {
			return -1, err
		}
		ids[i] = id
	}
	for _, s := range f.signatures {
		for i, id := range ids {
			if s.Version != 0 || s.KeyID != id {
				continue
			}
			if verify(keys[i], f.schema, s, f.sha512) {
				return i, nil
			}
			return -1, ErrNoTrustedSignature
		}
	}
	return -1, ErrNoTrustedSignature
}

// sign makes the payload of a version 0 signature block over an ADB block whose SHA-512 is adbSHA512.
func sign(signer crypto.Signer, schema string, adbSHA512 []byte) ([]byte, error) {
	id, err := KeyID(signer.Public())
	if err != nil {
		return nil, err
	}
	digest := sha512.Sum512(message(schema, 0, hashSHA512, id, adbSHA512))
	sig, err := signer.Sign(rand.Reader, digest[:], crypto.SHA512)
	if err != nil {
		return nil, err
	}
	out := append([]byte{0, hashSHA512}, id[:]...)
	return append(out, sig...), nil
}
