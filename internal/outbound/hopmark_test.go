package outbound

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/hopmark"
)

// R-REPO-025: a client of purpose remote sends the installation's loop mark after the marks of the client request in its
// context; a client of another purpose, and a factory without a mark, send none. Unit tier, milliseconds, no data.
func TestR_REPO_025_ARemotesRequestCarriesTheLoopMark(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header.Values("Via") }))
	defer srv.Close()
	own, before := hopmark.Of("this"), hopmark.Of("before")
	var self hopmark.Self
	self.Set(own)
	send := func(f *Factory, purpose string) []string {
		got = nil
		ctx := hopmark.WithReceived(context.Background(), []hopmark.Mark{before})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := f.Client(purpose).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return got
	}
	if v := send(New(allowLoopback(), WithHopMark(&self)), PurposeRemote); len(v) != 1 || v[0] != "1.1 "+string(before)+", 1.1 "+string(own) {
		t.Fatalf("Via of a remote's request = %q", v)
	}
	if v := send(New(allowLoopback(), WithHopMark(&self)), PurposeWebhook); len(v) != 0 {
		t.Fatalf("Via of a webhook = %q", v)
	}
	if v := send(New(allowLoopback(), WithHopMark(&hopmark.Self{})), PurposeRemote); len(v) != 0 {
		t.Fatalf("Via without a mark = %q", v)
	}
}

// R-REPO-025: a client of purpose remote does not send a request whose client request came back to the installation (its
// context carries the own mark): the answer is upstream_loop and nothing reaches the upstream. A client of another purpose sends
// it. Unit tier, milliseconds, no data.
func TestR_REPO_025_ARemoteDoesNotSendARequestThatCameBack(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	own := hopmark.Of("this")
	var self hopmark.Self
	self.Set(own)
	f := New(allowLoopback(), WithHopMark(&self))
	send := func(purpose string) error {
		ctx := hopmark.WithReceived(context.Background(), []hopmark.Mark{hopmark.Of("before"), own})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := f.Client(purpose).Do(req)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	err := send(PurposeRemote)
	if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeUpstreamLoop || hits != 0 {
		t.Fatalf("a remote's request: %v, the upstream asked %d times", err, hits)
	}
	if err := send(PurposeWebhook); err != nil || hits != 1 {
		t.Fatalf("a webhook: %v, the receiver asked %d times", err, hits)
	}
}
