package outboundproxies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// PasswordColumn is the sealed column of a proxy's password (R-ARCH-021). The row key is the name, which never changes, so a sealed
// value copied to another proxy's row does not open.
var PasswordColumn = secrets.Register("outbound_proxies", "name", "password")

// Notifier announces a change area in a transaction; *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// Database is what the store reads and writes; *postgres.DB implements it.
type Database interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [New].
type Options struct {
	DB      Database
	Ring    *secrets.KeyRing
	Changes Notifier
	Audit   audit.Recorder
	Log     *slog.Logger
}

// Store reads and writes the definitions. Every write records its event and notifies the change area outbound_proxies in its
// transaction, so every replica's snapshot follows within the propagation bound of R-ARCH-018.
type Store struct{ o Options }

// New creates the store.
func New(o Options) *Store {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Store{o: o}
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("outboundproxies: not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// List returns every definition, by name.
func (s *Store) List(ctx context.Context) ([]Proxy, error) {
	var out []Proxy
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		out, err = listOn(ctx, q.New(db), "")
		return err
	})
	return out, err
}

// Get returns one definition, or the 404 of a name no proxy has.
func (s *Store) Get(ctx context.Context, name string) (Proxy, error) {
	if name == "" {
		return Proxy{}, notFound(name)
	}
	var out []Proxy
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		out, err = listOn(ctx, q.New(db), name)
		return err
	})
	if err != nil {
		return Proxy{}, err
	}
	if len(out) == 0 {
		return Proxy{}, notFound(name)
	}
	return out[0], nil
}

func listOn(ctx context.Context, qs *q.Queries, name string) ([]Proxy, error) {
	rows, err := qs.ListOutboundProxies(ctx, name)
	if err != nil {
		return nil, err
	}
	out := make([]Proxy, 0, len(rows))
	for _, r := range rows {
		p := Proxy{
			Name: r.Name, URL: r.ProxyUrl, Username: r.Username, Bypass: nonNil(r.BypassHosts), Defaults: nonNil(r.DefaultScopes),
			Repositories: nonNil(r.Repositories), Revision: r.Revision, CreatedAt: r.CreatedAt.Time.UTC(), UpdatedAt: r.UpdatedAt.Time.UTC(),
		}
		p.Password.Set = r.Password != ""
		if r.PasswordRef != "" {
			var ref repository.SecretRef
			if err := json.Unmarshal([]byte(r.PasswordRef), &ref); err != nil {
				return nil, fmt.Errorf("outbound proxy %s: the stored reference: %w", r.Name, err)
			}
			p.Password.Ref = &ref
		}
		sort.Strings(p.Repositories)
		out = append(out, p)
	}
	return out, nil
}

// Create stores a new definition.
func (s *Store) Create(ctx context.Context, actor audit.Actor, in Input) (Proxy, error) {
	var out Proxy
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) (err error) {
		out, err = s.CreateTx(ctx, tx, actor, in)
		return err
	})
	return out, err
}

// CreateTx is [Store.Create] in the caller's transaction (the idempotent create of R-API-014). A name a proxy has is the 409
// already_exists, a scope another proxy is the default for the 409 proxy_default_taken.
func (s *Store) CreateTx(ctx context.Context, tx meta.Tx, actor audit.Actor, in Input) (Proxy, error) {
	var f fields
	validateName(&f, in.Name)
	def, err := resolve(in.Name, in.URL, in.Username, passwordOf(in.Password), in.Bypass, in.Defaults, nil)
	if err := mergeErrs(f, err); err != nil {
		return Proxy{}, err
	}
	qs, err := queries(tx)
	if err != nil {
		return Proxy{}, err
	}
	if err := s.lockAndCheckDefaults(ctx, qs, def); err != nil {
		return Proxy{}, err
	}
	sealed, ref, err := s.passwordColumns(def, "", "")
	if err != nil {
		return Proxy{}, err
	}
	n, err := qs.InsertOutboundProxy(ctx, q.InsertOutboundProxyParams{
		Name: def.name, ProxyUrl: def.url.String(), Username: def.username, Password: sealed, PasswordRef: ref,
		BypassHosts: def.bypass, DefaultScopes: def.defaults, Actor: actor.ID,
	})
	if err != nil {
		return Proxy{}, err
	}
	if n == 0 {
		return Proxy{}, errs.E(errs.Conflict, errs.CodeAlreadyExists, fmt.Sprintf("An outbound proxy named %q exists; choose another name or change that proxy.", def.name))
	}
	if err := s.changed(ctx, tx, actor, audit.EventOutboundProxyCreated, def.name, nil); err != nil {
		return Proxy{}, err
	}
	created, err := listOn(ctx, qs, def.name)
	if err != nil {
		return Proxy{}, err
	}
	if len(created) == 0 {
		return Proxy{}, notFound(def.name)
	}
	return created[0], nil
}

