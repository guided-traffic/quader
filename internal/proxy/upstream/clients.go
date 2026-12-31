package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// CacheClients is the name of the registered cache of the built clients
// (R-ARCH-018, R-REPO-049).
const CacheClients = "proxy_upstream_clients"

// failureMemory is how long a client whose secrets could not be resolved is not
// built again: a flood of requests for a repository with a missing file costs one
// resolution per interval, not one per request.
const failureMemory = 5 * time.Second

// maxClients bounds the cache: one client per remote repository in its current
// configuration version, a few more while versions change.
const maxClients = 2048

// SecretSource reads the stored configuration version of a repository together with its stored secret fields; a repository that is not
// stored is an error of the kind errs.NotFound. *repository.SecretStore implements it.
type SecretSource interface {
	Secrets(ctx context.Context, repoID int64) (version int64, rows []repository.StoredSecret, err error)
}

// ErrVersionNotStored is the cause of the 503 that [Clients.For] answers for a repository held in another configuration version than the
// stored one, or that is not stored any more (Q-REPO-8400). A request is sent again; a run reads its repository again.
var ErrVersionNotStored = errors.New("upstream: the configuration version of the repository is not the stored one")

// Options configure [New].
type Options struct {
	// Factory builds the outbound clients; the egress rules and the trust store
	// are its.
	Factory *outbound.Factory
	// Store reads the sealed values and references of saved repositories.
	Store SecretSource
	// Ring opens sealed values.
	Ring *secrets.KeyRing
	// Caches registers the client cache.
	Caches *cache.Registry
	// Catalog is the format catalog (the probe resource); nil is catalog.Default.
	Catalog *catalog.Registry
	// Proxy supplies proxy.max_redirects and proxy.global_offline.
	Proxy config.Proxy
	// Offline reports the global offline mode, the configuration's key or the runtime switch (R-REPO-031): offline.Switch.On. Nil
	// reads proxy.global_offline alone.
	Offline func() bool
	// Contact is the installation's contact address in force, "" for none (R-REPO-11280): read at every request to a registry whose
	// provider asks for one, so it must return at once. Nil sends none.
	Contact func() string
	// SecretsDir is config_as_code.secrets_dir.
	SecretsDir string
	// Accounts are the accounts of the project upstream the replica's configuration declares (R-REPO-077): a repository with an entry
	// sends the account read from its files, whatever account its document stores.
	Accounts repository.ConfiguredAccounts
	// Credentials takes every value read from a declared account's file, for the audit trail (Q-REPO-495); nil records nothing.
	Credentials CredentialSink
	// SafetyTTL bounds the age of a cached client (cache.snapshot_safety_ttl).
	SafetyTTL time.Duration
	Log       *slog.Logger

	// The seams of the tests: the clock, the file reader, the interface lister of
	// the source network.
	Now        func() time.Time
	ReadFile   func(string) ([]byte, error)
	Interfaces func() ([]netip.Addr, error)
}

// CredentialSink takes the values a replica reads from the files of a declared account (R-REPO-077, Q-REPO-495): it must return at
// once, since a fetch reads them. *repository.CredentialLedger implements it.
type CredentialSink interface {
	Seen(f repository.AccountFile, value observability.Secret)
}

// Clients builds and keeps the clients of the remote repositories of one replica.
type Clients struct {
	o     Options
	cat   *catalog.Registry
	res   resolver
	cache *cache.Cache[clientKey, *Client]

	mu     sync.Mutex
	calls  map[clientKey]*call
	failed map[clientKey]failure
	latest map[int64]latestClient // the newest client of each repository, to retire the older one
}

// latestClient is the newest client handed out for a repository and the version it was built for.
type latestClient struct {
	cl      *Client
	version int64
}

// clientKey names a client: the repository and the version of its configuration.
// A changed configuration or secret moves config_version, so it is a new key.
type clientKey struct {
	repo    int64
	version int64
}

type failure struct {
	err   error
	until time.Time
}

// call is a build in flight. overtaken says that a change of the repository was applied that evicts the version it builds (Clients.mu).
type call struct {
	done      chan struct{}
	cl        *Client
	err       error
	overtaken bool
}

