package outboundproxies

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The replica's snapshot of the table (R-REPO-037): the outbound factory asks it per request, so no request costs a query, and the
// change area outbound_proxies reloads it within the propagation bound of R-ARCH-018 (2 s), through PostgreSQL's change log when
// Valkey is stopped. A failed reload keeps the last snapshot; the first load must succeed for the replica to start (Start).

// Reload is the snapshot's safety period: a lost change is read again after it.
const Reload = time.Minute

// RefreshInterval is how long a password read from a reference is used before its file is read again, so a rotated file takes effect
// within it, as an upstream credential's (R-REPO-033, Q-REPO-89); a failed read is tried again after RetryInterval.
const (
	RefreshInterval = 10 * time.Second
	RetryInterval   = time.Second
)

// SnapshotOptions configure [NewSnapshot].
type SnapshotOptions struct {
	DB   Database
	Ring *secrets.KeyRing
	// SecretsDir is config_as_code.secrets_dir, the folder a password's reference is read below.
	SecretsDir string
	// ReadFile reads a reference's file; nil reads it from the disk.
	ReadFile func(string) ([]byte, error)
	Caches   *cache.Registry
	Log      *slog.Logger
	Now      func() time.Time
}

// Snapshot holds the definitions as the outbound clients use them; it implements outbound.ProxySource.
type Snapshot struct {
	o     SnapshotOptions
	state atomic.Pointer[snapshotState]
	kick  chan struct{}

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type snapshotState struct {
	byName   map[string]outbound.Proxy
	defaults map[string]string
}

var _ outbound.ProxySource = (*Snapshot)(nil)

// NewSnapshot builds the snapshot and registers its cache on o.Caches, which a change of the area reloads; a nil registry reloads it
// only at the safety period.
func NewSnapshot(o SnapshotOptions) *Snapshot {
	if o.ReadFile == nil {
		o.ReadFile = repository.ReadSecretFile
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	x := &Snapshot{o: o, kick: make(chan struct{}, 1)}
	x.state.Store(&snapshotState{byName: map[string]outbound.Proxy{}, defaults: map[string]string{}})
	if o.Caches != nil {
		cache.Register(o.Caches, "outbound_proxies", cache.Options[struct{}, struct{}]{
			MaxEntries: 1, SafetyTTL: Reload, Areas: []string{cluster.AreaOutboundProxies},
			OnChange: func(*cache.Cache[struct{}, struct{}], string, int, json.RawMessage) { x.Reload() },
			OnFlush:  func(string) { x.Reload() },
		})
	}
	return x
}

// Named implements outbound.ProxySource.
func (x *Snapshot) Named(name string) (outbound.Proxy, bool) {
	p, ok := x.state.Load().byName[name]
	return p, ok
}

// Default implements outbound.ProxySource.
func (x *Snapshot) Default(scope string) (outbound.Proxy, bool) {
	st := x.state.Load()
	n, ok := st.defaults[scope]
	if !ok {
		return outbound.Proxy{}, false
	}
	p, ok := st.byName[n]
	return p, ok
}

// Reload asks the loop to read the table now.
func (x *Snapshot) Reload() {
	select {
	case x.kick <- struct{}{}:
	default:
	}
}

// Name implements the composition root's Component.
func (x *Snapshot) Name() string { return "outbound-proxies" }

// Start loads the table once and runs the loop. A first load that fails fails the start: a replica without the snapshot would send
// the requests of every scope's default directly, past the proxy an organisation may require.
func (x *Snapshot) Start(ctx context.Context) error {
	if err := x.load(ctx); err != nil {
		return fmt.Errorf("outbound proxies: the first read of the table failed: %w", err)
	}
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	x.cancel = cancel
	x.wg.Add(1)
	go func() {
		defer x.wg.Done()
		t := time.NewTicker(Reload)
		defer t.Stop()
		for {
			select {
			case <-lctx.Done():
				return
			case <-t.C:
			case <-x.kick:
			}
			x.Load(lctx)
		}
	}()
	return nil
}

// Stop ends the loop.
func (x *Snapshot) Stop(context.Context) error {
	if x.cancel != nil {
		x.cancel()
	}
	x.wg.Wait()
	return nil
}

// Load reads the table and replaces the snapshot; a failed read keeps the last one.
func (x *Snapshot) Load(ctx context.Context) {
	if err := x.load(ctx); err != nil && ctx.Err() == nil {
		x.o.Log.Warn("the outbound proxies were not read; the last snapshot stays", "error", err)
	}
}

// load is [Snapshot.Load] with its error.
func (x *Snapshot) load(ctx context.Context) error {
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var rows []q.ListOutboundProxiesRow
	err := x.o.DB.Read(lctx, func(db q.DBTX) (err error) {
		rows, err = q.New(db).ListOutboundProxies(lctx, "")
		return err
	})
	if err != nil {
		return err
	}
	st := &snapshotState{byName: make(map[string]outbound.Proxy, len(rows)), defaults: map[string]string{}}
	for _, r := range rows {
		p, err := x.proxyOf(r)
		if err != nil {
			// A definition the replica cannot use fails the requests that would go through it; the others stay usable.
			x.o.Log.Warn("an outbound proxy cannot be used on this replica; the requests through it fail until it can", "proxy", r.Name, "error", err)
			p = outbound.Proxy{Name: r.Name, URL: nil}
		}
		st.byName[r.Name] = p
		for _, sc := range r.DefaultScopes {
			st.defaults[sc] = r.Name
		}
	}
	x.state.Store(st)
	return nil
}

// proxyOf is the client form of a row: the URL, the user, the password as the clients read it and the patterns.
func (x *Snapshot) proxyOf(r q.ListOutboundProxiesRow) (outbound.Proxy, error) {
	u, why := ParseURL(r.ProxyUrl)
	if why != "" {
		return outbound.Proxy{}, fmt.Errorf("the stored URL %s", why)
	}
	p := outbound.Proxy{Name: r.Name, URL: u, Username: r.Username, Bypass: r.BypassHosts}
	switch {
	case r.Password != "" && x.o.Ring == nil:
		return outbound.Proxy{}, fmt.Errorf("no key ring to open the sealed password")
	case r.Password != "":
		v, err := x.o.Ring.Open(PasswordColumn, secrets.Row(r.Name), r.Password)
		if err != nil {
			fail := fmt.Errorf("the sealed password does not open: %w", err)
			p.Password = func() (observability.Secret, error) { return "", fail }
			break
		}
		val := observability.Secret(v)
		p.Password = func() (observability.Secret, error) { return val, nil }
	case r.PasswordRef != "":
		var ref repository.SecretRef
		if err := json.Unmarshal([]byte(r.PasswordRef), &ref); err != nil {
			return outbound.Proxy{}, fmt.Errorf("the stored reference: %w", err)
		}
		p.Password = x.refReader(ref, u.Hostname())
	}
	return p, nil
}

// refReader reads a reference's file at use, again after RefreshInterval, and refuses a reference whose folder does not bind the
// proxy's host (Q-REPO-493): the password goes to the proxy alone.
func (x *Snapshot) refReader(ref repository.SecretRef, host string) func() (observability.Secret, error) {
	read := func() (observability.Secret, error) {
		if why := ref.Valid(); why != "" {
			return "", fmt.Errorf("the reference is invalid: %s", why)
		}
		if !ref.BindsHost(host) {
			return "", fmt.Errorf("the reference %s goes only to %s and the hosts below it, not to %s", ref.File, ref.Domain(), host)
		}
		if x.o.SecretsDir == "" {
			return "", fmt.Errorf("config_as_code.secrets_dir is not set")
		}
		return repository.AccountFileValue(x.o.ReadFile, filepath.Join(x.o.SecretsDir, filepath.FromSlash(ref.File)), false)
	}
	var mu sync.Mutex
	var val observability.Secret
	var err error
	var at time.Time
	return func() (observability.Secret, error) {
		mu.Lock()
		defer mu.Unlock()
		age := x.o.Now().Sub(at)
		if at.IsZero() || (err == nil && age >= RefreshInterval) || (err != nil && age >= RetryInterval) {
			val, err = read()
			at = x.o.Now()
		}
		return val, err
	}
}
