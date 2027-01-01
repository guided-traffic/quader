// Package condastub is a counting test upstream of conda channels (formats/conda.md R-CONDA-012 to R-CONDA-014): per channel and subdir
// a shard index, the shards, repodata.json and repodata.json.zst, the package files and the channel's terms.json, as a channel behind a
// web server serves them (condatest.Channel). The shard index names its bases relative, or absolute on a second host, as a channel that
// keeps its files on a CDN does. Every request is counted by host, path and kind (test/stubkit), so a test asserts what the remote asked;
// a document answers 304 to its ETag. It runs on TLS in the test process of the integration area condaremote.
//
//	GET https://conda.localhost/<channel>/<subdir>/repodata_shards.msgpack.zst  ─▶ the shard index; 404 for a channel without shards
//	GET https://conda.localhost/<channel>/<subdir>/repodata.json[.zst]          ─▶ the classic index; .zst 404 for a channel without it
//	GET https://<host>/<channel>/[shards/]<subdir>/<hex>.msgpack.zst             ─▶ a shard, below the index's shards base
//	GET https://<host>/<channel>/[pkgs/]<subdir>/<file>                          ─▶ a package file, below the index's base
//	GET https://conda.localhost/<channel>/terms.json                            ─▶ the channel's terms, 404 without
package condastub

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The stub's host names.
const (
	Host = "conda.localhost"
	// CDNHost is the host a channel's index names its bases on with Options.CDN: one a remote's extraHosts list.
	CDNHost = "cdn.conda.localhost"
)

// LoopbackHosts are the names a certificate of the stub needs, and the loopback address.
func LoopbackHosts() []string { return []string{Host, CDNHost, "127.0.0.1"} }

// Kinds of the counted requests.
const (
	KindShardIndex = "shard-index"
	KindShard      = "shard"
	KindRepodata   = "repodata"
	KindFile       = "file"
	KindTerms      = "terms"
)

// Options shape a channel as its upstream serves it.
type Options struct {
	// CDN names the bases absolute on CDNHost: the shards below <channel>/shards/<subdir>/, the files below <channel>/pkgs/<subdir>/.
	CDN bool
	// NoShards answers the shard indexes 404, as a channel without CEP-16's shards; NoZst answers repodata.json.zst 404.
	NoShards, NoZst bool
	// Tampered are paths <subdir>/<file> served with their last byte changed while the indexes name the true bytes.
	Tampered []string
	// BadShards are names whose shard is served with its last byte changed, so the bytes do not have the hash the index names.
	BadShards []string
	// Unlisted are paths <subdir>/<file> served while no record names them.
	Unlisted []string
	// Foreign makes a name's shard hold another package's record (condatest.ChannelOptions.Foreign).
	Foreign map[string]condatest.Spec
	// Relations are the channels every index tells a client to read as well, as JSON (condatest.ChannelOptions.Relations); nil for none.
	Relations json.RawMessage
	// Forbidden are subdirs whose indexes are answered 403, as a host answers for a file it does not have.
	Forbidden []string
	// After names, by subdir, another one: a request for an index of the first is answered once one for an index of the other came, or
	// when its client leaves, so a test orders two askings without a clock.
	After map[string]string
	// ForbidMissing answers 403 in place of 404 for every path the channel does not have.
	ForbidMissing bool
	// Terms is the body of terms.json; nil answers 404.
	Terms []byte
}

type channel struct {
	specs []condatest.Spec
	o     Options
	built *condatest.Channel
	// came are closed at the first request for an index of a subdir that Options.After waits for.
	came map[string]chan struct{}
}

// meets notes the request for an index of the subdir sub and waits for the one it has to come after.
func (c *channel) meets(ctx context.Context, sub string, mu *sync.Mutex) {
	mu.Lock()
	if ch := c.came[sub]; ch != nil {
		close(ch)
		c.came[sub] = nil
	}
	wait := c.came[c.o.After[sub]]
	mu.Unlock()
	if wait == nil { // it waits for none, or that one came
		return
	}
	select {
	case <-wait:
	case <-ctx.Done():
	}
}

// Server is the stub. Call [New].
type Server struct {
	mu       sync.Mutex
	channels map[string]*channel
	port     string
	counts   stubkit.Counter
}

// New creates a stub without channels.
func New() *Server { return &Server{channels: map[string]*channel{}} }

// SetChannel sets a channel's packages and shape; the indexes are built at the next request.
func (s *Server) SetChannel(name string, o Options, specs ...condatest.Spec) {
	came := map[string]chan struct{}{}
	for _, other := range o.After {
		came[other] = make(chan struct{})
	}
	s.mu.Lock()
	s.channels[name] = &channel{specs: append([]condatest.Spec(nil), specs...), o: o, came: came}
	s.mu.Unlock()
}

// Channel is the channel's content as the stub serves it now: its indexes name the bases of the running stub's port.
func (s *Server) Channel(name string) *condatest.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.build(name)
}

func (s *Server) build(name string) *condatest.Channel {
	c := s.channels[name]
	if c == nil {
		return nil
	}
	if c.built == nil {
		o := condatest.ChannelOptions{Unlisted: c.o.Unlisted, Foreign: c.o.Foreign, Relations: c.o.Relations}
		if c.o.CDN {
			cdn := "https://" + net.JoinHostPort(CDNHost, s.port) + "/" + name
			o.BaseURL, o.ShardsBaseURL = cdn+"/pkgs/", cdn+"/shards/"
		}
		c.built = condatest.NewChannel(c.specs, o)
	}
	return c.built
}