// New returns the clients of a replica and registers their cache.
func New(o Options) (*Clients, error) {
	switch {
	case o.Factory == nil:
		return nil, errors.New("upstream: no outbound factory")
	case o.Caches == nil:
		return nil, errors.New("upstream: no cache registry")
	case o.SafetyTTL <= 0:
		return nil, errors.New("upstream: no safety TTL for the client cache")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.ReadFile == nil {
		o.ReadFile = repository.ReadSecretFile
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	c := &Clients{
		o: o, cat: catalog.Or(o.Catalog),
		res:   resolver{dir: o.SecretsDir, readFile: o.ReadFile},
		calls: map[clientKey]*call{}, failed: map[clientKey]failure{}, latest: map[int64]latestClient{},
	}
	// The change log is already followed here: a flush that comes with the registration waits in overtake until c.cache is set.
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = cache.Register(o.Caches, CacheClients, cache.Options[clientKey, *Client]{
		MaxEntries: maxClients, SafetyTTL: o.SafetyTTL, Areas: []string{cluster.AreaRepoConfig},
		OnChange: func(cc *cache.Cache[clientKey, *Client], _ string, _ int, payload json.RawMessage) {
			// Once a change is applied, no client of an older version of its repository is
			// reached on this replica (Q-REPO-8400): the clients kept go, and the builds in
			// flight are marked first, so that none of them is kept afterwards (keep). A
			// replica applies a change twice, at once and again with the change-log poll
			// (R-ARCH-018), so only the versions below the one the change names go, and a
			// client built after the first application survives the second (Q-NUGET-94). The
			// change of a delivery rule names the version it found: no client goes, and no
			// build of the stored version is refused. A deletion drops every client of the
			// repository; a payload that does not read, or carries no version, flushes the
			// cache (OnFlush).
			id, older, ok := repository.ChangeEviction(payload)
			if !ok {
				cc.Flush(cache.ReasonChange)
				return
			}
			gone := func(k clientKey) bool { return k.repo == id && older(k.version) }
			c.overtake(gone)
			cc.InvalidateFunc(gone)
			c.retireRepo(id, older)
		},
		// A flush, of an unreadable payload, a gap in the change log or an administrator, covers every client. It has emptied the
		// cache already: what a build kept before its mark goes too.
		OnFlush: func(string) {
			every := func(clientKey) bool { return true }
			c.overtake(every)
			c.cache.InvalidateFunc(every)
			c.retireAll()
		},
	})
	return c, nil
}

// For returns the client of a saved remote repository in its current
// configuration version, building it when no replica-local copy exists. A
// credential that cannot be unsealed or resolved is 502
// upstream_secret_unavailable, and other repositories are unaffected. A client is
// built only while r.Version is the stored version: for any other, and for a build
// that a change of the repository overtook, the answer is 503 unavailable with the
// cause [ErrVersionNotStored], neither kept nor remembered.
func (c *Clients) For(ctx context.Context, r repository.Repository, s repository.RemoteSettings) (*Client, error) {
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("upstream: repository id %q: %w", r.ID, err)
	}
	k := clientKey{repo: id, version: r.Version}
	if cl, ok := c.cache.Get(k); ok {
		return cl, nil
	}
	if err := c.recentFailure(k); err != nil {
		return nil, err
	}
	cl, err := c.once(ctx, k, func(ctx context.Context) (*Client, error) {
		// A caller that began just after the leader of an earlier build ended finds its client.
		if cl, ok := c.cache.Get(k); ok {
			return cl, nil
		}
		cl, err := c.buildSaved(ctx, id, r, s)
		return c.keep(k, r.Name.String(), cl, err)
	})
	if err != nil {
		c.remember(k, err)
		return nil, err
	}
	c.retire(id, r.Version, cl)
	return cl, nil
}

// keep ends the build in flight of k: it keeps the client, or closes it and answers the refusal of a version that is not stored where a
// change of the repository overtook the build. The mark is read and the client kept under one hold of c.mu, so either the eviction finds
// the client or the build finds its mark; c.mu is taken before the cache's lock, never after it. The client is kept with Cache.Set and not
// by the fill rule of R-ARCH-018, which a change of any repository would stop: the next request would build, and handshake, again.
func (c *Clients) keep(k clientKey, repo string, cl *Client, err error) (*Client, error) {
	if !c.wasOvertaken(k, cl, err) {
		return cl, err
	}
	if cl != nil {
		cl.Close()
	}
	return nil, versionNotStored(repo)
}

// wasOvertaken reads the mark of the build of k, and keeps its client where there is none.
func (c *Clients) wasOvertaken(k clientKey, cl *Client, err error) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calls[k].overtaken {
		return true
	}
	if err == nil {
		c.cache.Set(k, cl)
	}
	return false
}

