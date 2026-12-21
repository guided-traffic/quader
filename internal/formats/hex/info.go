package hex

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handlePackageInfo is GET api/packages/<name> and api/repos/hexpm/packages/<name>: 404 until package HEX-7 (R-HEX-015). `mix
// hex.publish` reads it before a publish and takes a 404 as a new package.
func (f *Format) handlePackageInfo(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the package's information")
}

// handleUsersMe is GET api/users/me: 404 until package HEX-7 (R-HEX-015).
func (f *Format) handleUsersMe(context.Context, *formats.Request, http.ResponseWriter) error {
	return notYet("the caller's account")
}
