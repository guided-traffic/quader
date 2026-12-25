package huggingface

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// Preupload (R-HF-024) tells huggingface_hub how each file of an upload travels: regular, inline in the commit, or by LFS before it
// (R-HF-023, Q-HF-72); and, to a caller who may read the model, the oid of a path the branch's head holds, so the client leaves an
// unchanged file out. The card's check before a commit (R-HF-025) answers no errors: Quader checks no card (Q-HF-81).

// The bounds of a preupload and of the card's check (R-HF-038).
const (
	maxPreuploadBody  = 1 << 20
	maxPreuploadFiles = 1_000
	maxSample         = 512
	maxValidateBody   = 16 << 20
	// lfsThreshold is the size above which a file goes by LFS (Q-HF-72).
	lfsThreshold = 10_000_000
)

// The two ways a file travels (R-HF-023).
const (
	modeRegular = "regular"
	modeLFS     = "lfs"
)

// uploadMode is the way a file of the size, whose first bytes are sample, travels (R-HF-023, Q-HF-72): by LFS above 10,000,000 bytes
// or with a NUL byte in its sample, regular otherwise, an empty file included.
func uploadMode(size int64, sample []byte) string {
	if size > lfsThreshold || bytes.IndexByte(sample, 0) >= 0 {
		return modeLFS
	}
	return modeRegular
}

// preuploadFile is a file of a preupload's answer; OID is set for a path the head holds, for a caller who may read it.
type preuploadFile struct {
	Path         string `json:"path"`
	UploadMode   string `json:"uploadMode"`
	ShouldIgnore bool   `json:"shouldIgnore"`
	OID          string `json:"oid,omitempty"`
}

// preuploadAsk is a file the client asks about.
type preuploadAsk struct {
	Path   string `json:"path"`
	Sample string `json:"sample"`
	Size   int64  `json:"size"`
}

// readPreupload reads a preupload's body within its bounds: 1 MiB, 1,000 files, a sample of 512 bytes, each path a file's path. The
// sample comes back decoded, in the order of the files.
func readPreupload(r io.Reader) ([]preuploadAsk, [][]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxPreuploadBody+1))
	if err != nil {
		return nil, nil, err
	}
	bad := func(what string) error {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The preupload is refused: "+what+".")
	}
	if len(raw) > maxPreuploadBody {
		return nil, nil, bad("the body is larger than 1 MiB")
	}
	var doc struct {
		Files []preuploadAsk `json:"files"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, bad("the body is no object with files")
	}
	if len(doc.Files) > maxPreuploadFiles {
		return nil, nil, bad("it asks about more than 1,000 files")
	}
	samples := make([][]byte, len(doc.Files))
	for i, f := range doc.Files {
		if err := checkCommitPath(f.Path); err != nil {
			return nil, nil, bad("the path " + quote(f.Path) + " is no path of a file of a commit")
		}
		if f.Size < 0 || f.Size > MaxSize {
			return nil, nil, bad("the size of " + quote(f.Path) + " is out of bounds")
		}
		if base64.StdEncoding.DecodedLen(len(f.Sample)) > maxSample+2 {
			return nil, nil, bad("the sample of " + quote(f.Path) + " is longer than 512 bytes")
		}
		s, err := base64.StdEncoding.DecodeString(f.Sample)
		if err != nil || len(s) > maxSample {
			return nil, nil, bad("the sample of " + quote(f.Path) + " is no base64 of at most 512 bytes")
		}
		samples[i] = s
	}
	return doc.Files, samples, nil
}

// preupload is POST api/models/{org}/{name}/preupload/{rev} (R-HF-024): every asked path in its order, its upload mode, shouldIgnore
// false (Quader keeps no ignore rules and reads neither gitIgnore nor gitAttributes), and the oid of a path the head of the branch
// holds where the caller may read it. A path the caller may not deploy to refuses the preupload.
func (f Format) preupload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	id, rev := rq.Params.Get(paramModel), rq.Params.Get(paramRev)
	if err := authorizeModel(ctx, rq, id, rq.Route.Action); err != nil {
		return err
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	head, err := localBranch(ctx, st, rq.RepoRef().ID, id, rev, false)
	if err != nil {
		return err
	}
	asks, samples, err := readPreupload(bodyOf(rq))
	if err != nil {
		return err
	}
	// The commit decides these paths again; asked here, the client is refused before it uploads a byte (Q-HF-732).
	files := make([]string, len(asks))
	for i, a := range asks {
		files[i] = a.Path
	}
	if err := authorizeFiles(ctx, rq, id, head.Commit, files); err != nil {
		return err
	}
	out := make([]preuploadFile, len(asks))
	for i, a := range asks {
		out[i] = preuploadFile{Path: a.Path, UploadMode: uploadMode(a.Size, samples[i])}
	}
	if err := headOIDs(ctx, rq, st, id, head.VersionID, head.Commit, out); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

// headOIDs fills the oid of each answered path the head commit lists, for a caller who may read the stored file: its SHA-256 for an LFS
// file, its git blob SHA-1 for a regular one.
func headOIDs(ctx context.Context, rq *formats.Request, st Store, id string, versionID int64, commit string, out []preuploadFile) error {
	files, err := st.LocalFiles(ctx, versionID, MaxListingEntries+1)
	if err != nil {
		return err
	}
	oids := make(map[string]string, len(files))
	for _, lf := range files {
		if lf.GitSHA1 != nil {
			oids[lf.Path] = hex.EncodeToString(lf.GitSHA1[:])
		} else {
			oids[lf.Path] = hex.EncodeToString(lf.SHA256[:])
		}
	}
	var at []int
	var paths []string
	for i, o := range out {
		if _, ok := oids[o.Path]; ok {
			at = append(at, i)
			paths = append(paths, FilePath(id, commit, o.Path))
		}
	}
	if len(paths) == 0 {
		return nil
	}
	ok, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
	if err != nil {
		return err
	}
	for n, i := range at {
		if ok[n] {
			out[i].OID = oids[out[i].Path]
		}
	}
	return nil
}

// validateYAML is POST api/validate-yaml, the card's check huggingface_hub asks before a commit with README.md (R-HF-025): no errors and
// no warnings, since Quader checks no card and reads its facts bounded where it shows them (Q-HF-81, R-HF-019). The body is read to its
// bound and not parsed.
func (f Format) validateYAML(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	n, err := io.Copy(io.Discard, io.LimitReader(bodyOf(rq), maxValidateBody+1))
	if err != nil {
		return err
	}
	if n > maxValidateBody {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, "The card to check is larger than 16 MiB.")
	}
	return writeJSON(w, http.StatusOK, map[string][]string{"errors": {}, "warnings": {}})
}
