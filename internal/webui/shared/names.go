package shared

import (
	"context"
	"sync"
	"time"
)

// namesEvery is how often a replica reads the names of the store at most: a request for a name the last list lacks reads the list
// again only once it is this old, so distinct unknown names cost one list a second and no row read (H-544 narrowed). A name another
// replica publishes is found within it.
const namesEvery = time.Second

// nameSet is a replica's list of the names the store holds ("<locale>/<path>"), read whole and at most once per namesEvery, and only
// when a request asks for a name the list lacks.
type nameSet struct {
	now func() time.Time

	mu  sync.Mutex
	set map[string]struct{}
	at  time.Time
	// load serializes the reads of the list: concurrent misses wait for one read and find their answer in it.
	load sync.Mutex
}

// listed reports whether the store holds key, by the list. A name in the list is listed; one the list lacks is listed only if a read of
// the list, when the last one is older than namesEvery, finds it. read returns every name of the store.
func (n *nameSet) listed(ctx context.Context, key string, read func(context.Context) ([]string, error)) (bool, error) {
	if in, _ := n.lookup(key); in {
		return true, nil
	}
	n.load.Lock()
	defer n.load.Unlock()
	if in, fresh := n.lookup(key); in || fresh {
		return in, nil
	}
	names, err := read(ctx)
	if err != nil {
		return false, err
	}
	set := make(map[string]struct{}, len(names))
	for _, s := range names {
		set[s] = struct{}{}
	}
	n.mu.Lock()
	n.set, n.at = set, n.now()
	n.mu.Unlock()
	_, in := set[key]
	return in, nil
}

// lookup reports whether the list holds key and whether it is younger than namesEvery.
func (n *nameSet) lookup(key string) (in, fresh bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, in = n.set[key]
	return in, n.set != nil && n.now().Sub(n.at) < namesEvery
}
