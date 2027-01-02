package s3

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
)

// Client is the object.Store of one bucket.
type Client struct {
	API         *awss3.Client
	presign     *awss3.PresignClient
	http        *http.Client
	Bucket      string
	Config      config.StorageS3
	IdleTimeout time.Duration
	// copyAPI is the client of the requests that have no body and whose answer comes when the store has finished the work:
	// CopyObject, UploadPartCopy and the completion of a multipart upload. Its HTTP client has no response-header timeout,
	// because the store answers a server-side copy only when it is done; the callers bound these requests by a deadline
	// derived from the object size instead. Nil when the client was built from a bare HTTP client; api is used then.
	copyAPI *awss3.Client
	// singleCopyMax and copyStep replace the limits of a server-side copy when set; a test sets them to reach the multipart
	// copy with a small object.
	singleCopyMax, copyStep int64
}

// LongAPI is the client of the body-less, long-running requests.
func (c *Client) LongAPI() *awss3.Client {
	if c.copyAPI != nil {
		return c.copyAPI
	}
	return c.API
}

var _ object.Store = (*Client)(nil)

// NewFromFactory builds a client whose HTTP goes through the outbound factory
// with the purpose objectstore and the timeouts of cfg.HTTP (storage.object_store.http for a connection).
//
// cfg.CAFile (a connection's ca_file), when set, is the object store's whole trust store: the
// client verifies the endpoint against that bundle only, not against the system
// roots or proxy.outbound.tls.ca_files, and the factory re-reads the file
// without a restart (R-ARCH-035, R-STOR-030). A bundle that does not load at
// start is a configuration error.
//
// The TLS handshake's and the idle connections' bounds are the factory's.
// The proxy's credential, proxy_credentials_file, is read again at use and sent
// to the proxy alone (R-STOR-034).
func NewFromFactory(ctx context.Context, cfg config.StorageS3, f *outbound.Factory, opts ...Option) (*Client, error) {
	hc, err := factoryClient(cfg, f)
	if err != nil {
		return nil, err
	}
	c, err := New(ctx, cfg, hc, opts...)
	if err != nil {
		return nil, err
	}
	noHeaderWait := cfg
	noHeaderWait.HTTP.ResponseHeaderTimeout = 0
	hc2, err := factoryClient(noHeaderWait, f)
	if err != nil {
		return nil, err
	}
	awsCfg, err := awsConfig(ctx, c.Config, hc2, discard())
	if err != nil {
		return nil, err
	}
	// one credential provider per client: the copy requests sign with the credentials the main client resolved and cached
	awsCfg.Credentials = c.API.Options().Credentials
	c.copyAPI = newAPI(awsCfg, c.Config)
	return c, nil
}

// factoryClient builds the HTTP client of an object-store section through the factory.
func factoryClient(cfg config.StorageS3, f *outbound.Factory) (*http.Client, error) {
	var opts []outbound.ClientOption
	if cfg.CAFile != "" {
		trust, err := f.TrustStore(outbound.PurposeObjectStore, cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cfg.Setting("ca_file"), err)
		}
		opts = append(opts, outbound.WithRootCAs(trust))
	}
	if cfg.HTTP.ProxyCredentialsFile != "" && cfg.HTTP.ProxyURL == "" {
		return nil, fmt.Errorf("%s needs %s: the credential is for the proxy named there, not for one of the environment", cfg.HTTPSetting("proxy_credentials_file"), cfg.HTTPSetting("proxy_url"))
	}
	opts = append(opts,
		outbound.WithConnectTimeout(cfg.HTTP.DialTimeout),
		outbound.WithResponseHeaderTimeout(cfg.HTTP.ResponseHeaderTimeout),
		outbound.WithStreamReceiveWindow(int(cfg.HTTP.ReceiveWindow)),
	)
	if cfg.HTTP.ProxyURL != "" {
		u, err := url.Parse(cfg.HTTP.ProxyURL)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cfg.HTTPSetting("proxy_url"), err)
		}
		var bypass []string
		for _, h := range strings.Split(cfg.HTTP.NoProxy, ",") {
			if h = strings.TrimSpace(h); h != "" {
				bypass = append(bypass, h)
			}
		}
		p := outbound.Proxy{URL: u, Bypass: bypass}
		if f := cfg.HTTP.ProxyCredentialsFile; f != "" {
			p.Credential = newProxyCredentials(f).get
		}
		opts = append(opts, outbound.WithProxy(p))
	}
	return f.Client(outbound.PurposeObjectStore, opts...), nil
}

// Option configures a Client.
type Option func(*options)

