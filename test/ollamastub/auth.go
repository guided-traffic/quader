package ollamastub

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The signature of Ollama's token request (server/auth.go and auth/auth.go of Ollama, formats/ollama.md R-OLL-006): the client sends
// GET <realm>?nonce&scope&service&ts (the query encoded by url.Values.Encode, so sorted) with Authorization: <the base64 SSH wire blob
// of its ed25519 public key>:<the base64 ed25519 signature> over GET,<that URL>,<base64 of the hex SHA-256 of an empty body>.

const keyType = "ssh-ed25519"

// TSWindow is how far the token request's ts may lie from the stub's clock, either way.
const TSWindow = 5 * time.Minute

// emptyBodyHash is base64(hex(sha256(""))), the third field of the signed text.
var emptyBodyHash = func() string {
	sum := sha256.Sum256(nil)
	return base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString(sum[:])))
}()

// wireBlob is the SSH wire form of an ed25519 public key: the type and the key, each prefixed by its length.
func wireBlob(pub ed25519.PublicKey) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(keyType)))
	out = append(out, keyType...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(pub))) //nolint:gosec // 32
	return append(out, pub...)
}

func parseWireBlob(b []byte) (ed25519.PublicKey, error) {
	field := func() ([]byte, bool) {
		if len(b) < 4 {
			return nil, false
		}
		n := int64(binary.BigEndian.Uint32(b))
		if n > int64(len(b)-4) {
			return nil, false
		}
		f := b[4 : 4+n]
		b = b[4+n:]
		return f, true
	}
	typ, ok1 := field()
	key, ok2 := field()
	if !ok1 || !ok2 || len(b) != 0 || string(typ) != keyType || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("not an ssh-ed25519 public key")
	}
	return ed25519.PublicKey(key), nil
}

// AuthorizedKey is the public key in the authorized_keys form, "ssh-ed25519 AAAA…".
func AuthorizedKey(pub ed25519.PublicKey) string {
	return keyType + " " + base64.StdEncoding.EncodeToString(wireBlob(pub))
}

// ParseAuthorizedKey reads a public key in the authorized_keys form; a comment after the key is ignored.
func ParseAuthorizedKey(s string) (ed25519.PublicKey, error) {
	f := strings.Fields(s)
	if len(f) < 2 || f[0] != keyType {
		return nil, fmt.Errorf("want %s AAAA…", keyType)
	}
	raw, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil {
		return nil, err
	}
	return parseWireBlob(raw)
}

// Fingerprint is the key's OpenSSH fingerprint, SHA256:<unpadded base64 of the SHA-256 of the wire blob>.
func Fingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(wireBlob(pub))
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// Sign is the Authorization value Ollama sends with its token request to the URL, as auth.Sign makes it with the key.
func Sign(key ed25519.PrivateKey, tokenURL string) string {
	sig := ed25519.Sign(key, signedText(tokenURL))
	pub, _ := key.Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(wireBlob(pub)) + ":" + base64.StdEncoding.EncodeToString(sig)
}

func signedText(tokenURL string) []byte {
	return []byte(http.MethodGet + "," + tokenURL + "," + emptyBodyHash)
}

// verify checks a token request's Authorization against the URL as received and the clock; it returns the key.
func verify(authorization, tokenURL, ts string, now time.Time) (ed25519.PublicKey, error) {
	keyB64, sigB64, ok := strings.Cut(authorization, ":")
	if !ok || strings.ContainsAny(authorization, " \t") {
		return nil, errors.New("the Authorization is not <public key>:<signature>")
	}
	blob, err1 := base64.StdEncoding.DecodeString(keyB64)
	sig, err2 := base64.StdEncoding.DecodeString(sigB64)
	if err1 != nil || err2 != nil || len(sig) != ed25519.SignatureSize {
		return nil, errors.New("the public key or the signature is not base64 of the right length")
	}
	pub, err := parseWireBlob(blob)
	if err != nil {
		return nil, err
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, errors.New("ts is not a time in Unix seconds")
	}
	if d := now.Sub(time.Unix(sec, 0)); d > TSWindow || d < -TSWindow {
		return nil, errors.New("ts is too far from the registry's clock")
	}
	if !ed25519.Verify(pub, signedText(tokenURL), sig) {
		return nil, errors.New("the signature does not verify")
	}
	return pub, nil
}

// serveToken answers Ollama's signed token request on the registry's host or the realm elsewhere.
func (s *Server) serveToken(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tokenURL := "https://" + r.Host + r.URL.EscapedPath() + "?" + r.URL.RawQuery
	pub, err := verify(r.Header.Get("Authorization"), tokenURL, q.Get("ts"), s.cfg.Now())
	if err != nil {
		writeRegistryError(w, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	fp := Fingerprint(pub)
	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	token := hex.EncodeToString(tok)
	s.mu.Lock()
	_, known := s.keys[fp]
	if known {
		s.tokens[token] = true
		s.tokenReqs = append(s.tokenReqs, TokenRequest{Host: r.Host, Service: q.Get("service"), Scope: q["scope"], Fingerprint: fp})
	}
	s.mu.Unlock()
	if !known {
		writeRegistryError(w, http.StatusUnauthorized, "UNAUTHORIZED", "the key "+fp+" is not registered")
		return
	}
	writeJSON(w, http.StatusOK, "application/json", map[string]string{"token": token})
}

// authorized reports whether a request carries a token the stub issued.
func (s *Server) authorized(r *http.Request) bool {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens[tok]
}

// challenged reports whether the registry answers a request with its challenge: every request without a token under Mode.Challenge,
// else a manifest GET with Ollama's User-Agent, as registry.ollama.ai answered on 2026-12-12 ([V-live]: its HEAD answered 200).
func (s *Server) challenged(r *http.Request, kind string) bool {
	if s.authorized(r) {
		return false
	}
	if s.Mode().Challenge {
		return true
	}
	return kind == KindManifest && r.Method == http.MethodGet && strings.HasPrefix(r.UserAgent(), "ollama/")
}

func (s *Server) challenge(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if s.Mode().RealmElsewhere {
		host = withPort(s.cfg.AuthHost, r.Host)
	}
	w.Header().Set("WWW-Authenticate", `Bearer realm="https://`+host+`/v2/token",service="ollama",scope="-"`)
	writeRegistryError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
}

// relabel is the request as the counter sees it: Ollama's signature has no scheme, so it is counted under the scheme "Signature"
// instead of its whole value.
func relabel(r *http.Request) *http.Request {
	a := r.Header.Get("Authorization")
	if a == "" || strings.Contains(a, " ") || !strings.Contains(a, ":") {
		return r
	}
	c := *r
	c.Header = r.Header.Clone()
	c.Header.Set("Authorization", "Signature")
	return &c
}
