// Package ollamastub is the counting test upstream of quader's remote Ollama repositories (formats/ollama.md R-OLL-011 to R-OLL-014,
// R-OLL-016): a stub of registry.ollama.ai with the object store its blobs redirect to, a stub of Hugging Face's Ollama view with hf.co's
// redirect, its resolve and its CDN, and the CONNECT proxy an Ollama server of the e2e set reaches quader through (Q-OLL-15). Its answers
// are those registry.ollama.ai, hf.co and huggingface.co gave on 2026-12-11 and 2026-12-12 ([V-live]). The models are generated in code
// (corpus.go), every digest the SHA-256 of the bytes served, so every byte is the same on every run. It answers over TLS only, counts
// every request (test/stubkit) and fails on command (Mode).
//
// Hosts, told apart by the Host header on one listener:
//
//	the registry (every name that is none of the next five), registry.ollama.ai's shape
//	  GET|HEAD /v2/<ns>/<model>/manifests/<tag or digest>  the bytes as stored, Content-Type the manifest's type, Vary: Accept,
//	                                                       User-Agent, no Docker-Content-Digest; 404 MANIFEST_UNKNOWN
//	  HEAD     /v2/<ns>/<model>/blobs/<digest>            200, Content-Length
//	  GET      /v2/<ns>/<model>/blobs/<digest>            307 to the object store, X-Amz-Expires=86400
//	  GET      /v2/token?nonce&scope&service&ts           Ollama's signed token request: {"token":…}
//	  /v2/, tags/list, _catalog and every other path      404
//	the object store (Config.R2Host)    /ollama/docker/registry/v2/blobs/sha256/<hh>/<hex>/data?X-Amz-…: the blob, Range honoured;
//	                                    400 to a request with Authorization, 403 to a signature that does not match or has expired
//	the realm elsewhere (Config.AuthHost)  /v2/token as on the registry, named by the challenge under Mode.RealmElsewhere only
//	the Hub (Config.HubHost), huggingface.co's Ollama view
//	  GET|HEAD /v2/<org>/<repo>/manifests/<quant>          Content-Type application/json; charset=utf-8, the type in the document;
//	                                                       latest is the default quantisation; another case of the name: 307 to the
//	                                                       canonical one; an unknown quantisation 400; an unknown or private repo 401
//	  GET|HEAD /v2/<org>/<repo>/blobs/<digest>             the GGUF: 307 to resolve; a generated blob (config, template, params): 200
//	                                                       with its body and Location: ?__sign=<token>
//	  GET|HEAD /<org>/<repo>/resolve/main/<file>          302 to the CDN
//	hf.co (Config.HFCoHost)             every path: 307 to the same path on the Hub
//	the CDN (Config.CDNHost)            /repos/<repo id>/<hex>?Expires=&Signature=: the GGUF, Range honoured; 400 to Authorization
//
// Access, as registry.ollama.ai answers it: a request without a token is answered, except a manifest GET whose User-Agent is Ollama's
// (ollama/…), which is challenged with 401 Bearer realm="https://<host>/v2/token",service="ollama",scope="-". Mode.Challenge challenges
// every request of the registry that carries no token the stub issued. The token request is verified as Ollama signs it (Sign): the
// key's wire blob and signature, ts within five minutes of the stub's clock, the signature over GET,<the URL as received>,<base64 of the
// hex SHA-256 of nothing>, and the key one of AddKey's.
//
// The proxy (StartProxy) is a plain HTTP listener of its own that answers CONNECT only and tunnels to any host:port, counted as
// KindConnect with the target as its host.
//
// Use it in a Go test through New and Start, or as a process (cmd/ollamastub); a test reads what the upstream saw through Counts and
// TokenRequests, moves a tag with MoveTag and switches the failures with SetMode, or over the control API (/-/stub/) when the stub runs
// in a container.
package ollamastub

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// Default host names of the stub's hosts besides the registry.
const (
	// RegistryLoopbackHost is the registry's name when the stub listens on a loopback address.
	RegistryLoopbackHost = "ollama.localhost"
	DefaultR2Host        = "r2.localhost"
	DefaultAuthHost      = "auth.localhost"
	DefaultHubHost       = "hub.localhost"
	DefaultHFCoHost      = "hfco.localhost"
	DefaultCDNHost       = "cdn.localhost"
)

