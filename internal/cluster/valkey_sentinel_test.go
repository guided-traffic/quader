package cluster

import (
	"errors"
	"net"
	"runtime"
	"strings"
	"testing"
)

func TestClassifyStartup(t *testing.T) {
	refused := errors.New("dial tcp: connect: connection refused")
	wrongpass := realReplyError(t, "WRONGPASS invalid username-password pair")
	noauth := realReplyError(t, "NOAUTH Authentication required.")
	someErr := errors.New("connection refused")

	t.Run("R-HA-056 every Sentinel unreachable is transient", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Err: refused}, {Addr: "b", Err: refused}}
		if cfg, _ := classifyStartup("quader", probes, someErr); cfg {
			t.Fatal("unreachable Sentinels classified as a configuration error")
		}
	})
	t.Run("R-HA-056 a primary name no reachable Sentinel knows is a configuration error", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Unknown: true}, {Addr: "b", Unknown: true}, {Addr: "c", Err: refused}}
		cfg, cause := classifyStartup("trvoe", probes, someErr)
		if !cfg || !strings.Contains(cause.Error(), `"trvoe"`) || classify(cause) != KindNoPrimary {
			t.Fatalf("cause = %v, config = %v", cause, cfg)
		}
	})
	t.Run("R-HA-056 one Sentinel that names the primary makes a null answer elsewhere irrelevant", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Unknown: true}, {Addr: "b", Primary: "10.0.0.1:6379"}}
		if cfg, _ := classifyStartup("quader", probes, someErr); cfg {
			t.Fatal("classified as a configuration error although a Sentinel knows the primary")
		}
	})
	t.Run("R-HA-056 rejected Sentinel credentials are a configuration error", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Err: noauth}, {Addr: "b", Err: refused}}
		cfg, cause := classifyStartup("quader", probes, someErr)
		if !cfg || classify(cause) != KindAuth {
			t.Fatalf("cause = %v, config = %v", cause, cfg)
		}
	})
	t.Run("R-HA-056 a rejected data-node credential is a configuration error", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Primary: "10.0.0.1:6379"}}
		cfg, cause := classifyStartup("quader", probes, wrongpass)
		if !cfg || classify(cause) != KindAuth {
			t.Fatalf("cause = %v, config = %v", cause, cfg)
		}
	})
	t.Run("R-HA-056 a data node that refuses connections is transient", func(t *testing.T) {
		probes := []sentinelProbe{{Addr: "a", Primary: "10.0.0.1:6379"}}
		if cfg, _ := classifyStartup("quader", probes, refused); cfg {
			t.Fatal("refused connection classified as a configuration error")
		}
	})
	t.Run("R-HA-056 standalone mode classifies the connection error alone", func(t *testing.T) {
		if cfg, _ := classifyStartup("", nil, wrongpass); !cfg {
			t.Fatal("WRONGPASS in standalone mode is a configuration error")
		}
		if cfg, _ := classifyStartup("", nil, refused); cfg {
			t.Fatal("refused in standalone mode is transient")
		}
	})
	t.Run("R-ARCH-031 the status names the reason", func(t *testing.T) {
		got := describeConnectError(refused, []sentinelProbe{{Err: refused}, {Err: refused}})
		if !strings.Contains(got, "no Sentinel reachable (0 of 2)") {
			t.Fatalf("reason = %q", got)
		}
	})
}

// TestR_ARCH_031_SentinelProbeIsSizedToItsReply holds the probe's allocation: a connection sized for throughput made each
// probe allocate about 1.4 MB for a reply of a few bytes (measured 2026-12-01; about 19 KB since).
func TestR_ARCH_031_SentinelProbeIsSizedToItsReply(t *testing.T) {
	srv := newFakeServer(t, func(args []string) string {
		switch strings.ToUpper(args[0]) {
		case "HELLO":
			return helloReplyFor("valkey", "8.1.0")
		case "CLIENT":
			return "+OK\r\n"
		case "SENTINEL":
			return "*2\r\n" + bulk("10.0.0.1") + bulk("6379")
		}
		return "-ERR unknown command\r\n"
	})
	cfg := sentinelCfg(srv.addr())
	vt, err := newValkeyTLS(cfg.TLS)
	if err != nil {
		t.Fatal(err)
	}
	v := &Valkey{cfg: cfg, instance: "pod", creds: newCredentials(cfg), tls: vt, sentinelResolver: &net.Resolver{}}
	if p := v.probeSentinel(t.Context(), srv.addr()); p.Primary != "10.0.0.1:6379" {
		t.Fatalf("probe = %+v", p)
	}
	const probes, bound = 5, 256 << 10
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range probes {
		v.probeSentinel(t.Context(), srv.addr())
	}
	runtime.ReadMemStats(&after)
	if per := (after.TotalAlloc - before.TotalAlloc) / probes; per > bound {
		t.Fatalf("a probe allocates %d bytes, more than %d", per, bound)
	}
}
