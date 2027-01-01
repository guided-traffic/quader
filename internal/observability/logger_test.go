package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
)

type stringerVal string

func (s stringerVal) String() string { return string(s) }

type nilError struct{}

func (*nilError) Error() string { panic("Error called on a nil receiver") }

func testLogCfg() config.Log {
	return config.Log{
		Format: "json", Level: "info", RingBufferRecords: 3, RingBufferBytes: config.MiB, OverrideMaxDuration: time.Hour,
		Request: config.LogRequest{RedactQueryParams: DefaultQueryParams()},
	}
}

func decode(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("not JSON: %q: %v", line, err)
	}
	return m
}

// lockedBuffer is a log sink a timer's goroutine writes while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func lines(buf *bytes.Buffer) []string {
	s := strings.TrimSpace(buf.String())
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestLogRecord(t *testing.T) {
	t.Run("R-OPS-009 record carries time level msg log replica role as one JSON object per line", func(t *testing.T) {
		var buf bytes.Buffer
		log := NewLogger(testLogCfg(), &buf, WithIdentity("quader-web-0", "web"))
		log.With("component", "http").Info("hello", "n", 3)
		ls := lines(&buf)
		if len(ls) != 1 {
			t.Fatalf("want one line, got %d", len(ls))
		}
		rec := decode(t, ls[0])
		for _, k := range []string{"time", "level", "msg", "log", "component", "replica", "role"} {
			if _, ok := rec[k]; !ok {
				t.Errorf("missing field %q in %v", k, rec)
			}
		}
		if rec["level"] != "INFO" || rec["log"] != "app" || rec["replica"] != "quader-web-0" || rec["role"] != "web" || rec["component"] != "http" {
			t.Errorf("unexpected values: %v", rec)
		}
	})

	t.Run("R-OPS-009 time is RFC 3339 UTC with millisecond precision", func(t *testing.T) {
		var buf bytes.Buffer
		NewLogger(testLogCfg(), &buf).Info("x")
		ts := decode(t, lines(&buf)[0])["time"].(string)
		parsed, err := time.Parse("2006-01-02T15:04:05.000Z07:00", ts)
		if err != nil || !strings.HasSuffix(ts, "Z") || parsed.IsZero() {
			t.Errorf("time %q is not RFC 3339 UTC with milliseconds: %v", ts, err)
		}
	})

	t.Run("R-OPS-009 add_source renders source as file:line", func(t *testing.T) {
		var buf bytes.Buffer
		cfg := testLogCfg()
		cfg.AddSource = true
		NewLogger(cfg, &buf).Info("x")
		src, _ := decode(t, lines(&buf)[0])["source"].(string)
		if !strings.Contains(src, "logger_test.go:") {
			t.Errorf("source = %q", src)
		}
	})

	t.Run("R-OPS-009 a stream override replaces the log field instead of duplicating it", func(t *testing.T) {
		var buf bytes.Buffer
		lg := NewLogging(testLogCfg(), &buf)
		lg.Logger().With("log", StreamAudit).Info("x")
		line := lines(&buf)[0]
		if strings.Count(line, `"log"`) != 1 || decode(t, line)["log"] != "audit" {
			t.Errorf("record = %s", line)
		}
	})

	t.Run("R-OPS-009 text format keeps the field names", func(t *testing.T) {
		var buf bytes.Buffer
		cfg := testLogCfg()
		cfg.Format = "text"
		NewLogger(cfg, &buf, WithIdentity("r", "worker")).Info("x")
		out := buf.String()
		for _, k := range []string{"level=INFO", "msg=x", "log=app", "replica=r", "role=worker"} {
			if !strings.Contains(out, k) {
				t.Errorf("%q missing in %s", k, out)
			}
		}
	})

	t.Run("R-OPS-009 ring buffer keeps the last records after redaction", func(t *testing.T) {
		var buf bytes.Buffer
		lg := NewLogging(testLogCfg(), &buf)
		for _, m := range []string{"a", "b", "c", "d"} {
			lg.Logger().Info(m, "password", "hunter2")
		}
		rec := lg.Ring().Records()
		if len(rec) != 3 {
			t.Fatalf("ring holds %d records, want 3", len(rec))
		}
		if decode(t, rec[0])["msg"] != "b" || decode(t, rec[2])["msg"] != "d" {
			t.Errorf("order wrong: %v", rec)
		}
		if strings.Contains(strings.Join(rec, ""), "hunter2") {
			t.Error("ring holds an unredacted secret")
		}
	})

	t.Run("R-OPS-009 trace_id and span_id come from the context", func(t *testing.T) {
		var buf bytes.Buffer
		tr, err := Tracing(config.Tracing{})
		if err != nil {
			t.Fatal(err)
		}
		ctx, span := tr.Start(context.Background(), "job", 0)
		defer span.End()
		NewLogger(testLogCfg(), &buf).InfoContext(ctx, "x")
		rec := decode(t, lines(&buf)[0])
		if rec["trace_id"] != RequestID(ctx) || rec["span_id"] != SpanID(ctx) || rec["trace_id"] == "" {
			t.Errorf("record = %v", rec)
		}
	})
}

