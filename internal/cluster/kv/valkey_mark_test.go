package kv

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/config"
)

// markServer answers like a Valkey 9.1 whose GET of the installation mark is mark(), and counts the writes.
func markServer(t *testing.T, mark func() string) *fakeServer {
	t.Helper()
	return newFakeServer(t, func(args []string) string {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return helloReplyFor("valkey", "9.1.0")
		case "GET":
			if len(args) == 2 && args[1] == installationMarkKey {
				return mark()
			}
			return "_\r\n"
		case "SET", "CLIENT":
			return "+OK\r\n"
		case "PING":
			return "+PONG\r\n"
		case "ROLE":
			return roleMasterReply
		}
		return "-ERR unknown command\r\n"
	})
}

// markCfg is standaloneCfg with a reconnect within 100 ms and a probe at every tick of the monitor (250 ms).
func markCfg(addr string) config.Valkey {
	c := standaloneCfg(addr)
	c.HealthCheckInterval = 100 * time.Millisecond
	c.Reconnect = config.ValkeyReconnect{InitialBackoff: 50 * time.Millisecond, MaxBackoff: 100 * time.Millisecond}
	return c
}

// bastionCfg is a standalone configuration with a Bastion's key prefix (R-BAS-034).
func bastionCfg(addr string) config.Valkey {
	c := markCfg(addr)
	c.KeyPrefix = "quader-bastion:pkgs.example.com:"
	return c
}

func newBastionValkey(t *testing.T, cfg config.Valkey, logs *syncBuf) *Valkey {
	t.Helper()
	v, err := NewValkey(t.Context(), cfg, "bastion-0", "bastion", logTo(logs), prometheus.NewRegistry(), WithoutKeyspace(), WithMarkRefusal())
	if err != nil {
		t.Fatalf("NewValkey: %v", err)
	}
	t.Cleanup(v.Close)
	return v
}

// writes are the commands of srv that write a key.
func writes(srv *fakeServer) [][]string {
	var out [][]string
	for _, c := range srv.seen() {
		switch strings.ToUpper(c[0]) {
		case "SET", "INCR", "INCRBY", "EXPIRE", "DELIFEQ", "ZADD", "ZREM", "PUBLISH":
			out = append(out, c)
		}
	}
	return out
}

func countCmd(srv *fakeServer, name string) int {
	n := 0
	for _, c := range srv.seen() {
		if strings.EqualFold(c[0], name) {
			n++
		}
	}
	return n
}

func mustRefuse(t *testing.T, v *Valkey, logs *syncBuf) {
	t.Helper()
	st := v.Status()
	if !v.Refused() || st.Available || st.ReasonCode != ReasonForeignInstallation {
		t.Fatalf("refused %v, status %+v; want refused, unavailable, %s", v.Refused(), st, ReasonForeignInstallation)
	}
	eventually(t, "the ERROR record naming the mark", time.Second, func() bool { return strings.Contains(logs.String(), "level=ERROR") })
	if n := strings.Count(logs.String(), "level=ERROR"); n != 1 || !strings.Contains(logs.String(), installationMarkKey) {
		t.Fatalf("%d ERROR records, want one naming the mark:\n%s", n, logs.String())
	}
}

const markedMain = "$4\r\nmain\r\n"

func TestR_BAS_136_ABastionReadsTheMarkBeforeItWritesAndRefusesAMarkedValkey(t *testing.T) {
	srv := markServer(t, func() string { return markedMain })
	var logs syncBuf
	v := newBastionValkey(t, bastionCfg(srv.addr()), &logs)
	mustRefuse(t, v, &logs)
	if w := writes(srv); len(w) != 0 {
		t.Fatalf("a Bastion wrote to a marked Valkey: %v", w)
	}
	if reads := countCmd(srv, "GET"); reads != 1 {
		t.Fatalf("%d reads of the mark, want the one of the one connection attempt", reads)
	}
	// No reconnect: the backoff (50 to 100 ms) passes four times over with no new connection and no command.
	conns, seen := srv.accepted(), len(srv.seen())
	time.Sleep(400 * time.Millisecond)
	if n, m := srv.accepted(), len(srv.seen()); n != conns || m != seen {
		t.Fatalf("after the backoff: %d connections and %d commands, want %d and %d", n, m, conns, seen)
	}
	if err := v.StartupError(); err != nil {
		t.Fatalf("a refusal is no configuration error of the credential: %v", err)
	}
}

