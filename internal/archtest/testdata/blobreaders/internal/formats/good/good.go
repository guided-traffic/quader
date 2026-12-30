// Package good exchanges a token, which asks no upstream of a remote.
package good

import "context"

type tokens interface {
	Exchange(ctx context.Context, token string) (string, error)
}

// Token exchanges one.
func Token(ctx context.Context, t tokens) (string, error) { return t.Exchange(ctx, "a") }
