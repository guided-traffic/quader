package v1

import (
	"context"
	"net/http"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// PackageScriptReader reads the scripts the package files of a version carry (*formathost.PackageScripts, R-UI-221): rows only, never a
// blob or an upstream.
type PackageScriptReader interface {
	// Carries reports whether the package files of a format carry scripts Quader keeps.
	Carries(format string) bool
	// Scripts answers the file at path of the version in the repository, or the first without a path, the version's package files there,
	// and the scripts of the file; ok is false where the repository holds no such file.
	Scripts(ctx context.Context, repo formats.RepoRef, pkg, version, path string) (file formats.ScriptFile, files []formats.ScriptFile, scripts []scripttext.Script, ok bool, err error)
}

// scriptsMaxFile bounds the path of a package file a reader asks for, in characters.
const scriptsMaxFile = 1024

// GetPackageVersionScripts implements GET /api/v1/packages/{packageId}/versions/{version}/scripts (R-UI-221): what the package runs on
// the machine that installs it is a fact of the artifact, so whoever reads the version reads it and the wiki rule is not asked.
func (s *Server) GetPackageVersionScripts(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	params gen.GetPackageVersionScriptsParams,
) {
	out, err := s.versionScripts(r, id, version, params)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeTagged(w, r, out)
}

func (s *Server) versionScripts(r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	params gen.GetPackageVersionScriptsParams,
) (gen.PackageVersionScripts, error) {
	var out gen.PackageVersionScripts
	ps, err := s.packageServices()
	if err != nil {
		return out, err
	}
	st := s.o.PackageScripts
	if st == nil {
		return out, unavailable("The scripts of package files")
	}
	format, name, ok := view.ParseID(id)
	if !ok || !st.Carries(format) {
		return out, docsNotFound()
	}
	path := ""
	if params.File != nil {
		path = *params.File
	}
	if utf8.RuneCountInString(path) > scriptsMaxFile {
		return out, refusedParam(errs.AtMost("file", scriptsMaxFile, errs.UnitCharacters))
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}, ExactName: name})
	if err != nil {
		return out, err
	}
	d, found, err := ps.View.Version(ctx, sc, format, name, version)
	if err != nil {
		return out, err
	}
	if !found {
		return out, docsNotFound()
	}
	held := map[qname.Repo]string{}
	for _, e := range d.Repositories {
		held[e.Repo] = e.Class
	}
	cands, err := s.docsCandidates(ctx, ps, held, params.Repository, name, version)
	if err != nil {
		return out, err
	}
	return firstScripts(ctx, st, format, cands, params.Repository, name, version, path)
}

// firstScripts answers the scripts of the first candidate that holds the package file, named by the repository asked for as repoName says.
func firstScripts(ctx context.Context, st PackageScriptReader, format string, cands []repository.Repository, asked *gen.DocRepository,
	name, version, path string,
) (gen.PackageVersionScripts, error) {
	for i := range cands {
		ref := formats.RepoRef{ID: cands[i].NumericID(), Name: cands[i].Name, Class: cands[i].Class, Format: formats.ID(format)}
		file, files, scripts, ok, err := st.Scripts(ctx, ref, name, version, path)
		if err != nil {
			return gen.PackageVersionScripts{}, errs.Wrap(err, "api.getPackageVersionScripts")
		}
		if ok {
			return scriptsOf(repoName(ctx, asked, cands[i]), file, files, scripts), nil
		}
	}
	return gen.PackageVersionScripts{}, docsNotFound()
}

func scriptsOf(repo string, file formats.ScriptFile, files []formats.ScriptFile, scripts []scripttext.Script) gen.PackageVersionScripts {
	out := gen.PackageVersionScripts{
		Repository: repo, File: file.Path, Files: make([]gen.PackageScriptFile, 0, len(files)),
		State: gen.PackageVersionScriptsState(file.State), Items: make([]gen.PackageScript, 0, len(scripts)),
	}
	for _, f := range files {
		out.Files = append(out.Files, gen.PackageScriptFile{Path: f.Path, Label: f.Label})
	}
	for _, x := range scripts {
		//nolint:gosec // counts of bounded texts (scripttext.Max, MaxName, MaxInterpreter)
		lines, bidi, controls := int32(x.Lines), int32(x.Bidi), int32(x.Controls)
		e := gen.PackageScript{
			Name: x.Name, Interpreter: x.Interpreter, Kind: gen.PackageScriptKind(x.Kind), Size: x.Size, Bidi: bidi, Controls: controls,
		}
		if x.Kind == scripttext.Text {
			e.Text, e.Lines = &x.Text, &lines
		}
		if x.Rewritten {
			e.Rewritten = &x.Rewritten
		}
		out.Items = append(out.Items, e)
	}
	return out
}
