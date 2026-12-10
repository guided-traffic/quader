package tfprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The rules every resource shares (R-TFP-004). A resource of a later package uses them as the project and the member do:
//
//   - create: newIdempotencyKey once per create, sent as Idempotency-Key; Do repeats the request with it, so a retry after
//     a lost answer creates one object;
//   - the ETag of the last read or write in private state (setETag after create, read and update; etagOf before an update,
//     sent as If-Match), so a change made outside Terraform since the refresh answers 412 (Q-TFP-6);
//   - refresh: a 404 removes the resource from state (gone), every other failure is a diagnostic (diagnose);
//   - a write that answers 202 waits for its job (waitJob) within the resource's timeout, defaultJobTimeout when it has none.

// privateETag is the key of the ETag in a resource's private state.
const privateETag = "etag"

// defaultJobTimeout bounds the wait for a job when a resource's timeouts block names none (R-TFP-004).
const defaultJobTimeout = 20 * time.Minute

// newIdempotencyKey is the key of one create: a UUID (R-API-014).
func newIdempotencyKey() string { return uuid.NewString() }

// privateGetter and privateSetter are the private state of a request and of a response (the framework's ProviderData).
type privateGetter interface {
	GetKey(ctx context.Context, key string) ([]byte, diag.Diagnostics)
}

type privateSetter interface {
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

// setETag keeps the ETag of the last answer in private state. A JSON string, because private state holds JSON values.
func setETag(ctx context.Context, p privateSetter, etag string, diags *diag.Diagnostics) {
	b, err := json.Marshal(etag)
	if err != nil {
		diags.AddError("The ETag could not be kept", err.Error())
		return
	}
	diags.Append(p.SetKey(ctx, privateETag, b)...)
}

// etagOf is the ETag the last read or write kept. Without one the update is not sent: an If-Match the provider did not read
// would overwrite a change made outside Terraform.
func etagOf(ctx context.Context, p privateGetter, diags *diag.Diagnostics) (string, bool) {
	b, d := p.GetKey(ctx, privateETag)
	diags.Append(d...)
	var etag string
	if len(b) > 0 {
		_ = json.Unmarshal(b, &etag)
	}
	if etag == "" {
		diags.AddError("No ETag in the state", "The state holds no ETag of this object; run terraform refresh or plan, then apply again.")
		return "", false
	}
	return etag, true
}

// gone removes a resource whose refresh answered 404 from the state and reports whether it did (R-TFP-004).
func gone(ctx context.Context, status int, resp *resource.ReadResponse) bool {
	if status != http.StatusNotFound {
		return false
	}
	resp.State.RemoveResource(ctx)
	return true
}

// waitJob polls the job a write answered 202 with until it ends, honouring the Retry-After of each answer, within the
// context's deadline or, without one, defaultJobTimeout (R-API-015, R-TFP-004). A job that fails or is cancelled is an error
// naming its code.
func (a *api) waitJob(ctx context.Context, op string, id gen.JobId, diags *diag.Diagnostics) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultJobTimeout)
		defer cancel()
	}
	for {
		res, err := a.ops.GetJobWithResponse(ctx, id)
		if err != nil {
			diags.AddError("The job of "+op+" was not read", err.Error())
			return
		}
		if res.JSON200 == nil {
			diagnose(diags, answerOf("read the job of "+op, res.HTTPResponse, res.Body), nil)
			return
		}
		switch res.JSON200.State {
		case gen.JobStateSucceeded:
			return
		case gen.JobStateFailed, gen.JobStateCancelled:
			text := fmt.Sprintf("The job %s ended %s.", id, res.JSON200.State)
			if e := res.JSON200.Error; e != nil {
				text += fmt.Sprintf(" %s: %s", e.Code, deref(e.Detail))
			}
			diags.AddError("The job of "+op+" did not succeed", text)
			return
		}
		wait := retryAfter(res.HTTPResponse.Header.Get(headerRetryAfter), time.Now())
		if wait < 0 {
			wait = time.Second
		}
		if err := a.sleep(ctx, wait); err != nil {
			diags.AddError("The job of "+op+" did not end in time",
				fmt.Sprintf("The job %s was still %s when the wait ended (%v); raise the resource's timeout.", id, res.JSON200.State, err))
			return
		}
	}
}
