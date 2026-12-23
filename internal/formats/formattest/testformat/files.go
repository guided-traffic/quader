package testformat

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// FilesID is the format name of [Files].
const FilesID formats.ID = "testfiles"

// Files is a fixture format whose protocol is /files/ itself (catalog.FilesBasePath, architecture.md Q-ARCH-1172): it has the
// classes local, remote and virtual and no package names, and its one route, a file's GET of its remote and virtual repositories,
// is what the raw handler hands over to the dispatcher. The platform's hand-over is tested with it, without the format that needs it.
// The handler records the request it was handed in Seen and answers 204, or returns Err; with Upstream a remote's GET reads through
// the host's remote fetcher instead. The remote and the virtual adapter are never called.
type Files struct {
	formats.Base
	// Seen collects the requests the handler was handed; nil collects nothing.
	Seen *[]formats.Request
	// Upstream makes a remote repository's GET read the file through the host's remote fetcher, as a format's remote route does, so
	// that the engine's steps (the delivery rules by path, kit check 23's path variant) run over it; false answers 204.
	Upstream bool
	// Err is what the handler returns in place of its 204, nil for none: the 404 of a file the route found nothing for.
	Err error
}

// Descriptor implements formats.Format.
func (Files) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: FilesID, DisplayName: "Test files", Classes: []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout: string(FilesID), ProtocolBasePath: catalog.FilesBasePath, PatternSubject: formats.SubjectPath,
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeProblem},
		},
		ContractVersion:  formats.ContractVersion,
		NoProbe:          "a fixture format of the platform's tests",
		DownloadUnit:     formats.DownloadUnitFile,
		MaxDocumentBytes: 1 << 20,
	}
}

// FilesRoute is the name of the route of [Files].
const FilesRoute = "testfiles.get"

// Routes implements formats.Format.
func (g Files) Routes() []formats.Route {
	return []formats.Route{{
		Name: FilesRoute, Method: http.MethodGet, Template: "/{path...}", Examples: []string{"tools/x.zip"},
		Action: formats.ActionRead, Kind: formats.Download, Classes: []formats.Class{formats.Remote, formats.Virtual}, Handler: g.record,
	}}
}

func (g Files) record(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if g.Seen != nil {
		*g.Seen = append(*g.Seen, *rq)
	}
	if g.Upstream && rq.Repo.Class == formats.Remote {
		return rq.Host.Remote().Artifact(ctx, rq, rq.Path, formats.Digests{}, w)
	}
	if g.Err != nil {
		return g.Err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Match implements formats.Format.
func (g Files) Match(method, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(g.Routes(), method, path)
}

// Classify implements formats.Format: every file is content, a folder and the root the listing.
func (Files) Classify(p formats.Path) formats.PathInfo {
	if p.Folder || p.Path == "" {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	return formats.PathInfo{Kind: formats.Content}
}

// PackageDocumentPath implements formats.Format: the format has no package names.
func (Files) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// Remote implements formats.Format.
func (Files) Remote() formats.RemoteAdapter { return filesRemote{} }

// Virtual implements formats.Format.
func (Files) Virtual() formats.VirtualAdapter { return filesVirtual{} }

// Signatures implements formats.Format.
func (Files) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a fixture format of the platform's tests", "a fixture format of the platform's tests")
}

// filesRemote and filesVirtual are the adapters the classes need; the dispatcher's tests never call them.
type (
	filesRemote  struct{ formats.RemoteAdapter }
	filesVirtual struct{ formats.VirtualAdapter }
)
