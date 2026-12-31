package terraform

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// publish is what the upload hands OnCommit with the commit of the archive.
type publish struct {
	module  Module
	version string
	archive string
	// doc is what the archive documents, read in the pass that checked it (R-TF-022).
	doc   moduledoc.Module
	guard publishGuard
}

// uploadAnswer is the body of a publish (R-TF-004).
type uploadAnswer struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	System    string `json:"system"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Archive   string `json:"archive"`
}

// upload is PUT upload/modules/<ns>/<name>/<system>/<version> (R-TF-004): the body is the archive. Its first bytes complete the path it is
// stored at, on which the caller's deploy is decided before the body is spooled (Q-TF-160); it is then read once into the spool, checked
// as untrusted input outside any transaction, and committed at that path. What decides the version runs again inside the commit
// (OnCommit): the package row lock, the tombstone and the immutability of the number. The same bytes again answer 200 with the stored
// version, other bytes 409, a deleted number 409. The first version of a name passes the shadowing check first (R-TF-020). Sent to a
// virtual repository, the publish reaches this handler on its deploy target (R-REPO-021).
func (f Format) upload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	m, ok := ParseModule(rq.Params.Get(paramNamespace), rq.Params.Get(paramName), rq.Params.Get(paramSystem))
	if !ok {
		return invalidName("The module address " + quote(rq.Params.Get(paramNamespace)+"/"+rq.Params.Get(paramName)+"/"+rq.Params.Get(paramSystem)) +
			" is outside the grammar: a namespace and a name are 1 to 64 ASCII letters, digits, - and _, starting and ending with a letter or a " +
			"digit; a target system is 1 to 64 lower-case letters and digits.")
	}
	sv, err := version.ParseUpload(rq.Params.Get(paramVersion))
	if err != nil {
		return invalidVersion(rq.Params.Get(paramVersion))
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	body := bufio.NewReader(rq.Body)
	head, err := body.Peek(len(magicZip))
	if err != nil && !errors.Is(err, io.EOF) {
		return ioError(err)
	}
	typ := archiveType(head)
	if typ == "" {
		return neitherArchive()
	}
	pkg, ver := m.Package(), sv.String
	path := ArchivePath(pkg, ver, typ)
	target := formats.Target{Package: pkg, Version: ver, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, body, formats.IngestOptions{Length: rq.ContentLength})
	if err != nil {
		return ioError(err)
	}
	lim := f.Descriptor().Limits
	actx, cancel := lim.Context(ctx)
	_, doc, err := readArchive(actx, sp, lim)
	cancel()
	if err != nil {
		return err
	}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, pkg)
	if err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	if dead, err := st.Tombstoned(ctx, nil, repo.ID, pkg, ver); err != nil {
		return err
	} else if dead {
		return versionDeleted(m.Display(), ver)
	}
	sum := sp.Digests().SHA256
	for _, v := range live {
		if v.Version != ver {
			continue
		}
		stored := ArchivePath(pkg, ver, archiveOf(v.Attributes))
		it, found, err := rq.Host.Items().Stat(ctx, repo, formats.Path{Path: stored})
		if err != nil {
			return err
		}
		if found && sameDigest(it.Digests.SHA256, sum) {
			return writeUploadAnswer(w, http.StatusOK, m, ver, sum, archiveOf(v.Attributes))
		}
		return versionExists(m.Display(), ver)
	}
	guard, err := checkShadowing(ctx, rq, pkg, formats.OwnVersions(live))
	if err != nil {
		return err
	}
	p := &publish{module: m, version: ver, archive: typ, doc: doc, guard: guard}
	insp := &formats.Inspection{Package: pkg, Version: ver, Properties: properties(m, typ), Payload: p}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{
		Path: formats.Path{Path: path}, MediaType: MediaTypeOf(typ), CreateOnly: true, Inspection: insp, Payload: p,
	}); err != nil {
		return err
	}
	return writeUploadAnswer(w, http.StatusCreated, m, ver, sum, typ)
}

// properties are the read-only properties of an archive (FMT-008).
func properties(m Module, typ string) map[string]string {
	return map[string]string{
		"terraform.kind": "module", "terraform.namespace": m.Namespace, "terraform.name": m.Name, "terraform.system": m.System,
		"terraform.archive": typ,
	}
}

func writeUploadAnswer(w http.ResponseWriter, status int, m Module, ver string, sum []byte, typ string) error {
	body, err := json.Marshal(uploadAnswer{
		Namespace: m.Namespace, Name: m.Name, System: m.System, Version: ver, SHA256: hex.EncodeToString(sum), Archive: typ,
	})
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return nil
}

// Inspect reads an upload that enters the repository by another way than the upload route, and is the reader the conformance kit
// and its crafted inputs drive (R-TF-004): the archive rules of readArchive. The upload route reads the archive itself before the
// commit and hands the inspection over.
func (Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	actx, cancel := in.Limits.Context(ctx)
	defer cancel()
	if _, _, err := readArchive(actx, in.Body, in.Limits); err != nil {
		return nil, err
	}
	s, ok := ParsePath(in.Path.Path)
	if !ok || s.Archive == "" {
		return &formats.Inspection{}, nil
	}
	return &formats.Inspection{Package: s.Package, Version: s.Version}, nil
}
