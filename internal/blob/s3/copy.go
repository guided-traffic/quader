package s3

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
)

const (
	// singleCopyMax is the largest object CopyObject takes (5 GiB); a larger one moves with UploadPartCopy.
	singleCopyMax = 5 << 30
	// copyPartSize is the size of the parts of a copy above singleCopyMax: 1 GiB parts keep an object of the 5 TiB limit
	// within 10,000 parts.
	copyPartSize = 1 << 30
)

// copyBound is the time a server-side copy of n bytes may take: the store answers a copy when it has moved the bytes, so the
// request has no byte-idle watchdog and a deadline derived from its size bounds it instead.
func copyBound(n int64) time.Duration {
	return 2*time.Minute + time.Duration(n/(64<<20))*time.Second
}

// Copy implements object.Store: CopyObject for an object up to 5 GiB, a multipart copy with UploadPartCopy above, both
// inside the bucket and with the encryption settings of every write (R-STOR-032). md nil keeps the source's metadata
// (x-amz-metadata-directive COPY, and the source's metadata on the multipart copy); a value replaces it (REPLACE, R-STOR-062).
func (c *Client) Copy(ctx context.Context, srcKey, dstKey string, size int64, md object.Metadata) error {
	return c.copyFrom(ctx, c.Bucket, srcKey, dstKey, size, md)
}

var _ object.BucketCopier = (*Client)(nil)

// Location implements object.BucketCopier: the endpoint as the location rule compares it and the bucket.
func (c *Client) Location() (endpoint, bucket string) {
	return config.ComparableEndpoint(c.Config.Endpoint, c.Config.Region), c.Bucket
}

// CopyFrom implements object.BucketCopier: the copy of an object of another bucket on the same endpoint into this client's
// bucket, signed with this client's credential, which must be allowed to read the source (R-STOR-056).
func (c *Client) CopyFrom(ctx context.Context, srcBucket, srcKey, dstKey string, size int64, md object.Metadata) error {
	return c.copyFrom(ctx, srcBucket, srcKey, dstKey, size, md)
}

func (c *Client) copyFrom(ctx context.Context, srcBucket, srcKey, dstKey string, size int64, md object.Metadata) error {
	if size <= c.copyLimit() {
		return c.copyOne(ctx, srcBucket, srcKey, dstKey, size, md)
	}
	return c.copyParts(ctx, srcBucket, srcKey, dstKey, size, md)
}

// copyLimit is the largest object a single CopyObject takes.
func (c *Client) copyLimit() int64 {
	if c.singleCopyMax > 0 {
		return c.singleCopyMax
	}
	return singleCopyMax
}

// copyPart is the size of the parts of a multipart copy.
func (c *Client) copyPart() int64 {
	if c.copyStep > 0 {
		return c.copyStep
	}
	return copyPartSize
}

func (c *Client) copyOne(ctx context.Context, srcBucket, srcKey, dstKey string, size int64, md object.Metadata) error {
	s := c.SSE()
	ctx, cancel := context.WithTimeout(ctx, copyBound(size))
	defer cancel()
	in := &awss3.CopyObjectInput{
		Bucket: &c.Bucket, Key: &dstKey, CopySource: aws.String(CopySource(srcBucket, srcKey)),
		MetadataDirective: types.MetadataDirectiveCopy, StorageClass: types.StorageClass(c.Config.StorageClass),
		ServerSideEncryption: s.Mode, SSEKMSKeyId: s.Key, BucketKeyEnabled: s.Bucket,
	}
	if md != nil {
		// REPLACE replaces every header the object carries, so the content type goes with it
		in.MetadataDirective, in.Metadata, in.ContentType = types.MetadataDirectiveReplace, md, aws.String("application/octet-stream")
	}
	_, err := c.LongAPI().CopyObject(ctx, in)
	return MapError(ctx, "CopyObject", srcKey, err)
}

