package repository

import (
	"context"
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/wellknown"
)

// CreatePlace waits for what the creation of a repository of a format and class needs beside the database, before its transaction opens
// (Q-REPO-234540): the place an Alpine or Hex repository's first key is made in. It returns the context the transaction runs under, which
// carries what was reserved, and what gives it back; a context that carries it already needs no second. give is never nil.
type CreatePlace func(ctx context.Context, class string) (held context.Context, give func(), err error)

// Hold is the wait of one write, over every repository it creates. The transaction runs under the context it returns, and give runs once
// the transaction has ended, on every way out. give is never nil.
type Hold func(ctx context.Context) (held context.Context, give func(), err error)

var createPlaces = struct {
	mu sync.RWMutex
	by map[string]CreatePlace
}{by: map[string]CreatePlace{}}

// RegisterCreatePlace registers the wait of a format, beside the hook that uses what it reserved ([RegisterCreateHook]) and under the same
// rules: the composition root registers it, at most once for a format, and a second registration panics.
func RegisterCreatePlace(format string, fn CreatePlace) {
	if fn == nil {
		panic(fmt.Sprintf("repository: nil create place for format %q", format))
	}
	createPlaces.mu.Lock()
	defer createPlaces.mu.Unlock()
	if _, dup := createPlaces.by[format]; dup {
		panic(fmt.Sprintf("repository: a create place is registered twice for format %q", format))
	}
	createPlaces.by[format] = fn
}

// resetCreatePlaces empties the registry; tests use it.
func resetCreatePlaces() {
	createPlaces.mu.Lock()
	createPlaces.by = map[string]CreatePlace{}
	createPlaces.mu.Unlock()
}

// created is a repository a write is about to create, as far as its place depends on it.
type created struct {
	format string
	class  Class
}

// hold waits for the places of the repositories, one after the other, and gives all back at once. A wait that fails gives back what was
// taken before it.
func hold(ctx context.Context, repos []created) (context.Context, func(), error) {
	var gives []func()
	held := ctx
	give := func() {
		for _, g := range gives {
			g()
		}
		gives = nil
	}
	for _, r := range repos {
		createPlaces.mu.RLock()
		fn := createPlaces.by[r.format]
		createPlaces.mu.RUnlock()
		if fn == nil {
			continue
		}
		next, g, err := fn(held, string(r.class))
		if err != nil {
			give()
			return ctx, func() {}, err
		}
		held, gives = next, append(gives, g)
	}
	return held, give, nil
}

// createdBy reads the repository a body asks for. A body that does not decode creates none: its refusal is the write's.
func createdBy(out []created, body []byte) []created {
	d, err := DecodeDocument(body)
	if err != nil {
		return out
	}
	return append(out, created{format: d.Format, class: d.Class})
}

// HoldCreate is the wait of [Service.CreateTx] with the body.
func HoldCreate(body []byte) Hold {
	return func(ctx context.Context) (context.Context, func(), error) { return hold(ctx, createdBy(nil, body)) }
}

// HoldBatchCreate is the wait of [Service.BatchCreateTx] with the entries.
func HoldBatchCreate(entries []BatchCreate) Hold {
	return func(ctx context.Context) (context.Context, func(), error) {
		var repos []created
		for _, en := range entries {
			if en.Err == nil {
				repos = createdBy(repos, en.Body)
			}
		}
		return hold(ctx, repos)
	}
}

// HoldQuickSetup is the wait of [Service.QuickSetupTx] for a set of the format.
func HoldQuickSetup(format string) Hold {
	return func(ctx context.Context) (context.Context, func(), error) {
		repos := make([]created, len(quickParts))
		for i, p := range quickParts {
			repos[i] = created{format: format, class: p.class}
		}
		return hold(ctx, repos)
	}
}

// HoldDeclared is the wait of a reconcile of the project upstream with the declarations, which may create each of them ([Service.UpstreamStore]).
func HoldDeclared(decls []wellknown.Declaration) Hold {
	return func(ctx context.Context) (context.Context, func(), error) {
		repos := make([]created, len(decls))
		for i, d := range decls {
			repos[i] = created{format: string(d.Format), class: Remote}
			if d.Local() {
				repos[i].class = Local
			}
		}
		return hold(ctx, repos)
	}
}