// overtake marks the builds in flight whose key a change evicts. It comes before the eviction.
func (c *Clients) overtake(gone func(clientKey) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, b := range c.calls {
		if gone(k) {
			b.overtaken = true
		}
	}
}

// once shares one build among the concurrent callers of a key. The build belongs
// to every caller, so it does not end with the first one's request. A build that
// panics ends as well: every caller gets the internal error, and the next one builds
// (R-ARCH-028).
func (c *Clients) once(ctx context.Context, k clientKey, fn func(context.Context) (*Client, error)) (*Client, error) {
	c.mu.Lock()
	if cl, ok := c.calls[k]; ok {
		c.mu.Unlock()
		select {
		case <-cl.done:
			return cl.cl, cl.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	cl := &call{done: make(chan struct{})}
	c.calls[k] = cl
	c.mu.Unlock()

	bctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	if err := panics.Contain(c.o.Log, "the build of a remote's client", func() { cl.cl, cl.err = fn(bctx) }); err != nil {
		cl.cl, cl.err = nil, errs.Wrap(err, "upstream.build")
	}
	cancel()

	c.mu.Lock()
	delete(c.calls, k)
	c.mu.Unlock()
	close(cl.done)
	return cl.cl, cl.err
}

func (c *Clients) recentFailure(k clientKey) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.failed[k]
	if !ok {
		return nil
	}
	if c.o.Now().After(f.until) {
		delete(c.failed, k)
		return nil
	}
	return f.err
}

// remember keeps the refusal of a secret for failureMemory. Only that failure is
// kept: a database error or a cancelled request says nothing about the secret.
func (c *Clients) remember(k clientKey, err error) {
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamSecretUnavailable {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.failed) >= maxClients {
		clear(c.failed)
	}
	c.failed[k] = failure{err: err, until: c.o.Now().Add(failureMemory)}
}

// retire closes the idle connections of the client a newer version replaced. The
// requests that still run on it finish; its pool is not reused afterwards. A client of an
// older version than the newest one handed out is not recorded: the newer one stays.
func (c *Clients) retire(repo, version int64, cl *Client) {
	c.mu.Lock()
	old, had := c.latest[repo]
	if had && old.version > version {
		c.mu.Unlock()
		return
	}
	c.latest[repo] = latestClient{cl: cl, version: version}
	c.mu.Unlock()
	if had && old.cl != cl {
		old.cl.Close()
	}
}

// retireRepo closes the idle connections of the client a repository change replaces, and
// forgets it: a deleted repository leaves nothing behind. The client of a version the change
// did not make gone (older reports false) is the one the change produced, and it stays.
func (c *Clients) retireRepo(repo int64, older func(version int64) bool) {
	c.mu.Lock()
	old, had := c.latest[repo]
	gone := had && older(old.version)
	if gone {
		delete(c.latest, repo)
	}
	c.mu.Unlock()
	if gone {
		old.cl.Close()
	}
}

// retireAll does that for every repository, after a flush.
func (c *Clients) retireAll() {
	c.mu.Lock()
	all := c.latest
	c.latest = map[int64]latestClient{}
	c.mu.Unlock()
	for _, l := range all {
		l.cl.Close()
	}
}

// Ephemeral builds a client that is not cached and not tied to a repository, for
// the upstream test of a configuration that is not saved (R-REPO-024). password
// is the inline secret of the request; a reference in the settings is resolved
// like a saved one. The caller closes it.
func (c *Clients) Ephemeral(key string, s repository.RemoteSettings, password *observability.Secret) (*Client, error) {
	return c.ephemeral(key, "", s, password, nil)
}

// ephemeral is [Clients.Ephemeral] for a remote of the format, with the inline values of sensitive headers, by repository.Header.Field.
func (c *Clients) ephemeral(key, format string, s repository.RemoteSettings, password *observability.Secret, values repository.HeaderValues) (*Client, error) {
	var sec *secretValue
	switch {
	case password != nil:
		sec = newFixedSecret(*password)
	case s.Password != nil && s.Password.Ref != nil:
		sec = newRefSecret(*s.Password.Ref, c.res, c.o.Now)
	}
	custom := make([]customHeader, 0, len(s.Headers))
	for _, h := range s.Headers {
		ch := customHeader{name: h.Name, value: h.Value}
		switch {
		case !h.Sensitive:
		case h.Secret != nil && h.Secret.Ref != nil:
			ch.secret = newRefSecret(*h.Secret.Ref, c.res, c.o.Now)
		default:
			v, ok := values[h.Field()]
			if !ok {
				return nil, secretUnavailable(key, errors.New("the sensitive header "+h.Name+" has no value in the request"))
			}
			ch.secret = newFixedSecret(v)
		}
		custom = append(custom, ch)
	}
	// The unsaved upstream test asks the upstream alone: no source of a module is fetched with it, so the source credentials stay out.
	return c.build(key, format, s, sec, nil, custom, sources{knownHosts: knownHostsOf(s)})
}

// knownHostsOf is remote.sources.ssh.knownHosts, "" for none.
func knownHostsOf(s repository.RemoteSettings) string {
	if s.Sources == nil {
		return ""
	}
	return s.Sources.SSH.KnownHosts
}

// storedSecrets reads the secrets of the repository with its stored version, and refuses a repository that is held in another version or
// not stored any more: the settings of the held row and the secrets are those of one stored version (Q-REPO-8400).
func (c *Clients) storedSecrets(ctx context.Context, id int64, r repository.Repository) ([]repository.StoredSecret, error) {
	if c.o.Store == nil {
		return nil, fmt.Errorf("upstream: no store to read the secrets of repository %q", r.Name)
	}
	version, rows, err := c.o.Store.Secrets(ctx, id)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return nil, versionNotStored(r.Name.String())
	}
	if err != nil {
		return nil, fmt.Errorf("upstream: read the secrets of repository %q: %w", r.Name, err)
	}
	if version != r.Version {
		return nil, versionNotStored(r.Name.String())
	}
	return rows, nil
}