type options struct{ log *slog.Logger }

// discard returns the logger of a client built without WithLogger.
func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

// WithLogger sets the logger of the client's one line about its credentials: with credentials_source default, the
// provider the SDK's chain resolved, logged once at the first request (R-STOR-031).
func WithLogger(l *slog.Logger) Option { return func(o *options) { o.log = l } }

// New builds a client that sends its requests with hc, which must come from
// internal/outbound.
func New(ctx context.Context, cfg config.StorageS3, hc *http.Client, opts ...Option) (*Client, error) {
	o := options{log: discard()}
	for _, opt := range opts {
		opt(&o)
	}
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%s is required", cfg.Setting("bucket"))
	}
	// An endpoint without a scheme is a host and means https:// (R-STOR-030).
	cfg.Endpoint = config.NormalizeEndpoint(cfg.Endpoint)
	if err := checkEndpoint(cfg); err != nil {
		return nil, err
	}
	awsCfg, err := awsConfig(ctx, cfg, hc, o.log)
	if err != nil {
		return nil, err
	}
	api := newAPI(awsCfg, cfg)
	// a link is signed against the connection's own endpoint; the public address a link names is stage 3's (R-STOR-074)
	presign := awss3.NewPresignClient(api, func(o *awss3.PresignOptions) { o.Presigner = newS3Signer() })
	c := &Client{API: api, presign: presign, http: hc, Bucket: cfg.Bucket, Config: cfg, IdleTimeout: cfg.HTTP.IdleTransferTimeout}
	return c, nil
}

// newAPI is the SDK's client of a configuration, with a signer that follows a replaced secret key.
func newAPI(ac aws.Config, cfg config.StorageS3) *awss3.Client {
	return awss3.NewFromConfig(ac, func(o *awss3.Options) {
		o.HTTPSignerV4 = newS3Signer()
		o.UsePathStyle = cfg.ForcePathStyle
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
	})
}

// HTTPClient returns the HTTP client the object store is reached with: the same
// trust store (the connection's ca_file or the factory's), proxy and timeouts. A caller
// that fetches a presigned URL itself, such as the conformance check of
// R-STOR-035, uses it, so the fetch verifies the store the way the client does.
func (c *Client) HTTPClient() *http.Client { return c.http }

// checkEndpoint applies R-STOR-030: an absolute https URL, http only when
// allowed.
func checkEndpoint(cfg config.StorageS3) error {
	if cfg.Endpoint == "" {
		return nil
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s %q is not an absolute URL", cfg.Setting("endpoint"), cfg.Endpoint)
	}
	if u.Scheme == "http" && !cfg.AllowInsecureEndpoint {
		return fmt.Errorf("%s uses http: set allow_insecure_endpoint: true beside it to allow it", cfg.Setting("endpoint"))
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%s %q must be an https URL", cfg.Setting("endpoint"), cfg.Endpoint)
	}
	return nil
}

func retryer(cfg config.StorageS3Retry) func() aws.Retryer {
	return func() aws.Retryer {
		return retry.NewStandard(func(o *retry.StandardOptions) {
			o.MaxAttempts = cfg.MaxAttempts
			o.MaxBackoff = cfg.MaxBackoff
			// before the SDK's own rules, which repeat every InternalError: a full disk answers the next attempt the same way
			o.Retryables = append([]retry.IsErrorRetryable{retry.IsErrorRetryableFunc(func(err error) aws.Ternary {
				if diskFull(err) {
					return aws.FalseTernary
				}
				return aws.UnknownTernary
			})}, o.Retryables...)
		})
	}
}

func b64(b []byte) *string { return aws.String(base64.StdEncoding.EncodeToString(b)) }

// sse applies the server-side encryption of the client (a connection's sse_mode) to a write.
type SSE struct {
	Mode   types.ServerSideEncryption
	Key    *string
	Bucket *bool
}

func (c *Client) SSE() SSE {
	switch c.Config.SSE.Mode {
	case "s3":
		return SSE{Mode: types.ServerSideEncryptionAes256}
	case "kms":
		return SSE{Mode: types.ServerSideEncryptionAwsKms, Key: aws.String(c.Config.SSE.KMSKeyID), Bucket: aws.Bool(c.Config.SSE.BucketKey)}
	}
	return SSE{}
}

// call runs an upload under the stall detector.
func (c *Client) Watch(ctx context.Context) (context.Context, *Idle, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	w := NewIdle(c.IdleTimeout, cancel)
	return ctx, w, func() { w.stop(); cancel() }
}

