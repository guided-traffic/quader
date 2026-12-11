package stubkit

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Entry is the number of requests that had the same method, host, path, query and authorization scheme. Kind is the stub's class of
// the request; Auth is the scheme of the Authorization header ("Bearer", "Basic", ...) and empty for a request without one. Statuses
// counts the answers by status code; an answer that was cut before its status is counted under "0".
type Entry struct {
	Method   string         `json:"method"`
	Host     string         `json:"host"`
	Path     string         `json:"path"`
	Query    string         `json:"query,omitempty"`
	Auth     string         `json:"auth,omitempty"`
	Kind     string         `json:"kind"`
	Count    int            `json:"count"`
	Statuses map[string]int `json:"statuses,omitempty"`
}

// Counts is a snapshot of a [Counter].
type Counts struct {
	Entries []Entry `json:"entries"`
}

// Sum is the number of requests of the entries match admits.
func (c Counts) Sum(match func(Entry) bool) int {
	n := 0
	for _, e := range c.Entries {
		if match(e) {
			n += e.Count
		}
	}
	return n
}

// Total is the number of requests.
func (c Counts) Total() int { return c.Sum(func(Entry) bool { return true }) }

// Requests is the number of requests with a method for a path as the client wrote it, on any host and with any query.
func (c Counts) Requests(method, path string) int {
	return c.Sum(func(e Entry) bool { return e.Method == method && e.Path == path })
}

// OfKind is the number of requests of a kind with a method (empty: any).
func (c Counts) OfKind(kind, method string) int {
	return c.Sum(func(e Entry) bool { return e.Kind == kind && (method == "" || e.Method == method) })
}

// OnHost is the number of requests to a host name, compared without its port.
func (c Counts) OnHost(host string) int {
	return c.Sum(func(e Entry) bool { return HostName(e.Host) == strings.ToLower(host) })
}

// WithAuth is the number of requests to a host name (without port) that carried the authorization scheme; the scheme "" counts the
// requests without an Authorization header.
func (c Counts) WithAuth(host, scheme string) int {
	return c.Sum(func(e Entry) bool { return HostName(e.Host) == strings.ToLower(host) && e.Auth == scheme })
}

// HostName is the lower-case host of a Host header without its port.
func HostName(hostport string) string {
	h := hostport
	if i := strings.LastIndexByte(h, ':'); i >= 0 && !strings.Contains(h[i:], "]") {
		h = h[:i]
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}

type countKey struct{ method, host, path, query, auth string }

// Counter counts the requests of a stub by method, host, path, query and authorization scheme, with the status of each answer. Its zero
// value counts from zero; it is safe for concurrent use.
type Counter struct {
	mu      sync.Mutex
	entries map[countKey]*Entry
}

// Record counts r as a request of kind and returns the writer that counts the status of its answer: the status is counted when the
// handler sets it or writes its first byte, so a test that reads the counters once its client has the answer finds it. The returned
// function ends the request; a request that ended without an answer counts under status 0.
func (c *Counter) Record(w http.ResponseWriter, r *http.Request, kind string) (http.ResponseWriter, func()) {
	auth, _, _ := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	key := countKey{method: r.Method, host: r.Host, path: r.URL.EscapedPath(), query: r.URL.RawQuery, auth: auth}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[countKey]*Entry{}
	}
	e := c.entries[key]
	if e == nil {
		e = &Entry{Method: key.method, Host: key.host, Path: key.path, Query: key.query, Auth: auth, Kind: kind, Statuses: map[string]int{}}
		c.entries[key] = e
	}
	e.Count++
	c.mu.Unlock()
	sw := &statusWriter{ResponseWriter: w, note: func(status int) { c.note(key, status) }}
	return sw, func() { sw.set(0) }
}

func (c *Counter) note(key countKey, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.entries[key]; e != nil {
		e.Statuses[strconv.Itoa(status)]++
	}
}

// Reset zeroes the counters.
func (c *Counter) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
}

// Snapshot returns the counters, sorted by host, path, query, method and scheme.
func (c *Counter) Snapshot() Counts {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := Counts{Entries: make([]Entry, 0, len(c.entries))}
	for _, e := range c.entries {
		cp := *e
		cp.Statuses = make(map[string]int, len(e.Statuses))
		for k, v := range e.Statuses {
			cp.Statuses[k] = v
		}
		out.Entries = append(out.Entries, cp)
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		for _, d := range [][2]string{{a.Host, b.Host}, {a.Path, b.Path}, {a.Query, b.Query}, {a.Method, b.Method}} {
			if d[0] != d[1] {
				return d[0] < d[1]
			}
		}
		return a.Auth < b.Auth
	})
	return out
}

// statusWriter reports the status of an answer to the counter at the moment it is set.
type statusWriter struct {
	http.ResponseWriter
	status int
	set1   sync.Once
	note   func(status int)
}

func (w *statusWriter) set(code int) {
	w.set1.Do(func() {
		w.status = code
		w.note(code)
	})
}

func (w *statusWriter) WriteHeader(code int) {
	w.set(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.set(http.StatusOK)
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
