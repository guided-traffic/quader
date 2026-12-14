package iface

import (
	"encoding/base64"
	"strings"
)

// signedKeyBlob is the start of the SSH wire blob of an ed25519 public key: the length and the name of the algorithm, then the
// length of the 32-byte key (RFC 8709).
const signedKeyBlob = "\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"

// signedKeyBytes and signedSignatureBytes are the lengths of an ed25519 public key and signature.
const (
	signedKeyBytes       = 32
	signedSignatureBytes = 64
)

// SignedTokenRequestWellFormed reports whether an Authorization value has the form of a signed token request, the credential the
// token service reads beside a token (identity-and-authentication.md R-AUTH-050 step 1): "<base64 SSH wire blob>:<base64
// signature>" without a scheme, the blob that of an ed25519 key of 32 bytes and the signature 64 bytes, both in standard base64 as
// the main installation decodes them.
// A Bastion holds no key and no clock of the request's signer, so it checks the form only and passes the value to the main
// installation, which verifies the time, the signature over the URL the client built and the key (Q-BAS-563). It says nothing about
// whom the request stands for.
func SignedTokenRequestWellFormed(v string) bool {
	a, b, ok := strings.Cut(v, ":")
	if !ok || strings.ContainsAny(v, " \t") {
		return false
	}
	blob, err := base64.StdEncoding.DecodeString(a)
	if err != nil || len(blob) != len(signedKeyBlob)+signedKeyBytes || !strings.HasPrefix(string(blob), signedKeyBlob) {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(b)
	return err == nil && len(sig) == signedSignatureBytes
}