// Put implements object.Store.
func (c *Client) Put(ctx context.Context, key string, rs io.ReadSeeker, size int64, sum object.Checksum, md object.Metadata) error {
	ctx, w, done := c.Watch(ctx)
	defer done()
	w.Touch()
	s := c.SSE()
	in := &awss3.PutObjectInput{
		Bucket: &c.Bucket, Key: &key, Body: &Seeker{RS: rs, W: w}, ContentLength: aws.Int64(size),
		ContentType: aws.String("application/octet-stream"), StorageClass: types.StorageClass(c.Config.StorageClass),
		ServerSideEncryption: s.Mode, SSEKMSKeyId: s.Key, BucketKeyEnabled: s.Bucket, Metadata: md,
	}
	switch sum.Algorithm {
	case "sha256":
		in.ChecksumSHA256 = b64(sum.Value)
	case "md5":
		in.ContentMD5 = b64(sum.Value)
	}
	_, err := c.API.PutObject(ctx, in)
	if serr := w.Stalled("PutObject", key); serr != nil {
		return serr
	}
	return MapError(ctx, "PutObject", key, err)
}

// CreateMultipart implements object.Store.
func (c *Client) CreateMultipart(ctx context.Context, key, algorithm string, md object.Metadata) (string, error) {
	s := c.SSE()
	in := &awss3.CreateMultipartUploadInput{
		Bucket: &c.Bucket, Key: &key, ContentType: aws.String("application/octet-stream"),
		StorageClass:         types.StorageClass(c.Config.StorageClass),
		ServerSideEncryption: s.Mode, SSEKMSKeyId: s.Key, BucketKeyEnabled: s.Bucket, Metadata: md,
	}
	if algorithm == "sha256" {
		in.ChecksumAlgorithm = types.ChecksumAlgorithmSha256
	}
	out, err := c.API.CreateMultipartUpload(ctx, in)
	if err != nil {
		return "", MapError(ctx, "CreateMultipartUpload", key, err)
	}
	return aws.ToString(out.UploadId), nil
}

// UploadPart implements object.Store.
func (c *Client) UploadPart(ctx context.Context, key, uploadID string, number int, rs io.ReadSeeker, size int64, sum object.Checksum) (object.Part, error) {
	ctx, w, done := c.Watch(ctx)
	defer done()
	w.Touch()
	in := &awss3.UploadPartInput{
		Bucket: &c.Bucket, Key: &key, UploadId: &uploadID, PartNumber: aws.Int32(int32(number)), //nolint:gosec // at most 10,000
		Body: &Seeker{RS: rs, W: w}, ContentLength: aws.Int64(size),
	}
	switch sum.Algorithm {
	case "sha256":
		in.ChecksumSHA256 = b64(sum.Value)
		in.ChecksumAlgorithm = types.ChecksumAlgorithmSha256
	case "md5":
		in.ContentMD5 = b64(sum.Value)
	}
	out, err := c.API.UploadPart(ctx, in)
	if serr := w.Stalled("UploadPart", key); serr != nil {
		return object.Part{}, serr
	}
	if err != nil {
		return object.Part{}, MapError(ctx, "UploadPart", key, err)
	}
	return object.Part{Number: number, ETag: aws.ToString(out.ETag), Size: size, Checksum: sum}, nil
}

// CompleteMultipart implements object.Store.
func (c *Client) CompleteMultipart(ctx context.Context, key, uploadID string, parts []object.Part) error {
	cp := make([]types.CompletedPart, len(parts))
	for i, p := range parts {
		cp[i] = types.CompletedPart{ETag: aws.String(p.ETag), PartNumber: aws.Int32(int32(p.Number))} //nolint:gosec // at most 10,000
		if p.Checksum.Algorithm == "sha256" {
			cp[i].ChecksumSHA256 = b64(p.Checksum.Value)
		}
	}
	// The store answers when it has assembled the object, which takes longer the larger the object is, so the request has no
	// response-header timeout; a deadline derived from the size bounds it instead.
	var total int64
	for _, p := range parts {
		total += p.Size
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute+time.Duration(total/(64<<20))*time.Second)
	defer cancel()
	_, err := c.LongAPI().CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket: &c.Bucket, Key: &key, UploadId: &uploadID,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: cp},
	})
	return MapError(ctx, "CompleteMultipartUpload", key, err)
}

