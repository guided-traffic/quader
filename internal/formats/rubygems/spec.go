package rubygems

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// handleSpec is GET and HEAD of quick/Marshal.4.8/<full>.gemspec.rz (R-GEMS-006): zlib of the Marshal of the file's kept specification,
// which gem install loads before it downloads the .gem. Rendered at each request from the kept fields; nothing is stored beside the .gem.
// A file the repository does not list (one of a yanked version included) or that the caller may not read is 404. A remote's .rz is the
// upstream's, kept once fetched (handleRemoteFile).
func (f *Format) handleSpec(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Virtual {
		return f.handleVirtualFile(ctx, rq, w, names.ParseSpecPath(rq.Path.Path), f.handleSpec)
	}
	if rq.Repo.Class == formats.Remote {
		readings := names.ParseSpecPath(rq.Path.Path)
		if len(readings) == 0 {
			return notFound("file " + rq.Path.Path)
		}
		return f.handleRemoteFile(ctx, rq, w, readings, false)
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	row, err := heldFile(ctx, rq, st, names.ParseSpecPath(rq.Path.Path))
	if err != nil {
		return err
	}
	var spec gemfile.Spec
	if err := json.Unmarshal(row.Spec, &spec); err != nil {
		return err
	}
	body := marshal.SpecRZ(spec)
	sum := sha256.Sum256(body)
	return writeDoc(immutableWriter{w}, rq, mediaBytes, body, hex.EncodeToString(sum[:]))
}

// heldFile finds the live file of an unyanked version that a path's readings name, the first the repository holds (names.ParseFull), and
// decides the caller's read of it on the path asked. A file of no reading is 404.
func heldFile(ctx context.Context, rq *formats.Request, st Store, readings []names.Full) (rows.File, error) {
	repoID := rq.RepoRef().ID
	for _, r := range readings {
		row, found, err := st.Spec(ctx, repoID, names.Fold(r.Name), r.Version.String(), r.Platform)
		if err != nil {
			return rows.File{}, err
		}
		if !found || row.Name != r.Name || row.Yanked {
			continue
		}
		target := formats.Target{Package: r.Name, Version: row.Version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return rows.File{}, err
		}
		return row, nil
	}
	// The read of the path decides first, so a caller who may not read it learns nothing of the gem.
	target := formats.Target{Package: rq.Params.Get(paramName), Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return rows.File{}, err
	}
	return rows.File{}, notFound("file " + rq.Params.Get(paramFull))
}

// fileCacheControl is the Cache-Control of a .gem and a .rz (R-GEMS-010): a file is published once, so its bytes never change and a client
// keeps them for a year. Private: whether the anonymous principal may read the file is a decision of the repository's policies, which a
// shared cache cannot follow.
const fileCacheControl = "private, max-age=31536000, immutable"

// immutableWriter sets the Cache-Control of a file published once on the status line of an answer that carries or validates it: the
// core's serving sets the revalidation header of a stored file, which a file of a version published once outgrows.
type immutableWriter struct{ http.ResponseWriter }

func (w immutableWriter) WriteHeader(code int) {
	switch code {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		w.Header().Set("Cache-Control", fileCacheControl)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w immutableWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
