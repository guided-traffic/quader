package config

import "testing"

// TestR_STOR_118_TheStagedFillsOfAReplicaHaveABoundAndACallersShare: proxy.staged_fills defaults to 1 TiB per replica with a quarter
// of it per caller, 256 GiB, which holds the largest fill 10,000 parts of the default part size stage (156.25 GiB); the share is exact
// for a bound that does not divide by 100; a bound below 1 MiB and a share of 0 or above 100 % are refused naming the key.
func TestR_STOR_118_TheStagedFillsOfAReplicaHaveABoundAndACallersShare(t *testing.T) {
	s := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config.Proxy.StagedFills
	if s.MaxBytes != 1*TiB || s.MaxCallerPercent != 25 || s.Share() != 256*int64(GiB) {
		t.Fatalf("staged_fills = %+v, share %d", s, s.Share())
	}
	if odd := (ProxyStagedFills{MaxBytes: 1001, MaxCallerPercent: 25}); odd.Share() != 250 {
		t.Errorf("a quarter of 1001 bytes = %d, want 250", odd.Share())
	}
	for _, c := range []struct {
		name, yaml, key string
		bad             bool
	}{
		{"the smallest bound", "proxy:\n  staged_fills:\n    max_bytes: 1MiB\n", "proxy.staged_fills.max_bytes", false},
		{"a bound below 1 MiB", "proxy:\n  staged_fills:\n    max_bytes: 1KiB\n", "proxy.staged_fills.max_bytes", true},
		{"a share of 0", "proxy:\n  staged_fills:\n    max_caller_percent: 0\n", "proxy.staged_fills.max_caller_percent", true},
		{"a share of the whole bound", "proxy:\n  staged_fills:\n    max_caller_percent: 100\n", "proxy.staged_fills.max_caller_percent", false},
		{"a share above the whole bound", "proxy:\n  staged_fills:\n    max_caller_percent: 101\n", "proxy.staged_fills.max_caller_percent", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadM2(t, c.yaml)
			if got := hasIssue(err, c.key); got != c.bad || (!c.bad && err != nil) {
				t.Fatalf("issue on %s = %v, want %v (%v)", c.key, got, c.bad, err)
			}
		})
	}
}