// Counts is a snapshot of the counted requests; Reset zeroes them.
func (s *Server) Counts() stubkit.Counts { return s.counts.Snapshot() }
func (s *Server) Reset()                 { s.counts.Reset() }

// Running is a stub listening on a TLS socket.
type Running struct {
	// Addr is the listener's address.
	Addr string
	srv  *http.Server
	port string
}

// Start listens on addr with the TLS configuration; a client reaches the stub's hosts through DialOverride.
func (s *Server) Start(addr string, cfg *tls.Config) (*Running, error) {
	if cfg == nil || len(cfg.Certificates) == 0 {
		return nil, errors.New("condastub: a TLS certificate is required")
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	srv := &http.Server{Handler: s, TLSConfig: cfg.Clone(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	return &Running{Addr: ln.Addr().String(), srv: srv, port: port}, nil
}

// URL is the upstream URL of a remote of a channel: "https://conda.localhost:<port>/<channel>/".
func (r *Running) URL(name string) string {
	return "https://" + net.JoinHostPort(Host, r.port) + "/" + name + "/"
}

// DialOverride maps each of the stub's "host:port" to the listener: app.Options.DialOverride of a replica.
func (r *Running) DialOverride() map[string]string {
	return map[string]string{net.JoinHostPort(Host, r.port): r.Addr, net.JoinHostPort(CDNHost, r.port): r.Addr}
}

// HostPort is a host of the stub with the listener's port, as a remote's extraHosts names it.
func (r *Running) HostPort(host string) string { return net.JoinHostPort(host, r.port) }

// Close stops the listener.
func (r *Running) Close() error { return r.srv.Close() }

// KindOf is the kind of a request's path.
func KindOf(p string) string {
	switch {
	case strings.HasSuffix(p, "/repodata_shards.msgpack.zst"):
		return KindShardIndex
	case strings.HasSuffix(p, ".msgpack.zst"):
		return KindShard
	case strings.HasSuffix(p, "/repodata.json"), strings.HasSuffix(p, "/repodata.json.zst"):
		return KindRepodata
	case strings.HasSuffix(p, "/terms.json"):
		return KindTerms
	case strings.HasSuffix(p, ".conda"), strings.HasSuffix(p, ".tar.bz2"):
		return KindFile
	}
	return "other"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := stubkit.HostName(r.Host)
	kind := KindOf(r.URL.Path)
	w, done := s.counts.Record(w, r, kind)
	defer done()
	name, rest, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	s.mu.Lock()
	c := s.channels[name]
	var built *condatest.Channel
	if ok && c != nil {
		built = s.build(name)
	}
	s.mu.Unlock()
	if built == nil {
		http.NotFound(w, r)
		return
	}
	if sub, _, _ := strings.Cut(rest, "/"); kind == KindShardIndex || kind == KindRepodata {
		c.meets(r.Context(), sub, &s.mu)
		if slices.Contains(c.o.Forbidden, sub) {
			http.Error(w, "Access Denied", http.StatusForbidden)
			return
		}
	}
	body, found := s.lookup(c, built, host, kind, rest)
	if !found && c.o.ForbidMissing {
		http.Error(w, "Access Denied", http.StatusForbidden)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if kind == KindRepodata && !strings.HasSuffix(rest, ".zst") || kind == KindTerms {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: an index, a shard or a package file of the test channel, written with its own Content-Type
	}
}

// lookup finds what a path of a channel serves on a host.
func (s *Server) lookup(c *channel, built *condatest.Channel, host, kind, rest string) ([]byte, bool) {
	onCDN := host == CDNHost
	switch kind {
	case KindTerms:
		return c.o.Terms, rest == "terms.json" && c.o.Terms != nil && !onCDN
	case KindShardIndex:
		if c.o.NoShards || onCDN {
			return nil, false
		}
		b, ok := built.Docs[rest]
		return b, ok
	case KindRepodata:
		if onCDN || c.o.NoZst && strings.HasSuffix(rest, ".zst") {
			return nil, false
		}
		b, ok := built.Docs[rest]
		return b, ok
	case KindShard:
		if c.o.NoShards || c.o.CDN != onCDN {
			return nil, false
		}
		if c.o.CDN {
			rest = strings.TrimPrefix(rest, "shards/")
		}
		b, ok := built.Shards[rest]
		if ok && s.badShard(c, built, rest) {
			b = flipped(b)
		}
		return b, ok
	case KindFile:
		if c.o.CDN != onCDN {
			return nil, false
		}
		if c.o.CDN {
			rest = strings.TrimPrefix(rest, "pkgs/")
		}
		b, ok := built.Files[rest]
		if ok && slices.Contains(c.o.Tampered, rest) {
			b = flipped(b)
		}
		return b, ok
	}
	return nil, false
}

// badShard reports whether the shard at path is one of Options.BadShards.
func (s *Server) badShard(c *channel, built *condatest.Channel, path string) bool {
	sub, _, _ := strings.Cut(path, "/")
	for _, n := range c.o.BadShards {
		if built.ShardPath(sub, n) == path {
			return true
		}
	}
	return false
}

// flipped is b with its last byte changed.
func flipped(b []byte) []byte {
	out := append([]byte(nil), b...)
	if len(out) > 0 {
		out[len(out)-1] ^= 0xff
	}
	return out
}
