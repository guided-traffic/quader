//go:build integration

// Package proxy tests the remote engine against the integration stack: PostgreSQL,
// the S3 store, Valkey and, in-process, several replicas that share them. A replica
// here is the engine with everything it stands on and nothing above it: the
// PostgreSQL pools, the change log, the cache registry, the repository snapshot, the
// blob store with its spool, the item store, the upstream clients, a Valkey client
// and the invalidation set. What a format adds is replaced by the counting adapter of
// internal/proxy/proxytest, and the upstream by its counting TLS server, so the
// engine is measured on its own and not through npm.
//
// Valkey is used as the replicas use it (Sentinel discovery over TLS), and a replica
// can be given a client that cannot reach it, which is the path a stopped Valkey
// takes: the breaker and the unavailable answers. No test here stops Valkey or forces
// a failover; the variants with the real outage belong to the end-to-end set.
package proxy

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/proxy/offline"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/internal/uploads"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const schemaName = "quader"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// env is one test's database, object-store prefix and Valkey keyspace.
type env struct {
	t *testing.T
	*envState
}

// at is the env as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *env) at(t *testing.T) *env {
	if e == nil {
		return nil
	}
	return &env{t: t, envState: e.envState}
}

// envState is what every view of an env shares.
type envState struct {
	db    string
	cfg   config.Database
	admin *pgx.Conn
	mu    sync.Mutex // the admin connection is not safe for concurrent use
	s3    config.Storage
	obj   object.Store
	// ks is the keyspace id of the installation: the replicas of one test share it.
	ks string
	// prefix is the Valkey key prefix of this test.
	prefix string
	// ups are the upstreams the replicas trust.
	ups []*proxytest.Upstream
}

