//go:build integration

// Package docssearch tests the search over the manual (R-AGENT-016 to R-AGENT-018) against PostgreSQL with pgvector: a throwaway
// container of the image the release's index image builds on (DOCS_SEARCH_POSTGRES_IMAGE), TLS with the stack's certificate as
// every connection of the stack, a manual of ten pages indexed by internal/docssearch with a deterministic stub in place of the
// model. The model itself is checked where it runs: the release's index build and every start of serve compare its card's example
// (internal/docssearch/granite.CheckCard).
package docssearch

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guided-traffic/quader/internal/docssearch"
	"github.com/guided-traffic/quader/internal/manual"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

// pinned reads an image reference from tools/versions.env, the one pin file.
func pinned(t *testing.T, key string) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	f, err := os.Open(filepath.Join(filepath.Dir(file), "..", "..", "..", "tools", "versions.env"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok && k == key {
			return v
		}
	}
	t.Fatalf("%s is not pinned in tools/versions.env", key)
	return ""
}

// throwaway starts PostgreSQL with pgvector of the pinned image on a random local port, TLS only with the stack's certificate, and
// removes it when the test ends. It answers the DSN of its superuser.
func throwaway(t *testing.T) string {
	t.Helper()
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	name := "quader-it-docssearch-" + hex.EncodeToString(b)
	_, file, _, _ := runtime.Caller(0)
	conf := filepath.Join(filepath.Dir(file), "..", "conf")
	certs := testenv.CertDir(t)
	out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "-p", "127.0.0.1::5432",
		"-e", "POSTGRES_PASSWORD=docs-it", "-e", "POSTGRES_DB=quader_docs",
		"-e", "POSTGRES_INITDB_ARGS=--auth-host=scram-sha-256 --encoding=UTF8 --locale=C",
		"-e", "PGDATA=/var/lib/postgresql/data", "--tmpfs", "/var/lib/postgresql/data",
		"-v", certs+":/certs:ro", "-v", filepath.Join(conf, "postgres.sh")+":/conf/postgres.sh:ro",
		"-v", filepath.Join(conf, "pg_hba.conf")+":/etc/postgresql/pg_hba.conf:ro",
		"--entrypoint", "/conf/postgres.sh", pinned(t, "DOCS_SEARCH_POSTGRES_IMAGE"),
		"postgres", "-c", "ssl=on", "-c", "ssl_cert_file=/var/lib/postgresql/tls/server.crt",
		"-c", "ssl_key_file=/var/lib/postgresql/tls/server.key", "-c", "hba_file=/etc/postgresql/pg_hba.conf").CombinedOutput()
	if err != nil {
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	port, err := exec.Command("docker", "port", name, "5432/tcp").Output()
	if err != nil {
		t.Fatalf("docker port: %v", err)
	}
	hostPort := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	dsn := fmt.Sprintf("postgres://postgres:docs-it@%s/quader_docs?sslmode=verify-full&sslrootcert=%s", hostPort, filepath.Join(certs, "ca.crt"))
	deadline := time.Now().Add(60 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conn, err := pgx.Connect(ctx, dsn)
		if err == nil {
			err = conn.Ping(ctx)
			_ = conn.Close(ctx)
		}
		cancel()
		if err == nil {
			return dsn
		}
		if time.Now().After(deadline) {
			logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Fatalf("the throwaway PostgreSQL did not start: %v\n%s", err, logs)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// stub embeds a text as the sum of the axes of the concepts its words name, in English or German, so that a German question meets
// an English page by its vector alone and a text of no concept gets the same small vector as every other.
type stub struct{ name string }

const stubDims = 8

var concepts = map[string]int{
	"bastion": 0, "vorposten": 0,
	"token": 1, "zugriffsschlüssel": 1,
	"cleanup": 2, "aufräumen": 2,
	"project": 3, "projekt": 3,
	"mirror": 4, "spiegel": 4,
	"upstream": 5, "quelle": 5,
	"signature": 6, "signatur": 6,
}

func (s stub) Model() docssearch.Model { return docssearch.Model{Name: s.name, Dimensions: stubDims} }

func (s stub) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, stubDims)
		v[stubDims-1] = 0.01
		for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return (r < 'a' || r > 'z') && r <= 127 }) {
			w = strings.TrimSuffix(w, "s")
			if axis, ok := concepts[w]; ok {
				v[axis]++
			}
		}
		out[i] = docssearch.Normalize(v)
	}
	return out, nil
}