func TestR_BAS_136_AMarkThatAppearsLaterClosesTheBastionsClient(t *testing.T) {
	var (
		marked   atomic.Bool
		markedAt atomic.Int64 // the number of commands the server had read when it answered the mark
		srv      *fakeServer
	)
	srv = markServer(t, func() string {
		if marked.Load() {
			markedAt.CompareAndSwap(0, int64(len(srv.seen())))
			return markedMain
		}
		return "_\r\n"
	})
	var logs syncBuf
	v := newBastionValkey(t, bastionCfg(srv.addr()), &logs)
	// Quiet before the mark: the Pub/Sub connection subscribed and every command answered, so whatever the server reads
	// after the GET that finds the mark was sent after it.
	eventually(t, "the unmarked Valkey available and subscribed", 10*time.Second, func() bool { return v.Available() && v.Status().Subscribed })
	marked.Store(true)
	eventually(t, "the refusal at a probe", 10*time.Second, v.Refused)
	mustRefuse(t, v, &logs)
	// Every connection closed at the server: it has read all the client sent, no wall-clock window.
	eventually(t, "every connection closed", 10*time.Second, func() bool { return srv.openConns() == 0 })
	if after := srv.seen()[markedAt.Load():]; len(after) != 0 {
		t.Fatalf("the client sent %d commands to the marked Valkey after the GET that found the mark: %v", len(after), after)
	}
}

func TestR_BAS_136_TheMainInstallationMarksItsValkeyAtEveryConnectionAndProbe(t *testing.T) {
	for _, prefix := range []string{"quader:", "quader2:"} {
		t.Run(prefix, func(t *testing.T) {
			srv := markServer(t, func() string { return "_\r\n" })
			cfg := markCfg(srv.addr())
			cfg.KeyPrefix = prefix
			v, err := NewValkey(t.Context(), cfg, "api-0", "web", nil, prometheus.NewRegistry(), WithKeyspaceID(testKeyspace), WithInstallationMark())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(v.Close)
			marks := func() int {
				n := 0
				for _, c := range srv.seen() {
					if strings.EqualFold(c[0], "SET") && strings.Join(c[1:], " ") == installationMarkKey+" main PX 86400000" {
						n++
					}
				}
				return n
			}
			if marks() < 1 {
				t.Fatalf("no mark written at the connection: %v", srv.seen())
			}
			eventually(t, "the mark written again by a probe", 3*time.Second, func() bool { return marks() >= 2 })
			for _, c := range srv.seen() {
				if strings.EqualFold(c[0], "GET") && len(c) == 2 && c[1] == installationMarkKey {
					t.Fatal("the main installation read the mark: it never refuses anything a Bastion writes")
				}
			}
		})
	}
}

func TestR_BAS_136_AMarkTheBastionMayNotReadIsAConfigurationError(t *testing.T) {
	srv := markServer(t, func() string {
		return "-NOPERM User bastion has no permissions to access the '" + installationMarkKey + "' key\r\n"
	})
	var logs syncBuf
	v := newBastionValkey(t, bastionCfg(srv.addr()), &logs)
	if err := v.StartupError(); err == nil || !strings.Contains(err.Error(), "installation mark") {
		t.Fatalf("start-up error = %v, want the refused read of the mark", err)
	}
	if st := v.Status(); st.ReasonCode != ReasonAuthFailed || v.Refused() {
		t.Fatalf("status %+v, refused %v: want %s and not refused", st, v.Refused(), ReasonAuthFailed)
	}
	if w := writes(srv); len(w) != 0 {
		t.Fatalf("a Bastion wrote before its read of the mark answered: %v", w)
	}
	eventually(t, "a retry", 3*time.Second, func() bool { return srv.accepted() > 1 })
}

func logTo(buf *syncBuf) *slog.Logger { return slog.New(slog.NewTextHandler(buf, nil)) }

// syncBuf is a log sink the client's goroutines and the case read at once.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }

func (s *syncBuf) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