// Update applies a merge patch to a definition when its revision matches (the 412 of a stale one).
func (s *Store) Update(ctx context.Context, actor audit.Actor, name string, revision int64, p Patch) (Proxy, error) {
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := waitProxy.Take(ctx, func() error { return qs.LockOutboundProxyWriters(ctx) }); err != nil {
			return err
		}
		rows, err := postgres.TakeRows(ctx, waitProxy, func() ([]q.OutboundProxyForUpdateRow, error) { return qs.OutboundProxyForUpdate(ctx, name) })
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(name)
		}
		row := rows[0]
		if row.Revision != revision {
			return errs.Stale("The outbound proxy", row.Revision)
		}
		cur := Proxy{Name: name, URL: row.ProxyUrl, Username: row.Username, Bypass: row.BypassHosts, Defaults: row.DefaultScopes}
		cur.Password.Set = row.Password != ""
		if row.PasswordRef != "" {
			var ref repository.SecretRef
			if json.Unmarshal([]byte(row.PasswordRef), &ref) == nil {
				cur.Password.Ref = &ref
			}
		}
		def, err := patched(cur, p)
		if err != nil {
			return err
		}
		if err := s.checkDefaults(ctx, qs, def); err != nil {
			return err
		}
		sealed, ref, err := s.passwordColumns(def, row.Password, row.PasswordRef)
		if err != nil {
			return err
		}
		changes := changesOf(cur, def, p)
		if len(changes) == 0 {
			return nil
		}
		n, err := qs.UpdateOutboundProxy(ctx, q.UpdateOutboundProxyParams{
			Name: name, ProxyUrl: def.url.String(), Username: def.username, Password: sealed, PasswordRef: ref,
			BypassHosts: def.bypass, DefaultScopes: def.defaults, Actor: actor.ID, Revision: revision,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The outbound proxy", row.Revision)
		}
		return s.changed(ctx, tx, actor, audit.EventOutboundProxyUpdated, name, changes)
	})
	if err != nil {
		return Proxy{}, err
	}
	return s.Get(ctx, name)
}

// patched is the definition a merge patch makes of cur.
func patched(cur Proxy, p Patch) (definition, error) {
	rawURL, username, bypass, defaults := cur.URL, cur.Username, cur.Bypass, cur.Defaults
	if p.URL != nil {
		rawURL = *p.URL
	}
	if p.Username != nil {
		username = *p.Username
	}
	if p.Bypass != nil {
		bypass = *p.Bypass
	}
	if p.Defaults != nil {
		defaults = *p.Defaults
	}
	pw := passwordWrite{keep: true}
	switch {
	case p.ClearPassword:
		pw = passwordWrite{}
	case p.Password != nil:
		pw = passwordOf(p.Password)
	}
	if !pw.keep && pw.value == nil && pw.ref == nil && !cur.Password.Set && cur.Password.Ref == nil {
		pw.keep = true // removing a password that is not there changes nothing
	}
	return resolve(cur.Name, rawURL, username, pw, bypass, defaults, &cur)
}

// changesOf names the members a write changes, for the event: never a value of the password.
func changesOf(cur Proxy, def definition, p Patch) []string {
	var out []string
	if def.url.String() != cur.URL {
		out = append(out, "proxyUrl")
	}
	if def.username != cur.Username {
		out = append(out, "username")
	}
	if !def.password.keep || p.Password != nil {
		out = append(out, "password")
	}
	if !slices.Equal(def.bypass, nonNil(cur.Bypass)) {
		out = append(out, "bypassHosts")
	}
	if !slices.Equal(def.defaults, nonNil(cur.Defaults)) {
		out = append(out, "defaultScopes")
	}
	return out
}