const stubModel = "stub/concepts@1"

// tenPages is a manual of ten pages, kilobytes in all; the page of a configuration key comes last, so the vector's order of equal
// scores (the reading order) never puts it first.
func tenPages() fstest.MapFS {
	page := func(title, summary, body string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("# " + title + "\n\n" + summary + "\n\n" + body)}
	}
	return fstest.MapFS{
		"nav.yaml": {Data: []byte(`sections:
  - id: use
    title: Use
    icon: inventory_2
    summary: Using it.
    pages:
      - { id: tokens, kind: task }
      - { id: projects, kind: task }
      - { id: cleanup, kind: task }
      - { id: mirrors, kind: task }
      - { id: signatures, kind: concept }
  - id: operate
    title: Operate
    icon: dns
    summary: Running it.
    pages:
      - { id: bastion, kind: concept }
      - { id: upstreams, kind: task }
      - { id: backup, kind: runbook }
      - { id: monitor, kind: task }
      - { id: configuration, kind: reference }
`)},
		"use/tokens.md":            page("Tokens", "A token signs a client in.", "## Create a token\n\nOpen your account and create a token.\n\n## Revoke a token\n\nA revoked token signs nothing in.\n"),
		"use/projects.md":          page("Projects", "A project groups repositories.", "## Create a project\n\nName the project and its members.\n"),
		"use/cleanup.md":           page("Cleanup rules", "Cleanup removes old versions.", "## Keep the newest\n\nA cleanup rule keeps the newest versions.\n"),
		"use/mirrors.md":           page("Mirrors", "A mirror copies a repository.", "## Start a mirror\n\nThe mirror copies every version.\n"),
		"use/signatures.md":        page("Signatures", "A signature proves where a file came from.", "## Verify a signature\n\nThe client checks the signature.\n"),
		"operate/bastion.md":       page("Bastion", "A bastion serves the internet.", "## What a bastion is\n\nA bastion is a read-only cache in front of the installation.\n\n## Set up a bastion\n\nInstall the chart of the bastion.\n"),
		"operate/upstreams.md":     page("Upstreams", "An upstream is where a remote fetches.", "## Test an upstream\n\nThe test fetches the upstream's index.\n"),
		"operate/backup.md":        page("Backup", "Back up the database and the blobs.", "## Restore\n\nRestore the database first.\n"),
		"operate/monitor.md":       page("Monitor", "Read the metrics.", "## Metrics\n\nEvery replica serves its metrics.\n"),
		"operate/configuration.md": page("Configuration", "Every key of the configuration.", "## The database\n\n| Key | Meaning |\n|---|---|\n| `QUADER_DATABASE_POOL_MAX_CONNS` | the pool's connections |\n"),
	}
}

type fixture struct {
	ctx context.Context
	dsn string
	ix  *docssearch.Index
	m   *manual.Manual
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	dsn := throwaway(t)
	files := tenPages()
	m, err := manual.Load(files, "/")
	if err != nil {
		t.Fatal(err)
	}
	pages, chunks, err := docssearch.Split(m, files)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := docssearch.Build(ctx, dsn, stub{stubModel}, pages, chunks, docssearch.IndexOptions{Version: "1.2.3", ReaderRole: "quader_docs_search"})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Pages != 10 || stats.Chunks != len(chunks) {
		t.Fatalf("stats %+v of %d chunks", stats, len(chunks))
	}
	// The search runs as the pod's does: the reader role, every transaction read-only (docssearch.OpenAt). The pod reaches it over
	// the socket without a password; this server's TCP listener asks for one, which the test gives the role here.
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	_, err = admin.Exec(ctx, `ALTER ROLE quader_docs_search PASSWORD 'reader-it'`)
	_ = admin.Close(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ix, closeIndex, err := docssearch.OpenAt(ctx, strings.Replace(dsn, "postgres:docs-it@", "quader_docs_search:reader-it@", 1), stub{stubModel},
		"https://docs.example.com")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeIndex)
	return &fixture{ctx: ctx, dsn: dsn, ix: ix, m: m}
}