// AbortMultipart implements object.Store.
func (c *Client) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := c.API.AbortMultipartUpload(ctx, &awss3.AbortMultipartUploadInput{Bucket: &c.Bucket, Key: &key, UploadId: &uploadID})
	var se *object.StoreError
	if err = MapError(ctx, "AbortMultipartUpload", key, err); errors.As(err, &se) && se.Code == "NoSuchUpload" {
		return nil // already gone
	}
	return err
}

// SizeOf is the size a response announced; a response without Content-Length
// has an unknown size (-1), not an empty object.
func SizeOf(contentLength *int64) int64 {
	if contentLength == nil {
		return -1
	}
	return *contentLength
}

// Head implements object.Store.
func (c *Client) Head(ctx context.Context, key string) (object.Info, error) {
	out, err := c.API.HeadObject(ctx, &awss3.HeadObjectInput{Bucket: &c.Bucket, Key: &key})
	if err != nil {
		return object.Info{}, MapError(ctx, "HeadObject", key, err)
	}
	return object.Info{
		Key: key, Size: SizeOf(out.ContentLength), ETag: aws.ToString(out.ETag), LastModified: aws.ToTime(out.LastModified), Metadata: LowerKeys(out.Metadata),
		SSE: string(out.ServerSideEncryption), SSEKMSKeyID: aws.ToString(out.SSEKMSKeyId),
	}, nil
}

// Get implements object.Store.
func (c *Client) Get(ctx context.Context, key string, rng *object.ByteRange) (io.ReadCloser, object.Info, error) {
	rctx, cancel := context.WithCancel(ctx)
	in := &awss3.GetObjectInput{Bucket: &c.Bucket, Key: &key}
	if rng != nil {
		if rng.Length < 0 {
			in.Range = aws.String("bytes=" + strconv.FormatInt(rng.Offset, 10) + "-")
		} else {
			in.Range = aws.String("bytes=" + strconv.FormatInt(rng.Offset, 10) + "-" + strconv.FormatInt(rng.Offset+rng.Length-1, 10))
		}
	}
	out, err := c.API.GetObject(rctx, in)
	if err != nil {
		cancel()
		return nil, object.Info{}, MapError(ctx, "GetObject", key, err)
	}
	info := object.Info{
		Key: key, Size: -1, ETag: aws.ToString(out.ETag), LastModified: aws.ToTime(out.LastModified), Metadata: LowerKeys(out.Metadata),
		SSE: string(out.ServerSideEncryption), SSEKMSKeyID: aws.ToString(out.SSEKMSKeyId),
	}
	if rng == nil {
		info.Size = SizeOf(out.ContentLength)
	} else if cr := aws.ToString(out.ContentRange); cr != "" {
		if i := strings.LastIndexByte(cr, '/'); i >= 0 {
			if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil {
				info.Size = n
			}
		}
	}
	w := NewIdle(c.IdleTimeout, cancel)
	return &Body{ReadCloser: out.Body, W: w, Cancel: cancel, Op: "GetObject", Key: key}, info, nil
}

// Delete implements object.Store.
func (c *Client) Delete(ctx context.Context, key string) error {
	_, err := c.API.DeleteObject(ctx, &awss3.DeleteObjectInput{Bucket: &c.Bucket, Key: &key})
	if err = MapError(ctx, "DeleteObject", key, err); errors.Is(err, object.ErrNotFound) {
		return nil
	}
	return err
}

// DeleteMany implements object.Store.
func (c *Client) DeleteMany(ctx context.Context, keys []string) ([]object.DeleteFailure, error) {
	ids := make([]types.ObjectIdentifier, len(keys))
	for i := range keys {
		ids[i] = types.ObjectIdentifier{Key: &keys[i]}
	}
	out, err := c.API.DeleteObjects(ctx, &awss3.DeleteObjectsInput{
		Bucket: &c.Bucket, Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)},
	})
	if err != nil {
		return nil, MapError(ctx, "DeleteObjects", "", err)
	}
	var failed []object.DeleteFailure
	for _, e := range out.Errors {
		if aws.ToString(e.Code) == "NoSuchKey" {
			continue
		}
		code := aws.ToString(e.Code)
		failed = append(failed, object.DeleteFailure{Key: aws.ToString(e.Key), Code: code, Kind: codeKind(code)})
	}
	return failed, nil
}

