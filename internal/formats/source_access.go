package formats

import (
	"context"
	"net/url"
)

// SourceAccess is what an upstream request of a remote needs beside the request itself when it fetches a source the upstream's document
// named on another host (formats/terraform.md R-TF-017: a module's location over SSH, in S3 or Google Cloud Storage, over HTTP, or with
// a credential of its own). A format puts it on the context of the request [RemoteAdapter.UpstreamRequest] returns; the host hands it to
// the remote's client, which never sends any of it to a host the request does not name. The zero value asks for nothing.
type SourceAccess struct {
	// Cleartext lets the request go over HTTP without TLS although the upstream is reached over HTTPS: the upstream named the source so.
	// A redirect from HTTPS to HTTP stays refused, and no credential goes over it.
	Cleartext bool
	// Basic is the location's own user information: sent as Basic credentials to the request's host on its first hop, in place of the
	// remote's credential, and to nothing else.
	Basic *url.Userinfo
	// SSHKey is the location's own private key of an ssh:// request, used in place of the remote's key.
	SSHKey []byte
	// Sign names the remote's key that signs the request: "s3" (the AWS key of remote.sources.s3, with Region) or "gcs" (a token of the
	// service account of remote.sources.gcs). The client signs only a request to that store's hosts or to an extra host with
	// sendCredentials, and sends it anonymous otherwise.
	Sign string
	// Region is the AWS region an "s3" request is signed for.
	Region string
	// AWS is the location's own AWS key, which signs an "s3" request in place of the remote's.
	AWS AWSKey
	// Note is the format's own: the host carries it to the answer and hands it back on the context of the answer's request in
	// [RemoteAdapter.AcceptResponse] ([SourceAccessOf]); it is never sent.
	Note string
}

// AWSKey is an AWS access key.
type AWSKey struct{ ID, Secret, Token string }

// The values of [SourceAccess.Sign].
const (
	SignS3  = "s3"
	SignGCS = "gcs"
)

type sourceAccessKey struct{}

// WithSourceAccess returns ctx carrying a for the upstream request made with it.
func WithSourceAccess(ctx context.Context, a SourceAccess) context.Context {
	return context.WithValue(ctx, sourceAccessKey{}, a)
}

// SourceAccessOf is the access of WithSourceAccess; false when ctx carries none.
func SourceAccessOf(ctx context.Context) (SourceAccess, bool) {
	a, ok := ctx.Value(sourceAccessKey{}).(SourceAccess)
	return a, ok
}