// TestR_AGENT_016_TheManualIsIndexedWithVectorsAndTextSearch: a ten-page manual is indexed: every chunk has its vector of the model's
// length and a text search vector, every page its Markdown and its headings, and the index records the model and the release. On
// that index (R-AGENT-018) a query that only the lexical ranking finds (an exact name, which no concept of the stub knows) and one
// that only the vector ranking finds (German words, which the English text search does not know) each return their page first with
// every field, and read_page reads a section and a page and answers a tool's error for an unknown page or anchor; the search refuses
// an index of another model, naming both (R-AGENT-017); the search's own pool refuses an INSERT whatever its role (R-AGENT-019); the
// public endpoint serves both tools over MCP (R-AGENT-021) within its limits (R-AGENT-022); and the reader role reads the index and
// writes nothing.
func TestR_AGENT_016_TheManualIsIndexedWithVectorsAndTextSearch(t *testing.T) {
	f := newFixture(t)
	conn, err := pgx.Connect(f.ctx, f.dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(f.ctx) }()
	var chunks, withBoth, pages, sections int
	if err := conn.QueryRow(f.ctx, `SELECT count(*), count(*) FILTER (WHERE vector_dims(embedding) = $1 AND length(tsv) > 0) FROM docs_chunks`,
		stubDims).Scan(&chunks, &withBoth); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM docs_pages), (SELECT count(*) FROM docs_sections)`).Scan(&pages, &sections); err != nil {
		t.Fatal(err)
	}
	if chunks < 20 || withBoth != chunks || pages != 10 || sections != 12 {
		t.Errorf("%d chunks, %d with a vector and a text search vector, %d pages, %d sections", chunks, withBoth, pages, sections)
	}
	if meta := f.ix.Meta(); meta.Model.Name != stubModel || meta.Model.Dimensions != stubDims || meta.Version != "1.2.3" {
		t.Errorf("the index records %+v", meta)
	}

	t.Run("R-AGENT-018 a query only the lexical ranking finds returns its page first", func(t *testing.T) {
		res, err := f.ix.SearchDocs(f.ctx, docssearch.SearchArgs{Query: "What is QUADER_DATABASE_POOL_MAX_CONNS?", Limit: 3})
		if err != nil {
			t.Fatal(err)
		}
		want := docssearch.Hit{
			Page: "operate/configuration", Title: "Configuration", Heading: "The database", Anchor: "the-database",
			Snippet: "Key | Meaning QUADER_DATABASE_POOL_MAX_CONNS | the pool's connections", Version: "1.2.3",
			URL: "https://docs.example.com/operate/configuration#the-database",
		}
		if len(res.Hits) != 3 || res.Hits[0] != want {
			t.Errorf("hits %+v", res.Hits)
		}
	})
	t.Run("R-AGENT-018 a query only the vector ranking finds returns its page first", func(t *testing.T) {
		res, err := f.ix.SearchDocs(f.ctx, docssearch.SearchArgs{Query: "Wie richte ich einen Vorposten ein?"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Hits) != docssearch.DefaultLimit || res.Hits[0].Page != "operate/bastion" {
			t.Errorf("hits %+v", res.Hits)
		}
		seen := map[string]bool{}
		for _, h := range res.Hits {
			if seen[h.Page+"#"+h.Anchor] {
				t.Errorf("the section %s#%s twice", h.Page, h.Anchor)
			}
			seen[h.Page+"#"+h.Anchor] = true
		}
	})
	t.Run("R-AGENT-018 read_page reads a section and a page", func(t *testing.T) {
		sec, err := f.ix.ReadPage(f.ctx, docssearch.ReadArgs{Page: "operate/bastion", Anchor: "set-up-a-bastion"})
		if err != nil {
			t.Fatal(err)
		}
		if sec.Markdown != "## Set up a bastion\n\nInstall the chart of the bastion.\n" || sec.Title != "Bastion" || sec.Version != "1.2.3" ||
			sec.URL != "https://docs.example.com/operate/bastion#set-up-a-bastion" {
			t.Errorf("section %+v", sec)
		}
		page, err := f.ix.ReadPage(f.ctx, docssearch.ReadArgs{Page: "use/tokens"})
		if err != nil {
			t.Fatal(err)
		}
		if raw := tenPages()["use/tokens.md"].Data; page.Markdown != string(raw) || page.URL != "https://docs.example.com/use/tokens" {
			t.Errorf("page %+v", page)
		}
		for _, a := range []docssearch.ReadArgs{{Page: "use/nothing"}, {Page: "use/tokens", Anchor: "nothing"}} {
			if _, err := f.ix.ReadPage(f.ctx, a); !errors.Is(err, docssearch.ErrUnknownPage) {
				t.Errorf("%+v: %v, want ErrUnknownPage", a, err)
			}
		}
		if _, err := f.ix.ReadPage(f.ctx, docssearch.ReadArgs{Page: "../etc"}); !errors.Is(err, docssearch.ErrInvalidArgument) {
			t.Errorf("a page key of a path: %v", err)
		}
	})
	t.Run("R-AGENT-017 an index of another model is refused", func(t *testing.T) {
		_, err := docssearch.Open(f.ctx, conn, stub{"stub/other@2"}, "")
		if err == nil || !strings.Contains(err.Error(), stubModel) || !strings.Contains(err.Error(), "stub/other@2") {
			t.Errorf("Open: %v", err)
		}
	})
	t.Run("R-AGENT-019 the search's connection refuses a write even for a role that may write", func(t *testing.T) {
		// The pool of the binary (docssearch.PoolConfig) as the database's owner: the read-only transactions alone refuse the INSERT.
		cfg, err := docssearch.PoolConfig(f.dsn)
		if err != nil {
			t.Fatal(err)
		}
		pool, err := pgxpool.NewWithConfig(f.ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		_, err = pool.Exec(f.ctx, `INSERT INTO docs_pages (key, position, title, section, markdown) VALUES ('a/b', 0, 'x', 'y', 'z')`)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
			t.Errorf("INSERT through the search's pool: %v, want 25006 read_only_sql_transaction", err)
		}
	})
	t.Run("R-AGENT-021 the go-sdk's client lists the two tools, searches and reads over /mcp, and GET answers 405", func(t *testing.T) {
		testMCPClient(t, f)
	})
	t.Run("R-AGENT-022 a burst from one address is refused with 429, and the log holds neither the address nor the query", func(t *testing.T) {
		testBurst(t, f)
	})
	t.Run("R-AGENT-016 the reader role may read the index and write nothing", func(t *testing.T) {
		if _, err := conn.Exec(f.ctx, `SET ROLE quader_docs_search`); err != nil {
			t.Fatal(err)
		}
		defer func() { _, _ = conn.Exec(f.ctx, `RESET ROLE`) }()
		if _, err := docssearch.ReadMeta(f.ctx, conn); err != nil {
			t.Errorf("the reader cannot read: %v", err)
		}
		for _, stmt := range []string{
			`INSERT INTO docs_pages (key, position, title, section, markdown) VALUES ('a/b', 0, 'x', 'y', 'z')`,
			`DELETE FROM docs_chunks`, `CREATE TABLE intruder (x int)`,
		} {
			if _, err := conn.Exec(f.ctx, stmt); err == nil {
				t.Errorf("the reader ran %s", stmt)
			}
		}
	})
}

// testMCPClient: the go-sdk's own client connects to the endpoint over streamable HTTP, finds search_docs and read_page and nothing
// else, searches the index and reads a section; an unknown page is the tool's error, not a failure of the call; and GET /mcp,
// the stream a stateful server would open, answers 405 (R-AGENT-021).
func testMCPClient(t *testing.T, f *fixture) {
	h, err := docssearch.NewEndpoint(t.Context(), f.ix, docssearch.EndpointOptions{Version: "1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "quader-it", Version: "1"}, nil)
	cs, err := client.Connect(f.ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + docssearch.MCPPath, HTTPClient: srv.Client()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	tools, err := cs.ListTools(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
	}
	if strings.Join(names, ",") != "read_page,search_docs" {
		t.Errorf("the tools %v", names)
	}
	call := func(name string, args map[string]any, out any) *mcp.CallToolResult {
		t.Helper()
		res, err := cs.CallTool(f.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if out != nil && !res.IsError {
			raw, _ := json.Marshal(res.StructuredContent)
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		return res
	}
	var found docssearch.SearchResult
	call("search_docs", map[string]any{"query": "What is QUADER_DATABASE_POOL_MAX_CONNS?", "limit": 2}, &found)
	if len(found.Hits) != 2 || found.Hits[0].Page != "operate/configuration" || found.Hits[0].Version != "1.2.3" ||
		found.Hits[0].URL != "https://docs.example.com/operate/configuration#the-database" {
		t.Errorf("search_docs: %+v", found)
	}
	var page docssearch.PageText
	call("read_page", map[string]any{"page": "operate/bastion", "anchor": "set-up-a-bastion"}, &page)
	if page.Markdown != "## Set up a bastion\n\nInstall the chart of the bastion.\n" || page.Version != "1.2.3" {
		t.Errorf("read_page: %+v", page)
	}
	for _, c := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"read_page", map[string]any{"page": "use/nothing"}, "unknown page"},
		{"search_docs", map[string]any{"query": "x", "limit": 11}, "invalid argument"},
	} {
		res := call(c.name, c.args, nil)
		text := ""
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				text = tc.Text
			}
		}
		if !res.IsError || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: error %v, %q", c.name, c.args, res.IsError, text)
		}
	}

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req, _ := http.NewRequestWithContext(f.ctx, method, srv.URL+docssearch.MCPPath+"?query=bastion", nil)
		req.Header.Set("Accept", "text/event-stream")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "POST" {
			t.Errorf("%s /mcp: %d, Allow %q", method, resp.StatusCode, resp.Header.Get("Allow"))
		}
	}
}

// testBurst: 20 requests of one address pass at once and the 21st answers 429 with Retry-After; the pod's log lines name method,
// path, status, duration and bytes, never the address or a query (R-AGENT-022).
func testBurst(t *testing.T, f *fixture) {
	var logs bytes.Buffer
	h, err := docssearch.NewEndpoint(t.Context(), f.ix, docssearch.EndpointOptions{Version: "1.2.3", Logger: slog.New(slog.NewJSONHandler(&logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	const query = "Wie richte ich einen Vorposten ein?"
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_docs","arguments":{"query":"` + query + `","limit":1}}}`
	codes := map[int]int{}
	retry := ""
	for range docssearch.DefaultBurst + 1 {
		req, _ := http.NewRequestWithContext(f.ctx, http.MethodPost, srv.URL+docssearch.MCPPath, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("X-Forwarded-For", "198.51.100.23")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		codes[resp.StatusCode]++
		if resp.StatusCode == http.StatusTooManyRequests {
			retry = resp.Header.Get("Retry-After")
		}
	}
	if codes[http.StatusOK] != docssearch.DefaultBurst || codes[http.StatusTooManyRequests] != 1 || retry != "2" {
		t.Errorf("answers %v, Retry-After %q", codes, retry)
	}
	out := logs.String()
	if strings.Count(out, `"msg":"request"`) != docssearch.DefaultBurst+1 || !strings.Contains(out, `"status":429`) {
		t.Errorf("the request lines:\n%s", out)
	}
	for _, leak := range []string{"127.0.0.1", "198.51.100.23", "Vorposten", "X-Forwarded-For"} {
		if strings.Contains(out, leak) {
			t.Errorf("the log holds %q", leak)
		}
	}
}
