package caller

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/content"
)

// ContentWriterFor is [httpserver.ContentWriter] for the response to r. When a session
// cookie authenticated r, the resource policy is same-origin instead of
// same-site (Q-ARCH-86); a token or anonymous response keeps same-site.
func ContentWriterFor(w http.ResponseWriter, r *http.Request, kind httpserver.ContentKind, fileName string) http.ResponseWriter {
	return content.Wrap(w, kind, fileName, r != nil && SessionAuthenticated(r))
}

// SessionAuthenticated reports whether a session cookie authenticated the
// request, which is when its response needs the same-origin resource policy.
func SessionAuthenticated(r *http.Request) bool {
	return PrincipalFrom(r.Context()).Credential.Method == MethodSession
}