// Config configures a Server; the zero value serves the corpus without a control API.
type Config struct {
	// R2Host, AuthHost, HubHost, HFCoHost and CDNHost are the host names (without port) of the five other hosts; empty means the
	// Default constants. The listener's certificate has to carry them.
	R2Host, AuthHost, HubHost, HFCoHost, CDNHost string
	// ControlToken enables the control API under /-/stub/ for requests with this bearer token; empty: there is none.
	ControlToken string
	// Logger receives one line per request; nil discards.
	Logger *slog.Logger
	// Now is the stub's clock (the token request's ts, the links' expiry); nil means time.Now.
	Now func() time.Time
	// ProxyDial dials a CONNECT's target; nil means a net.Dialer.
	ProxyDial func(network, addr string) (net.Conn, error)
}

// Mode holds the failure switches. A list names models ("<ns>/<model>", without case) or, for Corrupt, blobs ("sha256:<hex>").
type Mode struct {
	// Challenge answers every request of the registry that carries no token the stub issued with the Bearer challenge.
	Challenge bool `json:"challenge,omitempty"`
	// RealmElsewhere names the token service on Config.AuthHost in the challenge, a realm on another host than the request's.
	RealmElsewhere bool `json:"realmElsewhere,omitempty"`
	// Gone answers the models as models the upstream does not have.
	Gone []string `json:"gone,omitempty"`
	// Corrupt serves the blobs with their last byte changed, wherever they are served.
	Corrupt []string `json:"corrupt,omitempty"`
	// Mislabel serves the models' manifests as model lists.
	Mislabel []string `json:"mislabel,omitempty"`
	// Down answers 503 to every request but the control API's and the proxy's.
	Down bool `json:"down,omitempty"`
}

func (m Mode) clone() Mode {
	return Mode{
		Challenge: m.Challenge, RealmElsewhere: m.RealmElsewhere, Gone: slices.Clone(m.Gone), Corrupt: slices.Clone(m.Corrupt),
		Mislabel: slices.Clone(m.Mislabel), Down: m.Down,
	}
}

// TokenRequest is a token request the stub granted.
type TokenRequest struct {
	Host        string   `json:"host"`
	Service     string   `json:"service"`
	Scope       []string `json:"scope"`
	Fingerprint string   `json:"fingerprint"`
}

// Server is the stub. It is safe for concurrent use.
type Server struct {
	cfg     Config
	counter stubkit.Counter

	mu        sync.Mutex
	mode      Mode
	models    map[string]*model // by the folded name
	keys      map[string]ed25519.PublicKey
	tokens    map[string]bool
	tokenReqs []TokenRequest
}

// ErrUnknown reports a model or a tag the stub does not have.
var ErrUnknown = errors.New("no such model or tag")

// New creates a Server.
func New(cfg Config) (*Server, error) {
	for _, d := range []struct {
		field *string
		def   string
	}{{&cfg.R2Host, DefaultR2Host}, {&cfg.AuthHost, DefaultAuthHost}, {&cfg.HubHost, DefaultHubHost}, {&cfg.HFCoHost, DefaultHFCoHost}, {&cfg.CDNHost, DefaultCDNHost}} {
		if *d.field == "" {
			*d.field = d.def
		}
		*d.field = strings.ToLower(*d.field)
	}
	names := []string{cfg.R2Host, cfg.AuthHost, cfg.HubHost, cfg.HFCoHost, cfg.CDNHost}
	slices.Sort(names)
	if len(slices.Compact(names)) != 5 {
		return nil, errors.New("ollamastub: the object store, realm, Hub, hf.co and CDN hosts need five names")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Server{cfg: cfg}
	s.resetAllLocked()
	return s, nil
}

func (s *Server) resetAllLocked() {
	s.mode = Mode{}
	s.models = defaultCorpus()
	s.keys = map[string]ed25519.PublicKey{}
	s.tokens = map[string]bool{}
	s.tokenReqs = nil
	s.counter.Reset()
}

// Counts returns a snapshot of the request counters. The control API is not counted.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }

// Reset zeroes the request counters and forgets the token requests; the mode, the keys, the tokens and the corpus stay.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counter.Reset()
	s.tokenReqs = nil
}

