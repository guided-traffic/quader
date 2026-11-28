//go:build integration

package bastionshared

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/shared"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// bastionRule is the ACL rule of the Bastion's user in the stack (conf/users-bastion.acl) without its name and password.
func bastionRule(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../conf/users-bastion.acl")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) > 3 && f[0] == "user" && f[1] == "bastion" {
			var rule []string
			for _, w := range f[2:] {
				if !strings.HasPrefix(w, ">") {
					rule = append(rule, w)
				}
			}
			return rule
		}
	}
	t.Fatal("no user bastion in conf/users-bastion.acl")
	return nil
}

// TestR_BAS_136_ABastionGivenTheMainInstallationsValkeyRefusesItAndWritesNothing: a Bastion configured with the main
// installation's Valkey (its Sentinels and a user with the Bastion's rule, the mistake of a copied block of values) finds the
// mark, keeps its replica on its own state and leaves no key of its prefix. The user is temporary and removed at the end.
func TestR_BAS_136_ABastionGivenTheMainInstallationsValkeyRefusesItAndWritesNothing(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: v.Sentinels, Username: v.AdminUsername, Password: v.AdminPassword, TLSConfig: testenv.TLSConfig(t),
		DisableCache: true,
		Sentinel:     valkey.SentinelOption{MasterSet: v.PrimaryName, Password: v.SentinelPassword, TLSConfig: testenv.TLSConfig(t)},
	})
	if err != nil {
		t.Fatalf("admin client of the main installation's Valkey: %v", err)
	}
	t.Cleanup(admin.Close)
	// The mark as a main installation writes it (cluster.WithInstallationMark), so the case holds whichever main
	// installation's client ran on the stack before.
	if err := admin.Do(ctx, admin.B().Set().Key("quader:installation:v1").Value("main").Px(24*time.Hour).Build()).Error(); err != nil {
		t.Fatal(err)
	}
	user, pass := "bastion-it-"+randHex(4), randHex(16)
	setuser := append([]string{"ACL", "SETUSER", user, ">" + pass}, bastionRule(t)...)
	if err := admin.Do(ctx, admin.B().Arbitrary(setuser...).Build()).Error(); err != nil {
		t.Fatalf("ACL SETUSER: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Do(context.Background(), admin.B().Arbitrary("ACL", "DELUSER", user).Build()).Error(); err != nil {
			t.Errorf("ACL DELUSER %s: %v", user, err)
		}
	})

	prefix := "it-mark-" + randHex(4)
	section := config.BastionValkey{
		Mode:         "sentinel",
		KeyPrefix:    prefix,
		UsernameFile: writeFile(t, "username", user+"\n"),
		PasswordFile: writeFile(t, "password", pass+"\n"),
		Sentinel: config.BastionSentinel{
			Addresses: v.Sentinels, PrimaryName: v.PrimaryName, TLS: true, RefreshInterval: 5 * time.Second,
			PasswordFile: writeFile(t, "sentinel-password", v.SentinelPassword+"\n"),
		},
		TLS:                  config.BastionValkeyTLS{Mode: "verify-full", CAFile: v.CAFile},
		ConnectTimeout:       2 * time.Second,
		CommandTimeout:       500 * time.Millisecond,
		SentinelQueryTimeout: 300 * time.Millisecond,
		MaxConnLifetime:      30 * time.Minute,
		HealthCheckInterval:  500 * time.Millisecond,
		Reconnect:            config.ValkeyReconnect{InitialBackoff: 100 * time.Millisecond, MaxBackoff: time.Second},
		CircuitBreaker:       config.ValkeyBreaker{FailureThreshold: 5, OpenDuration: 2 * time.Second},
	}
	s := newSetup(t)
	m, err := metrics.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	st, closer, err := shared.Open(ctx, shared.Options{
		Valkey: section, Replicas: 2, Instance: "it-mark-0", Signer: s.signer, Metrics: m, Now: s.clk.now,
	})
	if err != nil {
		t.Fatalf("shared.Open: %v", err)
	}
	t.Cleanup(func() { _ = closer.Close() })
	if st.Shared() || st.Sharing() != shared.SharingRefused {
		t.Fatalf("shared %v, word %q; want not shared, %q", st.Shared(), st.Sharing(), shared.SharingRefused)
	}
	// The replica works on its own state: a block and a count hold here and reach no Valkey.
	if err := st.Blocks.Set(ctx, "198.51.100.7", time.Minute, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.Blocks.Blocked(ctx, "198.51.100.7"); !ok {
		t.Fatal("the block does not hold on the replica's own state")
	}
	if _, err := st.Limiter.Add(ctx, "bastion.refusals", "198.51.100.7", time.Minute); err != nil {
		t.Fatal(err)
	}
	var cursor uint64
	for {
		e, err := admin.Do(ctx, admin.B().Scan().Cursor(cursor).Match(config.BastionKeyspace+prefix+":*").Count(10000).Build()).AsScanEntry()
		if err != nil {
			t.Fatalf("SCAN: %v", err)
		}
		if len(e.Elements) != 0 {
			t.Fatalf("the Bastion wrote to the main installation's Valkey: %v", e.Elements)
		}
		if cursor = e.Cursor; cursor == 0 {
			break
		}
	}
}