// buildSaved resolves the secrets of the stored rows and builds the client, for the stored version of the repository alone. A
// repository of the project upstream whose key the configuration declares an account for sends that account, read from its files
// (R-REPO-077, Q-REPO-484).
func (c *Clients) buildSaved(ctx context.Context, id int64, r repository.Repository, s repository.RemoteSettings) (*Client, error) {
	key := r.Name.String()
	rows, err := c.storedSecrets(ctx, id, r)
	if err != nil {
		return nil, err
	}
	if a, ok := c.o.Accounts.For(r.Name.Project, r.Name.Key); ok {
		return c.buildConfigured(id, r, a, s, rows)
	}
	var sec *secretValue
	if s.AuthMode != repository.AuthNone && s.Password != nil {
		sec, err = c.secretOf(id, key, rows, "/remote/password")
		if err != nil {
			c.o.Log.Warn("upstream: a secret of the repository cannot be resolved; its fetches fail until it can",
				"repo", key, "field", "/remote/password", "error", err)
			return nil, secretUnavailable(key, err)
		}
	}
	custom, err := c.customHeaders(id, key, s, rows)
	if err != nil {
		return nil, err
	}
	src, err := c.sourcesOf(id, key, s, rows)
	if err != nil {
		return nil, err
	}
	return c.build(key, r.Format, s, sec, nil, custom, src)
}

// sourcesOf is resolveSources with the failure of a secret that cannot be resolved.
func (c *Clients) sourcesOf(id int64, key string, s repository.RemoteSettings, rows []repository.StoredSecret) (sources, error) {
	src, err := c.resolveSources(id, key, s, rows)
	if err != nil {
		c.o.Log.Warn("upstream: a secret of the repository cannot be resolved; its fetches fail until it can",
			"repo", key, "field", "/remote/sources", "error", err)
		return sources{}, secretUnavailable(key, err)
	}
	return src, nil
}

