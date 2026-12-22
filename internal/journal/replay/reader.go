// Package replay reads the revocation journal and applies the handlers the domains registered (R-HA-054 "Replay run",
// R-BAK-024).
package replay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
)

// Source is the journal on one connection: the connection's id, its store and the prefix below which the journal lies.
type Source struct {
	Connection string
	Store      journal.Store
	Prefix     string
}

// Reader is the [journal.Reader] over the journal of one or more connections (storage.md R-STOR-059).
//
// Whoever holds the runtime credential of a connection can write objects below its journal prefix, so nothing there is an entry
// until its signature holds ([journal.Authenticator], ha-and-helm.md Q-HA-588). Every other object is returned with the reason and
// never replayed. A forged object hides nothing: every version of a key and every connection is read on its own, so the signed entry
// under the same key is found where the bucket still has it (audit finding H2).
type Reader struct {
	auth    *journal.Authenticator
	sources []Source
	now     func() time.Time
}

var _ journal.Reader = (*Reader)(nil)

// NewReader builds a reader of the journal below blobPrefix of one store.
func NewReader(auth *journal.Authenticator, store journal.Store, blobPrefix string) *Reader {
	return ReaderOf(auth, Source{Connection: "default", Store: store, Prefix: blobPrefix})
}

// ReaderOf builds a reader of the journal of every source, merged by entry (storage.md R-STOR-059).
func ReaderOf(auth *journal.Authenticator, sources ...Source) *Reader {
	return &Reader{auth: auth, sources: sources, now: time.Now}
}

// Entries lists the days from since to now on every source that can be listed, reads every object of them and returns the entries
// that authenticate with at > since, sorted by at and id. An object that cannot be read or does not authenticate, and a source that
// cannot be listed, are returned in the second result and stop nothing as long as one source was listed. A journal of which no source
// can be listed is a journal that is not known at all, and the caller refuses the restore (R-BAK-020 check 8) or reports the failure.
func (r *Reader) Entries(ctx context.Context, since time.Time) ([]journal.Object, []journal.Unreadable, error) {
	var (
		f       = findings{byID: map[string][]*journal.Object{}, keys: map[string]bool{}, signers: map[string]bool{}}
		listed  int
		lastErr error
	)
	for _, src := range r.sources {
		keys, err := r.list(ctx, src, since)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			lastErr = err
			f.bad = append(f.bad, refused{Unreadable: journal.Unreadable{Key: src.Connection + ": " + journal.ListPrefix(src.Prefix), Reason: "the connection cannot be listed: " + err.Error()}})
			continue
		}
		listed++
		for _, key := range keys {
			if err := r.read(ctx, src, key, since, &f); err != nil {
				return nil, nil, err
			}
		}
	}
	if listed == 0 && len(r.sources) > 0 {
		return nil, nil, lastErr
	}
	return f.entries(since), f.unreadable(), nil
}

// list returns the keys of the days from since to a day after now on one source.
func (r *Reader) list(ctx context.Context, src Source, since time.Time) ([]string, error) {
	var keys []string
	// A day further than now is listed too: a key cannot name the future, but the clock of the writer may run ahead of this
	// one by a day boundary.
	for _, p := range journal.DayPrefixes(src.Prefix, since, r.now().Add(24*time.Hour)) {
		if err := src.Store.List(ctx, p, func(key string) error { keys = append(keys, key); return nil }); err != nil {
			return nil, fmt.Errorf("journal: listing %s on connection %s: %w", p, src.Connection, err)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

// read reads every content of one key of a source into f. Only a cancelled context is an error.
func (r *Reader) read(ctx context.Context, src Source, key string, since time.Time, f *findings) error {
	where := key
	if len(r.sources) > 1 {
		where = src.Connection + ": " + key
	}
	rel := strings.TrimPrefix(key, strings.TrimSuffix(journal.ListPrefix(src.Prefix), journal.Dir+"/"))
	id, ok := journal.ParseKey(src.Prefix, key)
	if !ok {
		f.bad = append(f.bad, refused{Unreadable: journal.Unreadable{Key: where, Reason: "the key is not a journal key"}})
		return nil
	}
	return contentsOf(ctx, src.Store, key, func(body []byte, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var o journal.Object
		if err != nil {
			err = fmt.Errorf("read: %w", err)
		} else if o, err = r.auth.Open(body); err == nil && journal.Key("", o) != rel {
			err = &journal.RefusedError{Refusal: journal.RefusedMisplaced, KeyID: o.KeyID}
		}
		if err == nil {
			f.add(o)
			return nil
		}
		u := journal.Unreadable{Key: where, Reason: err.Error()}
		var re *journal.RefusedError
		if errors.As(err, &re) {
			if journal.Older(rel, id, since) {
				return nil
			}
			u.Refusal, u.KeyID = re.Refusal, re.KeyID
		}
		f.bad = append(f.bad, refused{Unreadable: u, rel: rel})
		return nil
	})
}

// findings is what the sources hold.
type findings struct {
	byID map[string][]*journal.Object // the entries that authenticate, by ID: more than one only when they differ
	keys map[string]bool              // the keys, relative to a prefix, under which an entry was found
	// signers are the keys of the key ring that authenticated an object.
	signers map[string]bool
	bad     []refused
}

// refused is an object that is not replayed, with its key relative to the prefix.
type refused struct {
	journal.Unreadable
	rel string
}

// add records an entry. The same entry on another connection, in another version of the object, or signed again after the active key
// changed is one entry.
func (f *findings) add(o journal.Object) {
	f.keys[journal.Key("", o)], f.signers[o.KeyID] = true, true
	if !slices.ContainsFunc(f.byID[o.ID], func(p *journal.Object) bool { return p.Same(o) }) {
		f.byID[o.ID] = append(f.byID[o.ID], &o)
	}
}

// entries returns the entries newer than since, sorted by at and id. Quader signs one entry per ID, so signed entries of one ID that
// differ were written by somebody who holds the key ring: every one is replayed, because a handler only removes or narrows, and
// carries a warning.
func (f *findings) entries(since time.Time) []journal.Object {
	var out []journal.Object
	for _, same := range f.byID {
		for _, o := range same {
			if len(same) > 1 {
				o.Warning = fmt.Sprintf("%d signed entries with this ID differ, which only a holder of the key ring can write; every one is replayed", len(same))
			}
			if o.At.After(since) {
				out = append(out, *o)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Less(out[j]) })
	return out
}

// unreadable returns the objects that are not replayed. An object whose signature does not match a key that authenticated no object
// at all is a question of the key ring, not a forgery for certain ([journal.RefusedWrongKey]).
func (f *findings) unreadable() []journal.Unreadable {
	var out []journal.Unreadable
	for _, b := range f.bad {
		u := b.Unreadable
		if u.Refusal == journal.RefusedMismatch && !f.signers[u.KeyID] {
			e := journal.RefusedError{Refusal: journal.RefusedWrongKey, KeyID: u.KeyID}
			u.Refusal, u.Reason = e.Refusal, e.Error()
		}
		u.EntryFound = f.keys[b.rel]
		out = append(out, u)
	}
	return out
}

// contentsOf hands fn the contents to read for a key: every version when the store was listed with versions, else the one.
func contentsOf(ctx context.Context, store journal.Store, key string, fn func(body []byte, err error) error) error {
	if av, ok := store.(journal.AllVersions); ok {
		return av.GetAll(ctx, key, fn)
	}
	return fn(store.Get(ctx, key))
}
