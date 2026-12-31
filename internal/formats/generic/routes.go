package generic

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// RouteGet is the format's one route (R-GENERIC-020, Q-GENERIC-20): a file's GET and HEAD of a remote or a virtual repository, which the
// raw handler of /files/ hands over (architecture.md Q-ARCH-1172). A local repository stays the files service's and has no route.
const RouteGet = "generic.get"

// Routes is the one route of the remote and the virtual class. A folder, a write and every request on a local repository stay the files
// service's.
func (f Format) Routes() []formats.Route {
	return []formats.Route{{
		Name: RouteGet, Method: http.MethodGet, Template: "/{path...}", Examples: []string{"tool.bin", "v1.2/tool.tar.gz", "a%20b/c.bin"},
		Action: formats.ActionRead, Kind: formats.Download, Classes: []formats.Class{formats.Remote, formats.Virtual}, Handler: f.get,
	}}
}

// Match finds the route of a file's path.
func (f Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.Routes(), method, escapedPath)
}

// get serves a file of a remote repository (R-GENERIC-009): the stored file, else one fetch from the upstream under the remote engine
// (R-REPO-025), or a checksum file beside a file (R-GENERIC-025). A HEAD is the probe of the file it names (R-GENERIC-023). A virtual
// repository's file is its members' (virtual.go).
func (Format) get(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	p := rq.Path.Path
	if err := authorizeRead(ctx, rq, p); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return serveVirtual(ctx, rq, w, p)
	}
	if file, alg, ok := sidecar.Split(p); ok {
		return checksumFile(ctx, rq, w, p, file, alg)
	}
	return serveFile(ctx, rq, w, p)
}

// authorizeRead decides the read of a path of the repository.
func authorizeRead(ctx context.Context, rq *formats.Request, p string) error {
	return rq.Host.Authorize(ctx, rq, formats.Target{Path: p, Actions: []formats.Action{formats.ActionRead}})
}

// serveFile serves the file p names: its own stored file, or the file a name stored for it leads to, or the upstream's answer, which is
// stored under p unless it came through a redirect within the upstream's origin; then the name is asked and its target served
// (names.go). A HEAD of a path the remote knows nothing of asks the name first, so that its probe names the file a download would store,
// and answers the SHA-256 the upstream stated in that answer (R-GENERIC-013).
//
// A refusal of its own (a name that does not say where the file moved, a chain of names beyond the bound) follows exchanges that all
// succeeded, so it tells the host of the failed download (R-UI-299).
func serveFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p string) error {
	err := serveNamed(ctx, rq, w, p)
	if isMoved(err) || isTooManyNames(err) {
		rq.Host.Remote().DownloadRefused(ctx, rq, formats.Path{Path: p}, err)
	}
	return err
}

// serveNamed is serveFile without the record of its refusals.
func serveNamed(ctx context.Context, rq *formats.Request, w http.ResponseWriter, p string) error {
	head := rq.Method == http.MethodHead
	t, err := resolve(ctx, rq, p, head)
	if err != nil {
		return err
	}
	for range maxNameHops {
		out := w
		if head && t.Digest != "" {
			out = &statedDigest{ResponseWriter: w, digest: t.Digest}
		}
		err = rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: t.Target}, formats.Digests{}, out)
		if !isMoved(err) {
			if err == nil && head {
				// A HEAD names one file and fetches none of it (R-REPO-065, Q-GENERIC-26): its path, and no version.
				rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: t.Target, Files: []formats.Path{{Path: t.Target}}})
			}
			return err
		}
		n, err := askName(ctx, rq, t.Target)
		switch {
		case err != nil:
			return err
		case n.Target == t.Target:
			return movedAnswer() // the upstream answered the file with a move and the name without one: asked again next time
		}
		if err := authorizeRead(ctx, rq, n.Target); err != nil {
			return err
		}
		if t, err = resolve(ctx, rq, n.Target, false); err != nil {
			return err
		}
		if t.Digest == "" && t.Target == n.Target {
			t.Digest = n.Digest
		}
	}
	return tooManyNames()
}
