package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// The scopes a named outbound proxy is the default for (repositories-and-proxy.md R-REPO-037).
const (
	// ScopeRepositories is the default of the remote repositories in mode default: the clients of purpose remote.
	ScopeRepositories = "repositories"
	// ScopeSystem is the default of every other client of the factory but the object store's, which has a proxy of its own
	// (storage.md R-STOR-034).
	ScopeSystem = "system"
)

// ErrUnknownProxy is matched by errors.Is when a client names an outbound proxy the source does not hold.
var ErrUnknownProxy = errors.New("unknown outbound proxy")

// Proxy is a named outbound proxy as a client uses it: its address without user information, the user and the password it sends as
// Proxy-Authorization: Basic to the proxy alone, and the host patterns that bypass it.
type Proxy struct {
	Name string
	// URL is the proxy's http or https URL with host and port and no user information.
	URL      *url.URL
	Username string
	// Password returns the current password; nil when the proxy has none. An error fails the request: the proxy's credential cannot
	// be read, and the request is not sent without it.
	Password func() (observability.Secret, error)
	// Bypass are the host patterns (path.Match syntax, compared in lower case, "*.corp.example") whose hosts are reached directly.
	Bypass []string
	// Credential, when set, returns the user and the password in place of Username and Password: both read together from one file
	// (the object store's proxy_credentials_file, storage.md R-STOR-034). An error fails the request, as Password's.
	Credential func() (string, observability.Secret, error)
}

// Bypasses reports whether host is reached without the proxy.
func (p Proxy) Bypasses(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	for _, pat := range p.Bypass {
		if ok, _ := path.Match(strings.ToLower(pat), h); ok {
			return true
		}
	}
	return false
}

// address is the URL the transport dials and authenticates to: the proxy's URL with the user and the current password.
func (p Proxy) address() (*url.URL, error) {
	if p.URL == nil {
		return nil, fmt.Errorf("the outbound proxy %s cannot be used on this replica: its stored definition does not load", p.Name)
	}
	u := *p.URL
	if p.Credential != nil {
		user, pw, err := p.Credential()
		if err != nil {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
				"The credential of the outbound proxy "+u.Host+" cannot be read on this replica.", errs.WithCause(err))
		}
		u.User = url.UserPassword(user, pw.Reveal())
		return &u, nil
	}
	if p.Username == "" && p.Password == nil {
		return &u, nil
	}
	var pw string
	if p.Password != nil {
		v, err := p.Password()
		if err != nil {
			// The upstream_secret_unavailable of R-REPO-033: the request is not sent without the credential the proxy asks for.
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
				"The password of the outbound proxy "+p.Name+" cannot be unsealed or read on this replica.", errs.WithCause(err))
		}
		pw = v.Reveal()
	}
	u.User = url.UserPassword(p.Username, pw)
	return &u, nil
}

// ProxySource holds the named outbound proxies of the installation: the replica's snapshot of the table (internal/outboundproxies).
// Every request asks it again, so a changed default takes effect on the next request of every client.
type ProxySource interface {
	// Named returns the proxy of the name.
	Named(name string) (Proxy, bool)
	// Default returns the proxy that is the default of the scope.
	Default(scope string) (Proxy, bool)
}

type proxySourceBox struct{ ProxySource }

// UseProxies makes the factory's clients pick their proxy from src per request (R-REPO-037): a client that names a proxy takes it,
// one of purpose remote the default of ScopeRepositories, every other one but the object store's the default of ScopeSystem, and
// one without a default proxy_from_environment's proxy where that is on. Before UseProxies, and with nil, only
// proxy_from_environment applies. The composition root calls it once the snapshot is loaded; a client built before takes the source
// as well, because it asks the factory per request.
func (f *Factory) UseProxies(src ProxySource) {
	if src == nil {
		f.proxies.Store(nil)
		return
	}
	f.proxies.Store(&proxySourceBox{src})
}

