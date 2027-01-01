package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
)

// Log stream names, the value of the log field (R-OPS-009).
const (
	StreamApp      = "app"
	StreamRequest  = "request"
	StreamUpstream = "upstream"
	StreamAudit    = "audit"
)

// LogOption configures NewLogging and NewLogger.
type LogOption func(*logOptions)

type logOptions struct {
	replica, role string
}

// WithIdentity sets the replica and role fields of every record (R-OPS-009).
func WithIdentity(replica, role string) LogOption {
	return func(o *logOptions) { o.replica, o.role = replica, role }
}

// Logging is the process-wide logging state: the output, the ring buffer and
// the level of every component.
type Logging struct {
	cfg   config.Log
	base  slog.Handler
	ring  *Ring
	scrub *Scrubber

	mu       sync.Mutex
	levels   map[string]*slog.LevelVar
	override map[string]slog.Level
	expiry   time.Time
	timer    *time.Timer
	def      *slog.LevelVar
}

// NewLogger returns the application logger (log=app) writing JSON records to w.
func NewLogger(cfg config.Log, w io.Writer, opts ...LogOption) *slog.Logger {
	return NewLogging(cfg, w, opts...).Logger()
}

// NewLogging builds the logging state. Every record goes to w and, after
// redaction, into the ring buffer bounded by cfg.RingBufferRecords records and
// cfg.RingBufferBytes bytes.
func NewLogging(cfg config.Log, w io.Writer, opts ...LogOption) *Logging {
	var o logOptions
	for _, f := range opts {
		f(&o)
	}
	if w == nil {
		w = os.Stdout
	}
	params := cfg.Request.RedactQueryParams
	if params == nil {
		params = DefaultQueryParams()
	}
	l := &Logging{
		cfg:    cfg,
		ring:   NewRing(cfg.RingBufferRecords, int64(cfg.RingBufferBytes)),
		scrub:  NewScrubber(params),
		levels: map[string]*slog.LevelVar{},
		def:    new(slog.LevelVar),
	}
	l.def.Set(parseLevel(cfg.Level))
	hopts := &slog.HandlerOptions{
		AddSource:   cfg.AddSource,
		Level:       slog.LevelDebug, // the component level decides, see compHandler.Enabled
		ReplaceAttr: l.replaceAttr,
	}
	out := io.MultiWriter(w, l.ring)
	if cfg.Format == "text" {
		l.base = slog.NewTextHandler(out, hopts)
	} else {
		l.base = slog.NewJSONHandler(out, hopts)
	}
	if o.replica != "" {
		l.base = l.base.WithAttrs([]slog.Attr{slog.String("replica", o.replica)})
	}
	if o.role != "" {
		l.base = l.base.WithAttrs([]slog.Attr{slog.String("role", o.role)})
	}
	return l
}

// Logger returns the application logger (log=app, no component).
func (l *Logging) Logger() *slog.Logger { return l.Stream(StreamApp) }

// Stream returns a logger for one of the record streams.
func (l *Logging) Stream(name string) *slog.Logger {
	h := &compHandler{core: l, stream: name, level: l.def}
	h.rebuild()
	return slog.New(h)
}

// Component returns the application logger of a registered component. Its level
// follows log.levels and any active override without a restart (R-OPS-012).
func (l *Logging) Component(name string) *slog.Logger {
	return l.Logger().With("component", name)
}

// Ring returns the in-memory record buffer.
func (l *Logging) Ring() *Ring { return l.ring }

// Scrubber returns the scrubber built from log.request.redact_query_params.
func (l *Logging) Scrubber() *Scrubber { return l.scrub }

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// componentLevel returns the level variable of a component, creating it.
func (l *Logging) componentLevel(name string) *slog.LevelVar {
	l.mu.Lock()
	defer l.mu.Unlock()
	if lv, ok := l.levels[name]; ok {
		return lv
	}
	lv := new(slog.LevelVar)
	lv.Set(l.effectiveLocked(name))
	l.levels[name] = lv
	return lv
}

