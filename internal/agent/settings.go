package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// KeyColumn is the sealed column of the endpoint's key (R-ARCH-021). The table has one row, so the row key is a constant.
var KeyColumn = secrets.Register("agent_settings", "singleton", "api_key")

// keyRow is the row key the key is sealed under.
const keyRow = "true"

// The bounds of the setting (R-AGENT-001, R-AGENT-009, Q-AGENT-17).
const (
	maxURL   = 2048
	maxModel = 256
	// maxServiceName bounds the panel's name of the service, in characters (Q-AGENT-60).
	maxServiceName = 64
	// maxKey is the longest key value, the bound of every secret value of a request (R-REPO-033).
	maxKey = 8 << 10
	// The budgets of a user's day and their ranges; the defaults are the migration's.
	DefaultTurnsPerDay  = 200
	DefaultTokensPerDay = 2_000_000
	MinTurnsPerDay      = 1
	MaxTurnsPerDay      = 100_000
	MinTokensPerDay     = 1_000
	MaxTokensPerDay     = 1_000_000_000
	// The days of agent_usage the setting keeps (R-AGENT-009, Q-AGENT-53).
	DefaultUsageRetentionDays = 90
	MinUsageRetentionDays     = 1
	MaxUsageRetentionDays     = 730
	// The limits of anonymous callers (R-AGENT-002, Q-AGENT-55): turns per client address and hour, one daily budget of tokens they
	// share, and the turns of all of them that run at once.
	DefaultAnonymousTurnsPerHour = 20
	MinAnonymousTurnsPerHour     = 1
	MaxAnonymousTurnsPerHour     = 3600
	DefaultAnonymousTokensPerDay = 200_000
	DefaultAnonymousTurnsAtOnce  = 4
	MinAnonymousTurnsAtOnce      = 1
	MaxAnonymousTurnsAtOnce      = 100
	// MaxListed bounds each of the lists of users and groups (R-AGENT-001).
	MaxListed = 1000
)

// Key is the stored form of the endpoint's key: none, a sealed value, or a reference to a file under config_as_code.secrets_dir whose
// folder binds it to the endpoint's host (Q-REPO-493).
type Key struct {
	Set bool
	Ref *repository.SecretRef
}

// Settings are the stored model endpoint as the API reads it.
type Settings struct {
	EndpointURL string
	Model       string
	// ServiceName is the name the panel gives the model service, as stored: empty for the endpoint's host (Q-AGENT-60).
	ServiceName string
	Key         Key
	// DocsSearchURL is the setting's own address of the manual's search (R-AGENT-020); DocsSearchDeclared says the configuration's
	// agent.docs_search_url is set, which then leads and is the value read here.
	DocsSearchURL      string
	DocsSearchDeclared bool
	TurnsPerDay        int
	TokensPerDay       int64
	UsageRetentionDays int
	Access             Access
	Anonymous          AnonymousLimits
	// AnonymousAvailable says the default endpoint admits requests without a credential (endpoints.default.auth.anonymous): only
	// then may Access.Anonymous be turned on (R-AGENT-002, Q-AGENT-55).
	AnonymousAvailable bool
	Revision           int64
	UpdatedAt          time.Time
}

// Available reports whether the assistant is on: an endpoint and a model are set (R-AGENT-001). A key is optional (Q-AGENT-16).
func (s Settings) Available() bool { return s.EndpointURL != "" && s.Model != "" }

