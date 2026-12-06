package config

import (
	"strings"
	"testing"
)

func TestValkeyRules(t *testing.T) {
	load := func(file string) error {
		_, err := Load(Options{File: "/c.yaml", ReadFile: fakeFS(map[string]string{"/c.yaml": file}), Environ: servableEnv(), Command: CommandServe})
		return err
	}
	t.Run("R-ARCH-030 key_prefix must end in a colon", func(t *testing.T) {
		err := load("valkey:\n  key_prefix: \"quader\"\n")
		if err == nil || !strings.Contains(err.Error(), "valkey.key_prefix") {
			t.Fatalf("want an error naming valkey.key_prefix, got %v", err)
		}
		if err := load("valkey:\n  key_prefix: \"tenant-a:\"\n"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-HA-056 plaintext Sentinels need allow_insecure", func(t *testing.T) {
		err := load("valkey:\n  sentinel:\n    tls: false\n")
		if err == nil || !strings.Contains(err.Error(), "valkey.sentinel.tls") {
			t.Fatalf("want an error naming valkey.sentinel.tls, got %v", err)
		}
		if err := load("valkey:\n  allow_insecure: true\n  sentinel:\n    tls: false\n"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-HA-056 sentinel mode requires addresses and primary_name", func(t *testing.T) {
		_, err := Load(Options{ReadFile: fakeFS(nil), Environ: minimalEnv("QUADER_PROCESS_ROLE=web"), Command: CommandServe})
		if err == nil || !strings.Contains(err.Error(), "valkey.sentinel.addresses") || !strings.Contains(err.Error(), "valkey.sentinel.primary_name") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-HA-056 endpoint and standalone mode require address", func(t *testing.T) {
		for _, mode := range []string{"endpoint", "standalone"} {
			err := load("valkey:\n  mode: " + mode + "\n")
			if err == nil || !strings.Contains(err.Error(), "valkey.address is required in "+mode+" mode") {
				t.Fatalf("%s without address: %v", mode, err)
			}
			if err := load("valkey:\n  mode: " + mode + "\n  address: valkey.example.com:6379\n"); err != nil {
				t.Fatalf("%s with address: %v", mode, err)
			}
		}
		if err := load("valkey:\n  mode: cluster\n  address: valkey.example.com:6379\n"); err == nil || !strings.Contains(err.Error(), "valkey.mode") {
			t.Fatalf("mode cluster: %v", err)
		}
	})
	t.Run("R-HA-056 reconnect backoff is ordered", func(t *testing.T) {
		err := load("valkey:\n  reconnect:\n    initial_backoff: 10s\n    max_backoff: 1s\n")
		if err == nil || !strings.Contains(err.Error(), "valkey.reconnect.initial_backoff") {
			t.Fatalf("got %v", err)
		}
	})
}
