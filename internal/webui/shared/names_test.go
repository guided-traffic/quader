package shared

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
)

// R-HA-020 (H-544 narrowed): requests for distinct unknown names cost one read of the list of names a second, and no row read each.
// 1,000 unknown names in one second read the list once, concurrent misses included; a known name needs no read; a name published
// after the list is found once the list is a second old; a failed read is the store's error and is not remembered. Microseconds.
func TestR_HA_020_UnknownNamesCostOneListASecond(t *testing.T) {
	at := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	n := nameSet{now: func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return at }}
	advance := func(d time.Duration) { clockMu.Lock(); at = at.Add(d); clockMu.Unlock() }
	var readMu sync.Mutex
	reads, names, fail := 0, []string{"en/main-ABCD1234.js"}, false
	read := func(context.Context) ([]string, error) {
		readMu.Lock()
		defer readMu.Unlock()
		reads++
		if fail {
			return nil, errors.New("the database is down")
		}
		return append([]string(nil), names...), nil
	}
	ctx := context.Background()

	var wg sync.WaitGroup
	for i := range 1000 {
		wg.Go(func() {
			if in, err := n.listed(ctx, "en/chunk-"+strconv.Itoa(10000000+i)+".js", read); in || err != nil {
				t.Errorf("an unknown name: %v %v", in, err)
			}
		})
	}
	wg.Wait()
	if reads != 1 {
		t.Fatalf("1,000 unknown names read the list %d times, want 1", reads)
	}
	if in, err := n.listed(ctx, "en/main-ABCD1234.js", read); !in || err != nil || reads != 1 {
		t.Fatalf("a known name: %v %v, %d reads", in, err, reads)
	}

	names = append(names, "de/chunk-NEWNEW00.js") // another replica publishes
	if in, _ := n.listed(ctx, "de/chunk-NEWNEW00.js", read); in || reads != 1 {
		t.Fatalf("within the second: %v, %d reads", in, reads)
	}
	advance(namesEvery)
	if in, _ := n.listed(ctx, "de/chunk-NEWNEW00.js", read); !in || reads != 2 {
		t.Fatalf("after the second: %v, %d reads", in, reads)
	}

	advance(namesEvery)
	fail = true
	if _, err := n.listed(ctx, "en/other-ZZZZZZZZ.js", read); err == nil {
		t.Fatal("a failed read of the list is no answer")
	}
	fail = false
	if in, err := n.listed(ctx, "en/other-ZZZZZZZZ.js", read); in || err != nil || reads != 4 {
		t.Fatalf("after a failed read the next request reads again: %v %v, %d reads", in, err, reads)
	}
}