// Service is where the questions go, as the panel names it (R-AGENT-013, Q-AGENT-60): the stored name, or the endpoint's host; empty
// without an endpoint.
func (s Settings) Service() string {
	if s.ServiceName != "" {
		return s.ServiceName
	}
	u, err := url.Parse(s.EndpointURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// SecretInput is a key of a request: a value, sealed at once, or a reference.
type SecretInput struct {
	Value *observability.Secret
	Ref   *repository.SecretRef
}

// Patch is a JSON merge patch of the setting: a nil member keeps the stored value; ClearKey removes the key.
type Patch struct {
	EndpointURL   *string
	Model         *string
	ServiceName   *string
	Key           *SecretInput
	ClearKey      bool
	DocsSearchURL *string
	TurnsPerDay   *int
	TokensPerDay  *int64
	// UsageRetentionDays and the anonymous limits are members of the patch's limits.
	UsageRetentionDays    *int
	AnonymousTurnsPerHour *int
	AnonymousTokensPerDay *int64
	AnonymousTurnsAtOnce  *int
	// SignedIn, Anonymous, Allow and Deny are the patch's access; a list is replaced whole by its references (user:<name>,
	// group:<name>).
	SignedIn  *bool
	Anonymous *bool
	Allow     *[]string
	Deny      *[]string
}

// Database is what the store reads and writes; *postgres.DB implements it.
type Database interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [NewStore].
type Options struct {
	DB    Database
	Ring  *secrets.KeyRing
	Audit audit.Recorder
	// DeclaredDocsSearchURL is agent.docs_search_url: set, it leads, and a write of the member is the 409 managed_by_config.
	DeclaredDocsSearchURL string
	// SecretsDir is config_as_code.secrets_dir, where a key's reference is read; ReadFile reads it (os.ReadFile by default).
	SecretsDir string
	ReadFile   func(string) ([]byte, error)
	// PublicAvailable reports whether the default endpoint admits requests without a credential; nil is false.
	PublicAvailable func() bool
}

// Store reads and writes the setting. Every write records settings.agent.changed in its transaction, never with the key.
type Store struct{ o Options }

// NewStore creates the store.
func NewStore(o Options) *Store {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	return &Store{o: o}
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("agent: not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

func (s *Store) publicAvailable() bool { return s.o.PublicAvailable != nil && s.o.PublicAvailable() }

// Get reads the setting with its lists.
func (s *Store) Get(ctx context.Context) (Settings, error) {
	var row q.AgentSettingsRow
	var listed []q.AgentAccessEntriesRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		qs := q.New(db)
		if row, err = qs.AgentSettings(ctx); err != nil {
			return err
		}
		listed, err = qs.AgentAccessEntries(ctx)
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	out := Settings{
		EndpointURL: row.EndpointUrl, Model: row.Model, ServiceName: row.ServiceName, DocsSearchURL: row.DocsSearchUrl, TurnsPerDay: int(row.TurnsPerDay),
		TokensPerDay: row.TokensPerDay, UsageRetentionDays: int(row.UsageRetentionDays),
		Access: Access{SignedIn: row.SignedIn, Anonymous: row.Anonymous},
		Anonymous: AnonymousLimits{
			TurnsPerHour: int(row.AnonymousTurnsPerHour), TokensPerDay: row.AnonymousTokensPerDay, TurnsAtOnce: int(row.AnonymousTurnsAtOnce),
		},
		AnonymousAvailable: s.publicAvailable(), Revision: row.Revision, UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	for _, l := range listed {
		p := Listed{ID: l.PrincipalID, Kind: l.Kind, Name: l.Name, DisplayName: l.DisplayName}
		if l.List == listAllow {
			out.Access.Allow = append(out.Access.Allow, p)
		} else {
			out.Access.Deny = append(out.Access.Deny, p)
		}
	}
	out.Key, err = keyOf(row.ApiKey, row.ApiKeyRef)
	if s.o.DeclaredDocsSearchURL != "" {
		out.DocsSearchURL, out.DocsSearchDeclared = s.o.DeclaredDocsSearchURL, true
	}
	return out, err
}

func keyOf(sealed, ref string) (Key, error) {
	k := Key{Set: sealed != ""}
	if ref != "" {
		var r repository.SecretRef
		if err := json.Unmarshal([]byte(ref), &r); err != nil {
			return Key{}, fmt.Errorf("agent: the stored reference of the key: %w", err)
		}
		k.Ref = &r
	}
	return k, nil
}

// Update applies a merge patch when the revision matches (the 412 of a stale one) and returns the setting after it.
func (s *Store) Update(ctx context.Context, actor audit.Actor, revision int64, p Patch) (Settings, error) {
	if p.DocsSearchURL != nil && s.o.DeclaredDocsSearchURL != "" {
		return Settings{}, errs.E(errs.Conflict, errs.CodeManagedByConfig,
			"From the Helm configuration: docsSearch.enabled sets config.agent.docs_search_url. The address of the manual's search cannot be changed through the API.")
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		row, err := qs.AgentSettingsForUpdate(ctx)
		if err != nil {
			return err
		}
		if row.Revision != revision {
			return errs.Stale("The assistant's setting", row.Revision)
		}
		cur := storedOf(row)
		var f fields
		lists, err := resolveLists(ctx, qs, &f, p)
		if err != nil {
			return err
		}
		next, changes, err := s.apply(&f, cur, p)
		if err != nil {
			return err
		}
		if err := f.err(); err != nil {
			return err
		}
		listChanges, err := writeLists(ctx, qs, lists)
		if err != nil {
			return err
		}
		changes = append(changes, listChanges...)
		if len(changes) == 0 {
			return nil
		}
		n, err := qs.UpdateAgentSettings(ctx, updateOf(next, actor.ID, revision))
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The assistant's setting", row.Revision)
		}
		raw, err := json.Marshal(map[string]any{"changes": changes})
		if err != nil {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventAgentSettingsChanged, Outcome: audit.Success, Actor: actor,
			Subject: audit.Subject{Kind: "settings", Name: "agent"}, Details: raw,
		})
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Get(ctx)
}

func storedOf(row q.AgentSettingsForUpdateRow) stored {
	return stored{
		endpoint: row.EndpointUrl, model: row.Model, service: row.ServiceName, sealed: row.ApiKey, ref: row.ApiKeyRef, docs: row.DocsSearchUrl,
		turns: int(row.TurnsPerDay), tokens: row.TokensPerDay, retention: int(row.UsageRetentionDays), signedIn: row.SignedIn,
		anonymous: row.Anonymous, anon: AnonymousLimits{
			TurnsPerHour: int(row.AnonymousTurnsPerHour), TokensPerDay: row.AnonymousTokensPerDay, TurnsAtOnce: int(row.AnonymousTurnsAtOnce),
		},
	}
}

//nolint:gosec // G115: every figure is bounded by checkLimits
func updateOf(next stored, actor string, revision int64) q.UpdateAgentSettingsParams {
	return q.UpdateAgentSettingsParams{
		EndpointUrl: next.endpoint, Model: next.model, ServiceName: next.service, ApiKey: next.sealed, ApiKeyRef: next.ref, DocsSearchUrl: next.docs,
		TurnsPerDay: int32(next.turns), TokensPerDay: next.tokens, UsageRetentionDays: int32(next.retention), SignedIn: next.signedIn,
		Anonymous: next.anonymous, AnonymousTurnsPerHour: int32(next.anon.TurnsPerHour), AnonymousTokensPerDay: next.anon.TokensPerDay,
		AnonymousTurnsAtOnce: int32(next.anon.TurnsAtOnce), Actor: actor, Revision: revision,
	}
}

// stored is the row as a write reads and writes it.
type stored struct {
	endpoint, model, service, sealed, ref, docs string
	turns                                       int
	tokens                                      int64
	retention                                   int
	signedIn, anonymous                         bool
	anon                                        AnonymousLimits
}

// apply is the row a patch makes of cur, and the members it changes (never a value of the key). A rule a member breaks is added to f;
// the error is one the write answers at once (an insecure address, the anonymous switch without anonymous access).
func (s *Store) apply(f *fields, cur stored, p Patch) (stored, []string, error) {
	next := cur
	set(&next.endpoint, p.EndpointURL, strings.TrimSpace)
	set(&next.model, p.Model, strings.TrimSpace)
	set(&next.service, p.ServiceName, strings.TrimSpace)
	set(&next.docs, p.DocsSearchURL, strings.TrimSpace)
	set(&next.turns, p.TurnsPerDay, nil)
	set(&next.tokens, p.TokensPerDay, nil)
	set(&next.retention, p.UsageRetentionDays, nil)
	set(&next.anon.TurnsPerHour, p.AnonymousTurnsPerHour, nil)
	set(&next.anon.TokensPerDay, p.AnonymousTokensPerDay, nil)
	set(&next.anon.TurnsAtOnce, p.AnonymousTurnsAtOnce, nil)
	set(&next.signedIn, p.SignedIn, nil)
	set(&next.anonymous, p.Anonymous, nil)
	if next.anonymous && !cur.anonymous && !s.publicAvailable() {
		return stored{}, nil, errs.E(errs.Conflict, errs.CodeAgentAnonymousUnavailable,
			"Visitors who are not signed in can use the assistant only while the default endpoint admits requests without a credential: "+
				"endpoints.default.auth.anonymous in the Helm configuration.", errs.WithFields(errs.FieldError{
				Pointer: "/access/anonymous", Code: errs.CodeAgentAnonymousUnavailable, Detail: "the default endpoint admits no anonymous request",
			}))
	}
	endpoint, err := checkEndpoint(f, "/endpointUrl", next.endpoint)
	if err != nil {
		return stored{}, nil, err
	}
	if _, err := checkEndpoint(f, "/docsSearchUrl", next.docs); err != nil {
		return stored{}, nil, err
	}
	checkModel(f, next.model)
	checkServiceName(f, next.service)
	if endpoint == nil || strings.EqualFold(next.service, endpoint.Hostname()) {
		// The host is the default: stored as none, it follows the next change of the endpoint.
		next.service = ""
	}
	checkLimits(f, next)
	if err := s.applyKey(f, cur, &next, endpoint, p); err != nil {
		return stored{}, nil, err
	}
	return next, changesOf(cur, next, p), nil
}

// set replaces *dst with *v when the patch holds the member, cleaned by clean where one is given.
func set[T any](dst *T, v *T, clean func(T) T) {
	switch {
	case v == nil:
	case clean != nil:
		*dst = clean(*v)
	default:
		*dst = *v
	}
}

// applyKey decides the key of a write: a new value sealed at once, a reference bound to the endpoint's host, removed, or kept. A
// stored key is not kept across a change of the endpoint's host: it would go to another host than the one it was given for
// (Q-REPO-503), so the write gives it again. An endpoint removed takes its key with it.
func (s *Store) applyKey(f *fields, cur stored, next *stored, endpoint *url.URL, p Patch) error {
	switch {
	case endpoint == nil:
		next.sealed, next.ref = "", ""
		if p.Key != nil {
			f.add("/apiKey", "invalid_secret", "a key goes with an endpoint: give endpointUrl")
		}
		return nil
	case p.ClearKey:
		next.sealed, next.ref = "", ""
		return nil
	case p.Key != nil:
		return s.newKey(f, next, endpoint, *p.Key)
	}
	if cur.sealed == "" && cur.ref == "" {
		return nil
	}
	old, _ := url.Parse(cur.endpoint)
	if old == nil || !strings.EqualFold(old.Hostname(), endpoint.Hostname()) {
		f.add("/apiKey", errs.CodeSecretValueRequired, "the stored key was given for the host "+hostOf(old)+"; give it again for "+
			endpoint.Hostname()+", or remove it")
		return nil
	}
	if cur.ref != "" {
		k, err := keyOf("", cur.ref)
		if err == nil && !k.Ref.BindsHost(endpoint.Hostname()) {
			f.add("/apiKey/secretRef", "invalid_secret", "the stored reference "+k.Ref.File+" is bound to the domain "+k.Ref.Domain()+
				" by its folder; the endpoint's host "+endpoint.Hostname()+" is outside it")
		}
	}
	return nil
}

func hostOf(u *url.URL) string {
	if u == nil || u.Hostname() == "" {
		return "(none)"
	}
	return u.Hostname()
}

// newKey checks a key of a request and stores it: a value sealed, or a reference that binds the endpoint's host.
func (s *Store) newKey(f *fields, next *stored, endpoint *url.URL, in SecretInput) error {
	switch {
	case in.Value != nil && in.Ref != nil:
		f.add("/apiKey", "invalid_secret", "give either value or secretRef, not both")
	case in.Value != nil:
		v := in.Value.Reveal()
		switch {
		case v == "":
			f.add("/apiKey/value", "invalid_secret", "must not be empty")
		case len(v) > maxKey:
			f.add("/apiKey/value", "out_of_range", "at most 8 KiB")
		case strings.ContainsAny(v, "\r\n\x00"):
			f.add("/apiKey/value", "invalid_secret", "must not contain line breaks or NUL: it travels in a request header")
		default:
			if s.o.Ring == nil {
				return errors.New("agent: no key ring to seal the key")
			}
			sealed, err := s.o.Ring.Seal(KeyColumn, secrets.Row(keyRow), []byte(v))
			if err != nil {
				return err
			}
			next.sealed, next.ref = sealed, ""
		}
	case in.Ref != nil:
		if why := in.Ref.Valid(); why != "" {
			f.add("/apiKey/secretRef", "invalid_secret", why)
			return nil
		}
		if !in.Ref.BindsHost(endpoint.Hostname()) {
			f.add("/apiKey/secretRef", "invalid_secret", "the reference "+in.Ref.File+" is bound to the domain "+in.Ref.Domain()+
				" by its folder and goes only to that host or one below it; the endpoint's host "+endpoint.Hostname()+" is neither")
			return nil
		}
		b, err := json.Marshal(in.Ref)
		if err != nil {
			return err
		}
		next.sealed, next.ref = "", string(b)
	}
	return nil
}

// changesOf names the members a write changes, for the event.
func changesOf(cur, next stored, p Patch) []string {
	var out []string
	if next.endpoint != cur.endpoint {
		out = append(out, "endpointUrl")
	}
	if next.model != cur.model {
		out = append(out, "model")
	}
	if next.sealed != cur.sealed || next.ref != cur.ref || p.Key != nil {
		out = append(out, "apiKey")
	}
	if next.service != cur.service {
		out = append(out, "serviceName")
	}
	if next.docs != cur.docs {
		out = append(out, "docsSearchUrl")
	}
	if next.turns != cur.turns || next.tokens != cur.tokens || next.retention != cur.retention || next.anon != cur.anon {
		out = append(out, "limits")
	}
	if next.signedIn != cur.signedIn {
		out = append(out, "access.signedIn")
	}
	if next.anonymous != cur.anonymous {
		out = append(out, "access.anonymous")
	}
	return out
}

// fields collects the field errors of one write.
type fields []errs.FieldError

func (f *fields) add(ptr, code, detail string) {
	*f = append(*f, errs.FieldError{Pointer: ptr, Code: code, Detail: detail})
}

func (f fields) err() error {
	if len(f) == 0 {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "The assistant's setting breaks one or more rules.", errs.WithFields(f...))
}

// CheckEndpoint reads an endpoint's address (the model endpoint, the manual's search): empty is none; otherwise an absolute http or
// https URL with a host, no user information, query or fragment. A URL that is neither https nor http to a loopback address is the 400
// agent_endpoint_insecure, with a key or without (Q-AGENT-16): what the tools return is the user's data and never crosses a network in
// plain text. Any other fault is a field error at pointer.
func CheckEndpoint(pointer, raw string) (*url.URL, error) {
	var f fields
	u, err := checkEndpoint(&f, pointer, raw)
	if err != nil {
		return nil, err
	}
	return u, f.err()
}

func checkEndpoint(f *fields, pointer, raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxURL {
		f.add(pointer, "too_long", "is at most "+strconv.Itoa(maxURL)+" characters")
		return nil, nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil || !u.IsAbs() || u.Opaque != "":
		f.add(pointer, "invalid_value", "is an absolute http:// or https:// URL")
		return nil, nil //nolint:nilerr // the parse error is the field problem f holds, which the caller answers as a 400
	case u.Scheme != "http" && u.Scheme != "https":
		f.add(pointer, "invalid_value", "is an http:// or https:// URL")
		return nil, nil
	case u.Hostname() == "":
		f.add(pointer, "invalid_value", "names a host")
		return nil, nil
	case u.User != nil:
		f.add(pointer, "invalid_value", "carries no user information: give the key in its field")
		return nil, nil
	case u.RawQuery != "" || u.Fragment != "":
		f.add(pointer, "invalid_value", "has no query or fragment")
		return nil, nil
	case u.Scheme == "http" && !Loopback(u.Hostname()):
		return nil, errs.E(errs.Invalid, errs.CodeAgentEndpointInsecure,
			"The address "+raw+" is plain http to a host that is not a loopback address; use https, or http to a loopback address.",
			errs.WithFields(errs.FieldError{Pointer: pointer, Code: errs.CodeAgentEndpointInsecure, Detail: "is https, or http to a loopback address"}),
			errs.WithBadRequest())
	}
	return u, nil
}

// Loopback reports whether a URL's host is a loopback address or the name localhost.
func Loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && a.Unmap().IsLoopback()
}

func checkModel(f *fields, model string) {
	switch {
	case len(model) > maxModel:
		f.add("/model", "too_long", "is at most "+strconv.Itoa(maxModel)+" characters")
	case strings.IndexFunc(model, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0:
		f.add("/model", "invalid_value", "holds no control characters")
	}
}

// checkServiceName holds the panel's name of the service to one line of at most maxServiceName characters.
func checkServiceName(f *fields, name string) {
	switch {
	case utf8.RuneCountInString(name) > maxServiceName:
		f.add("/serviceName", "too_long", "is at most "+strconv.Itoa(maxServiceName)+" characters")
	case strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) >= 0:
		f.add("/serviceName", "invalid_value", "is one line without control characters")
	}
}

func checkLimits(f *fields, next stored) {
	between := func(ptr string, v, lo, hi int64) {
		if v < lo || v > hi {
			f.add(ptr, "out_of_range", fmt.Sprintf("is %d to %d", lo, hi))
		}
	}
	between("/limits/turnsPerDay", int64(next.turns), MinTurnsPerDay, MaxTurnsPerDay)
	between("/limits/tokensPerDay", next.tokens, MinTokensPerDay, MaxTokensPerDay)
	between("/limits/usageRetentionDays", int64(next.retention), MinUsageRetentionDays, MaxUsageRetentionDays)
	between("/limits/anonymous/turnsPerHour", int64(next.anon.TurnsPerHour), MinAnonymousTurnsPerHour, MaxAnonymousTurnsPerHour)
	between("/limits/anonymous/tokensPerDay", next.anon.TokensPerDay, MinTokensPerDay, MaxTokensPerDay)
	between("/limits/anonymous/turnsAtOnce", int64(next.anon.TurnsAtOnce), MinAnonymousTurnsAtOnce, MaxAnonymousTurnsAtOnce)
}

// Connection is what a turn needs of the setting: the endpoint, the model, the key's value, the manual's search, who may use it and the
// budgets.
type Connection struct {
	EndpointURL   string
	Model         string
	Key           observability.Secret
	DocsSearchURL string
	TurnsPerDay   int
	TokensPerDay  int64
	// SignedIn and Anonymous are the setting's switches; Anonymous is the stored one, which the admission holds to the endpoint.
	SignedIn  bool
	Anonymous bool
	AnonLimit AnonymousLimits
	// claim is the claim of the user's one running turn that Runner.Admit took; Run ends it (Q-AGENT-33).
	claim string
}

// Connection reads the setting and opens the key. An assistant that is off is the 409 agent_off; a key that cannot be read is the 503
// of a setting this replica cannot use, never its value.
func (s *Store) Connection(ctx context.Context) (Connection, error) {
	var row q.AgentSettingsRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		row, err = q.New(db).AgentSettings(ctx)
		return err
	})
	if err != nil {
		return Connection{}, err
	}
	if row.EndpointUrl == "" || row.Model == "" {
		return Connection{}, Off()
	}
	c := Connection{
		EndpointURL: row.EndpointUrl, Model: row.Model, DocsSearchURL: row.DocsSearchUrl, TurnsPerDay: int(row.TurnsPerDay),
		TokensPerDay: row.TokensPerDay, SignedIn: row.SignedIn, Anonymous: row.Anonymous,
		AnonLimit: AnonymousLimits{
			TurnsPerHour: int(row.AnonymousTurnsPerHour), TokensPerDay: row.AnonymousTokensPerDay, TurnsAtOnce: int(row.AnonymousTurnsAtOnce),
		},
	}
	if s.o.DeclaredDocsSearchURL != "" {
		c.DocsSearchURL = s.o.DeclaredDocsSearchURL
	}
	c.Key, err = s.keyValue(row)
	if err != nil {
		return Connection{}, errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The assistant's key cannot be read on this replica; an administrator sets it again.", errs.WithCause(err))
	}
	return c, nil
}

// StoredKey is the key a test of the stored endpoint sends: the value when the tested endpoint's host is the stored one's, else the
// 422 secret_value_required of Q-REPO-503. No stored key is none.
func (s *Store) StoredKey(ctx context.Context, endpoint *url.URL) (observability.Secret, error) {
	var row q.AgentSettingsRow
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		row, err = q.New(db).AgentSettings(ctx)
		return err
	})
	if err != nil || (row.ApiKey == "" && row.ApiKeyRef == "") {
		return "", err
	}
	old, _ := url.Parse(row.EndpointUrl)
	if old == nil || endpoint == nil || !strings.EqualFold(old.Hostname(), endpoint.Hostname()) {
		var f fields
		f.add("/apiKey", errs.CodeSecretValueRequired, "the stored key was given for the host "+hostOf(old)+"; give it for "+hostOf(endpoint))
		return "", f.err()
	}
	return s.keyValue(row)
}