// customHeaders are the custom headers of a saved repository (R-REPO-036), a sensitive value unsealed or resolved from its row.
func (c *Clients) customHeaders(id int64, key string, s repository.RemoteSettings, rows []repository.StoredSecret) ([]customHeader, error) {
	out := make([]customHeader, 0, len(s.Headers))
	for _, h := range s.Headers {
		ch := customHeader{name: h.Name, value: h.Value}
		if h.Sensitive {
			sec, err := c.secretOf(id, key, rows, h.Field())
			if err != nil {
				c.o.Log.Warn("upstream: a secret of the repository cannot be resolved; its fetches fail until it can",
					"repo", key, "field", h.Field(), "error", err)
				return nil, secretUnavailable(key, err)
			}
			ch.secret = sec
		}
		out = append(out, ch)
	}
	return out, nil
}

// buildConfigured builds the client of a declared account: the settings' authMode is the declaration's, and the username and the
// password are files read again after RefreshInterval, so a rotated Secret takes effect without a new configuration version. A file
// that cannot be read fails the build with 502 upstream_secret_unavailable; the log names the file's path and never its content. rows are
// the stored secrets of the headers and the sources.
func (c *Clients) buildConfigured(id int64, r repository.Repository, a repository.ConfiguredAccount, s repository.RemoteSettings,
	rows []repository.StoredSecret,
) (*Client, error) {
	key := r.Name.String()
	s.AuthMode, s.Username, s.Password = a.AuthMode, "", nil
	var user *secretValue
	if a.AuthMode == repository.AuthBasic {
		user = newFileSecret(c.o.ReadFile, a.UsernameFile, true, c.o.Now, c.seen(id, r, a, repository.AccountFileUsername))
	}
	sec := newFileSecret(c.o.ReadFile, a.PasswordFile, false, c.o.Now, c.seen(id, r, a, repository.AccountFilePassword))
	for _, v := range []*secretValue{user, sec} {
		if v == nil {
			continue
		}
		if _, err := v.get(); err != nil {
			c.o.Log.Warn("upstream: a file of the account the configuration declares cannot be read; the repository's fetches fail until it can",
				"repo", key, "error", err)
			return nil, secretUnavailable(key, err)
		}
	}
	custom, err := c.customHeaders(id, key, s, rows)
	if err != nil {
		return nil, err
	}
	src, err := c.sourcesOf(id, key, s, rows)
	if err != nil {
		return nil, err
	}
	return c.build(key, r.Format, s, sec, user, custom, src)
}

// seen is the hook that hands a value read from a file of a declared account to the audit trail's ledger; nil without one.
func (c *Clients) seen(id int64, r repository.Repository, a repository.ConfiguredAccount, file string) func(observability.Secret) {
	if c.o.Credentials == nil {
		return nil
	}
	f := repository.AccountFile{RepoID: id, Repository: r, File: file, SecretName: a.SecretName}
	return func(v observability.Secret) { c.o.Credentials.Seen(f, v) }
}

// secretOf picks the row of a secret field and unseals or resolves it.
func (c *Clients) secretOf(id int64, key string, rows []repository.StoredSecret, field string) (*secretValue, error) {
	for _, r := range rows {
		if r.Field != field {
			continue
		}
		if r.Ref != nil {
			if why := r.Ref.Valid(); why != "" {
				return nil, errors.New("the stored reference is invalid: " + why)
			}
			sv := newRefSecret(*r.Ref, c.res, c.o.Now)
			if _, err := sv.get(); err != nil {
				return nil, err
			}
			return sv, nil
		}
		v, err := repository.OpenSecret(c.o.Ring, id, field, r.Sealed)
		if err != nil {
			return nil, fmt.Errorf("unseal the value of repository %q: %w", key, err)
		}
		return newFixedSecret(v), nil
	}
	return nil, errors.New("the repository has no stored value for " + field)
}

// contact answers the installation's contact address for the requests of a remote on the host of a preset whose provider asks every
// client for one (R-REPO-11280), nil for any other remote. It goes to the registry alone, over https: to the upstream's origin and to the
// catalogue hosts of the preset whose URL the remote has. An extraHosts entry, a redirect's target and every other host get none.
func (c *Clients) contact(facts catalog.Facts, origin *url.URL, normalizedURL string) func(*url.URL) string {
	if c.o.Contact == nil || !facts.PresetAsksContact(normalizedURL) {
		return nil
	}
	var hosts []string
	if p, ok := facts.PresetFor(normalizedURL); ok {
		for _, h := range p.CatalogueHosts {
			hosts = append(hosts, h.Pattern)
		}
	}
	return func(u *url.URL) string {
		if outbound.SameOrigin(origin, u) || (strings.EqualFold(u.Scheme, "https") && outbound.HostIn(hosts, u.Hostname())) {
			return c.o.Contact()
		}
		return ""
	}
}

