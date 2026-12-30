// Package formats stands for the contract's names.
package formats

import (
	"context"
	"net/http"
)

// Request is a client's request.
type Request struct{}

// Exchange is one request to an upstream.
type Exchange struct{ Path string }

// RemoteFetcher is the host's service of a remote repository.
type RemoteFetcher interface {
	Exchange(ctx context.Context, rq *Request, x Exchange) (*http.Response, error)
}