// ResetAll returns the stub to its start: counters zero, no switch, no key, no token, the corpus as generated.
func (s *Server) ResetAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetAllLocked()
}

// SetMode replaces the switches.
func (s *Server) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = m.clone()
}

// Mode returns the switches.
func (s *Server) Mode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode.clone()
}

// AddKey registers a public key in the authorized_keys form ("ssh-ed25519 AAAA… [comment]") whose signed token requests the stub
// grants, as ollama.com grants the keys of an account.
func (s *Server) AddKey(authorized string) error {
	pub, err := ParseAuthorizedKey(authorized)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[Fingerprint(pub)] = pub
	return nil
}

// TokenRequests returns the token requests granted since the last reset, oldest first.
func (s *Server) TokenRequests() []TokenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.tokenReqs)
}

// MoveTag makes the upstream publish a new manifest under a tag of a model of the registry: the next generation of its params, whose
// digest and the config's change; the older manifests and blobs stay readable by digest. It returns the new manifest's digest.
func (s *Server) MoveTag(name, tag string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[strings.ToLower(name)]
	if m == nil || m.hub {
		return "", fmt.Errorf("model %s: %w", name, ErrUnknown)
	}
	if _, ok := m.tags[strings.ToLower(tag)]; !ok {
		return "", fmt.Errorf("tag %s of %s: %w", tag, name, ErrUnknown)
	}
	m.gen++
	d := m.build(m, m.gen)
	m.tags[strings.ToLower(tag)] = d
	return d, nil
}

// Manifest returns the manifest a tag (or a Hub model's quantisation) names, as the stub serves it without a switch.
func (s *Server) Manifest(name, tag string) (Manifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[strings.ToLower(name)]
	if m == nil {
		return Manifest{}, fmt.Errorf("model %s: %w", name, ErrUnknown)
	}
	d, ok := m.tag(tag)
	if !ok {
		return Manifest{}, fmt.Errorf("tag %s of %s: %w", tag, name, ErrUnknown)
	}
	return *m.manifests[d], nil
}

// Blob returns a blob's bytes as the stub serves them without a switch.
func (s *Server) Blob(digest string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.blobLocked(digest); b != nil {
		return b, nil
	}
	return nil, fmt.Errorf("blob %s: %w", digest, ErrUnknown)
}

func (s *Server) blobLocked(digest string) []byte {
	for _, m := range s.models {
		if b, ok := m.blobs[digest]; ok {
			return b.body
		}
	}
	return nil
}

// lookup returns a model by its name without case, nil for one the stub does not have or Mode.Gone names.
func (s *Server) lookup(name string, hub bool) *model {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[strings.ToLower(name)]
	if m == nil || m.hub != hub || slices.ContainsFunc(s.mode.Gone, func(g string) bool { return strings.EqualFold(g, name) }) {
		return nil
	}
	return m
}

// body is a blob's bytes as served now: changed in its last byte while Mode.Corrupt names it.
func (s *Server) body(digest string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.blobLocked(digest)
	if b == nil {
		return nil, false
	}
	if slices.Contains(s.mode.Corrupt, digest) && len(b) > 0 {
		b = slices.Clone(b)
		b[len(b)-1] ^= 0xff
	}
	return b, true
}
