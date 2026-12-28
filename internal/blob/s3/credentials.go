package s3

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	quader "github.com/guided-traffic/quader/internal/config"
)

// fileReread is how long static credentials are served from memory before the
// files are read again, so that a rotated Secret applies without a restart
// (R-STOR-031) and a request does not read three files.
const fileReread = time.Second

// errNoRegion marks a configuration without a region; the message names the client's own region key (StorageS3.Setting).
var errNoRegion = errors.New("no region in the environment either")

// awsConfig builds the SDK configuration: region, HTTP client, retryer,
// checksum behaviour and the credential source of R-STOR-031. With the source default, log receives the one line that names
// the provider the SDK's chain resolved.
func awsConfig(ctx context.Context, cfg quader.StorageS3, hc *http.Client, log *slog.Logger) (aws.Config, error) {
	reqCalc, respVal := aws.RequestChecksumCalculationWhenSupported, aws.ResponseChecksumValidationWhenSupported
	if cfg.Checksums.RequestCalculation == "when_required" {
		reqCalc = aws.RequestChecksumCalculationWhenRequired
	}
	if cfg.Checksums.ResponseValidation == "when_required" {
		respVal = aws.ResponseChecksumValidationWhenRequired
	}
	var ac aws.Config
	switch cfg.Credentials.Source {
	case "static", "webIdentity":
		ac = aws.Config{Region: cfg.Region}
	default:
		opts := []func(*config.LoadOptions) error{config.WithHTTPClient(hc)}
		if cfg.Region != "" {
			opts = append(opts, config.WithRegion(cfg.Region))
		}
		loaded, err := config.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			return aws.Config{}, fmt.Errorf("load the default AWS configuration: %w", err)
		}
		ac = loaded
		ac.Credentials = &chainSource{inner: ac.Credentials, log: log, client: cfg.Names.Settings}
	}
	ac.HTTPClient = hc
	ac.Retryer = retryer(cfg.Retry)
	ac.RequestChecksumCalculation = reqCalc
	ac.ResponseChecksumValidation = respVal
	if ac.Region == "" {
		return aws.Config{}, fmt.Errorf("%s is required (%w)", cfg.Setting("region"), errNoRegion)
	}

	switch cfg.Credentials.Source {
	case "static":
		ac.Credentials = &fileCredentials{
			idFile: cfg.Credentials.AccessKeyIDFile, secretFile: cfg.Credentials.SecretAccessKeyFile,
			tokenFile: cfg.Credentials.SessionTokenFile, now: time.Now,
		}
	case "webIdentity":
		stsc := sts.NewFromConfig(ac, func(o *sts.Options) {
			if cfg.Credentials.STSEndpoint != "" {
				o.BaseEndpoint = aws.String(cfg.Credentials.STSEndpoint)
			}
		})
		ac.Credentials = aws.NewCredentialsCache(stscreds.NewWebIdentityRoleProvider(
			stsc, cfg.Credentials.RoleARN, stscreds.IdentityTokenFile(cfg.Credentials.WebIdentityTokenFile)))
		return ac, nil
	}
	if cfg.Credentials.RoleARN != "" {
		stsc := sts.NewFromConfig(ac, func(o *sts.Options) {
			o.HTTPSignerV4 = newSTSSigner() // the base credential signs this request, and its secret key may be replaced
			if cfg.Credentials.STSEndpoint != "" {
				o.BaseEndpoint = aws.String(cfg.Credentials.STSEndpoint)
			}
		})
		ac.Credentials = aws.NewCredentialsCache(stscreds.NewAssumeRoleProvider(stsc, cfg.Credentials.RoleARN))
	}
	return ac, nil
}

// chainSource passes the SDK's default chain through and logs once, at the first credential it resolves, which provider
// answered (aws.Credentials.Source: environment, shared config, web identity, container or node metadata), so that an
// operator sees a node's identity in use (R-STOR-031). The line names the provider, never a key.
type chainSource struct {
	inner  aws.CredentialsProvider
	log    *slog.Logger
	client string
	once   sync.Once
}

// Retrieve implements aws.CredentialsProvider.
func (c *chainSource) Retrieve(ctx context.Context) (aws.Credentials, error) {
	creds, err := c.inner.Retrieve(ctx)
	if err == nil {
		c.once.Do(func() {
			c.log.Info("the object store's default credential chain resolved a provider", "client", c.client, "provider", creds.Source)
		})
	}
	return creds, err
}

// ProviderSources passes the chain's sources on to the SDK's user agent.
func (c *chainSource) ProviderSources() []aws.CredentialSource {
	if s, ok := c.inner.(aws.CredentialProviderSource); ok {
		return s.ProviderSources()
	}
	return nil
}

// fileCredentials serves static credentials from files and reads them again
// when they may have changed.
type fileCredentials struct {
	idFile, secretFile, tokenFile string
	now                           func() time.Time

	mu      sync.Mutex
	read    time.Time
	current aws.Credentials
}

// Retrieve implements aws.CredentialsProvider.
func (f *fileCredentials) Retrieve(context.Context) (aws.Credentials, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.read.IsZero() && f.now().Sub(f.read) < fileReread {
		return f.current, nil
	}
	id, err := readSecret(f.idFile)
	if err != nil {
		return aws.Credentials{}, err
	}
	secret, err := readSecret(f.secretFile)
	if err != nil {
		return aws.Credentials{}, err
	}
	var token string
	if f.tokenFile != "" {
		if token, err = readSecret(f.tokenFile); err != nil {
			return aws.Credentials{}, err
		}
	}
	f.current = aws.Credentials{AccessKeyID: id, SecretAccessKey: secret, SessionToken: token, Source: "quader static files"}
	f.read = f.now()
	return f.current, nil
}

func readSecret(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // operator-configured secret file
	if err != nil {
		return "", fmt.Errorf("read object-store credential file: %w", err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", fmt.Errorf("object-store credential file %s is empty", path)
	}
	return s, nil
}
