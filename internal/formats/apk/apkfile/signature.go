package apkfile

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// The signature types of a v2 signature member (apk-v2(5)) and the hash each signs with.
const (
	SigRSA    = "RSA"    // SHA-1
	SigRSA256 = "RSA256" // SHA-256
	SigRSA512 = "RSA512" // SHA-512
	SigDSA    = "DSA"    // read and recorded, never verified (H-4027)
)

const signaturePrefix = ".SIGN."

// maxKeyNameBytes bounds the name a signature gives its key: that of a file in /etc/apk/keys, and a file name has at most 255 bytes
// (formats/alpine.md Q-APK-93760).
const maxKeyNameBytes = 255

// Signature is one signature member of a v2 package or index: the entry .SIGN.<Type>.<KeyName> and its bytes.
type Signature struct {
	Type    string
	KeyName string // the file name of the key in /etc/apk/keys; a hint, not a proof
	Value   []byte
	// Offset and Size place the member in the file it was read from: its compressed bytes, which a detector keeps as the signature
	// object (formats/alpine.md R-APK-024).
	Offset, Size int64
}

// ParseSignatureName splits an entry name .SIGN.<type>.<key file name>; ok is false for any other name or type, and for a key name no file
// can have.
func ParseSignatureName(name string) (typ, key string, ok bool) {
	rest, found := strings.CutPrefix(name, signaturePrefix)
	if !found {
		return "", "", false
	}
	typ, key, found = strings.Cut(rest, ".")
	if !found || key == "" || len(key) > maxKeyNameBytes || strings.ContainsAny(key, "/\x00") {
		return "", "", false
	}
	switch typ {
	case SigRSA, SigRSA256, SigRSA512, SigDSA:
		return typ, key, true
	}
	return "", "", false
}

// ErrUnsupported is the error of a signature whose type Quader does not verify (DSA).
var ErrUnsupported = errors.New("the signature type is not verified")

// ErrBadSignature is the error of a signature that does not verify with the key.
var ErrBadSignature = errors.New("the signature does not verify")

// Hash returns the hash the signature's type signs with.
func (s Signature) Hash() (crypto.Hash, error) {
	switch s.Type {
	case SigRSA:
		return crypto.SHA1, nil
	case SigRSA256:
		return crypto.SHA256, nil
	case SigRSA512:
		return crypto.SHA512, nil
	}
	return 0, ErrUnsupported
}

// Verify checks the RSA PKCS#1 v1.5 signature over the signed bytes whose digests d holds: a package's compressed control member, an
// index's index member.
func (s Signature) Verify(pub *rsa.PublicKey, d Digests) error {
	h, err := s.Hash()
	if err != nil {
		return err
	}
	var sum []byte
	switch h {
	case crypto.SHA1:
		sum = d.SHA1
	case crypto.SHA256:
		sum = d.SHA256
	default:
		sum = d.SHA512
	}
	if len(sum) != h.Size() {
		return errors.New("the digest of the signed bytes is missing")
	}
	if err := rsa.VerifyPKCS1v15(pub, h, sum, s.Value); err != nil {
		return ErrBadSignature
	}
	return nil
}

// Sign makes the RSA256 signature member of keyName over the signed bytes, for a v2 index (R-APK-007): the RSA PKCS#1 v1.5
// signature over their SHA-256, one tar entry .SIGN.RSA256.<keyName>, the tar cut after the entry's data as abuild-sign cuts it, in
// a gzip member of its own.
func Sign(signer crypto.Signer, keyName string, d Digests) ([]byte, error) {
	if _, ok := signer.Public().(*rsa.PublicKey); !ok {
		return nil, errors.New("a v2 signature is made with an RSA key")
	}
	if len(d.SHA256) != crypto.SHA256.Size() {
		return nil, errors.New("the digest of the signed bytes is missing")
	}
	sig, err := signer.Sign(rand.Reader, d.SHA256, crypto.SHA256)
	if err != nil {
		return nil, err
	}
	return SignatureMember(SigRSA256, keyName, sig)
}

// SignatureMember writes one signature member: a gzip member of a tar that holds the one entry and no end-of-archive blocks.
func SignatureMember(typ, keyName string, sig []byte) ([]byte, error) {
	name := signaturePrefix + typ + "." + keyName
	if _, _, ok := ParseSignatureName(name); !ok || len(name) > 100 {
		return nil, fmt.Errorf("%q is no signature entry of at most 100 bytes", name)
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if err := writeSignatureEntry(zw, name, sig); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// writeSignatureEntry writes one ustar entry owned by root with modification time 0, without the end-of-archive blocks.
func writeSignatureEntry(w io.Writer, name string, data []byte) error {
	tw := tar.NewWriter(w)
	h := &tar.Header{
		Name: name, Mode: 0o644, Size: int64(len(data)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg,
		Uname: "root", Gname: "root", Format: tar.FormatUSTAR,
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	return tw.Flush()
}
