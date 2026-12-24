package engine

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"sync"
)

// lruKey is what a store holds of a key: its SHA-256. A key is built of the request target and of header values, so its length is the
// caller's to choose, and a bound in entries would say nothing about the bytes the keys take (Q-BAS-595).
type lruKey [sha256.Size]byte

func keyOf(key string) lruKey { return sha256.Sum256([]byte(key)) }

// hex is the key as the shared store names the same record (hashKey).
func (k lruKey) hex() string { return hex.EncodeToString(k[:]) }

// lruCache is a least-recently-used map bounded by an entry count, a total cost, or both; a bound of 0 is
// no bound. It is the one eviction structure of the engine: the answers (R-BAS-020), the negative entries
// (R-BAS-024), the private document copies (R-BAS-023, bounded by bytes) and the small registries. It hashes the keys it is given
// and hands its callbacks the hash: no store holds a caller's string as its key.
type lruCache[V any] struct {
	mu       sync.Mutex
	maxItems int
	maxCost  int64
	cost     int64
	ll       *list.List
	items    map[lruKey]*list.Element
	onRemove func(key lruKey, v V)
}

type lruEntry[V any] struct {
	key  lruKey
	val  V
	cost int64
}

func newLRU[V any](maxItems int, maxCost int64, onRemove func(key lruKey, v V)) *lruCache[V] {
	return &lruCache[V]{maxItems: maxItems, maxCost: maxCost, ll: list.New(), items: map[lruKey]*list.Element{}, onRemove: onRemove}
}

// get returns the value and marks it as recently used.
func (c *lruCache[V]) get(key string) (V, bool) {
	k := keyOf(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		c.ll.MoveToFront(el)
		return el.Value.(*lruEntry[V]).val, true
	}
	var zero V
	return zero, false
}

// put stores a value and evicts from the cold end until the bounds hold. It reports false when the value
// alone exceeds the cost bound; nothing is stored then.
func (c *lruCache[V]) put(key string, v V, cost int64) bool {
	_, _, stored := c.swap(key, v, cost)
	return stored
}

// swap is put that returns the value it replaced, in one step: of concurrent swaps of one key one finds none.
func (c *lruCache[V]) swap(key string, v V, cost int64) (old V, had, stored bool) {
	k := keyOf(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[k]; ok {
		old, had = el.Value.(*lruEntry[V]).val, true
	}
	return old, had, c.putLocked(k, v, cost)
}

func (c *lruCache[V]) putLocked(k lruKey, v V, cost int64) bool {
	if c.maxCost > 0 && cost > c.maxCost {
		c.removeLocked(k)
		return false
	}
	if el, ok := c.items[k]; ok {
		e := el.Value.(*lruEntry[V])
		c.cost += cost - e.cost
		old := e.val
		e.val, e.cost = v, cost
		c.ll.MoveToFront(el)
		if c.onRemove != nil {
			c.onRemove(k, old)
		}
		c.shrink()
		return true
	}
	c.items[k] = c.ll.PushFront(&lruEntry[V]{key: k, val: v, cost: cost})
	c.cost += cost
	c.shrink()
	return true
}

func (c *lruCache[V]) shrink() {
	for c.ll.Len() > 1 && ((c.maxItems > 0 && c.ll.Len() > c.maxItems) || (c.maxCost > 0 && c.cost > c.maxCost)) {
		last := c.ll.Back()
		c.removeLocked(last.Value.(*lruEntry[V]).key)
	}
}

func (c *lruCache[V]) removeLocked(key lruKey) {
	el, ok := c.items[key]
	if !ok {
		return
	}
	e := el.Value.(*lruEntry[V])
	c.ll.Remove(el)
	delete(c.items, key)
	c.cost -= e.cost
	if c.onRemove != nil {
		c.onRemove(key, e.val)
	}
}

// remove deletes a key.
func (c *lruCache[V]) remove(key string) {
	k := keyOf(key)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(k)
}

// len is the number of entries.
func (c *lruCache[V]) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

// retain removes every entry for which keep is false.
func (c *lruCache[V]) retain(keep func(key lruKey, v V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.items {
		if !keep(key, el.Value.(*lruEntry[V]).val) {
			c.removeLocked(key)
		}
	}
}