func (s *Store) keyValue(row q.AgentSettingsRow) (observability.Secret, error) {
	switch {
	case row.ApiKey != "":
		if s.o.Ring == nil {
			return "", errors.New("no key ring to open the sealed key")
		}
		v, err := s.o.Ring.Open(KeyColumn, secrets.Row(keyRow), row.ApiKey)
		if err != nil {
			return "", fmt.Errorf("the sealed key does not open: %w", err)
		}
		return observability.Secret(v), nil
	case row.ApiKeyRef != "":
		k, err := keyOf("", row.ApiKeyRef)
		if err != nil {
			return "", err
		}
		u, _ := url.Parse(row.EndpointUrl)
		return s.refValue(k.Ref, u)
	}
	return "", nil
}

// refValue reads a reference's file under config_as_code.secrets_dir, when the reference is valid and binds the endpoint's host.
func (s *Store) refValue(ref *repository.SecretRef, endpoint *url.URL) (observability.Secret, error) {
	if why := ref.Valid(); why != "" {
		return "", fmt.Errorf("the reference is invalid: %s", why)
	}
	if endpoint == nil || !ref.BindsHost(endpoint.Hostname()) {
		return "", fmt.Errorf("the reference %s does not go to the endpoint's host", ref.File)
	}
	if s.o.SecretsDir == "" {
		return "", errors.New("config_as_code.secrets_dir is not set")
	}
	read := s.o.ReadFile
	if read == nil {
		return "", errors.New("no file reader")
	}
	return repository.AccountFileValue(read, filepath.Join(s.o.SecretsDir, filepath.FromSlash(ref.File)), false)
}

// TestKey is the key a test of an endpoint that may not be saved sends (R-AGENT-001): a value as given, a reference's file (bound to
// the endpoint's host), the stored key when keep ({"set": true}, only to the host it was given for), or none.
func (s *Store) TestKey(ctx context.Context, endpoint *url.URL, in *SecretInput, keep bool) (observability.Secret, error) {
	var f fields
	switch {
	case keep:
		return s.StoredKey(ctx, endpoint)
	case in == nil:
		return "", nil
	case in.Value != nil && in.Ref != nil:
		f.add("/apiKey", "invalid_secret", "give either value or secretRef, not both")
	case in.Value != nil:
		v := in.Value.Reveal()
		if v == "" || len(v) > maxKey || strings.ContainsAny(v, "\r\n\x00") {
			f.add("/apiKey/value", "invalid_secret", "is 1 byte to 8 KiB without line breaks or NUL")
			break
		}
		return *in.Value, nil
	case in.Ref != nil:
		v, err := s.refValue(in.Ref, endpoint)
		if err != nil {
			f.add("/apiKey/secretRef", "invalid_secret", err.Error())
			break
		}
		return v, nil
	}
	return "", f.err()
}
