package cluster

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

// flightKeys returns n distinct keys of 64 hex digits, the form of a flight's key (kv.FlightKey.String).
func flightKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		keys[i] = hex.EncodeToString(sum[:])
	}
	return keys
}

// A burst of take-overs reaches the holder's process key by key, not as a coarse batch that pre-empts every background fetch of it
// (R-REPO-078 rule 1, R-ARCH-018, Q-ARCH-1299). A key is 67 bytes of JSON with its comma, so 14 fill one message of 960 bytes.
// Milliseconds; payloads of 64 hex digits.
func TestR_REPO_078_ABurstOfTakeOversIsSentKeyByKeyInSeveralMessages(t *testing.T) {
	t.Run("14, 15 and 40 keys are 1, 2 and 3 messages within the limit, none coarse", func(t *testing.T) {
		for _, c := range []struct{ keys, messages int }{{14, 1}, {15, 2}, {40, 3}} {
			keys := flightKeys(c.keys)
			bodies, err := encodeSignal(keys, false)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, body := range bodies {
				var m signalMessage
				if len(body) > signalBodyLimit || json.Unmarshal([]byte(body), &m) != nil || m.C {
					t.Fatalf("%d keys: message %q of %d bytes", c.keys, body, len(body))
				}
				got = append(got, m.P...)
			}
			if len(bodies) != c.messages || !slices.Equal(got, keys) {
				t.Fatalf("%d keys: %d messages carrying %d keys, want %d messages carrying all", c.keys, len(bodies), len(got), c.messages)
			}
		}
	})

	t.Run("another replica's subscriber receives every key of a burst in one window and no coarse signal", func(t *testing.T) {
		bus := newFakeBus()
		holder, _ := newTestSignals(t, bus, time.Hour)
		var (
			mu     sync.Mutex
			got    []string
			coarse bool
		)
		if _, err := holder.Subscribe(context.Background(), AreaFlightTakeover, func(p []string, c bool) {
			mu.Lock()
			got, coarse = append(got, p...), coarse || c
			mu.Unlock()
		}); err != nil {
			t.Fatal(err)
		}
		clients, _ := newTestSignals(t, bus, time.Hour)
		keys := flightKeys(41)
		for _, k := range keys { // the first leaves at once, the other 40 wait for the window
			clients.Publish(AreaFlightTakeover, k)
		}
		clients.flush(clients.areas[AreaFlightTakeover]) // the window's end
		// The bus counts a message before it delivers it, so the keys received say when the burst has arrived.
		waitFor(t, "every key of the burst", time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(got) >= len(keys)
		})
		if n := bus.count(); n != 4 {
			t.Fatalf("the burst left in %d messages, want 4", n)
		}
		mu.Lock()
		defer mu.Unlock()
		slices.Sort(got)
		want := slices.Sorted(slices.Values(keys))
		if coarse || !slices.Equal(got, want) {
			t.Fatalf("the holder received %d of %d keys, coarse %v", len(got), len(keys), coarse)
		}
	})
}