func (c *Client) copyParts(ctx context.Context, srcBucket, srcKey, dstKey string, size int64, md object.Metadata) (err error) {
	api := c.LongAPI()
	s := c.SSE()
	if md == nil {
		// a multipart copy creates a new object: the source's metadata is carried over by hand
		hctx, hcancel := context.WithTimeout(ctx, copyBound(0))
		ho, herr := api.HeadObject(hctx, &awss3.HeadObjectInput{Bucket: &srcBucket, Key: &srcKey})
		hcancel()
		if herr != nil {
			return MapError(ctx, "HeadObject", srcKey, herr)
		}
		md = LowerKeys(ho.Metadata)
	}
	cctx, cancel := context.WithTimeout(ctx, copyBound(0))
	out, err := api.CreateMultipartUpload(cctx, &awss3.CreateMultipartUploadInput{
		Bucket: &c.Bucket, Key: &dstKey, ContentType: aws.String("application/octet-stream"), StorageClass: types.StorageClass(c.Config.StorageClass),
		ServerSideEncryption: s.Mode, SSEKMSKeyId: s.Key, BucketKeyEnabled: s.Bucket, Metadata: md,
	})
	cancel()
	if err != nil {
		return MapError(ctx, "CreateMultipartUpload", dstKey, err)
	}
	id := out.UploadId
	defer func() {
		if err != nil {
			actx, acancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer acancel()
			_, _ = api.AbortMultipartUpload(actx, &awss3.AbortMultipartUploadInput{Bucket: &c.Bucket, Key: &dstKey, UploadId: id})
		}
	}()
	var parts []types.CompletedPart
	step := c.copyPart()
	for off := int64(0); off < size; off += step {
		last := min(off+step, size) - 1
		n := int32(len(parts) + 1) //nolint:gosec // at most 10,000 by the size limit of an object
		pctx, pcancel := context.WithTimeout(ctx, copyBound(last-off+1))
		po, perr := api.UploadPartCopy(pctx, &awss3.UploadPartCopyInput{
			Bucket: &c.Bucket, Key: &dstKey, UploadId: id, PartNumber: aws.Int32(n),
			CopySource: aws.String(CopySource(srcBucket, srcKey)), CopySourceRange: aws.String(fmt.Sprintf("bytes=%d-%d", off, last)),
		})
		pcancel()
		if perr != nil {
			return MapError(ctx, "UploadPartCopy", srcKey, perr)
		}
		parts = append(parts, types.CompletedPart{ETag: po.CopyPartResult.ETag, PartNumber: aws.Int32(n)})
	}
	cctx, cancel = context.WithTimeout(ctx, copyBound(size))
	defer cancel()
	_, err = api.CompleteMultipartUpload(cctx, &awss3.CompleteMultipartUploadInput{
		Bucket: &c.Bucket, Key: &dstKey, UploadId: id, MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	})
	return MapError(ctx, "CompleteMultipartUpload", dstKey, err)
}

// SetCopyLimits makes a copy of more than single bytes a multipart copy with parts of step bytes. The limits are 5 GiB and 1 GiB
// otherwise, which a test cannot reach with a real object; nothing else calls it.
func (c *Client) SetCopyLimits(single, step int64) { c.singleCopyMax, c.copyStep = single, step }

// ListMultipartPage implements [object.MultipartPager].
func (c *Client) ListMultipartPage(ctx context.Context, prefix string, after object.MultipartMarker, max int) ([]object.MultipartUpload, object.MultipartMarker, error) {
	in := &awss3.ListMultipartUploadsInput{Bucket: &c.Bucket, Prefix: &prefix, MaxUploads: aws.Int32(int32(max))} //nolint:gosec // bounded by the caller
	if after.Key != "" {
		in.KeyMarker, in.UploadIdMarker = &after.Key, &after.UploadID
	}
	page, err := c.API.ListMultipartUploads(ctx, in)
	if err != nil {
		return nil, object.MultipartMarker{}, MapError(ctx, "ListMultipartUploads", prefix, err)
	}
	out := make([]object.MultipartUpload, 0, len(page.Uploads))
	for _, u := range page.Uploads {
		out = append(out, object.MultipartUpload{Key: aws.ToString(u.Key), UploadID: aws.ToString(u.UploadId), Initiated: aws.ToTime(u.Initiated)})
	}
	if !aws.ToBool(page.IsTruncated) {
		return out, object.MultipartMarker{}, nil
	}
	return out, object.MultipartMarker{Key: aws.ToString(page.NextKeyMarker), UploadID: aws.ToString(page.NextUploadIdMarker)}, nil
}

// CopySource is the x-amz-copy-source value of bucket/key, with the key percent-encoded.
func CopySource(bucket, key string) string {
	segs := strings.Split(key, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return url.PathEscape(bucket) + "/" + strings.Join(segs, "/")
}