func newEnv(t *testing.T) *env {
	t.Helper()
	port, err := strconv.Atoi(testenv.Get(t, "QUADER_TEST_PG_PORT"))
	if err != nil {
		t.Fatalf("QUADER_TEST_PG_PORT: %v", err)
	}
	host, user, secret := testenv.Get(t, "QUADER_TEST_PG_HOST"), testenv.Get(t, "QUADER_TEST_PG_USER"), testenv.Get(t, "QUADER_TEST_PG_PASSWORD")
	connect := func(database string) *pgx.Conn {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cfg, err := pgx.ParseConfig(testenv.PgDSN(t, database))
		if err != nil {
			t.Fatal(err)
		}
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatalf("connect to %s: %v", database, err)
		}
		t.Cleanup(func() { _ = conn.Close(context.Background()) })
		return conn
	}
	// A clone of the test process's migrated template, dropped when the test ends: migrating a new database took about 1.9 s of
	// each of the area's 126 environments, the clone takes tens of milliseconds.
	name := "quader_proxy_" + randHex(5)
	testenv.MigratedDatabase(t, name)
	maint := connect("postgres")
	dir := t.TempDir()
	userFile, passFile := filepath.Join(dir, "username"), filepath.Join(dir, "password")
	if err := os.WriteFile(userFile, []byte(user+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(passFile, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Database{
		Host: host, Port: port, Name: name, Schema: schemaName,
		UsernameFile: userFile, PasswordFile: passFile,
		SSLMode: "verify-full", SSLRootCertFile: testenv.CAFile(t),
		ConnectTimeout: 5 * time.Second, TargetSessionAttrs: "read-write",
		Pooler:        config.DatabasePooler{Mode: "none"},
		Pool:          config.DatabasePool{MaxConns: 24, MinConns: 1, MaxConnLifetime: 30 * time.Minute, MaxConnLifetimeJitter: time.Minute, MaxConnIdleTime: 5 * time.Minute, HealthCheckPeriod: 30 * time.Second},
		LeasePoolSize: 3, LeaseCheckInterval: time.Second,
		Session: config.DatabaseSession{
			StatementTimeout: 60 * time.Second, LockTimeout: 10 * time.Second,
			IdleInTransactionSessionTimeout: 120 * time.Second,
		},
		Retry:           config.DatabaseRetry{InitialBackoff: 50 * time.Millisecond, MaxBackoff: 200 * time.Millisecond, MaxElapsed: 2 * time.Second},
		Keepalive:       config.DatabaseKeepalive{Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3, UserTimeout: 30 * time.Second},
		ServerKeepalive: config.DatabaseServerKeepalive{Idle: 60 * time.Second, Interval: 10 * time.Second, Count: 6},
		Preflight:       config.DatabasePreflight{ConnectionBudget: "enforce", ReservedConnections: 10, AllowSuperuser: true},
	}
	if testenv.PgPooled(t) {
		cfg = testenv.ThroughPgBouncer(t, cfg, user, maint)
	}
	e := &env{t: t, envState: &envState{db: name, cfg: cfg, admin: connect(name), ks: randHex(8), prefix: "quader:itp" + randHex(3) + ":"}}
	e.exec("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'it', 'it')")
	e.s3, e.obj = newS3(t)
	return e
}

func newS3(t *testing.T) (config.Storage, object.Store) {
	t.Helper()
	cfg := blobtest.Storage(t, t.TempDir())
	cfg.Connections = []config.StorageConnection{testenv.Connection(t, t.TempDir(), "it-proxy/"+randHex(5))}
	cfg.Spool.MinFreeBytes = 0
	f := outbound.New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true}})
	s3cfg := config.ClientConfig(0, cfg.Connections[0], cfg.ObjectStore)
	c, err := s3.NewFromFactory(context.Background(), s3cfg, f)
	if err != nil {
		t.Fatalf("object store client: %v", err)
	}
	testenv.RemoveObjectsAtCleanup(t, s3cfg.Bucket, s3cfg.Prefix)
	return cfg, c
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, err := e.admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) number(sql string, args ...any) int64 {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	var v int64
	if err := e.admin.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// text reads the first column of the first row, "" when there is none.
func (e *env) text(sql string, args ...any) string {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	var v string
	err := e.admin.QueryRow(context.Background(), sql, args...).Scan(&v)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// upstream starts a counting upstream that the replicas of this test trust.
func (e *env) upstream() *proxytest.Upstream {
	u := proxytest.NewUpstream(e.t)
	e.ups = append(e.ups, u)
	return u
}

// remoteSettings are the defaults of R-REPO-024 with the upstream URL.
func remoteSettings(url string) repository.RemoteSettings {
	return repository.RemoteSettings{
		URL: strings.TrimSuffix(url, "/") + "/", ExtraHosts: []repository.ExtraHost{}, AuthMode: repository.AuthNone,
		Headers: []repository.Header{}, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDefault},
		ConnectTimeoutMs: 10000, ReadTimeoutMs: 15000, CacheFillAction: repository.FillRead,
		Cache: repository.RemoteCache{
			StoreArtifacts: true, MetadataTTLSeconds: 60, MetadataRefreshTimeoutSeconds: 60, NotFoundTTLSeconds: 1800,
		},
		Integrity: repository.RemoteIntegrity{
			ChecksumPolicy: repository.ChecksumVerifyIfAvailable, BlockUnexpectedContentTypes: true, AllowedContentTypes: []string{},
		},
		Availability: repository.Availability{Mode: repository.AvailabilityOnline, FailureThreshold: 5, CircuitOpenSeconds: 300},
		Limits:       repository.RemoteLimits{MaxConcurrentFetches: 64},
	}
}

// remote creates a remote repository row for the upstream and returns it as the
// engine takes it. mutate changes the settings before they are stored.
func (e *env) remote(key string, up *proxytest.Upstream, mutate ...func(*repository.RemoteSettings)) proxy.Remote {
	e.t.Helper()
	s := remoteSettings(up.URL)
	for _, m := range mutate {
		m(&s)
	}
	raw, err := json.Marshal(map[string]any{"remote": s})
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec("INSERT INTO repositories (key, format, class, config, project_id) SELECT $1, 'proxytest', 'remote', $2::jsonb, id FROM project WHERE key = 'it'", key, string(raw))
	return e.lookup(key)
}

// upstreamRemote creates a remote repository of the built-in project upstream, with its upstream_repository row in the same
// statement (the deferred guard AI010 asks for it), where an account the configuration declares applies (R-REPO-077).
func (e *env) upstreamRemote(key string, up *proxytest.Upstream, mutate ...func(*repository.RemoteSettings)) proxy.Remote {
	e.t.Helper()
	s := remoteSettings(up.URL)
	for _, m := range mutate {
		m(&s)
	}
	raw, err := json.Marshal(map[string]any{"remote": s})
	if err != nil {
		e.t.Fatal(err)
	}
	e.exec(`WITH r AS (INSERT INTO repositories (key, format, class, config, project_id)
	        SELECT $1, 'proxytest', 'remote', $2::jsonb, id FROM project WHERE key = 'upstream' RETURNING id)
	        INSERT INTO upstream_repository (repository_id, kind) SELECT id, 'preset' FROM r`, key, string(raw))
	return e.lookupIn("upstream", key)
}

// lookup reads a repository as a replica's snapshot would.
func (e *env) lookup(key string) proxy.Remote {
	e.t.Helper()
	return e.lookupIn(testenv.DefaultProject, key)
}

func (e *env) lookupIn(project, key string) proxy.Remote {
	e.t.Helper()
	r := e.newReader()
	repo, err := r.ByName(context.Background(), qname.Repo{Project: project, Key: key})
	if err != nil {
		e.t.Fatalf("ByName(%s): %v", key, err)
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		e.t.Fatal(err)
	}
	return rem
}

func (e *env) newReader() *repository.SnapshotReader {
	db, err := postgres.Open(context.Background(), e.cfg, "it-reader", "web", quiet)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	reg, err := cache.NewRegistry(nil, prometheus.NewRegistry())
	if err != nil {
		e.t.Fatal(err)
	}
	r, err := repository.NewReader(repository.ReaderOptions{
		Runner: db, Catalog: catalog.Default(), Caches: reg, SafetyTTL: time.Minute, UnknownKeys: 10, LookupWait: time.Second, Log: quiet,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// recorder keeps the audit events of a replica that were committed or recorded.
type recorder struct {
	mu     sync.Mutex
	events []audit.Event
}

func (r *recorder) Record(_ context.Context, ev audit.Event) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *recorder) RecordTx(_ context.Context, tx meta.Tx, ev audit.Event) error {
	tx.After(func() {
		r.mu.Lock()
		r.events = append(r.events, ev)
		r.mu.Unlock()
	})
	return nil
}

func (r *recorder) ofType(name string) []audit.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []audit.Event
	for _, ev := range r.events {
		if ev.Type == name {
			out = append(out, ev)
		}
	}
	return out
}

// chaosStore wraps the object store of a replica so that a test can make it fail
// (R-STOR-036: the object store is unavailable) and can delay its writes.
type chaosStore struct {
	object.Store
	down atomic.Bool
	// full: the store reads and refuses every write, as one that is full or over its quota.
	full atomic.Bool
	// parts counts the parts sent to multipart uploads.
	parts atomic.Int64
}

func (c *chaosStore) UploadPart(ctx context.Context, key, id string, number int, body io.ReadSeeker, size int64, sum object.Checksum) (object.Part, error) {
	c.parts.Add(1)
	return c.Store.UploadPart(ctx, key, id, number, body, size, sum)
}

// refusal is the store's answer to a write, nil for one it takes.
func (c *chaosStore) refusal() error {
	switch {
	case c.down.Load():
		return object.ErrCircuitOpen
	case c.full.Load():
		return &object.StoreError{Kind: object.KindFull, Connection: "main", Code: "XMinioStorageFull", Status: http.StatusInsufficientStorage}
	}
	return nil
}

func (c *chaosStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, sum object.Checksum, md object.Metadata) error {
	if err := c.refusal(); err != nil {
		return err
	}
	return c.Store.Put(ctx, key, body, size, sum, md)
}

func (c *chaosStore) CreateMultipart(ctx context.Context, key, algorithm string, md object.Metadata) (string, error) {
	if err := c.refusal(); err != nil {
		return "", err
	}
	return c.Store.CreateMultipart(ctx, key, algorithm, md)
}

// valkeyMode says how a replica reaches Valkey.
type valkeyMode int

const (
	// vkReal: Sentinel discovery over TLS, the way a replica is configured.
	vkReal valkeyMode = iota
	// vkUnreachable: a client whose Sentinels do not answer: the breaker and the
	// unavailable answers of a stopped Valkey (the real outage is an e2e test).
	vkUnreachable
)

// patientValkey is a valkey.command_timeout no call of a loaded machine reaches.
const patientValkey = 30 * time.Second

// replicaOpts describe one in-process replica.
type replicaOpts struct {
	valkey valkeyMode
	// valkeyCall is valkey.command_timeout: the time after which a Valkey call is given up on and counts as Valkey unavailable. Zero is the
	// default of 500 ms; a test whose subject is what happens when Valkey answers gives [patientValkey].
	valkeyCall time.Duration
	// proxy mutates the proxy configuration.
	proxy func(*config.Proxy)
	// cluster mutates the cluster configuration.
	cluster func(*config.Cluster)
	// replicas is the number n of live replicas; nil is 1.
	replicas func() int
	// invalidations starts the invalidation set (R-REPO-045).
	invalidations bool
	// poll is cluster.epoch_poll_interval.
	poll time.Duration
	// flights wraps the cross-replica lock.
	flights func(kv.FlightLock) kv.FlightLock
	// items wraps the item store the engine reads and commits through.
	items func(proxy.ItemStore) proxy.ItemStore
	// blobs wraps the blob store the engine commits metadata documents through.
	blobs func(proxy.BlobStore) proxy.BlobStore
	// runner wraps the transaction runner the engine uses.
	runner func(meta.Runner) meta.Runner
	// detach is the engine's Detach hook: it marks the context of a flight's fetch.
	detach func(context.Context) (_ context.Context, end func())
	// negatives wraps the Valkey side of the negative cache.
	negatives func(kv.NegativeStore) kv.NegativeStore
	// upstreamLog receives the upstream log.
	upstreamLog io.Writer
	// signals gives the engine the signal path of the replica (cluster.Signals on its Valkey client) and starts it, so that it
	// raises and hears mirror_yield (R-REPO-055) and flight_takeover (R-REPO-078).
	signals bool
	// ups are further upstreams the replica trusts.
	ups []*proxytest.Upstream
	// hooks are the storage hooks of the item store; nil runs none.
	hooks items.Hooks
	// secrets gives every repository the credential of the source, sealed under its ring; nil gives the stored ones, which are none.
	secrets *bearerSource
	// accounts are the accounts the replica's configuration declares for the project upstream (R-REPO-077).
	accounts repository.ConfiguredAccounts
	// downloads sees the replica's downloads from the upstream (R-OPS-049); nil sees none.
	downloads proxy.DownloadTracker
	// hop is the installation's loop mark (R-REPO-025): the replica's remote clients send it, and its engine and clients refuse a
	// request that came back with it; nil sends and refuses none.
	hop *hopmark.Self
	// storage mutates the replica's storage configuration (its spool, storage.uploads).
	storage func(*config.Storage)
	// stager gives the engine the replica's upload sessions, which stage a fill above one part (R-STOR-118).
	stager bool
	// outbound is called with the replica and its outbound factory before the clients are built, for a source of named
	// proxies (R-REPO-037).
	outbound func(*replica, *outbound.Factory)
	// offline gives the replica the global offline switch of the database (R-REPO-031): the engine asks it and runs its upstream
	// exchanges under its epoch, as the composition root wires it.
	offline bool
}

// ringOf is the key ring the source seals under, nil without a source.
func ringOf(b *bearerSource) *secrets.KeyRing {
	if b == nil {
		return nil
	}
	return b.ring
}

// storedSecrets reads a repository's stored version as a replica does, with the source's credential in place of the stored secrets.
type storedSecrets struct {
	*repository.SecretStore
	source *bearerSource
}

func (s storedSecrets) Secrets(ctx context.Context, id int64) (int64, []repository.StoredSecret, error) {
	version, rows, err := s.SecretStore.Secrets(ctx, id)
	if err != nil || s.source == nil {
		return version, rows, err
	}
	rows, err = s.source.rows(id)
	return version, rows, err
}

// replica is one in-process web replica.
type replica struct {
	t       *testing.T
	e       *env
	name    string
	reg     *prometheus.Registry
	db      *postgres.DB
	changes *cluster.Changes
	caches  *cache.Registry
	obj     *chaosStore
	blobs   *blob.Store
	items   *items.Store
	vk      *kv.Valkey
	vkReg   *prometheus.Registry
	inv     *invalidation.Set
	invSvc  *invalidation.Service
	offline *offline.Switch
	engine  *proxy.Engine
	signals *cluster.Signals
	rec     *recorder
	uploads *uploads.Service
}

// at is the replica as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (r *replica) at(t *testing.T) *replica {
	if r == nil {
		return nil
	}
	c := *r
	c.t = t
	c.e = r.e.at(t)
	return &c
}

func (e *env) newReplica(name string, o replicaOpts) *replica {
	t := e.t
	t.Helper()
	if o.poll == 0 {
		o.poll = 200 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	r := &replica{t: t, e: e, name: name, reg: prometheus.NewRegistry(), rec: &recorder{}}
	t.Cleanup(r.stop)
	var err error
	if r.db, err = postgres.Open(ctx, e.cfg, name, "web", quiet); err != nil {
		t.Fatalf("Open(%s): %v", name, err)
	}
	clu := config.Cluster{
		LeaseRetryInterval: 500 * time.Millisecond, EpochPollInterval: o.poll, EpochMaxStaleness: 20 * time.Second,
		ChangeRetention: time.Hour, SignalCoalesceWindow: 20 * time.Millisecond, FlightLockTTL: 30 * time.Second,
	}
	if o.cluster != nil {
		o.cluster(&clu)
	}
	r.vk, r.vkReg = e.valkeyClient(name, o.valkey, o.valkeyCall)
	opts := cluster.ChangesOptions{DB: r.db.ControlPool(), Config: clu, WatchdogTimeout: 30 * time.Second, Log: quiet, Metrics: r.reg}
	if r.changes, err = cluster.NewChanges(opts); err != nil {
		t.Fatal(err)
	}
	if r.caches, err = cache.NewRegistry(r.changes, r.reg); err != nil {
		t.Fatal(err)
	}
	r.changes.AddListener(r.caches)
	if o.invalidations {
		if r.inv, err = invalidation.NewSet(invalidation.SetOptions{Runner: r.db, Changes: r.changes, SafetyInterval: time.Minute, Log: quiet}); err != nil {
			t.Fatal(err)
		}
		if r.invSvc, err = invalidation.NewService(invalidation.ServiceOptions{Runner: r.db, Notifier: r.changes, Recorder: r.rec}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.changes.Start(ctx); err != nil {
		t.Fatalf("changes.Start: %v", err)
	}
	if r.inv != nil {
		if err := r.inv.Start(ctx); err != nil {
			t.Fatalf("invalidation set: %v", err)
		}
	}
	if o.offline {
		r.offline = offline.New(offline.Options{DB: r.db, Changes: r.changes, Audit: r.rec, Caches: r.caches, Log: quiet})
		if err := r.offline.Start(ctx); err != nil {
			t.Fatalf("offline switch: %v", err)
		}
	}

	cfg := e.s3
	cfg.Spool.Dir = t.TempDir()
	if o.storage != nil {
		o.storage(&cfg)
	}
	r.obj = &chaosStore{Store: e.obj}
	conns, err := blob.NewConnections(blob.NewConnection(cfg.Connections[0], r.obj))
	if err != nil {
		t.Fatal(err)
	}
	if r.blobs, err = blob.New(cfg, conns, r.db, blob.WithLogger(quiet), blob.WithWaitPoll(25*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	// the copy rows refer to the connection's row (R-STOR-052)
	if err := r.blobs.RecordConnections(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.items, err = items.New(items.Options{Runner: r.db, Blobs: r.blobs, Recorder: r.rec, Storage: cfg, Hooks: o.hooks, Log: quiet}); err != nil {
		t.Fatal(err)
	}

	upLog := io.Discard
	if o.upstreamLog != nil {
		upLog = o.upstreamLog
	}
	factory := proxytest.FactoryWith(t, slog.New(slog.NewJSONHandler(upLog, nil)), []outbound.Option{outbound.WithHopMark(o.hop)},
		append(append([]*proxytest.Upstream(nil), e.ups...), o.ups...)...)
	if o.outbound != nil {
		o.outbound(r, factory)
	}
	pcfg := proxyConfig(t)
	if o.proxy != nil {
		o.proxy(&pcfg)
	}
	clients, err := upstream.New(upstream.Options{
		Factory: factory, Caches: r.caches, Proxy: pcfg, SafetyTTL: time.Minute, Log: quiet,
		Store: storedSecrets{SecretStore: repository.NewSecretStore(r.db), source: o.secrets}, Ring: ringOf(o.secrets), Accounts: o.accounts,
	})
	if err != nil {
		t.Fatal(err)
	}
	flights := kv.NewFlightLock(r.vk, kv.FlightLockOptions{
		TTL: clu.FlightLockTTL, PollInterval: pcfg.LockPollInterval(), InstanceUID: name + "-" + randHex(3), Registerer: r.reg,
	})
	if o.flights != nil {
		flights = o.flights(flights)
	}
	po := proxy.Options{
		Runner: r.db, Items: r.items, Blobs: r.blobs, Flights: flights, Negatives: kv.NewNegativeStore(r.vk),
		Lookups: r.vk, Changes: r.changes, Clients: clients, Caches: r.caches, Replicas: o.replicas,
		Audit: r.rec, Config: pcfg, SafetyTTL: time.Minute, Metrics: r.reg, Log: quiet, Downloads: o.downloads, HopMark: o.hop,
		Pace: kv.NewPace(r.vk, nil),
	}
	if o.items != nil {
		po.Items = o.items(r.items)
	}
	if o.stager {
		if r.uploads, err = uploads.New(uploads.Options{DB: r.db, Connections: conns, Spool: r.blobs.Spool(), Storage: cfg, Log: quiet}); err != nil {
			t.Fatal(err)
		}
		po.Stager, po.Spool = r.uploads, r.blobs.Spool()
	}
	if o.blobs != nil {
		po.Blobs = o.blobs(r.blobs)
	}
	if o.runner != nil {
		po.Runner = o.runner(r.db)
	}
	po.Detach = o.detach
	if o.negatives != nil {
		po.Negatives = o.negatives(po.Negatives)
	}
	if r.inv != nil {
		po.Invalid = r.inv
	}
	if r.offline != nil {
		po.GlobalOffline, po.OfflineCut = r.offline.On, r.offline.Cut
	}
	if o.signals {
		if r.signals, err = cluster.NewSignals(cluster.SignalsOptions{Bus: r.vk, Config: clu, Log: quiet, Metrics: r.reg}); err != nil {
			t.Fatal(err)
		}
		po.Signals = r.signals
	}
	if r.engine, err = proxy.New(po); err != nil {
		t.Fatal(err)
	}
	if o.signals {
		if err := r.engine.Start(ctx); err != nil {
			t.Fatalf("engine.Start: %v", err)
		}
	}
	return r
}

func (r *replica) stop() {
	if r.engine != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = r.engine.Stop(ctx)
		cancel()
	}
	if r.signals != nil {
		r.signals.Close()
	}
	if r.inv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = r.inv.Stop(ctx)
		cancel()
	}
	if r.offline != nil {
		_ = r.offline.Stop(context.Background())
	}
	if r.changes != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = r.changes.Stop(ctx)
		cancel()
	}
	if r.vk != nil {
		r.vk.Close()
	}
	if r.db != nil {
		r.db.Close()
	}
}

// proxyConfig is the proxy section with its defaults.
func proxyConfig(t *testing.T) config.Proxy {
	t.Helper()
	l, err := config.Load(config.Options{
		ReadFile: func(string) ([]byte, error) { return nil, os.ErrNotExist },
		Environ: []string{
			"QUADER_DATABASE_HOST=db.invalid", "QUADER_DATABASE_NAME=quader", "QUADER_STORAGE_CONNECTIONS=[{\"bucket\":\"blobs\"}]",
			"QUADER_STORAGE_SPOOL_DIR=" + t.TempDir(),
		},
		Command: config.CommandMigrate,
	})
	if err != nil {
		t.Fatalf("proxy defaults: %v", err)
	}
	p := l.Config.Proxy
	p.LockPollIntervalMs = 100
	return p
}

// valkeyClient returns a Valkey client of the installation, or one that cannot
// reach its Sentinels. call is its valkey.command_timeout, zero for the default.
func (e *env) valkeyClient(name string, mode valkeyMode, call time.Duration) (*kv.Valkey, *prometheus.Registry) {
	t := e.t
	t.Helper()
	v := testenv.ValkeyConfig(t)
	write := func(file, content string) string {
		p := filepath.Join(t.TempDir(), file)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cfg := config.Valkey{
		Mode: "sentinel", KeyPrefix: e.prefix,
		UsernameFile: write("username", v.Username+"\n"), PasswordFile: write("password", v.Password+"\n"),
		Sentinel: config.ValkeySentinel{
			Addresses: v.Sentinels, PrimaryName: v.PrimaryName, PasswordFile: write("sentinel-password", v.SentinelPassword+"\n"),
			TLS: true, RefreshInterval: time.Second,
		},
		TLS:                  config.ValkeyTLS{Mode: "verify-full", CAFile: v.CAFile},
		ConnectTimeout:       2 * time.Second,
		CommandTimeout:       cmp.Or(call, 500*time.Millisecond),
		SentinelQueryTimeout: 300 * time.Millisecond,
		MaxConnLifetime:      30 * time.Minute,
		HealthCheckInterval:  500 * time.Millisecond,
		Reconnect:            config.ValkeyReconnect{InitialBackoff: 100 * time.Millisecond, MaxBackoff: time.Second},
		CircuitBreaker:       config.ValkeyBreaker{FailureThreshold: 5, OpenDuration: 2 * time.Second},
	}
	if mode == vkUnreachable {
		cfg.Sentinel.Addresses = []string{"127.0.0.1:1"}
	}
	reg := prometheus.NewRegistry()
	vk, err := kv.NewValkey(context.Background(), cfg, name, "web", quiet, reg, kv.WithKeyspaceID(e.ks))
	if err != nil {
		t.Fatalf("NewValkey: %v", err)
	}
	if mode == vkReal {
		deadline := time.Now().Add(15 * time.Second)
		for !vk.Available() {
			if time.Now().After(deadline) {
				t.Fatalf("Valkey did not become available: %v", vk.Status().DegradedReason)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	return vk, reg
}

// --- driving the engine ---------------------------------------------------------------

// served is what a client got.
type served struct {
	status int
	header http.Header
	body   []byte
	err    error
	// aborted: the connection was cut without completing the response
	// (http.ErrAbortHandler), which is what a client of a failed transfer sees.
	aborted bool
}

func (s served) cacheStatus() string { return s.header.Get("Cache-Status") }

// metadata drives Metadata the way a format's handler would and returns the answer
// as a client sees it: the document's bytes with its Cache-Status, or the error.
func (r *replica) metadata(rem proxy.Remote, path string, mutate ...func(*proxy.Request)) served {
	rq := r.request(rem, path, proxy.Metadata, mutate...)
	doc, err := r.engine.Metadata(context.Background(), rq)
	return r.document(doc, err)
}

func (r *replica) document(doc *proxy.Document, err error) served {
	if err != nil {
		return errServed(err)
	}
	h := http.Header{"Cache-Status": {doc.Status.Header()}}
	if doc.Status.Negative {
		return served{status: http.StatusNotFound, header: h}
	}
	b, berr := doc.Bytes(context.Background())
	if berr != nil {
		return served{status: 500, header: h, err: berr}
	}
	return served{status: http.StatusOK, header: h, body: b}
}

// errServed renders an error as the problem answer the client would get.
func errServed(err error) served {
	rec := httptest.NewRecorder()
	errs.Write(rec, httptest.NewRequest(http.MethodGet, "/", nil), err, "it", nil)
	return served{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes(), err: err}
}

// request builds the engine's request for a path of the test format.
func (r *replica) request(rem proxy.Remote, path string, kind proxy.Kind, mutate ...func(*proxy.Request)) proxy.Request {
	rq := proxy.Request{
		Remote: rem, Path: path, Kind: kind, Package: proxytest.Package(path), Adapter: &proxytest.Adapter{},
		Populate: proxytest.Allowed(), Caller: proxy.CallerFacts{Principal: "it-" + r.name, Endpoint: "default"},
	}
	for _, m := range mutate {
		m(&rq)
	}
	return rq
}

// serveFunc serves a stored item the way the host's item store does, without Range
// handling: the whole content, with the status line the engine's tests look at.
func (r *replica) serveFunc() proxy.ServeFunc {
	return func(ctx context.Context, w http.ResponseWriter, it items.Item) error {
		rc, err := r.items.Open(ctx, it, nil)
		if err != nil {
			return err
		}
		defer func() { _ = rc.Close() }()
		w.Header().Set("Content-Length", strconv.FormatInt(it.Size, 10))
		w.WriteHeader(http.StatusOK)
		_, err = io.Copy(w, rc)
		return err
	}
}

// artifact drives Artifact on a recorder, as a GET.
func (r *replica) artifact(rem proxy.Remote, path string, mutate ...func(*proxy.Request)) served {
	return r.artifactWith(rem, http.MethodGet, path, nil, mutate...)
}

func (r *replica) artifactWith(rem proxy.Remote, method, path string, hdr http.Header, mutate ...func(*proxy.Request)) (out served) {
	rq := r.request(rem, path, proxy.Artifact, mutate...)
	defer func() {
		if rec := recover(); rec != nil {
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				out = served{aborted: true, err: err}
				return
			}
			panic(rec)
		}
	}()
	if rq.Serve == nil {
		rq.Serve = r.serveFunc()
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/"+path, nil)
	for k, v := range hdr {
		req.Header[k] = v
	}
	rq.Arriving = arrivingAnswer(req)
	if err := r.engine.Artifact(context.Background(), rq, rec, req); err != nil {
		return errServed(err)
	}
	return served{status: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

// arrivingAnswer answers req from a file that arrives, as the format host does; nil for a request that only the stored file answers.
func arrivingAnswer(req *http.Request) *proxy.ArrivingAnswer {
	a, ok := edge.AsksArriving(req)
	if !ok {
		return nil
	}
	return &proxy.ArrivingAnswer{Tagged: a.Tagged, Suffix: a.Suffix, Serve: func(_ context.Context, w http.ResponseWriter, f proxy.ArrivingFile) error {
		return edge.ServeArriving(w, req, edge.ArrivingFile{Path: req.URL.Path, MediaType: f.MediaType, Size: f.Size, SHA256: f.SHA256},
			func(rng *items.Range) (io.ReadCloser, error) {
				if rng == nil {
					return f.Open(0, f.Size)
				}
				return f.Open(rng.Offset, rng.Length)
			}, edge.ServeOptions{Served: f.Served})
	}}
}

// gauge reads one series of a family of a replica's registry; label is the first
// label value, empty for an unlabelled family.
func (r *replica) metric(name string, labels ...string) float64 {
	r.t.Helper()
	return gather(r.reg, name, labels...)
}

// gather reads one series of a registry: labels are name, value pairs.
func gather(reg *prometheus.Registry, name string, labels ...string) float64 {
	mfs, err := reg.Gather()
	if err != nil {
		panic(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != name {
			continue
		}
		for _, m := range mf.GetMetric() {
			if labelsMatch(m, labels) {
				switch {
				case m.GetGauge() != nil:
					return m.GetGauge().GetValue()
				case m.GetCounter() != nil:
					return m.GetCounter().GetValue()
				case m.GetHistogram() != nil:
					return float64(m.GetHistogram().GetSampleCount())
				}
			}
		}
	}
	return 0
}

// labelsMatch reports whether the metric has the labels, which are name, value pairs. The value of the
// label repo is the qualified name of the repository (R-OPS-007); a bare key stands for the repository of that
// key in the default project.
func labelsMatch(m *dto.Metric, want []string) bool {
	for i := 0; i+1 < len(want); i += 2 {
		value := want[i+1]
		if want[i] == "repo" && !strings.Contains(value, "/") {
			value = testenv.DefaultProject + "/" + value
		}
		found := false
		for _, l := range m.GetLabel() {
			if l.GetName() == want[i] && l.GetValue() == value {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// waitFor polls cond until it holds.
func waitFor(t testing.TB, what string, within time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s did not happen within %s", what, within)
}

// next is the next value of a channel: the answer or the event a test waits for. slotsBound only ends a hung test.
func next[T any](t testing.TB, what string, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(slotsBound):
		t.Fatalf("%s did not happen within %s", what, slotsBound)
		panic("unreachable")
	}
}

// notifyState announces a change of a repository's upstream state the way the replica
// that made it does (the change area upstream_state of R-ARCH-018), for a test that
// changes the rows itself.
func (r *replica) notifyState(rem proxy.Remote) {
	r.t.Helper()
	err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		return r.changes.Notify(tx, cluster.AreaUpstreamState, 1, map[string]int64{"r": rem.ID()})
	})
	if err != nil {
		r.t.Fatalf("Notify(upstream_state): %v", err)
	}
}
