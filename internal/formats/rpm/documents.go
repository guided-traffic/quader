package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// documentOf reads the root and the name of an attached document's path (R-RPM-011): the directory it lies in, "" for the top.
func documentOf(p string) (root, name string, ok bool) {
	rp, ok := parsePath(p)
	if !ok || rp.kind != kindDocument {
		return "", "", false
	}
	return strings.Join(rp.segs[:len(rp.segs)-1], "/"), rp.file, true
}

// documentMedia is the media type an attached document is served with.
func documentMedia(name string) string {
	if name == repodata.NameModules {
		return "application/yaml"
	}
	return "text/xml; charset=utf-8"
}

// handleDocument is GET and HEAD of a root's attached document (R-RPM-011): the file as it was uploaded, after the read check of its
// path, with the SHA-256 as its ETag. A root that holds none answers 404, the not found of a hidden item. A remote's and a virtual's
// files of these names are packages RPM-6's and RPM-8's.
func (f *Format) handleDocument(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Repo.Class == formats.Remote {
		// A remote's comps.xml beside its packages is a file of its upstream's tree (R-RPM-014).
		return f.serveRemote(ctx, rq, w)
	}
	if rq.Endpoint.Exposure != nil {
		// An advisory, a group or a module names packages the endpoint may hide (R-RPM-029, Q-RPM-93): after the read check of the path,
		// the 404 of a document the root does not hold.
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return err
		}
		return errs.NotFoundBecause("an endpoint with exposure rules serves no attached document")
	}
	if rq.Repo.Class == formats.Virtual {
		// A virtual repository's own documents are merged into its metadata (R-RPM-020); the file beside a root is its first member's.
		return f.serveVirtualFile(ctx, rq, w, documentMedia(path.Base(rq.Path.Path)))
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	root, name, ok := documentOf(rq.Path.Path)
	if !ok {
		return errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	d, found, err := st.Document(ctx, rq.RepoRef().ID, root, name)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the root holds no " + name)
	}
	etag := `"` + hex.EncodeToString(d.SHA256[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", documentMedia(name))
	h.Set("Cache-Control", cacheRevalidate)
	h.Set("Last-Modified", d.UploadedAt.UTC().Format(http.TimeFormat))
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(d.Body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(d.Body)
	}
	return nil
}

// DocumentAnswer is the body of an attached document's upload (R-RPM-011): its path, its root, its digest and size, and the root's
// change sequence after the commit, which `GET …/index?waitFor=<root>:<changeSeq>` waits for (R-RPM-012, R-API-090).
type DocumentAnswer struct {
	Path      string `json:"path"`
	Root      string `json:"root"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	ChangeSeq int64  `json:"changeSeq"`
}

// handleDocumentPut is PUT of a root's attached document (R-RPM-011): deploy on its path, the root at the folder depth (422
// rpm_path_depth), at most MaxDocumentBytes (413), of its kind (422 rpm_document_invalid); then it is written or replaces the root's
// document of the name in one transaction, which enqueues the root's build. 201 for a new document, 200 for a replacement. A document is
// no package: no scan, no version.
func (f *Format) handleDocumentPut(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	root, name, repoID, depth, st, err := f.documentWrite(ctx, rq, formats.ActionDeploy)
	if err != nil {
		return err
	}
	body, err := untrusted.ReadAll(rq.Body, MaxDocumentBytes)
	if err != nil {
		return refusal(err)
	}
	if err := checkDocument(ctx, name, body); err != nil {
		return err
	}
	var created bool
	var seq int64
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, _ formats.PackageWriter) error {
		if err := sameDepth(ctx, st, tx, repoID, depth); err != nil {
			return err
		}
		var err error
		if created, err = st.PutDocument(ctx, tx, repoID, root, name, body); err != nil {
			return err
		}
		return st.RootSeq(ctx, tx, repoID, root, func(s int64) { seq = s })
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	sum := sha256Hex(body)
	out, err := json.Marshal(DocumentAnswer{Path: rq.Path.Path, Root: root, SHA256: sum, Size: int64(len(body)), ChangeSeq: seq})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(out)
	return err
}

// handleDocumentDelete is DELETE of a root's attached document (R-RPM-011): delete on its path; the next build of the root lists it no
// more. 204, or 404 for a root that holds none.
func (f *Format) handleDocumentDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	root, name, repoID, _, st, err := f.documentWrite(ctx, rq, formats.ActionDelete)
	if err != nil {
		return err
	}
	var found bool
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, _ formats.PackageWriter) (err error) {
		found, err = st.DeleteDocument(ctx, tx, repoID, root, name)
		return err
	})
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the root holds no " + name)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// documentWrite decides what every write of an attached document decides before its body: a local repository, the permission on the
// path, and the root at the folder depth.
func (f *Format) documentWrite(ctx context.Context, rq *formats.Request, a formats.Action) (root, name string, repoID int64, depth int, st Store, err error) {
	if rq.Repo.Class != formats.Local {
		return "", "", 0, 0, nil, notLocal()
	}
	root, name, ok := documentOf(rq.Path.Path)
	if !ok {
		return "", "", 0, 0, nil, errs.E(errs.NotFound, errs.CodeRPMNotFound, "The path is not one of this RPM repository.")
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{a}}); err != nil {
		return "", "", 0, 0, nil, err
	}
	depth = SettingsOf(rq.Repo.Config).Depth
	if !build.AtDepth(root, depth) {
		return "", "", 0, 0, nil, documentDepth(name, depth)
	}
	st, err = hostPort(rq.Host)
	return root, name, rq.RepoRef().ID, depth, st, err
}

// sameDepth refuses a write that a change of the folder depth overtook (Q-RPM-45): the depth it read is not the one its transaction
// holds under the share lock of the repository's row.
func sameDepth(ctx context.Context, st Store, tx formats.Tx, repoID int64, depth int) error {
	now, err := st.LockDepth(ctx, tx, repoID)
	if err != nil {
		return err
	}
	if now != depth {
		return errs.E(errs.Conflict, errs.CodeRPMDepthConflict,
			"The folder depth of the repository changed from "+strconv.Itoa(depth)+" to "+strconv.Itoa(now)+" while this upload ran; upload it again.")
	}
	return nil
}

// checkDocument holds an attached document to its kind (R-RPM-011): what the merge of a virtual repository reads of it reads.
func checkDocument(ctx context.Context, name string, body []byte) error {
	err := repodata.CheckAttached(ctx, name, bytes.NewReader(body), repodata.DefaultLimits())
	var re *repodata.Error
	if errors.As(err, &re) {
		return errs.E(errs.Unprocessable, errs.CodeRPMDocumentInvalid, "The file is no "+name+" Quader takes: "+re.Rule+".")
	}
	return refusal(err)
}

// documentDepth refuses an attached document that does not lie directly in a root of the folder depth.
func documentDepth(name string, depth int) error {
	where := "at the top of the repository, its one root (rpm.depth 0)"
	if depth > 0 {
		where = "directly in a root, a folder " + strconv.Itoa(depth) + " levels below the repository (rpm.depth)"
	}
	return errs.E(errs.Unprocessable, errs.CodeRPMPathDepth, "An attached "+name+" lies "+where+".")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
