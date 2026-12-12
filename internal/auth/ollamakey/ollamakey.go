// Package ollamakey reads an Ollama key, the public half of an Ollama server's ed25519 key that a user registers as a credential
// (identity-and-authentication.md R-AUTH-049), and verifies Ollama's signed token request with it (R-AUTH-050). It holds no state and
// reads no database: a forged request is refused here, before the authentication stage looks the key up.
package ollamakey

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Algorithm is the one key type Ollama makes (`~/.ollama/id_ed25519`) and the only one Quader accepts.
const Algorithm = ssh.KeyAlgoED25519

// Window is how far a signed request's ts may lie from the server's clock either way (Q-AUTH-682).
const Window = 300 * time.Second

// The reasons a key or a signed request is refused. Every one answers 401 at the token service and 422 at the registration.
var (
	ErrMalformed = errors.New("ollamakey: malformed")
	ErrAlgorithm = errors.New("ollamakey: not an ssh-ed25519 key")
	ErrTime      = errors.New("ollamakey: ts outside the window")
	ErrSignature = errors.New("ollamakey: the signature does not verify")
)

// Key is an Ollama server's public key.
type Key struct {
	pub ssh.PublicKey
	// Comment is the third field of the public key line, "" for none.
	Comment string
}

// ParsePublicKey reads the line of `~/.ollama/id_ed25519.pub`: `ssh-ed25519 <base64 wire blob> [comment]`. Another algorithm is
// [ErrAlgorithm], anything that is no single public key line [ErrMalformed].
func ParsePublicKey(line string) (Key, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.ContainsAny(line, "\r\n") {
		return Key{}, ErrMalformed
	}
	pub, comment, _, rest, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil || len(rest) != 0 {
		return Key{}, ErrMalformed
	}
	if pub.Type() != Algorithm {
		return Key{}, ErrAlgorithm
	}
	if strings.Fields(line)[0] != Algorithm {
		// The first field names the blob's algorithm; a line whose two disagree is no key a user copied.
		return Key{}, ErrMalformed
	}
	return Key{pub: pub, Comment: comment}, nil
}

// parseBlob reads the base64 SSH wire blob of a key, as the first field of Ollama's signature carries it.
func parseBlob(b64 string) (Key, error) {
	blob, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return Key{}, ErrMalformed
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		if algorithmOf(blob) != "" && algorithmOf(blob) != Algorithm {
			return Key{}, ErrAlgorithm
		}
		return Key{}, ErrMalformed
	}
	if pub.Type() != Algorithm {
		return Key{}, ErrAlgorithm
	}
	return Key{pub: pub}, nil
}

// algorithmOf is the first string of a wire blob, "" when there is none.
func algorithmOf(blob []byte) string {
	if len(blob) < 4 {
		return ""
	}
	n := int(blob[0])<<24 | int(blob[1])<<16 | int(blob[2])<<8 | int(blob[3])
	if n <= 0 || n > 64 || len(blob) < 4+n {
		return ""
	}
	return string(blob[4 : 4+n])
}

// Hash is the SHA-256 of the key's wire blob: the row's secret_sha256 (Q-AUTH-681).
func (k Key) Hash() [32]byte { return sha256.Sum256(k.pub.Marshal()) }

// Fingerprint is the OpenSSH fingerprint `SHA256:<base64>`, the one `ssh-keygen -lf` prints: the row's hint and what the user
// compares.
func (k Key) Fingerprint() string { return ssh.FingerprintSHA256(k.pub) }

// Line is the public key line in its canonical form, with the comment when there is one.
func (k Key) Line() string {
	l := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k.pub)))
	if k.Comment != "" {
		l += " " + k.Comment
	}
	return l
}

// IsZero reports a Key that holds no key.
func (k Key) IsZero() bool { return k.pub == nil }

// Signature is Ollama's Authorization value taken apart: the key it names and the signature.
type Signature struct {
	Key Key
	sig []byte
}

// Looks reports whether an Authorization value has the form of Ollama's signature: two base64 fields joined by a colon, without a
// scheme. Only the token service reads it; everywhere else a value of this form is no credential (R-AUTH-049).
func Looks(v string) bool {
	a, b, ok := strings.Cut(v, ":")
	return ok && a != "" && b != "" && !strings.ContainsAny(v, " \t")
}

// ParseAuthorization reads `<base64 SSH public key blob>:<base64 ed25519 signature>` (R-AUTH-050 step 1): the blob an ssh-ed25519
// key of 32 bytes, the signature 64 bytes.
func ParseAuthorization(v string) (Signature, error) {
	if !Looks(v) {
		return Signature{}, ErrMalformed
	}
	a, b, _ := strings.Cut(v, ":")
	k, err := parseBlob(a)
	if err != nil {
		return Signature{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(b)
	if err != nil || len(sig) != 64 {
		return Signature{}, ErrMalformed
	}
	return Signature{Key: k, sig: sig}, nil
}

// SignedData is what Ollama signs for a token request: `GET,<url>,<base64(hex(sha256("")))>`, the hash of the empty body.
func SignedData(url string) []byte {
	empty := sha256.Sum256(nil)
	return []byte("GET," + url + "," + base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(empty[:]))))
}

// CheckTime is step 2 of R-AUTH-050: ts is Unix seconds within [Window] of now either way.
func CheckTime(ts string, now time.Time) error {
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ErrTime
	}
	d := now.Unix() - sec
	if d < 0 {
		d = -d
	}
	if d > int64(Window/time.Second) {
		return ErrTime
	}
	return nil
}

// Verify is step 3 of R-AUTH-050: the signature verifies with the presented key over [SignedData] of url.
func (s Signature) Verify(url string) error {
	if s.Key.IsZero() {
		return ErrMalformed
	}
	if err := s.Key.pub.Verify(SignedData(url), &ssh.Signature{Format: Algorithm, Blob: s.sig}); err != nil {
		return ErrSignature
	}
	return nil
}

// VerifyRequest runs steps 1 to 3 of R-AUTH-050 in their order, none of which needs a database: the value parses, ts lies within
// the window, and the signature verifies over url, the URL the client built. It returns the key the request names, which step 4
// looks up by its [Key.Hash].
func VerifyRequest(authorization, url, ts string, now time.Time) (Key, error) {
	s, err := ParseAuthorization(authorization)
	if err != nil {
		return Key{}, err
	}
	if err := CheckTime(ts, now); err != nil {
		return Key{}, err
	}
	if err := s.Verify(url); err != nil {
		return Key{}, err
	}
	return s.Key, nil
}