// List implements object.Store.
func (c *Client) List(ctx context.Context, prefix string, opts object.ListOptions) (object.ListPage, error) {
	in := &awss3.ListObjectsV2Input{Bucket: &c.Bucket, Prefix: &prefix}
	if opts.Delimiter != "" {
		in.Delimiter = &opts.Delimiter
	}
	if opts.StartAfter != "" {
		in.StartAfter = &opts.StartAfter
	}
	if opts.Token != "" {
		in.ContinuationToken = &opts.Token
	}
	if opts.Max > 0 {
		in.MaxKeys = aws.Int32(int32(opts.Max)) //nolint:gosec // bounded by the caller
	}
	out, err := c.API.ListObjectsV2(ctx, in)
	if err != nil {
		return object.ListPage{}, MapError(ctx, "ListObjectsV2", prefix, err)
	}
	page := object.ListPage{Next: aws.ToString(out.NextContinuationToken)}
	for _, o := range out.Contents {
		page.Objects = append(page.Objects, object.Info{Key: aws.ToString(o.Key), Size: aws.ToInt64(o.Size), ETag: aws.ToString(o.ETag), LastModified: aws.ToTime(o.LastModified)})
	}
	for _, p := range out.CommonPrefixes {
		page.Prefixes = append(page.Prefixes, aws.ToString(p.Prefix))
	}
	if !aws.ToBool(out.IsTruncated) {
		page.Next = ""
	}
	return page, nil
}

// ListMultipart implements object.Store.
func (c *Client) ListMultipart(ctx context.Context, prefix string) ([]object.MultipartUpload, error) {
	var (
		out       []object.MultipartUpload
		keyMarker *string
		idMarker  *string
	)
	for {
		page, err := c.API.ListMultipartUploads(ctx, &awss3.ListMultipartUploadsInput{
			Bucket: &c.Bucket, Prefix: &prefix, KeyMarker: keyMarker, UploadIdMarker: idMarker,
		})
		if err != nil {
			return nil, MapError(ctx, "ListMultipartUploads", prefix, err)
		}
		for _, u := range page.Uploads {
			out = append(out, object.MultipartUpload{Key: aws.ToString(u.Key), UploadID: aws.ToString(u.UploadId), Initiated: aws.ToTime(u.Initiated)})
		}
		if !aws.ToBool(page.IsTruncated) {
			return out, nil
		}
		keyMarker, idMarker = page.NextKeyMarker, page.NextUploadIdMarker
	}
}

// Presign implements object.Store (R-STOR-072): the query parameters of Signature Version 4 for GET of the key, signed by
// the connection's runtime credential, with the overrides of o in the signed query, against o.Address when it is set and the
// connection's endpoint otherwise. The credential is retrieved once and signs with the expiry it was read with, so the link's
// expiry and its signature agree; a temporary credential bounds the life (object.LinkLife).
func (c *Client) Presign(ctx context.Context, key string, o object.PresignOptions) (object.Link, error) {
	provider := c.API.Options().Credentials
	if provider == nil {
		return object.Link{}, &object.StoreError{Op: "PresignGetObject", Key: key, Kind: object.KindConfig, Err: errors.New("the connection has no credential to sign with")}
	}
	creds, err := provider.Retrieve(ctx)
	if err != nil {
		return object.Link{}, MapError(ctx, "PresignGetObject", key, err)
	}
	now := time.Now()
	var expires time.Time
	if creds.CanExpire {
		expires = creds.Expires
	}
	life, err := object.LinkLife(now, o.Life, expires)
	if err != nil {
		return object.Link{}, err
	}
	in := &awss3.GetObjectInput{Bucket: &c.Bucket, Key: &key}
	if o.ContentType != "" {
		in.ResponseContentType = aws.String(o.ContentType)
	}
	if o.ContentDisposition != "" {
		in.ResponseContentDisposition = aws.String(o.ContentDisposition)
	}
	if o.CacheControl != "" {
		in.ResponseCacheControl = aws.String(o.CacheControl)
	}
	r, err := c.presign.PresignGetObject(ctx, in, func(po *awss3.PresignOptions) {
		po.Expires = life
		po.ClientOptions = append(po.ClientOptions, func(so *awss3.Options) {
			so.Credentials = aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return creds, nil })
			if o.Address != "" {
				so.BaseEndpoint = aws.String(o.Address)
			}
		})
	})
	if err != nil {
		return object.Link{}, MapError(ctx, "PresignGetObject", key, err)
	}
	return object.Link{URL: r.URL, ExpiresAt: now.Add(life)}, nil
}

// LowerKeys is the metadata of an answer with lower-case keys, nil when it has none (R-STOR-062): HTTP headers are not case
// sensitive, and Quader writes its keys in lower case.
func LowerKeys(md map[string]string) object.Metadata {
	if len(md) == 0 {
		return nil
	}
	out := make(object.Metadata, len(md))
	for k, v := range md {
		out[strings.ToLower(k)] = v
	}
	return out
}
