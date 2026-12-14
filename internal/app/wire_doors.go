package app

import (
	"slices"

	"github.com/guided-traffic/quader/internal/api/login"
	"github.com/guided-traffic/quader/internal/api/scanlisten"
	"github.com/guided-traffic/quader/internal/docserver"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/webui"
)

// routesOf returns the patterns and uncleaned prefixes that register adds to the router.
func routesOf(router *httpserver.Router, register func()) []string {
	before := append(router.Patterns(), router.UncleanedPrefixes()...)
	register()
	var added []string
	for _, p := range append(router.Patterns(), router.UncleanedPrefixes()...) {
		if !slices.Contains(before, p) {
			added = append(added, p)
		}
	}
	return added
}

// doors is the start-up rule's view of an endpoint's route table (httpserver.CheckDoors): the doors of the read-only mode
// (R-OPS-024), the package families with what their owners registered (owned), and the routes outside every door that may take a
// write, each for its reason. extra are the routes of Options.Extra, which only tests and the drain fixture pass.
func (a *App) doors(owned, extra []string) httpserver.Doors {
	d := httpserver.Doors{
		Prefixes: []string{"/api/v1/", "/files/", httpserver.ReservedOCIPrefix + "/", httpserver.ReservedWellKnownPrefix + "/"},
		Families: []string{"/files/", httpserver.ReservedWellKnownPrefix + "/"},
		Owned:    owned,
		Exempt: append([]string{
			// A sign-in and a sign-out write only the caller's session, which reading needs in the read-only mode too; the challenge of a
			// sign-in with a security key writes nothing but its cookie, and its sign-in claims the challenge (R-AUTH-048).
			login.RouteLocalLogin, login.RouteLogout, login.RouteLocalChallenge,
			// The UI and the documentation answer every method but GET and HEAD with 405.
			webui.MountPath, docserver.MountPath,
			// A scanner replica's report of itself and its sign-off are the replica's own row, kept in the read-only mode.
			scanlisten.ReplicaReportPattern, scanlisten.ReplicaSignOffPattern,
		}, append(trustedPublishingRoutes(), extra...)...),
	}
	if disp := part[formatHostArea](a.parts).disp; disp != nil {
		for _, id := range disp.Prefixes() {
			d.Prefixes = append(d.Prefixes, "/api/"+id+"/")
			d.Families = append(d.Families, "/api/"+id+"/")
		}
	}
	return d
}