func TestComponentLevels(t *testing.T) {
	t.Run("R-OPS-012 per-component level from log.levels", func(t *testing.T) {
		var buf bytes.Buffer
		cfg := testLogCfg()
		cfg.Levels = map[string]string{"proxy": "debug", "auth": "error"}
		lg := NewLogging(cfg, &buf)
		lg.Component("proxy").Debug("p")
		lg.Component("auth").Warn("a")
		lg.Component("api").Debug("d")
		lg.Component("api").Info("i")
		got := lines(&buf)
		if len(got) != 2 || decode(t, got[0])["msg"] != "p" || decode(t, got[1])["msg"] != "i" {
			t.Errorf("records = %v", got)
		}
	})
}

// R-OPS-012: a temporary override is validated against the registry of components, the four levels and the duration's bounds; a
// replica puts it in force at once and reverts it locally at its expiry. Unit tier, about 0.1 s (one 80 ms expiry), no data.
func TestR_OPS_012_ATemporaryLogLevelOverride(t *testing.T) {
	t.Run("R-OPS-012 an override changes the level without a restart and reverts at its expiry", func(t *testing.T) {
		buf := &lockedBuffer{}
		lg := NewLogging(testLogCfg(), buf)
		proxy := lg.Component("proxy")
		proxy.Debug("before")
		if !lg.ApplyOverride(Override{Levels: map[string]string{"proxy": "debug"}, ExpiresAt: time.Now().Add(80 * time.Millisecond)}) {
			t.Fatal("the override changed nothing")
		}
		proxy.Debug("during")
		// The expiry's record is written by the timer after it released the override, so the wait is for both.
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			if _, ok := lg.ActiveOverride(); !ok && strings.Contains(buf.String(), "override expired") {
				break
			}
			if time.Now().After(end) {
				t.Fatal("the override did not revert at its expiry")
			}
		}
		proxy.Debug("after")
		got := lines(bytes.NewBufferString(buf.String()))
		if len(got) != 2 || decode(t, got[0])["msg"] != "during" || decode(t, got[1])["component"] != LogLevelsComponent {
			t.Errorf("records = %v, want the debug record during the override and the record of its expiry", got)
		}
	})

	t.Run("R-OPS-012 a replaced override's expiry does not end its successor, and an expired one clears", func(t *testing.T) {
		lg := NewLogging(testLogCfg(), &bytes.Buffer{})
		lg.ApplyOverride(Override{Levels: map[string]string{"proxy": "debug"}, ExpiresAt: time.Now().Add(20 * time.Millisecond)})
		next := Override{Levels: map[string]string{"auth": "warn"}, ExpiresAt: time.Now().Add(time.Hour)}
		lg.ApplyOverride(next)
		if lg.ApplyOverride(next) {
			t.Error("applying the override in force again reported a change")
		}
		time.Sleep(60 * time.Millisecond)
		if o, ok := lg.ActiveOverride(); !ok || o.Levels["auth"] != "warn" || len(o.Levels) != 1 {
			t.Fatalf("active = %v %v", o, ok)
		}
		if !lg.ApplyOverride(Override{Levels: map[string]string{"auth": "debug"}, ExpiresAt: time.Now().Add(-time.Second)}) {
			t.Error("an expired override did not clear the active one")
		}
		if _, ok := lg.ActiveOverride(); ok {
			t.Error("an override is still in force")
		}
		if lg.ClearOverride() {
			t.Error("clearing without an override reported a change")
		}
	})

	t.Run("R-OPS-012 an override's request is refused for an unknown component, level or duration", func(t *testing.T) {
		if f := ValidateOverride(map[string]string{"proxy": "debug", "auth": "error"}, time.Minute, time.Hour); len(f) != 0 {
			t.Errorf("a valid override refused: %v", f)
		}
		cases := []struct {
			levels map[string]string
			d      time.Duration
			want   OverrideFault
		}{
			{map[string]string{"nope": "debug"}, time.Minute, OverrideFault{Component: "nope", Detail: `"nope" is not a registered log component.`}},
			{map[string]string{"proxy": "loud"}, time.Minute, OverrideFault{Component: "proxy", Detail: "The level is debug, info, warn or error."}},
			{map[string]string{"proxy": "DEBUG"}, time.Minute, OverrideFault{Component: "proxy", Detail: "The level is debug, info, warn or error."}},
			{map[string]string{"proxy": "debug"}, 59 * time.Second, OverrideFault{Detail: "The duration lies between 1m and 1h0m0s."}},
			{map[string]string{"proxy": "debug"}, time.Hour + time.Second, OverrideFault{Detail: "The duration lies between 1m and 1h0m0s."}},
			{map[string]string{}, time.Minute, OverrideFault{Detail: "An override names at least one component."}},
		}
		for _, c := range cases {
			if f := ValidateOverride(c.levels, c.d, time.Hour); len(f) != 1 || f[0] != c.want {
				t.Errorf("%v %s: faults %v, want %v", c.levels, c.d, f, c.want)
			}
		}
	})

	t.Run("R-OPS-012 the configured levels leave the override out", func(t *testing.T) {
		cfg := testLogCfg()
		cfg.Levels = map[string]string{"proxy": "warn"}
		lg := NewLogging(cfg, &bytes.Buffer{})
		lg.ApplyOverride(Override{Levels: map[string]string{"proxy": "debug"}, ExpiresAt: time.Now().Add(time.Hour)})
		got := lg.ConfiguredLevels()
		if got["proxy"] != "warn" || got["auth"] != "info" || len(got) != len(Components()) || lg.ConfiguredLevel() != "info" {
			t.Errorf("configured = %v", got)
		}
	})
}

