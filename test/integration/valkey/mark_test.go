//go:build integration

package valkey

import (
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_136_TheMainInstallationsClientMarksItsValkey: the main installation's client writes the mark
// quader:installation:v1 = main with an expiry of 24 h at its connection, whatever its key prefix, and writes it again at a
// probe after it was deleted. Deleting the mark on the shared stack is harmless: every main installation's client writes it
// again within its probe, and the Bastion's areas use a Valkey of their own.
func TestR_BAS_136_TheMainInstallationsClientMarksItsValkey(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	ctx := t.Context()
	const mark = "quader:installation:v1"
	c, err := cluster.NewValkey(ctx, stackConfig(t, 2*time.Second), "it"+randHex(3), "web", slog.New(slog.DiscardHandler),
		prometheus.NewRegistry(), cluster.WithKeyspaceID(randHex(8)), cluster.WithInstallationMark())
	if err != nil {
		t.Fatalf("NewValkey: %v", err)
	}
	t.Cleanup(c.Close)
	eventually(t, "the client becoming available", 15*time.Second, c.Available)
	admin := adminAt(t, v, c.Status().Primary)

	check := func(what string) {
		t.Helper()
		val, err := admin.Do(ctx, admin.B().Get().Key(mark).Build()).ToString()
		if err != nil || val != "main" {
			t.Fatalf("%s: GET %s = %q, %v; want main", what, mark, val, err)
		}
		ttl, err := admin.Do(ctx, admin.B().Pttl().Key(mark).Build()).AsInt64()
		if err != nil || ttl <= (24*time.Hour-time.Minute).Milliseconds() || ttl > (24*time.Hour).Milliseconds() {
			t.Fatalf("%s: PTTL %s = %d ms, %v; want about 24 h", what, mark, ttl, err)
		}
	}
	check("after the connection")

	if err := admin.Do(ctx, admin.B().Del().Key(mark).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the mark written again by a probe", 5*time.Second, func() bool {
		n, err := admin.Do(ctx, admin.B().Exists().Key(mark).Build()).AsInt64()
		return err == nil && n == 1
	})
	check("after a probe")
}
