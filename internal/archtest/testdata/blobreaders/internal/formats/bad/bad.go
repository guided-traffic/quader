// Package bad sends exchanges in functions the test's list does not name.
package bad

import (
	"context"
	"net/http"

	"example.test/fix/internal/formats"
)

// Answer passes an upstream's answer on.
func Answer(ctx context.Context, r formats.RemoteFetcher) (*http.Response, error) {
	return r.Exchange(ctx, &formats.Request{}, formats.Exchange{Path: "a"})
}

// Listed is named in the test's list.
func Listed(ctx context.Context, r formats.RemoteFetcher) (*http.Response, error) {
	return r.Exchange(ctx, &formats.Request{}, formats.Exchange{Path: "a"})
}

// value takes the method as a value.
func value(r formats.RemoteFetcher) func(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
	return r.Exchange
}

var _ = value
