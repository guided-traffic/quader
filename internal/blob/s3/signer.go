package s3

import (
	"context"
	"crypto/subtle"
	"net/http"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// rotatingSigner signs with the SDK's Signature Version 4 signer and starts a new one whenever the secret key changes. The SDK's
// signer derives its signing key once per access key ID and UTC day, so by itself it would go on signing with the secret key that
// was replaced under the same access key ID, until the day ends or the process restarts (R-STOR-031).
type rotatingSigner struct {
	opts func(*v4.SignerOptions)

	mu     sync.Mutex
	secret string
	signer *v4.Signer
}

var (
	_ awss3.HTTPSignerV4    = (*rotatingSigner)(nil)
	_ awss3.HTTPPresignerV4 = (*rotatingSigner)(nil)
	_ sts.HTTPSignerV4      = (*rotatingSigner)(nil)
)

// newS3Signer signs as the S3 client's own signer does: the path of an object is not escaped a second time.
func newS3Signer() *rotatingSigner {
	return &rotatingSigner{opts: func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true }}
}

// newSTSSigner signs as the STS client's own signer does.
func newSTSSigner() *rotatingSigner { return &rotatingSigner{opts: func(*v4.SignerOptions) {}} }

// of returns the signer of a secret key.
func (s *rotatingSigner) of(secret string) *v4.Signer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.signer == nil || subtle.ConstantTimeCompare([]byte(s.secret), []byte(secret)) != 1 {
		s.secret, s.signer = secret, v4.NewSigner(s.opts)
	}
	return s.signer
}

// SignHTTP signs a request's headers.
func (s *rotatingSigner) SignHTTP(ctx context.Context, creds aws.Credentials, r *http.Request, payloadHash, service, region string, at time.Time, opts ...func(*v4.SignerOptions)) error {
	return s.of(creds.SecretAccessKey).SignHTTP(ctx, creds, r, payloadHash, service, region, at, opts...)
}

// PresignHTTP signs a request's address, for a link.
func (s *rotatingSigner) PresignHTTP(ctx context.Context, creds aws.Credentials, r *http.Request, payloadHash, service, region string, at time.Time, opts ...func(*v4.SignerOptions)) (string, http.Header, error) {
	return s.of(creds.SecretAccessKey).PresignHTTP(ctx, creds, r, payloadHash, service, region, at, opts...)
}