func (l *Logging) effectiveLocked(name string) slog.Level {
	if lvl, ok := l.override[name]; ok {
		return lvl
	}
	return l.configured(name)
}

// configured is the level log.levels gives a component, else log.level.
func (l *Logging) configured(name string) slog.Level {
	if s, ok := l.cfg.Levels[name]; ok {
		return parseLevel(s)
	}
	return parseLevel(l.cfg.Level)
}

func (l *Logging) refreshLocked() {
	for name, lv := range l.levels {
		lv.Set(l.effectiveLocked(name))
	}
}

// LogLevelsComponent is the component of the records that say when an override began and ended on a replica.
const LogLevelsComponent = "log-levels"

// Override is a temporary level override (R-OPS-012): the level of each named component until ExpiresAt.
type Override struct {
	Levels    map[string]string
	ExpiresAt time.Time
}

// Levels are the values a component's level takes, in the order of their severity.
func Levels() []string { return []string{"debug", "info", "warn", "error"} }

// OverrideFault is one rule a requested override breaks: Component names the component it is about, empty for the duration or for an
// override that names none.
type OverrideFault struct {
	Component string
	Detail    string
}

// ValidateOverride checks a requested override (R-OPS-012): at least one component, every component registered, every level one of
// [Levels], the duration between 1m and max (log.override_max_duration). The faults are sorted by component, the duration's last.
func ValidateOverride(levels map[string]string, d, max time.Duration) []OverrideFault {
	var out []OverrideFault
	if len(levels) == 0 {
		out = append(out, OverrideFault{Detail: "An override names at least one component."})
	}
	names := make([]string, 0, len(levels))
	for c := range levels {
		names = append(names, c)
	}
	slices.Sort(names)
	for _, c := range names {
		switch {
		case !RegisteredComponent(c):
			out = append(out, OverrideFault{Component: c, Detail: fmt.Sprintf("%q is not a registered log component.", c)})
		case !slices.Contains(Levels(), levels[c]):
			out = append(out, OverrideFault{Component: c, Detail: "The level is debug, info, warn or error."})
		}
	}
	if d < time.Minute || d > max {
		out = append(out, OverrideFault{Detail: fmt.Sprintf("The duration lies between 1m and %s.", max)})
	}
	return out
}

