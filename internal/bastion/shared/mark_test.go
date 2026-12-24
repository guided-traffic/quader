package shared

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/config"
)

// markedValkey is a RESP server that answers like a Valkey 9.1 carrying the main installation's mark, and records the
// commands it receives.
type markedValkey struct {
	mu   sync.Mutex
	cmds []string
}

func (s *markedValkey) reply(args []string) string {
	s.mu.Lock()
	s.cmds = append(s.cmds, strings.Join(args, " "))
	s.mu.Unlock()
	switch strings.ToUpper(args[0]) {
	case "HELLO":
		return "%4\r\n$6\r\nserver\r\n$6\r\nvalkey\r\n$7\r\nversion\r\n$5\r\n9.1.0\r\n$5\r\nproto\r\n:3\r\n$4\r\nrole\r\n$6\r\nmaster\r\n"
	case "GET":
		return "$4\r\nmain\r\n"
	case "PING":
		return "+PONG\r\n"
	case "CLIENT", "SET":
		return "+OK\r\n"
	}
	return "-ERR unknown command\r\n"
}

func (s *markedValkey) writes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, c := range s.cmds {
		if !strings.HasPrefix(c, "HELLO") && !strings.HasPrefix(c, "GET") && !strings.HasPrefix(c, "CLIENT") && c != "PING" {
			out = append(out, c)
		}
	}
	return out
}

func serveRESP(t *testing.T, reply func([]string) string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				r := bufio.NewReader(conn)
				for {
					args, err := readRESP(r)
					if err != nil {
						return
					}
					if _, err := io.WriteString(conn, reply(args)); err != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func readRESP(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("unexpected line %q", line)
	}
	n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
	args := make([]string, 0, n)
	for range n {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, _ := strconv.Atoi(strings.TrimSpace(hdr[1:]))
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:size]))
	}
	return args, nil
}

// openAt opens the state of a replica of two on the RESP server at addr.
func openAt(t *testing.T, addr string) (*State, *cache.Signer, *metrics.Metrics) {
	t.Helper()
	signer, err := cache.NewSigner(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	st, c, err := Open(context.Background(), Options{
		Valkey: config.BastionValkey{
			Mode: "standalone", Address: addr, KeyPrefix: "pkgs.example.com", AllowInsecure: true,
			TLS:            config.BastionValkeyTLS{Mode: "disable"},
			ConnectTimeout: time.Second, CommandTimeout: 300 * time.Millisecond, SentinelQueryTimeout: 200 * time.Millisecond,
			MaxConnLifetime: 30 * time.Minute, HealthCheckInterval: time.Second,
			Reconnect:      config.ValkeyReconnect{InitialBackoff: 50 * time.Millisecond, MaxBackoff: 100 * time.Millisecond},
			CircuitBreaker: config.ValkeyBreaker{FailureThreshold: 3, OpenDuration: time.Second},
		},
		Replicas: 2, Instance: "bastion-0", Signer: signer, Metrics: m, Now: newClock().now,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return st, signer, m
}

func TestR_BAS_136_ARefusedValkeyLeavesTheReplicaOnItsOwnState(t *testing.T) {
	srv := &markedValkey{}
	st, _, m := openAt(t, serveRESP(t, srv.reply))
	if st.Shared() || st.Sharing() != SharingRefused {
		t.Fatalf("shared %v, word %q; want not shared, %q", st.Shared(), st.Sharing(), SharingRefused)
	}
	for _, s := range metrics.SharedStates() {
		want := 0.0
		if s == metrics.StateRefused {
			want = 1
		}
		var got dto.Metric
		if err := m.SharedState.WithLabelValues(s).Write(&got); err != nil || got.GetGauge().GetValue() != want {
			t.Errorf("quader_bastion_shared_state{state=%q} = %v, want %v", s, got.GetGauge().GetValue(), want)
		}
	}
	// The guard counts per replica: the burst of 40 is 20 on a replica of two (Q-BAS-34).
	admitted := 0
	for range 100 {
		if ok, _, _ := st.Limiter.Allow(context.Background(), "bastion.anonymous", "203.0.113.7", Rate{PerSecond: 10, Burst: 40}); ok {
			admitted++
		}
	}
	if admitted != 20 {
		t.Fatalf("admitted %d at once, want the burst of 40 ÷ 2 replicas", admitted)
	}
	_ = st.Blocks.Set(context.Background(), "203.0.113.7", time.Minute, 1)
	if w := srv.writes(); len(w) != 0 {
		t.Fatalf("the replica wrote to the marked Valkey: %v", w)
	}
}

// TestR_BAS_034_ASwappedRecordThatFailsItsSignatureIsNone: the record a swap replaced in Valkey is returned only when it carries the
// signature of its kind and key; any other is none and is counted, as one that is read is.
func TestR_BAS_034_ASwappedRecordThatFailsItsSignatureIsNone(t *testing.T) {
	var mu sync.Mutex
	held := "" // the one answer record the server holds
	addr := serveRESP(t, func(args []string) string {
		switch strings.ToUpper(args[0]) {
		case "GET":
			return "_\r\n"
		case "SET":
			if strings.Contains(args[1], ":ans:") && strings.EqualFold(args[3], "GET") {
				mu.Lock()
				defer mu.Unlock()
				old := held
				held = args[2]
				return fmt.Sprintf("$%d\r\n%s\r\n", len(old), old)
			}
		}
		return (&markedValkey{}).reply(args)
	})
	st, signer, m := openAt(t, addr)
	for end := time.Now().Add(5 * time.Second); !st.Shared() && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	h := strings.Repeat("ab", 32)
	for _, c := range []struct {
		name string
		held string
		want string
	}{
		{"the record of the key", string(signer.Sign(cache.DomainAnswer, "credential:"+h, []byte("a"))), "a"},
		{"a record of another key", string(signer.Sign(cache.DomainAnswer, "credential:"+strings.Repeat("cd", 32), []byte("a"))), ""},
		{"a record without a signature", "a", ""},
	} {
		mu.Lock()
		held = c.held
		mu.Unlock()
		bad := m.AnswersTotal.WithLabelValues("credential", metrics.AnswerBadSignature)
		var before, after dto.Metric
		_ = bad.Write(&before)
		old, ok, err := st.Answers.Swap(context.Background(), AnswerCredential, h, []byte("b"), time.Minute)
		_ = bad.Write(&after)
		counted := after.GetCounter().GetValue() - before.GetCounter().GetValue()
		if err != nil || ok != (c.want != "") || string(old) != c.want || (counted == 1) == ok {
			t.Errorf("%s: replaced %q %v %v, counted %v", c.name, old, ok, err, counted)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if held != string(signer.Sign(cache.DomainAnswer, "credential:"+h, []byte("b"))) {
		t.Errorf("the record written is %q", held)
	}
}
