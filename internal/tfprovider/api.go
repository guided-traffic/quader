package tfprovider

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The headers of the shared rules (R-TFP-004; api-and-ui.md R-API-014, R-API-052).
const (
	headerIdempotencyKey = "Idempotency-Key"
	headerReplayed       = "Idempotency-Replayed"
	headerEpoch          = "Quader-Authz-Epoch"
	headerMinEpoch       = "Quader-Authz-Min-Epoch"
	headerRetryAfter     = "Retry-After"
	// headerManagedBy marks what the provider writes (R-TFP-013): the server honours it only from a provisioning pipeline's
	// token and keeps that pipeline as the object's writer. The provider cannot know which token it holds, so it sends it on
	// every request; a reading or a refused request marks nothing.
	headerManagedBy = "Quader-Managed-By"
	managedByValue  = "terraform"
)

// Bounds of the retries (R-TFP-004): the backoff after a network error or a 429 or 503 without Retry-After doubles from
// backoffBase up to backoffMax, and no wait, Retry-After's included, is longer than maxWait, so a server that names an hour
// does not hold a pipeline for hours.
const (
	backoffBase = 500 * time.Millisecond
	backoffMax  = 8 * time.Second
	maxWait     = time.Minute
)

// apiConfig is what the provider block configures (R-TFP-001).
type apiConfig struct {
	Endpoint       *url.URL
	Token          string
	CAFile         string
	RequestTimeout time.Duration
	Retries        int
	UserAgent      string
}

// api is the client wrapper of the provider: every request of every resource and data source passes its Do, which adds the
// token and the epoch, and repeats a request on the conditions of R-TFP-004 and on nothing else. It is built once per run at
// configure. A header every request carries (the marker of R-TFP-013) is added in Do.
type api struct {
	endpoint  *url.URL
	token     string
	userAgent string
	http      *http.Client
	retries   int
	// minEpoch is the highest Quader-Authz-Epoch seen in this run, sent as Quader-Authz-Min-Epoch (R-API-052).
	minEpoch atomic.Int64
	// sleep waits between two attempts; a test replaces it to record the waits instead of spending them.
	sleep func(ctx context.Context, d time.Duration) error
	// backoff is the first wait of the doubling backoff.
	backoff time.Duration
	ops     *gen.ClientWithResponses
	members *memberLists
}