// Delete removes a definition when its revision matches. A proxy a remote repository names is the 409 proxy_in_use, which names
// them: the row is locked first, so a repository write that names it either committed before (and is listed) or waits for the delete
// and then finds no proxy of the name (422 unknown_reference).
func (s *Store) Delete(ctx context.Context, actor audit.Actor, name string, revision int64) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := waitProxy.Take(ctx, func() error { return qs.LockOutboundProxyWriters(ctx) }); err != nil {
			return err
		}
		rows, err := postgres.TakeRows(ctx, waitProxy, func() ([]q.OutboundProxyForUpdateRow, error) { return qs.OutboundProxyForUpdate(ctx, name) })
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(name)
		}
		if rows[0].Revision != revision {
			return errs.Stale("The outbound proxy", rows[0].Revision)
		}
		repos, err := qs.OutboundProxyReferences(ctx, name)
		if err != nil {
			return err
		}
		if len(repos) > 0 {
			return inUse(name, repos)
		}
		n, err := qs.DeleteOutboundProxy(ctx, q.DeleteOutboundProxyParams{Name: name, Revision: revision})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The outbound proxy", rows[0].Revision)
		}
		return s.changed(ctx, tx, actor, audit.EventOutboundProxyDeleted, name, nil)
	})
}

// waitProxy is the wait of a write of the definitions: for another write, which the writers' lock orders, or for a repository's that names
// the proxy.
var waitProxy = postgres.ChangeWait(postgres.WaitedForOutboundProxy, "An outbound proxy is being changed, or a repository that names it is being saved")

// lockAndCheckDefaults takes the writers' lock and refuses a scope another definition is the default for.
func (s *Store) lockAndCheckDefaults(ctx context.Context, qs *q.Queries, def definition) error {
	if err := waitProxy.Take(ctx, func() error { return qs.LockOutboundProxyWriters(ctx) }); err != nil {
		return err
	}
	return s.checkDefaults(ctx, qs, def)
}

// checkDefaults refuses a scope another definition is the default for (409 proxy_default_taken), under the writers' lock: at most one
// definition is the default of a scope (R-REPO-037).
func (s *Store) checkDefaults(ctx context.Context, qs *q.Queries, def definition) error {
	if len(def.defaults) == 0 {
		return nil
	}
	rows, err := qs.OutboundProxyDefaultsOf(ctx, q.OutboundProxyDefaultsOfParams{Name: def.name, Scopes: def.defaults})
	if err != nil {
		return err
	}
	others := map[string][]string{}
	for _, r := range rows {
		others[r.Name] = r.DefaultScopes
	}
	taken := takenScopes(def.defaults, others)
	if len(taken) == 0 {
		return nil
	}
	var parts []string
	for _, sc := range scopes() {
		if n, ok := taken[sc]; ok {
			parts = append(parts, sc+" ("+n+")")
		}
	}
	return errs.E(errs.Conflict, errs.CodeProxyDefaultTaken,
		"Another outbound proxy is the default for "+strings.Join(parts, " and ")+"; take the default from it first.",
		errs.WithExtension("defaults", taken))
}

// passwordColumns are the stored password and reference of a write; storedSealed and storedRef are the row's, which a kept password
// keeps.
func (s *Store) passwordColumns(def definition, storedSealed, storedRef string) (sealed, ref string, err error) {
	switch {
	case def.password.keep:
		return storedSealed, storedRef, nil
	case def.password.value != nil:
		if s.o.Ring == nil {
			return "", "", errors.New("outboundproxies: no key ring to seal a password")
		}
		sealed, err := s.o.Ring.Seal(PasswordColumn, secrets.Row(def.name), []byte(def.password.value.Reveal()))
		return sealed, "", err
	case def.password.ref != nil:
		b, err := json.Marshal(def.password.ref)
		return "", string(b), err
	}
	return "", "", nil
}

// changed records the event of a write and notifies the change area, in the write's transaction.
func (s *Store) changed(ctx context.Context, tx meta.Tx, actor audit.Actor, event, name string, changes []string) error {
	if s.o.Changes != nil {
		if err := s.o.Changes.Notify(tx, cluster.AreaOutboundProxies, 1, map[string]string{"name": name}); err != nil {
			return err
		}
	}
	data := map[string]any{"name": name}
	if event == audit.EventOutboundProxyUpdated {
		data["changes"] = changes
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: actor, Subject: audit.Subject{Kind: "outbound_proxy", Name: name}, Details: raw,
	})
}

func mergeErrs(f fields, err error) error {
	if len(f) == 0 {
		return err
	}
	var e *errs.Error
	if errors.As(err, &e) {
		f = append(f, e.Fields...)
	} else if err != nil {
		return err
	}
	return f.err()
}

func notFound(name string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("No outbound proxy is named %q.", name))
}

func inUse(name string, repos []string) error {
	return errs.E(errs.Conflict, errs.CodeProxyInUse,
		fmt.Sprintf("The outbound proxy %q is named by %d remote repositories; choose another proxy in their settings first.", name, len(repos)),
		errs.WithExtension("repositories", repos))
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
