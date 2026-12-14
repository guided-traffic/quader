//go:build integration

package proxy

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// TestR_REPO_046_TheFlushWritesAClientsUseOfAStoredDocument: a client served a stored document whose recorded use is two hours old moves
// last_used_at at the next flush, through the statement ProxyMetadataUsed; a document used ten minutes ago and one a mirror's pass read
// keep theirs. Integration, about 1 s, three documents of a few bytes on one replica.
func TestR_REPO_046_TheFlushWritesAClientsUseOfAStoredDocument(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	for _, p := range []string{"/pkg/used", "/pkg/recent", "/pkg/pass"} {
		up.Set(p, proxytest.Route{Body: []byte(`{"name":"` + p + `"}`), Type: "application/json"})
	}
	rem := e.remote("uses", up)
	r := e.newReplica("a", replicaOpts{})
	for _, p := range []string{"pkg/used", "pkg/recent", "pkg/pass"} {
		if s := r.metadata(rem, p); s.status != 200 {
			t.Fatalf("%s: %d", p, s.status)
		}
	}
	age := func(path, interval string) {
		e.exec(`UPDATE remote_cache_entries SET last_used_at = now() - $2::interval
			WHERE repo_id = (SELECT id FROM repositories WHERE key = 'uses') AND path = $1`, path, interval)
	}
	age("pkg/used", "2 hours")
	age("pkg/recent", "10 minutes")
	age("pkg/pass", "2 hours")

	r.metadata(rem, "pkg/used")
	r.metadata(rem, "pkg/recent")
	r.metadata(rem, "pkg/pass", func(rq *proxy.Request) { rq.Priority = proxy.PriorityBackground })
	if n := up.Total(); n != 3 {
		t.Fatalf("%d upstream requests: the second reads were not hits", n)
	}
	if err := r.engine.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	minutes := func(path string) int64 {
		return e.number(`SELECT (extract(epoch FROM now() - last_used_at) / 60)::bigint FROM remote_cache_entries
			WHERE repo_id = (SELECT id FROM repositories WHERE key = 'uses') AND path = $1`, path)
	}
	if m := minutes("pkg/used"); m > 1 {
		t.Errorf("the used document's last use is %d minutes old, want now", m)
	}
	if m := minutes("pkg/recent"); m != 10 {
		t.Errorf("the document used ten minutes ago was written again: %d minutes", m)
	}
	if m := minutes("pkg/pass"); m != 120 {
		t.Errorf("a mirror's pass counted as a use: %d minutes", m)
	}
}
