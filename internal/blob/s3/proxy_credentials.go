package s3

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/observability"
)

// proxyCredentials serves the user and the password of the object store's proxy from storage.object_store.http.proxy_credentials_file
// (storage.md R-STOR-034): one line "user:password", read again after fileReread so that a rotated Secret applies without a restart.
// The outbound layer sends it as Proxy-Authorization: Basic to the proxy alone (outbound.Proxy.Credential).
type proxyCredentials struct {
	file string
	now  func() time.Time
	read func(string) (string, error)

	mu   sync.Mutex
	at   time.Time
	user string
	pass observability.Secret
	err  error
}

func newProxyCredentials(file string) *proxyCredentials {
	return &proxyCredentials{file: file, now: time.Now, read: readSecret}
}

// get returns the current user and password; an unreadable or malformed file is an error that fails the request.
func (p *proxyCredentials) get() (string, observability.Secret, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.at.IsZero() && p.now().Sub(p.at) < fileReread {
		return p.user, p.pass, p.err
	}
	p.at = p.now()
	p.user, p.pass, p.err = "", "", nil
	line, err := p.read(p.file)
	if err != nil {
		p.err = err
		return "", "", err
	}
	user, pass, ok := strings.Cut(line, ":")
	switch {
	case !ok || user == "":
		p.err = fmt.Errorf("the proxy credential file %s holds no user:password", p.file)
	case strings.ContainsAny(line, "\r\n\x00"):
		p.err = errors.New("the proxy credential file holds more than one line")
	default:
		p.user, p.pass = user, observability.Secret(pass)
	}
	return p.user, p.pass, p.err
}