func TestRedaction(t *testing.T) {
	scrub := func(t *testing.T, attrs ...any) string {
		t.Helper()
		var buf bytes.Buffer
		NewLogger(testLogCfg(), &buf).Info("event", attrs...)
		return buf.String()
	}

	t.Run("R-OPS-013 key-based redaction of password secret token authorization cookie api_key credential", func(t *testing.T) {
		keys := []string{"password", "client_secret", "access_token", "Authorization", "Set-Cookie", "api_key", "apikey", "private_key", "credentials", "webhook_SECRET"}
		for _, k := range keys {
			out := scrub(t, k, "value-that-must-not-appear")
			if strings.Contains(out, "value-that-must-not-appear") {
				t.Errorf("key %q not redacted: %s", k, out)
			}
			if !strings.Contains(out, RedactedValue) {
				t.Errorf("key %q has no marker: %s", k, out)
			}
		}
	})

	t.Run("R-OPS-013 token_id and token_type are exempt", func(t *testing.T) {
		out := scrub(t, "token_id", "0190-abc", "token_type", "pat")
		if !strings.Contains(out, "0190-abc") || !strings.Contains(out, `"pat"`) {
			t.Errorf("exempt ID fields redacted: %s", out)
		}
	})

	t.Run("R-OPS-013 quader token formats are scrubbed in free text", func(t *testing.T) {
		for _, typ := range []string{"pat", "sat", "cit"} {
			tok := "qdr_" + typ + "_0123456789AbCdEfGhIjKlMnOp"
			out := scrub(t, "detail", "failed for "+tok+" today")
			if strings.Contains(out, "0123456789") {
				t.Errorf("%s token leaked: %s", typ, out)
			}
			if !strings.Contains(out, "qdr_"+typ+"_[REDACTED]") {
				t.Errorf("%s marker missing: %s", typ, out)
			}
		}
		if strings.Contains(scrub(t, "msgtext", "x"), "qdr_") {
			t.Error("unexpected token text")
		}
	})

	t.Run("R-OPS-013 a token's public hint stays readable, one character more is redacted", func(t *testing.T) {
		if out := scrub(t, "detail", "rejected qdr_bst_AbCd today"); !strings.Contains(out, "qdr_bst_AbCd today") {
			t.Errorf("hint redacted: %s", out)
		}
		if out := scrub(t, "detail", "rejected qdr_bst_AbCdE today"); strings.Contains(out, "AbCdE") {
			t.Errorf("five characters of a token kept: %s", out)
		}
	})

	t.Run("R-OPS-013 the message text is scrubbed too", func(t *testing.T) {
		var buf bytes.Buffer
		NewLogger(testLogCfg(), &buf).Info("got qdr_pat_ABCDEFGHIJKLMNOP")
		if strings.Contains(buf.String(), "ABCDEFGHIJKLMNOP") {
			t.Errorf("leak in msg: %s", buf.String())
		}
	})

	t.Run("R-AUTH-022 a token in the Hub spelling is scrubbed as the token is", func(t *testing.T) {
		// Assembled at run time: a literal of this shape is what a secret scanner takes for a Hub token.
		hub := "hf_" + "qdrpat" + strings.Repeat("0", 43) + "3INAaE"
		for _, in := range []string{"got " + hub, "/api/huggingface/p/r/x?t=" + hub, `{"hint":"` + hub + `"}`} {
			if out := Scrub(in); strings.Contains(out, "INAaE") || !strings.Contains(out, "hf_qdrpat"+RedactedValue) {
				t.Errorf("Scrub(%q) = %q", in, out)
			}
		}
		if raw, err := ScrubJSON([]byte(`{"detail":"` + hub + `"}`)); err != nil || strings.Contains(string(raw), "INAaE") {
			t.Errorf("ScrubJSON: %s %v", raw, err)
		}
		if out := Scrub("hf_qdrpat3kQ9"); out != "hf_qdrpat3kQ9" {
			t.Errorf("a hint of four characters is redacted: %q", out)
		}
	})

	t.Run("R-OPS-013 Bearer values and Basic credentials are scrubbed", func(t *testing.T) {
		out := scrub(t, "detail", "header was Bearer abc.def-ghi and Basic dXNlcjpwYXNzd29yZA==")
		if strings.Contains(out, "abc.def-ghi") || strings.Contains(out, "dXNlcjpwYXNzd29yZA") {
			t.Errorf("leak: %s", out)
		}
		if !strings.Contains(out, "Bearer [REDACTED]") {
			t.Errorf("marker missing: %s", out)
		}
	})

	t.Run("R-OPS-013 URL user information is scrubbed", func(t *testing.T) {
		out := scrub(t, "url", "https://svc:s3cr3tpw@registry.example/npm/")
		if strings.Contains(out, "s3cr3tpw") || !strings.Contains(out, "svc:[REDACTED]@registry.example") {
			t.Errorf("userinfo: %s", out)
		}
		out = scrub(t, "url", "https://onlytoken123@registry.example/")
		if strings.Contains(out, "onlytoken123") {
			t.Errorf("bare userinfo leaked: %s", out)
		}
	})

	t.Run("R-OPS-013 query parameters on the redaction list are scrubbed", func(t *testing.T) {
		out := scrub(t, "path", "/files/x?token=abc123&keep=1&X-Amz-Signature=deadbeef")
		if strings.Contains(out, "abc123") || strings.Contains(out, "deadbeef") || !strings.Contains(out, "keep=1") {
			t.Errorf("query: %s", out)
		}
	})

	t.Run("R-OPS-013 the poll secret of the npm web login is scrubbed", func(t *testing.T) {
		out := scrub(t, "path", "/auth/cli/pollsecret-9f8e7d/done")
		if strings.Contains(out, "pollsecret") || !strings.Contains(out, "/auth/cli/[REDACTED]") {
			t.Errorf("poll secret: %s", out)
		}
	})

	t.Run("R-OPS-013 error values are scrubbed", func(t *testing.T) {
		out := scrub(t, "error", errors.New("GET https://u:pw12345@up.example/x failed"))
		if strings.Contains(out, "pw12345") {
			t.Errorf("error leaked: %s", out)
		}
	})

	t.Run("R-OPS-013 secret-typed values never print their content", func(t *testing.T) {
		s := Secret("plain-value-123")
		for name, out := range map[string]string{
			"slog":   scrub(t, "innocent", s),
			"config": scrub(t, "innocent", config.Secret{Value: "cfg-value-456"}),
			"cfgptr": scrub(t, "innocent", &config.Secret{Value: "cfg-value-456"}),
		} {
			if strings.Contains(out, "plain-value-123") || strings.Contains(out, "cfg-value-456") {
				t.Errorf("%s leaked: %s", name, out)
			}
		}
		j, _ := json.Marshal(struct{ P Secret }{s})
		if strings.Contains(string(j), "plain-value") {
			t.Errorf("MarshalJSON leaked: %s", j)
		}
		if strings.Contains(s.String()+s.LogValue().String(), "plain-value") {
			t.Error("String or LogValue leaked")
		}
		if s.Reveal() != "plain-value-123" {
			t.Error("Reveal broken")
		}
	})

	t.Run("R-OPS-013 text format redacts like JSON", func(t *testing.T) {
		var buf bytes.Buffer
		cfg := testLogCfg()
		cfg.Format = "text"
		NewLogger(cfg, &buf).Info("x", "password", "pw-xyz", "u", "qdr_pat_AAAABBBBCCCC")
		if strings.Contains(buf.String(), "pw-xyz") || strings.Contains(buf.String(), "AAAABBBB") {
			t.Errorf("leak: %s", buf.String())
		}
	})

	t.Run("R-OPS-013 user information is redacted up to the last @, with quotes and unencoded @ in the password", func(t *testing.T) {
		for in, leak := range map[string]string{
			"https://svc:pa'ss'word@registry.example/npm/":   "ss'word",
			"https://svc:p@ss@w0rd@registry.example/npm/":    "w0rd",
			"https://svc:p@ss@w0rd@registry.example?x=1":     "w0rd",
			`parse "http://svc:pa\"ssw0rd@registry.example"`: "ssw0rd",
			"git+ssh://bot@corp:tok3n@git.example:org/repo":  "tok3n",
		} {
			out := scrub(t, "detail", in)
			if strings.Contains(out, leak) || !strings.Contains(out, RedactedValue+"@") {
				t.Errorf("%s: %s", in, out)
			}
		}
		if out := scrub(t, "detail", "https://svc:p@ss@registry.example/npm/@scope/pkg"); !strings.Contains(out, "svc:[REDACTED]@registry.example/npm/@scope/pkg") {
			t.Errorf("an @ in the path must not widen the match: %s", out)
		}
		if out := scrub(t, "detail", "see https://registry.example/x and mail ops@example.org"); strings.Contains(out, RedactedValue) {
			t.Errorf("a URL without user information is redacted: %s", out)
		}
	})

	t.Run("R-OPS-013 values of kind Any are scrubbed: Stringer, URL, header, map, slice, struct", func(t *testing.T) {
		u, _ := url.Parse("https://svc:urlpw123@up.example/p?token=qtok123&v=1")
		h := http.Header{"Authorization": {"Bearer hdrtok123"}, "Cookie": {"sid=cookie123"}, "X-Api-Key": {"key123"}, "Accept": {"application/json"}}
		type upstream struct {
			Name     string
			URL      string
			Password string
		}
		for name, val := range map[string]any{
			"stringer": stringerVal("fetch https://svc:strpw123@up.example/ failed"),
			"url":      u,
			"urlvalue": *u,
			"header":   h,
			"map":      map[string]any{"endpoint": "https://svc:mappw123@up.example/", "client_secret": "mapsecret123", "n": 12345678901234567},
			"slice":    []any{"Bearer slicetok123", map[string]string{"api_key": "slicekey123"}},
			"strings":  []string{"qdr_pat_STRINGSLICE123"},
			"struct":   upstream{Name: "npm", URL: "https://svc:structpw123@up.example/", Password: "structpw456"},
			"ptr":      &upstream{Name: "npm", Password: "ptrpw789"},
		} {
			out := scrub(t, "value", val)
			for _, leak := range []string{"urlpw123", "qtok123", "strpw123", "hdrtok123", "cookie123", "key123", "mappw123", "mapsecret123", "slicetok123", "slicekey123", "STRINGSLICE123", "structpw123", "structpw456", "ptrpw789"} {
				if strings.Contains(out, leak) {
					t.Errorf("%s: %q leaked: %s", name, leak, out)
				}
			}
			if !strings.Contains(out, RedactedValue) {
				t.Errorf("%s: no marker: %s", name, out)
			}
		}
		out := scrub(t, "value", map[string]any{"n": int64(12345678901234567), "accept": "application/json"})
		if !strings.Contains(out, `"n":12345678901234567`) || !strings.Contains(out, `"accept":"application/json"`) {
			t.Errorf("harmless content changed: %s", out)
		}
		doc := json.RawMessage(`{"digest": "sha256:0", "url": "https://svc:docpw123@up.example/", "client_secret": "docsecret123"}`)
		if out := scrub(t, "details", doc); !strings.Contains(out, `"details":{"client_secret":"`+RedactedValue+`","digest":"sha256:0","url":"https://svc:`+RedactedValue+`@up.example/"}`) {
			t.Errorf("a raw document is not a scrubbed JSON value of the record: %s", out)
		}
		// A document its producer scrubbed keeps its members whatever they are called; its strings and names pass the scrubber again.
		stored := ScrubbedJSON(`{"tokenId":"019","url":"https://svc:docpw123@up.example/","https://svc:docpw123@up.example/":1}`)
		if out := scrub(t, "details", stored); !strings.Contains(out, `"details":{"https://svc:`+RedactedValue+`@up.example/":1,"tokenId":"019","url":"https://svc:`+RedactedValue+`@up.example/"}`) {
			t.Errorf("a scrubbed document is not the value of the record with every member: %s", out)
		}
		var text bytes.Buffer
		cfg := testLogCfg()
		cfg.Format = "text"
		if NewLogger(cfg, &text).Info("x", "details", ScrubbedJSON(`{"tokenId":"019"}`)); !strings.Contains(text.String(), `details="{\"tokenId\":\"019\"}"`) {
			t.Errorf("a scrubbed document is no JSON text in a record of the format text: %s", text.String())
		}
		if out := scrub(t, "value", h); !strings.Contains(out, "application/json") {
			t.Errorf("a harmless header lost its value: %s", out)
		}
		var nilErr *nilError
		if out := scrub(t, "err", nilErr); !strings.Contains(out, `"err":null`) {
			t.Errorf("typed nil error: %s", out)
		}
	})

	t.Run("R-OPS-013 grouped attributes are redacted", func(t *testing.T) {
		var buf bytes.Buffer
		NewLogger(testLogCfg(), &buf).Info("x", slog.Group("auth", slog.String("password", "gpw"), slog.String("user", "bob")))
		if strings.Contains(buf.String(), "gpw") || !strings.Contains(buf.String(), "bob") {
			t.Errorf("group: %s", buf.String())
		}
	})
}

