package postgres

import (
	"net"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// R-HA-015, R-BAK-021: the one connection of a migration and of a restore carries the client's keepalive and TCP_USER_TIMEOUT, so
// that the kernel ends it when its peer is gone without a reset, whether it waits for an answer (the keepalive) or sends (the user
// timeout).
func TestR_HA_015_TheRestoresConnectionDetectsAVanishedServer(t *testing.T) {
	c := testConfig()
	c.UsernameFile = filepath.Join(t.TempDir(), "user")
	tlstest.WriteFile(t, c.UsernameFile, []byte("quader\n"))
	c.Keepalive = config.DatabaseKeepalive{Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3, UserTimeout: 30 * time.Second}
	cc, err := connectConfig(c, sessionEndpoint(c), "u", classMigrate, true)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := cc.DialFunc(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	raw, err := conn.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []struct {
		name          string
		level, option int
		want          int
	}{
		{"SO_KEEPALIVE", syscall.SOL_SOCKET, syscall.SO_KEEPALIVE, 1},
		{"TCP_KEEPIDLE", syscall.IPPROTO_TCP, syscall.TCP_KEEPIDLE, 15},
		{"TCP_KEEPINTVL", syscall.IPPROTO_TCP, syscall.TCP_KEEPINTVL, 5},
		{"TCP_KEEPCNT", syscall.IPPROTO_TCP, syscall.TCP_KEEPCNT, 3},
		{"TCP_USER_TIMEOUT", syscall.IPPROTO_TCP, 0x12, 30_000},
	} {
		var got int
		var gerr error
		if err := raw.Control(func(fd uintptr) { got, gerr = syscall.GetsockoptInt(int(fd), o.level, o.option) }); err != nil || gerr != nil {
			t.Fatalf("%s: %v, %v", o.name, err, gerr)
		}
		if got != o.want {
			t.Errorf("%s = %d, want %d", o.name, got, o.want)
		}
	}
}
