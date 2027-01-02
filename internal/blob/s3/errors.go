package s3

import (
	"context"
	"errors"
	"net/http"
	"strings"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/smithy-go"

	"github.com/guided-traffic/quader/internal/blob/object"
)

// configCodes are the store's answers that retrying does not fix: wrong
// bucket, wrong or missing permission, wrong region or credentials.
func configCode(code string) bool {
	switch code {
	case "AccessDenied", "AllAccessDisabled", "NoSuchBucket", "InvalidBucketName", "InvalidAccessKeyId",
		"SignatureDoesNotMatch", "AuthorizationHeaderMalformed", "InvalidToken", "ExpiredToken",
		"InvalidRegion", "PermanentRedirect", "MethodNotAllowed", "NotImplemented", "AccountProblem":
		return true
	}
	return false
}

func transientCode(code string) bool {
	switch code {
	case "SlowDown", "RequestTimeout", "InternalError", "ServiceUnavailable", "Throttling", "ThrottlingException",
		"RequestTimeTooSkewed", "OperationAborted", "TooManyRequests":
		return true
	}
	return false
}

// fullCode reports the store's refusals of a write because it is full or over a quota (storage.md R-STOR-036): MinIO's
// XMinioStorageFull (HTTP 507) and XMinioAdminBucketQuotaExceeded (its bucket quota), Ceph RGW's QuotaExceeded (HTTP 403, a
// bucket or user quota). Any other answer with HTTP 507 is one too.
func fullCode(code string, status int) bool {
	switch code {
	case "XMinioStorageFull", "XMinioAdminBucketQuotaExceeded", "QuotaExceeded":
		return true
	}
	return status == http.StatusInsufficientStorage
}

// noRoomText is the operating system's text for a full disk (ENOSPC), which a store written in Go puts into the message of its answer.
const noRoomText = "no space left on device"

// diskFull reports an InternalError whose message says that the store's disk is full: MinIO answers a write so while its own figure of
// the free space is older than what the disk holds, and XMinioStorageFull afterwards (R-STOR-036).
func diskFull(err error) bool {
	var ae smithy.APIError
	return errors.As(err, &ae) && ae.ErrorCode() == "InternalError" && strings.Contains(ae.ErrorMessage(), noRoomText)
}

// codeKind classifies a code that came without an HTTP status of its own: a key DeleteObjects did not delete. An empty code is
// transient, since nothing says the store would answer it again.
func codeKind(code string) object.ErrorKind {
	switch {
	case configCode(code):
		return object.KindConfig
	case code == "" || transientCode(code):
		return object.KindTransient
	}
	return object.KindOther
}

// MapError turns an SDK error into the classified errors of internal/blob. A
// missing key becomes object.ErrNotFound; the caller's cancellation is returned
// as is.
func MapError(ctx context.Context, op, key string, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	se := &object.StoreError{Op: op, Key: key, Err: err}
	var re *awshttp.ResponseError
	if errors.As(err, &re) {
		se.Status = re.HTTPStatusCode()
	}
	var ae smithy.APIError
	if errors.As(err, &ae) {
		se.Code = ae.ErrorCode()
	}
	switch {
	case se.Code == "NoSuchKey" || se.Code == "NotFound" && op != "HeadBucket" || se.Status == http.StatusNotFound && se.Code != "NoSuchBucket" && se.Code != "NoSuchUpload":
		return object.ErrNotFound
	case fullCode(se.Code, se.Status), diskFull(err):
		// before the 403 and the 5xx below: a full store is an answer about the write, not a permission and not an outage
		se.Kind = object.KindFull
	case configCode(se.Code) || se.Status == http.StatusForbidden || se.Status == http.StatusUnauthorized:
		se.Kind = object.KindConfig
	case se.Status >= 500 || se.Status == http.StatusTooManyRequests || transientCode(se.Code):
		se.Kind = object.KindTransient
	case se.Status == 0:
		// No answer: a network error, a timeout or a credential problem.
		se.Kind = object.KindTransient
	default:
		se.Kind = object.KindOther
	}
	if se.Status == 0 && strings.Contains(err.Error(), "failed to retrieve credentials") {
		se.Kind = object.KindTransient
	}
	return se
}
