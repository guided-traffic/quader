package s3

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// ErrProtectionUnknown is returned by the bucket-protection reads when the credential may not read the setting (R-HA-023:
// "otherwise unknown"). The runtime credential deliberately holds no bucket-level rights, so this is the common answer.
var ErrProtectionUnknown = errors.New("s3: the credential may not read this bucket setting")

// VersioningStatus returns the versioning state of the blob bucket (GetBucketVersioning): "Enabled", "Suspended", or "" for a
// bucket that never had versioning.
func (c *Client) VersioningStatus(ctx context.Context) (string, error) {
	out, err := c.API.GetBucketVersioning(ctx, &awss3.GetBucketVersioningInput{Bucket: &c.Bucket})
	if err != nil {
		return "", protectionErr("GetBucketVersioning", err)
	}
	return string(out.Status), nil
}

// NoncurrentExpiry is one enabled lifecycle rule that expires noncurrent versions.
type NoncurrentExpiry struct {
	// Prefix is what the keys the rule matches begin with; empty is every key of the bucket.
	Prefix string
	// Days is how long an object stays after it became noncurrent.
	Days int
}

// NoncurrentExpiries returns the enabled lifecycle rules that expire noncurrent versions (GetBucketLifecycleConfiguration); none
// when deleted objects are kept. A rule that is narrowed by a tag or a size is returned as if it were not: it may match an object
// below its prefix.
func (c *Client) NoncurrentExpiries(ctx context.Context) ([]NoncurrentExpiry, error) {
	out, err := c.API.GetBucketLifecycleConfiguration(ctx, &awss3.GetBucketLifecycleConfigurationInput{Bucket: &c.Bucket})
	if err != nil {
		var ae smithy.APIError
		if errors.As(err, &ae) && ae.ErrorCode() == "NoSuchLifecycleConfiguration" {
			return nil, nil
		}
		return nil, protectionErr("GetBucketLifecycleConfiguration", err)
	}
	var res []NoncurrentExpiry
	for _, r := range out.Rules {
		if r.Status != types.ExpirationStatusEnabled || r.NoncurrentVersionExpiration == nil || r.NoncurrentVersionExpiration.NoncurrentDays == nil {
			continue
		}
		res = append(res, NoncurrentExpiry{Prefix: rulePrefix(r), Days: int(*r.NoncurrentVersionExpiration.NoncurrentDays)})
	}
	return res, nil
}

// rulePrefix is the prefix of a lifecycle rule: its filter's, that of the filter's conjunction, or the rule's own member, where
// an older configuration has it.
func rulePrefix(r types.LifecycleRule) string {
	switch {
	case r.Filter != nil && r.Filter.Prefix != nil:
		return *r.Filter.Prefix
	case r.Filter != nil && r.Filter.And != nil && r.Filter.And.Prefix != nil:
		return *r.Filter.And.Prefix
	}
	return aws.ToString(r.Prefix) //nolint:staticcheck // SA1019: stores still answer with the deprecated member
}

func protectionErr(op string, err error) error {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "AccessDenied", "AllAccessDisabled", "Forbidden", "NotImplemented", "MethodNotAllowed", "XNotImplemented":
			return fmt.Errorf("%s: %w", op, ErrProtectionUnknown)
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}
