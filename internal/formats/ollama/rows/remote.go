package rows

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

// RemoteKey is the public half of an Ollama remote's own key (ollama_remote_keys, formats/ollama.md R-OLL-011, Q-OLL-10): the private
// half never crosses the data port, which signs with it (the port's SignTokenRequest).
type RemoteKey struct {
	// PublicKey is the key in the form of an authorized_keys line, "ssh-ed25519 AAAA…".
	PublicKey string
	// Fingerprint is the OpenSSH fingerprint, "SHA256:<unpadded base64>".
	Fingerprint string
	CreatedAt   time.Time
}

// HeldTag is a tag a remote repository holds (formats/ollama.md R-OLL-016): its cached document, which the upstream need not list any
// more, and the size of what its manifest names.
type HeldTag struct {
	Tag string
	// Digest is the SHA-256 of the manifest the tag names.
	Digest [32]byte
	// ContentSize is the sum of a model's config and layers, 0 for a list.
	ContentSize int64
	// Children are the recorded manifests of a list's children, with the size of what each names.
	Children  []HeldChild
	FetchedAt time.Time
}

// HeldChild is a child of a list a remote holds.
type HeldChild struct {
	Digest      [32]byte
	ContentSize int64
}

// keyType is the SSH name of an ed25519 key.
const keyType = "ssh-ed25519"

// emptyBodyHash is base64(hex(sha256(""))), the third field of the text Ollama signs for a request without a body.
var emptyBodyHash = func() string {
	sum := sha256.Sum256(nil)
	return base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(sum[:])))
}()

// wireBlob is the SSH wire form of an ed25519 public key: the type and the key, each prefixed by its length.
func wireBlob(pub ed25519.PublicKey) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(keyType)))
	out = append(out, keyType...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(pub))) //nolint:gosec // an ed25519 key is 32 bytes
	return append(out, pub...)
}

// AuthorizedKey is the public key as a line of authorized_keys, "ssh-ed25519 AAAA…", the form ollama.com and a Quader take it in.
func AuthorizedKey(pub ed25519.PublicKey) string {
	return keyType + " " + base64.StdEncoding.EncodeToString(wireBlob(pub))
}

// ParseAuthorizedKey reads an ed25519 public key in the form AuthorizedKey writes; a comment after the key is ignored.
func ParseAuthorizedKey(line string) (ed25519.PublicKey, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[0] != keyType {
		return nil, ErrNotEd25519
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return nil, ErrNotEd25519
	}
	want := wireBlob(make(ed25519.PublicKey, ed25519.PublicKeySize))
	if len(blob) != len(want) || string(blob[:len(want)-ed25519.PublicKeySize]) != string(want[:len(want)-ed25519.PublicKeySize]) {
		return nil, ErrNotEd25519
	}
	return ed25519.PublicKey(blob[len(want)-ed25519.PublicKeySize:]), nil
}

// Fingerprint is the key's OpenSSH fingerprint, SHA256:<unpadded base64 of the SHA-256 of the wire blob>.
func Fingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(wireBlob(pub))
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// ErrNotEd25519 is the refusal of a key that is no ed25519 key.
var ErrNotEd25519 = errors.New("rows: the key is no ed25519 private key")

// TokenRequestText is the text Ollama's token request to tokenURL is signed over, as Ollama's auth.Sign makes it (R-AUTH-050's form):
// "GET,<tokenURL>,<base64 of the hex SHA-256 of the empty body>". tokenURL is the request's URL as it is sent, its query included.
func TokenRequestText(tokenURL string) []byte {
	return []byte(strings.Join([]string{http.MethodGet, tokenURL, emptyBodyHash}, ","))
}

// TokenAuthorization is the Authorization value of Ollama's token request: the base64 SSH wire blob of the public key, a colon, and the
// base64 ed25519 signature of TokenRequestText. The data port signs with the remote's key; its private half never reaches this
// package (Q-ARCH-1503).
func TokenAuthorization(pub ed25519.PublicKey, sig []byte) string {
	return base64.StdEncoding.EncodeToString(wireBlob(pub)) + ":" + base64.StdEncoding.EncodeToString(sig)
}