// TestRoleValuesOfTheCut: a log record carries the role as given to --role (Q-OPS-161), the roles of the cut included.
func TestRoleValuesOfTheCut(t *testing.T) {
	for _, role := range []string{"api", "packages", "worker", "web", "all"} {
		t.Run("R-OPS-009 the record of a "+role+" replica says role="+role, func(t *testing.T) {
			var buf bytes.Buffer
			NewLogger(testLogCfg(), &buf, WithIdentity("quader-"+role+"-0", role)).Info("hello")
			ls := lines(&buf)
			if len(ls) != 1 || decode(t, ls[0])["role"] != role {
				t.Fatalf("record = %v", ls)
			}
		})
	}
}

// TestR_OPS_010_TheRequestLogAndTheAuditCopyFollowNoLevel: neither log.level, a component's level nor an override of http keeps a
// request record or the copy of an audit event out of the log, while they do quiet the messages of http. Unit, under 5 ms, bytes.
func TestR_OPS_010_TheRequestLogAndTheAuditCopyFollowNoLevel(t *testing.T) {
	for _, tc := range []struct {
		name     string
		level    string
		levels   map[string]string
		override map[string]string
	}{
		{name: "log.level error", level: "error"},
		{name: "log.levels of http error", level: "info", levels: map[string]string{"http": "error"}},
		{name: "an override of http to error", level: "info", override: map[string]string{"http": "error"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg := testLogCfg()
			cfg.Level, cfg.Levels = tc.level, tc.levels
			lg := NewLogging(cfg, &buf)
			h := RequestLog(lg.Logger(), NewMetrics("web"))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			if tc.override != nil {
				lg.ApplyOverride(Override{Levels: tc.override, ExpiresAt: time.Now().Add(time.Hour)})
				defer lg.ClearOverride()
				buf.Reset()
			}
			lg.Component("http").Info("a message")
			lg.Stream(StreamAudit).Debug("no record")
			lg.Stream(StreamAudit).Info("repository.created")
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
			var got []string
			for _, l := range lines(&buf) {
				got = append(got, decode(t, l)["log"].(string))
			}
			if want := []string{StreamAudit, StreamRequest}; !slices.Equal(got, want) {
				t.Fatalf("streams of the records = %v, want %v", got, want)
			}
		})
	}
}
