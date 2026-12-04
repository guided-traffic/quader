package account

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// Clients returns the HTTP clients of the connections: one per connection, built at its first use and kept, through the outbound
// factory (its address policy, its logs and metrics under the purpose ci_provider), https only, direct unless the connection sets
// use_outbound_proxy, trusting the installation's roots plus the connection's ca_bundle_ref (a file: reference).
func Clients(f *outbound.Factory, out config.Outbound) func(config.CIProvider) (*http.Client, error) {
	var mu sync.Mutex
	clients := make(map[string]*http.Client)
	return func(p config.CIProvider) (*http.Client, error) {
		mu.Lock()
		defer mu.Unlock()
		if c, ok := clients[p.Name]; ok {
			return c, nil
		}
		opts := []outbound.ClientOption{
			outbound.WithTimeout(20 * time.Second), outbound.WithMaxRedirects(3),
			outbound.WithRedirectCheck(func(req *http.Request, _ []*http.Request) error {
				if req.URL.Scheme != "https" {
					return outbound.ErrInsecureRedirect
				}
				return nil
			}),
		}
		if !p.UseOutboundProxy {
			opts = append(opts, outbound.WithDirect())
		}
		if p.CABundleRef != "" {
			path, ok := strings.CutPrefix(p.CABundleRef, "file:")
			if !ok {
				return nil, errors.New("a provider connection's ca_bundle_ref is file:<path>")
			}
			store := tlsfiles.New(tlsfiles.Spec{CAFiles: append(append([]string{}, out.TLS.CAFiles...), path), SystemRoots: out.TLS.UseSystemRoots},
				tlsfiles.Labels{Kind: tlsfiles.KindOutbound})
			if err := store.Loaded(); err != nil {
				return nil, err
			}
			opts = append(opts, outbound.WithRootCAs(store))
		}
		c := f.Client(outbound.PurposeCIProvider, opts...)
		clients[p.Name] = c
		return c, nil
	}
}