// ApplyOverride puts an override in force on this replica until its expiry and reverts it locally at that time, so no timer needs
// coordinating between replicas (R-OPS-012). A new override replaces the active one; one whose expiry has passed clears it. It
// validates nothing: what is stored was validated when it was written, and a level it cannot read is skipped. It reports whether
// the levels or the expiry in force changed.
func (l *Logging) ApplyOverride(o Override) bool {
	now := time.Now()
	if !o.ExpiresAt.After(now) {
		return l.clear(time.Time{}, true)
	}
	parsed := make(map[string]slog.Level, len(o.Levels))
	for c, s := range o.Levels {
		if slices.Contains(Levels(), s) {
			parsed[c] = parseLevel(s)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.override != nil && l.expiry.Equal(o.ExpiresAt) && maps.Equal(l.override, parsed) {
		return false
	}
	if l.timer != nil {
		l.timer.Stop()
	}
	at := o.ExpiresAt
	l.override, l.expiry = parsed, at
	l.timer = time.AfterFunc(at.Sub(now), func() {
		if l.clear(at, false) {
			// Logged after the lock is released: the record asks the component's level, which takes it.
			l.Component(LogLevelsComponent).Info("log-level override expired; the configured levels apply")
		}
	})
	l.refreshLocked()
	return true
}

// ClearOverride removes the active override and reports whether one was in force.
func (l *Logging) ClearOverride() bool { return l.clear(time.Time{}, true) }

// clear removes the override; a timer's call (force false) removes only the override whose expiry it was set for, so the timer of a
// replaced override cannot end its successor.
func (l *Logging) clear(at time.Time, force bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.override == nil || !force && !l.expiry.Equal(at) {
		return false
	}
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	l.override, l.expiry = nil, time.Time{}
	l.refreshLocked()
	return true
}

// ActiveOverride returns the override in force on this replica, if any.
func (l *Logging) ActiveOverride() (Override, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.override == nil {
		return Override{}, false
	}
	out := Override{Levels: map[string]string{}, ExpiresAt: l.expiry}
	for c, lvl := range l.override {
		out.Levels[c] = strings.ToLower(lvl.String())
	}
	return out, true
}

// ConfiguredLevels returns the configured level of every registered component (log.levels, else log.level), without the override.
func (l *Logging) ConfiguredLevels() map[string]string {
	out := map[string]string{}
	for _, c := range Components() {
		out[c] = strings.ToLower(l.configured(c).String())
	}
	return out
}

// ConfiguredLevel is log.level, the level of every component log.levels does not name.
func (l *Logging) ConfiguredLevel() string { return strings.ToLower(parseLevel(l.cfg.Level).String()) }

// replaceAttr applies the format rules of R-OPS-009 and the redaction rules of
// R-OPS-013 to every attribute.
func (l *Logging) replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 {
		switch a.Key {
		case slog.TimeKey:
			if t, ok := a.Value.Any().(time.Time); ok {
				return slog.String(slog.TimeKey, t.UTC().Format("2006-01-02T15:04:05.000Z07:00"))
			}
			return a
		case slog.LevelKey:
			return a
		case slog.MessageKey:
			return slog.String(slog.MessageKey, l.scrub.String(a.Value.String()))
		case slog.SourceKey:
			if src, ok := a.Value.Any().(*slog.Source); ok && src != nil {
				return slog.String("source", src.File+":"+strconv.Itoa(src.Line))
			}
		}
	}
	if SensitiveKey(a.Key) {
		return slog.String(a.Key, RedactedValue)
	}
	v := a.Value
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, l.scrub.String(v.String()))
	case slog.KindAny:
		return slog.Attr{Key: a.Key, Value: l.scrubAny(v.Any())}
	}
	return a
}

