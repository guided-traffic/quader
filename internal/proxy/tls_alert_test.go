package proxy

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// tlsListener is a server over TLS of the version v with a certificate of ca, that asks for a client certificate as auth says.
func tlsListener(t *testing.T, ca *tlstest.CA, v uint16, auth tls.ClientAuthType) *url.URL {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ErrorLog = nil
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS}, ClientAuth: auth, MinVersion: v, MaxVersion: v}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestR_REPO_029_ATLSFailureIsNamedAndSided: a handshake the upstream ends is upstream_tls_failed at the step TLS, with TLS 1.2 (in the
// handshake) and 1.3 (after it). A failure of the outbound proxy's own TLS, its alert and a certificate of its that is not trusted, is
// outbound_proxy_tls_failed, whose answer names no address of the proxy; it counts toward no circuit. A certificate that is not trusted
// is the security event proxy.tls_untrusted with the upstream's host; the proxy's says via and neither its name nor its address. An alert
// is no event. Loopback servers in the test process. Unit, milliseconds.
func TestR_REPO_029_ATLSFailureIsNamedAndSided(t *testing.T) {
	ca, other := tlstest.NewCA(t, "test ca"), tlstest.NewCA(t, "another ca")
	trusting := func(c *tlstest.CA) *outbound.Factory {
		cfg := allowLoopbackOutbound()
		cfg.TLS.CAFiles = []string{c.WriteCA(t, t.TempDir(), "ca.crt")}
		return outbound.New(cfg)
	}
	type want struct{ code, event string }
	for name, v := range map[string]uint16{"TLS 1.2": tls.VersionTLS12, "TLS 1.3": tls.VersionTLS13} {
		insists := tlsListener(t, ca, v, tls.RequireAnyClientCert)
		plain := tlsListener(t, ca, v, tls.NoClientCert)
		for _, tc := range []struct {
			name   string
			client *http.Client
			target *url.URL
			proxy  *url.URL
			want   want
		}{
			{"the upstream requires a client certificate", trusting(ca).Client(outbound.PurposeRemote), insists, nil, want{errs.CodeUpstreamTLSFailed, ""}},
			{
				"the upstream's certificate is not trusted", trusting(other).Client(outbound.PurposeRemote), plain, nil,
				want{errs.CodeTLSUntrusted, `proxy.tls_untrusted {"host":"upstream.test"}`},
			},
			{
				"the proxy requires a client certificate", trusting(ca).Client(outbound.PurposeRemote, outbound.WithProxyURL(insists)), plain, insists,
				want{errs.CodeOutboundProxyTLSFailed, ""},
			},
			{
				"the proxy's certificate is not trusted", trusting(other).Client(outbound.PurposeRemote, outbound.WithProxyURL(plain)), insists, plain,
				want{errs.CodeOutboundProxyTLSFailed, `proxy.tls_untrusted {"host":"upstream.test","via":"outbound_proxy"}`},
			},
		} {
			t.Run("R-REPO-029 "+name+", "+tc.name, func(t *testing.T) {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, tc.target.String()+"/left-pad", nil)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := tc.client.Do(req)
				if err == nil {
					_ = resp.Body.Close()
					t.Fatal("the request passed")
				}
				fail := (&Engine{}).classifyError(context.Background(), testRemote(), tc.target, err, false)
				got := Describe(context.Background(), withExchange(fail.err, fail.x))
				if fail.err.Code != tc.want.code || fail.err.Kind != errs.UpstreamFailed || fail.count {
					t.Errorf("%v: code %s, counted %v, want %+v and no count", err, fail.err.Code, fail.count, tc.want)
				}
				log := &hsRecorder{}
				e := &Engine{o: Options{Audit: log, Now: time.Now}, throttled: map[string]time.Time{}}
				e.failureEvent(t.Context(), Request{Remote: testRemote()}, fail.event, "upstream.test")
				if got := strings.Join(log.types(), "; "); got != tc.want.event {
					t.Errorf("the audit events are %q, want %q", got, tc.want.event)
				}
				if got.Class != remotecuration.ClassTLS || got.Side != remotecuration.SideConnection || got.Step != remotecuration.StepTLS ||
					got.Recourse(false) != remotecuration.RetryRepeats {
					t.Errorf("class %s, side %s, step %s, recourse %s, want the connection's at tls", got.Class, got.Side, got.Step, got.Recourse(false))
				}
				if tc.proxy != nil {
					if strings.Contains(fail.err.Detail, tc.proxy.Host) || strings.Contains(got.Detail, tc.proxy.Host) {
						t.Errorf("the answer names the proxy: %q, %q", fail.err.Detail, got.Detail)
					}
					if proxys := "The secure connection to the outbound proxy failed. "; !strings.HasPrefix(got.Detail, proxys) {
						t.Errorf("the failure's sentence is %q, want one of the proxy, not of the upstream", got.Detail)
					}
					if cause := errors.Unwrap(fail.err); cause == nil || !strings.Contains(cause.Error(), "outbound proxy "+tc.proxy.Host) {
						t.Errorf("the log's cause does not name the proxy: %v", cause)
					}
				}
			})
		}
	}
}