// build applies the settings to an outbound client, with the redirect rule of the format's catalog entry ("" for none). user is the
// username from a declared account's file, nil for the settings'.
func (c *Clients) build(key, format string, s repository.RemoteSettings, sec, user *secretValue, custom []customHeader, src sources) (*Client, error) {
	origin, err := url.Parse(s.URL)
	if err != nil {
		return nil, fmt.Errorf("upstream: the url of repository %q: %w", key, err)
	}
	if origin.Host == "" {
		return nil, fmt.Errorf("upstream: the url of repository %q has no host", key)
	}
	cred := &credential{mode: s.AuthMode, username: s.Username, user: user, secret: sec, custom: custom}
	policy := &outbound.CredentialPolicy{
		Origin: origin, ForwardOnRedirect: s.ForwardAuthOnRedirect, Headers: cred.headers,
		Bound: cred.binding(key),
	}
	for _, h := range s.ExtraHosts {
		if h.SendCredentials {
			policy.SendCredentials = append(policy.SendCredentials, h.Pattern)
		}
	}
	entry, _ := c.cat.Lookup(format)
	contact := c.contact(entry.Facts, origin, s.URL)
	opts := func(header time.Duration) []outbound.ClientOption {
		o := []outbound.ClientOption{
			outbound.WithConnectTimeout(time.Duration(s.ConnectTimeoutMs) * time.Millisecond),
			outbound.WithResponseHeaderTimeout(header),
			outbound.WithMaxRedirects(c.o.Proxy.MaxRedirects),
			outbound.WithLogAttrs(slog.String("repo", key)),
			outbound.WithHopPolicy(policy),
			outbound.WithContact(contact),
		}
		if entry.RedirectsHeldToHosts {
			o = append(o, outbound.WithRedirectCheck(func(req *http.Request, _ []*http.Request) error {
				if reachable(origin, s.ExtraHosts, req.URL) {
					return nil
				}
				return fmt.Errorf("%w: %w", outbound.ErrForeignRedirect, &RefusedTarget{Address: observability.ScrubURLPath(req.URL)})
			}))
		}
		if s.SourceNetwork != nil {
			o = append(o, outbound.WithLocalPrefix(*s.SourceNetwork, c.o.Interfaces))
		}
		// The proxy is picked per request (R-REPO-037): direct takes none, named that definition, default the default of the scope
		// repositories, which the factory reads from its source, so a changed default needs no new client.
		switch {
		case s.OutboundProxy.Mode == repository.ProxyDirect:
			o = append(o, outbound.WithDirect())
		case s.OutboundProxy.Mode == repository.ProxyNamed && s.OutboundProxy.Name != nil:
			o = append(o, outbound.WithNamedProxy(*s.OutboundProxy.Name))
		}
		if s.PrivateAddressesDenied() {
			o = append(o, outbound.WithoutPrivateAddresses())
		}
		// The client certificate is taken from the replica's snapshot at every handshake (R-REPO-034) and presented where the hop
		// policy sends the credentials.
		if s.ClientCertificate != nil {
			o = append(o, outbound.WithNamedClientCertificate(*s.ClientCertificate))
		}
		return o
	}
	base := c.o.Factory.Client(outbound.PurposeRemote, opts(time.Duration(s.ReadTimeoutMs)*time.Millisecond)...)
	hc := *base
	hc.Transport = &guard{next: base.Transport, repo: key, cred: cred}
	// The client of a format's own exchange (the advisory request of an npm audit) waits for a provider that computes its
	// answer: the caller's context bounds it, not the repository's read timeout, which is about silence in a transfer.
	ex := c.o.Factory.Client(outbound.PurposeRemote, opts(ExchangeHeaderTimeout)...)
	ex.Transport = &guard{next: ex.Transport, repo: key, cred: cred}
	return &Client{key: key, settings: s, origin: origin, http: &hc, base: base, exchange: ex, cred: cred, policy: policy, src: src}, nil
}