// scrubAny applies R-OPS-013 to a value of kind Any, whatever its type: an
// error, a fmt.Stringer and a URL become their scrubbed text; an http.Header
// keeps its names, with the values of sensitive headers redacted and the others
// scrubbed; anything else (maps, slices, structs, a raw JSON document) is encoded as JSON, decoded
// again, and every string in it is scrubbed and every value under a sensitive
// key redacted. A [ScrubbedJSON] is the one document whose members are not judged by their names. Nothing of kind Any reaches the
// output unscrubbed.
func (l *Logging) scrubAny(x any) slog.Value {
	if isNil(x) {
		return slog.AnyValue(nil)
	}
	switch t := x.(type) {
	case config.Secret, *config.Secret:
		return slog.StringValue(RedactedValue)
	case *url.URL:
		return slog.StringValue(l.scrub.URL(t))
	case url.URL:
		return slog.StringValue(l.scrub.URL(&t))
	case http.Header:
		return slog.AnyValue(l.scrubHeader(t))
	case error:
		return slog.StringValue(l.scrub.String(t.Error()))
	case ScrubbedJSON:
		doc, err := l.scrub.JSON(t)
		if err != nil {
			return slog.StringValue(l.scrub.String(string(t)))
		}
		return slog.AnyValue(json.RawMessage(doc))
	case json.RawMessage:
		// A Stringer by its type, and a document: it stays JSON in the record, scrubbed below.
	case fmt.Stringer:
		return slog.StringValue(l.scrub.String(t.String()))
	case []string:
		out := make([]string, len(t))
		for i, s := range t {
			out[i] = l.scrub.String(s)
		}
		return slog.AnyValue(out)
	}
	b, err := json.Marshal(x)
	if err != nil {
		return slog.StringValue(l.scrub.String(fmt.Sprintf("%+v", x)))
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var tree any
	if err := dec.Decode(&tree); err != nil {
		return slog.StringValue(l.scrub.String(string(b)))
	}
	return slog.AnyValue(l.scrubTree(tree))
}

// scrubTree scrubs a decoded JSON value in place.
func (l *Logging) scrubTree(v any) any {
	switch t := v.(type) {
	case string:
		return l.scrub.String(t)
	case []any:
		for i := range t {
			t[i] = l.scrubTree(t[i])
		}
	case map[string]any:
		for k, x := range t {
			if SensitiveKey(k) {
				t[k] = RedactedValue
			} else {
				t[k] = l.scrubTree(x)
			}
		}
	}
	return v
}

// scrubHeader copies h with the values of sensitive headers (Authorization,
// Cookie, X-Api-Key, …: SensitiveKey of the name with "-" read as "_")
// redacted and every other value scrubbed.
func (l *Logging) scrubHeader(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for name, vs := range h {
		if SensitiveKey(strings.ReplaceAll(name, "-", "_")) {
			out[name] = []string{RedactedValue}
			continue
		}
		c := make([]string, len(vs))
		for i, s := range vs {
			c[i] = l.scrub.String(s)
		}
		out[name] = c
	}
	return out
}

// isNil reports a nil interface or a nil pointer, map, slice or function inside
// one, so that a typed nil error is logged as null instead of panicking in Error.
func isNil(x any) bool {
	if x == nil {
		return true
	}
	switch rv := reflect.ValueOf(x); rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

// compHandler wraps the output handler with the per-component level, the log
// stream field and the component field. It keeps the attributes and groups
// added with With/WithGroup so that a later log stream replaces the earlier one
// instead of duplicating the key.
type compHandler struct {
	core      *Logging
	inner     slog.Handler
	stream    string
	component string
	level     *slog.LevelVar
	ops       []handlerOp
}

type handlerOp struct {
	attrs []slog.Attr
	group string
}

// Enabled follows the component's level, except for the request log and the copy of the audit trail: they are records an operator
// relies on, not messages, so no level and no override keeps them out (R-OPS-010, R-OPS-015). log.request.enabled switches the
// request log off.
func (h *compHandler) Enabled(_ context.Context, lvl slog.Level) bool {
	if h.stream == StreamRequest || h.stream == StreamAudit {
		return lvl >= slog.LevelInfo
	}
	return lvl >= h.level.Level()
}

func (h *compHandler) Handle(ctx context.Context, r slog.Record) error {
	if !recordHas(r, "trace_id") {
		if id := RequestID(ctx); id != "" {
			r = r.Clone()
			r.AddAttrs(slog.String("trace_id", id))
			if sp := SpanID(ctx); sp != "" {
				r.AddAttrs(slog.String("span_id", sp))
			}
		}
	}
	return h.inner.Handle(ctx, r)
}

// rebuild derives the inner handler from the base: the stream first, then the
// recorded attributes and groups in order.
func (h *compHandler) rebuild() {
	in := h.core.base.WithAttrs([]slog.Attr{slog.String("log", h.stream)})
	for _, op := range h.ops {
		if op.group != "" {
			in = in.WithGroup(op.group)
		} else {
			in = in.WithAttrs(op.attrs)
		}
	}
	h.inner = in
}

func (h *compHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.ops = append([]handlerOp(nil), h.ops...)
	var keep []slog.Attr
	for _, a := range attrs {
		switch a.Key {
		case "log":
			c.stream = a.Value.String()
		case "component":
			c.component = a.Value.String()
			c.level = h.core.componentLevel(c.component)
			keep = append(keep, a)
		default:
			keep = append(keep, a)
		}
	}
	if len(keep) > 0 {
		c.ops = append(c.ops, handlerOp{attrs: keep})
	}
	c.rebuild()
	return &c
}

func (h *compHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.ops = append(append([]handlerOp(nil), h.ops...), handlerOp{group: name})
	c.rebuild()
	return &c
}

func recordHas(r slog.Record, key string) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == key {
			found = true
		}
		return !found
	})
	return found
}