// WithNamedProxy sends the client's requests through the named outbound proxy of the factory's source (a remote repository's
// outboundProxy.mode named). A name the source does not hold fails each request with ErrUnknownProxy, never a request without it.
func WithNamedProxy(name string) ClientOption { return func(s *clientSettings) { s.named = name } }

// scopeOf is the scope whose default a client of the purpose takes; "" for the object store, whose proxy is its own.
func scopeOf(purpose string) string {
	switch purpose {
	case PurposeRemote:
		return ScopeRepositories
	case PurposeObjectStore:
		return ""
	}
	return ScopeSystem
}

// ProxyNote records which named proxy a request went through, for the upstream test's answer (R-REPO-024).
type ProxyNote struct {
	mu   sync.Mutex
	name string
}

// Name is the name of the named proxy the last request of the context went through; "" for none, also for the proxy of
// proxy_from_environment, which has no name.
func (n *ProxyNote) Name() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.name
}

func (n *ProxyNote) set(name string) {
	n.mu.Lock()
	n.name = name
	n.mu.Unlock()
}

type proxyNoteKey struct{}

// WithProxyNote makes the requests of ctx record in n the named proxy they go through.
func WithProxyNote(ctx context.Context, n *ProxyNote) context.Context {
	return context.WithValue(ctx, proxyNoteKey{}, n)
}

func noteProxy(ctx context.Context, name string) {
	if p := probeFrom(ctx); p != nil {
		p.proxyNamed(name)
	}
	if n, ok := ctx.Value(proxyNoteKey{}).(*ProxyNote); ok && n != nil {
		n.set(name)
	}
}

// proxyAddrs is the set of proxy addresses ("host:port") a client's selector has handed to its transport: a dial to one of them
// goes to a proxy the administrator configured, so the client's own refusal of private addresses (WithoutPrivateAddresses, a rule
// about the targets a repository's document names) does not apply to it; the address policy does.
type proxyAddrs struct{ m sync.Map }

func (a *proxyAddrs) add(u *url.URL) {
	if a != nil {
		a.m.Store(canonicalAddr(u), struct{}{})
	}
}

func (a *proxyAddrs) has(addr string) bool {
	if a == nil {
		return false
	}
	_, ok := a.m.Load(addr)
	return ok
}

// canonicalAddr is "host:port" of a proxy URL as the transport dials it: the port of the scheme where the URL names none.
func canonicalAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// selector is the proxy choice of one client, made per request (R-REPO-037): a named proxy, else the default of the purpose's scope,
// else proxy_from_environment's proxy, else none. A named proxy or a default sends to the target directly when a bypass pattern
// matches its host.
func (f *Factory) selector(purpose, named string, seen *proxyAddrs) func(*http.Request) (*url.URL, error) {
	scope := scopeOf(purpose)
	env := f.cfg.ProxyFromEnvironment
	return func(r *http.Request) (*url.URL, error) {
		box := f.proxies.Load()
		if named != "" {
			if box == nil {
				return nil, fmt.Errorf("%w: %s", ErrUnknownProxy, named)
			}
			p, ok := box.Named(named)
			if !ok {
				return nil, fmt.Errorf("%w: %s", ErrUnknownProxy, named)
			}
			return use(r, p, seen)
		}
		if box != nil && scope != "" {
			if p, ok := box.Default(scope); ok {
				return use(r, p, seen)
			}
		}
		if env {
			return http.ProxyFromEnvironment(r)
		}
		return nil, nil
	}
}

// use is the URL of p for the request, or none when p's bypass patterns match the target's host.
func use(r *http.Request, p Proxy, seen *proxyAddrs) (*url.URL, error) {
	if p.Bypasses(r.URL.Hostname()) {
		return nil, nil
	}
	u, err := p.address()
	if err != nil {
		return nil, err
	}
	seen.add(u)
	noteProxy(r.Context(), p.Name)
	return u, nil
}

// proxySourceHolder is the factory's late-bound source (UseProxies).
type proxySourceHolder = atomic.Pointer[proxySourceBox]