// newAPI builds the wrapper and the generated client over it.
func newAPI(c apiConfig) (*api, error) {
	transport, err := transportFor(c.CAFile)
	if err != nil {
		return nil, err
	}
	a := &api{
		endpoint: c.Endpoint, token: c.Token, userAgent: c.UserAgent, retries: c.Retries,
		// No redirect is followed: the token goes to the endpoint and nowhere else, and the management API answers in place
		// (Q-TFP-17). A 3xx is the answer, and its diagnostic names it.
		http: &http.Client{
			Transport: transport, Timeout: c.RequestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		sleep:   sleepCtx,
		backoff: backoffBase,
		members: newMemberLists(),
	}
	// The generated paths start with /api/v1/, so the server is the endpoint without a trailing slash.
	a.ops, err = gen.NewClientWithResponses(strings.TrimSuffix(c.Endpoint.String(), "/"), gen.WithHTTPClient(a))
	if err != nil {
		return nil, fmt.Errorf("the client of %s: %w", c.Endpoint, err)
	}
	return a, nil
}

// transportFor is the default transport, trusting the PEM bundle of caFile besides the system's roots.
func transportFor(caFile string) (*http.Transport, error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
	if caFile == "" {
		return t, nil
	}
	pem, err := os.ReadFile(caFile) //nolint:gosec // G304: the operator names the file in the provider block
	if err != nil {
		return nil, fmt.Errorf("ca_file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("ca_file %s holds no PEM certificate", caFile)
	}
	t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return t, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Do sends one request of the generated client (gen.HttpRequestDoer). It repeats the request, with the same headers and
// so with the same Idempotency-Key, at most retries times: after a network error before an answer, and after a 429 or a 503
// once Retry-After has passed. Every other answer is returned as it is: a 401, a 409, a 412 of a stale ETag and every 5xx
// but 503 end the operation (R-TFP-004). The one exception is the 412 authz_epoch_unknown of R-API-052: the request is
// refused before it is processed, so the epoch is dropped and the request sent once more without it (Q-TFP-13).
func (a *api) Do(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	droppedEpoch, resent := false, false
	for attempt, again := 0, false; ; attempt++ {
		r, sent, err := a.prepare(req, again)
		if err != nil {
			return nil, err
		}
		if resent {
			r = r.WithContext(context.WithValue(ctx, resentKey{}, true))
		}
		again = true
		res, err := a.http.Do(r) //nolint:gosec // G704: the URL is the endpoint the operator configured (https, or http to a loopback address) joined with a path of the generated client; no redirect is followed (Q-TFP-17)
		if err != nil {
			if ctx.Err() != nil || attempt >= a.retries {
				return nil, fmt.Errorf("%s %s: %w", req.Method, req.URL.Path, err)
			}
			if err := a.sleep(ctx, a.backoffFor(attempt)); err != nil {
				return nil, err
			}
			resent = true
			continue
		}
		a.noteEpoch(res)
		switch {
		case (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable) && attempt < a.retries:
			wait := retryAfter(res.Header.Get(headerRetryAfter), time.Now())
			if wait < 0 {
				wait = a.backoffFor(attempt)
			}
			discard(res)
			if err := a.sleep(ctx, wait); err != nil {
				return nil, err
			}
			resent = true
			continue
		case res.StatusCode == http.StatusPreconditionFailed && sent > 0 && !droppedEpoch:
			unknown, kept, err := epochUnknown(res)
			if err != nil {
				return nil, err
			}
			if unknown {
				a.minEpoch.CompareAndSwap(sent, 0)
				droppedEpoch = true
				attempt-- // the refused request was not processed and does not count against the retries
				continue
			}
			return kept, nil
		}
		return res, nil
	}
}

// resentKey marks the context of a request that was sent before and got no answer, or a 429 or a 503: the first sending may have
// taken effect (Q-TFP-7810).
type resentKey struct{}

// resent reports whether the answer is one to a repeated request.
func resent(res *http.Response) bool {
	if res == nil || res.Request == nil {
		return false
	}
	again, _ := res.Request.Context().Value(resentKey{}).(bool)
	return again
}

// prepare is the request of one sending: a copy with the token, the user agent, the marker of R-TFP-013 and the epoch, and a
// fresh body when it is sent again. sent is the epoch it carries, 0 for none.
func (a *api) prepare(req *http.Request, again bool) (*http.Request, int64, error) {
	r := req.Clone(req.Context())
	if again && req.Body != nil && req.Body != http.NoBody {
		if req.GetBody == nil {
			return nil, 0, fmt.Errorf("%s %s: the body cannot be sent again", req.Method, req.URL.Path)
		}
		body, err := req.GetBody()
		if err != nil {
			return nil, 0, err
		}
		r.Body = body
	}
	r.Header.Set("Authorization", "Bearer "+a.token)
	r.Header.Set("User-Agent", a.userAgent)
	r.Header.Set(headerManagedBy, managedByValue)
	sent := a.minEpoch.Load()
	if sent > 0 {
		r.Header.Set(headerMinEpoch, strconv.FormatInt(sent, 10))
	} else {
		r.Header.Del(headerMinEpoch)
	}
	return r, sent, nil
}

// noteEpoch keeps the highest Quader-Authz-Epoch of the run.
func (a *api) noteEpoch(res *http.Response) {
	n, err := strconv.ParseInt(res.Header.Get(headerEpoch), 10, 64)
	if err != nil || n <= 0 {
		return
	}
	for {
		cur := a.minEpoch.Load()
		if n <= cur || a.minEpoch.CompareAndSwap(cur, n) {
			return
		}
	}
}

// backoffFor is the wait after the attempt: backoff, doubled per attempt, at most backoffMax.
func (a *api) backoffFor(attempt int) time.Duration {
	d := a.backoff
	for i := 0; i < attempt && d < backoffMax; i++ {
		d *= 2
	}
	return min(d, backoffMax)
}

// retryAfter reads a Retry-After value, seconds or an HTTP date, bounded by maxWait; -1 when there is none.
func retryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return -1
	}
	var d time.Duration
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n < 0 {
			return -1
		}
		d = time.Duration(min(n, int64(maxWait/time.Second))) * time.Second
	} else if at, err := http.ParseTime(v); err == nil {
		d = max(at.Sub(now), 0)
	} else {
		return -1
	}
	return min(d, maxWait)
}

// epochUnknown reads a 412: whether it is authz_epoch_unknown, and otherwise the answer with its body still readable.
func epochUnknown(res *http.Response) (bool, *http.Response, error) {
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		return false, nil, fmt.Errorf("the 412 answer: %w", err)
	}
	var p struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &p) == nil && p.Code == "authz_epoch_unknown" {
		return true, nil, nil
	}
	res.Body = io.NopCloser(bytes.NewReader(body))
	return false, res, nil
}

func discard(res *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	_ = res.Body.Close()
}
