package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/repository"
)

// DeployRequest is one PUT of /files/ (R-STOR-007).
type DeployRequest struct {
	Repo qname.Repo
	// Path is the canonical path; Folder says the request ended in a slash and
	// creates an explicit folder.
	Path repository.Cleaned
	Body io.Reader
	// ContentLength is the declared length, -1 when unknown.
	ContentLength int64
	// MediaType is stored with the item (Content-Type); "" stores none.
	MediaType string
	// Expect are the digests the client announced (Repr-Digest).
	Expect items.Expected
	// CreateOnly is If-None-Match: * (R-API-012): an existing path answers 412.
	CreateOnly bool
	// Literal stores the body as a file at its path even where the path names a checksum file of a format that answers them
	// (storage.md R-STOR-010, Q-STOR-642): the UI's upload, whose user means the file.
	Literal bool
	// BeginCommit, when set, runs right before the commit protocol, once the body
	// has arrived: the server then lets the request finish past the shutdown
	// deadline (R-ARCH-024 step 5).
	BeginCommit func()
	// ByChecksum is the form of a deploy by checksum (storage.md R-STOR-008), ChecksumNone for an upload of the body.
	ByChecksum ChecksumMode
	// Properties are the properties the deploy carries, from the header Quader-Properties and the matrix parameters
	// (R-STOR-009), each held to the rules of a key and a value already; nil for none. They need `annotate` besides `deploy`,
	// decided before the body is read, and are written to the file in the commit transaction.
	Properties properties.Set
}

// DeployResult is the outcome of a deploy.
type DeployResult struct {
	// Created is true for 201, false for 200 (an identical re-upload, or an
	// existing folder).
	Created bool
	// Overwritten says that different content replaced an existing file.
	Overwritten bool
	Item        items.Item
	// Repo is the repository the deploy wrote to: the addressed one, or a virtual repository's deploy target (R-REPO-021), which
	// the answer's Location names (Q-REPO-544).
	Repo qname.Repo
	// Sidecar is set when the deploy was the upload of a checksum file (storage.md R-STOR-010), which stores no item: Item is the
	// file it was checked against, the zero item while it waits for that file.
	Sidecar *SidecarOutcome
}

// Deploy implements R-STOR-007, R-ARCH-014 and R-GENERIC-004: the coarse check
// before the body is read, the format's answer to a raw deploy (a format with a
// protocol of its own takes nothing through /files/, Q-ARCH-223), the admission of
// the path, the spool and the single hashing pass, the fine check (`overwrite`
// when different content replaces a file) before anything reaches the object
// store, and the commit of the item store (R-STOR-005) with the item rows, the
// event and the audit of the allowed write in one transaction. A deploy addressed to a virtual repository is its deploy target's
// (R-REPO-021).
func (s *Service) Deploy(ctx context.Context, c Caller, req DeployRequest) (DeployResult, error) {
	if req.Path.Path == "" {
		return DeployResult{}, errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root is neither a file nor a folder that can be created.")
	}
	t := s.locateWrite(ctx, req.Repo, req.Path.Path, req.Path.Folder)
	// A virtual repository without a deploy target is the decision's 405 no_deploy_target to a caller its gate let through (R-REPO-021).
	dec, err := c.decide(ctx, req.Repo, req.Path.Path, t.class, authz.KindWrite, req.actions()...)
	if err != nil {
		return DeployResult{}, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return DeployResult{}, err
	}
	repo, err := t.resolved(true)
	if err != nil {
		return DeployResult{}, err
	}
	if repo, err = writtenTo(repo, true); err != nil {
		return DeployResult{}, err
	}
	res, err := s.deployInto(ctx, c, repo, req, t.class, dec)
	res.Repo = repo.Name
	return res, err
}

// locateWrite is [Service.locate] for a deploy: a path of a virtual repository is classified as its deploy target's format gives it,
// because the decision point decides the write on the target with that coordinate (R-AUTHZ-009 rule 5, R-EP-014), whatever the virtual
// repository's own format (a virtual repository of a format served at /files/ takes a target of every format, Q-REPO-543).
func (s *Service) locateWrite(ctx context.Context, key qname.Repo, path string, folder bool) target {
	t := s.locate(ctx, key, path, folder)
	if t.err == nil && t.repo.Class == repository.Virtual {
		if dt, ok := t.repo.DeployTarget(); ok {
			t.class = s.classify(dt, path, folder)
		}
	}
	return t
}

// writtenTo is the repository a deploy addressed to repo writes to: a local repository itself, a virtual repository's deploy target
// (R-REPO-021, Q-REPO-544), whose write it is in full from here on (its format's answer, its patterns, its checksum files, its items),
// and a refusal for a remote repository (notServed).
func writtenTo(repo repository.Repository, byMethod bool) (repository.Repository, error) {
	if repo.Class == repository.Virtual {
		t, err := repo.WriteTarget()
		if err != nil {
			return repository.Repository{}, err
		}
		repo = t
	}
	if repo.Class != repository.Local {
		return repository.Repository{}, notServed(repo, byMethod, "A "+string(repo.Class)+" repository does not accept deploys.")
	}
	return repo, nil
}

// notServed is the refusal of an operation the repository's class does not serve: 422 not_applicable in the management API
// (Q-ARCH-1519), and at /files/, where the request's method is the operation (byMethod), 405 with the methods the repository serves
// there.
func notServed(repo repository.Repository, byMethod bool, detail string) error {
	if byMethod {
		return errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, detail, errs.WithAllow(repository.FilesMethods(repo.Class)...))
	}
	return errs.E(errs.Unprocessable, errs.CodeNotApplicable, detail)
}

// deployInto is the deploy into the local repository repo, decided with dec on the path class pc.
func (s *Service) deployInto(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, pc PathClass, dec authz.Decision) (DeployResult, error) {
	// Before the body is read, so a refused upload spools nothing and sends no
	// 100 Continue; a folder is refused as a file is, because an empty folder at a
	// path the format writes would block its next write there.
	if err := s.rawDeploy(repo); err != nil {
		return DeployResult{}, err
	}
	if !admits(repo, req.Path.Path, req.Path.Folder, pc) {
		return DeployResult{}, errs.E(errs.Forbidden, errs.CodeNotAdmitted, "The path is not admitted by the include and exclude patterns of the repository.")
	}
	if len(req.Properties) > 0 {
		if req.Path.Folder {
			return DeployResult{}, errs.E(errs.Invalid, errs.CodeInvalid,
				"A folder is created without properties; set a folder's properties through the properties API (PATCH …/properties?path=).")
		}
		if err := req.Properties.CheckReserved(s.Reserved()); err != nil {
			return DeployResult{}, err
		}
	}
	if req.ByChecksum == ChecksumExplicit {
		if err := checkExplicit(req); err != nil {
			return DeployResult{}, err
		}
	}
	if file, alg, ok, err := s.sidecarPath(ctx, repo, req); err != nil {
		return DeployResult{}, err
	} else if ok {
		return s.deploySidecar(ctx, c, repo, req, file, alg)
	}
	if req.Path.Folder {
		return s.deployFolder(ctx, c, repo, req, pc, dec)
	}
	// What is stored is measured in full, the ending of a checksum file's name included, which CleanPath left out (Q-GENERIC-21220).
	if err := repository.CheckPath(req.Path.Path); err != nil {
		return DeployResult{}, err
	}
	// A deploy by checksum links stored content before a byte of the body is read (R-STOR-008); the transparent form uploads the
	// body when there is nothing it may link.
	if req.ByChecksum != ChecksumNone {
		if res, linked, err := s.deployLinked(ctx, c, repo, req, pc, dec); linked || err != nil {
			return res, err
		}
	}
	return s.deployFile(ctx, c, repo, req, pc, dec)
}

// maxUpload reads the repository's own upload limit, storage.maxUploadSize of its document
// in bytes (R-STOR-004 admission); zero means none. A value that is not a
// non-negative integer cannot be a limit someone meant to lift: the repository
// refuses the upload (fails closed) instead of reading it as "none". The
// management API refuses to store such a value; this guards a document that
// predates the rule or was written around it.
func maxUpload(repo repository.Repository) (int64, error) {
	var doc struct {
		Storage struct {
			MaxUploadSize json.RawMessage `json:"maxUploadSize"`
		} `json:"storage"`
	}
	if len(repo.Config) == 0 {
		return 0, nil
	}
	if err := json.Unmarshal(repo.Config, &doc); err != nil {
		return 0, invalidUploadLimit()
	}
	raw := bytes.TrimSpace(doc.Storage.MaxUploadSize)
	if len(raw) == 0 {
		return 0, nil
	}
	n, err := strconv.ParseUint(string(raw), 10, 63)
	if err != nil {
		return 0, invalidUploadLimit()
	}
	return int64(n), nil
}

func invalidUploadLimit() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The repository's upload limit (storage.maxUploadSize) is not a non-negative integer; uploads are refused until it is corrected.")
}

func (s *Service) deployFile(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, pc PathClass, dec authz.Decision) (DeployResult, error) {
	limit, err := maxUpload(repo)
	if err != nil {
		return DeployResult{}, err
	}
	// The repository's and its project's storage quota, before a byte of the body is read (R-STOR-029).
	if err := s.quota.Admit(ctx, repository.QuotaTarget(repo), req.ContentLength); err != nil {
		return DeployResult{}, err
	}
	sp, err := s.items.Spool(ctx, req.Body, items.IngestOptions{
		ContentLength: req.ContentLength, MaxSize: limit, Expect: req.Expect, Caller: items.UploaderOf(c.Subject.UploaderKey()),
	})
	if err != nil {
		return DeployResult{}, err
	}
	defer sp.Close()
	// The body may have taken minutes: what follows is decided on the index of
	// this moment (R-AUTHZ-015), not on the one the request began with.
	if c, err = c.afterBody(ctx, req.Repo); err != nil {
		return DeployResult{}, err
	}

	spec, err := s.commitSpec(ctx, c, repo, req, pc, dec, sp)
	if err != nil {
		return DeployResult{}, err
	}
	res, err := s.items.Commit(ctx, spec)
	return deployed(ctx, c, req, pc, res, err)
}

// commitSpec makes the fine check of a deploy of the content sp at the request's path and the commit of it (R-ARCH-014 steps 5 and 6),
// for an upload and for a deploy by checksum alike: an existing file with other content needs `overwrite` as well, the decision is
// made again on the caller's index, and whether `overwrite` is held for a path that appears meanwhile is settled, all before the commit
// transaction opens.
func (s *Service) commitSpec(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, pc PathClass, dec authz.Decision,
	sp *items.Spooled,
) (items.CommitSpec, error) {
	ref, path := items.RepoOf(repo), req.Path.Path
	// The fine check runs before the object is written (R-ARCH-014 step 5): an
	// existing item with other content needs `overwrite` as well.
	existing, found, err := s.items.Live(ctx, ref, path)
	if err != nil {
		return items.CommitSpec{}, err
	}
	overwriteChecked := false
	if found {
		switch {
		case existing.Kind != items.KindFile:
			return items.CommitSpec{}, items.PathConflict("the path is a folder")
		case req.CreateOnly:
			return items.CommitSpec{}, items.CreateOnlyFailed()
		case existing.Digest != sp.SHA256:
			if dec, err = c.decide(ctx, req.Repo, path, pc, authz.KindWrite, append(req.actions(), authz.Overwrite)...); err != nil {
				return items.CommitSpec{}, err
			}
			overwriteChecked = true
		}
	}
	if !overwriteChecked {
		// The commit-time re-check of R-AUTHZ-015: the body may have taken minutes,
		// and a grant removed meanwhile stops the write, new file or identical
		// re-upload alike. It runs before the commit transaction opens, because a
		// stale index makes a decision wait (R-ARCH-019).
		if dec, err = c.decide(ctx, req.Repo, path, pc, authz.KindWrite, req.actions()...); err != nil {
			return items.CommitSpec{}, err
		}
	}
	// A concurrent upload may create the path between the check above and the
	// link step, which then replaces content. Whether `overwrite` is held is
	// settled here, outside the transaction, so no decision waits for the index
	// inside it while it holds the blob row and the item (R-STOR-007, R-ARCH-019).
	overwriteOK := overwriteChecked
	if !overwriteOK {
		if overwriteOK, err = c.mayOverwrite(ctx, req.Repo, path, pc); err != nil {
			return items.CommitSpec{}, err
		}
	}

	// The checksum files the uploader sent before the file are checked in the commit (R-STOR-010).
	pending := s.applySidecars(repo, c, sp)
	return items.CommitSpec{
		Repo: repo, Path: req.Path, Spooled: sp, MediaType: req.MediaType, Declared: req.Expect,
		Origin: items.OriginUpload, CreateOnly: req.CreateOnly, MayOverwrite: overwriteOK,
		// A person's overwrite keeps what it replaces in the trash can (storage.md Q-STOR-746).
		TrashReplaced: true,
		Actor:         c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		Extra: func(ctx context.Context, tx meta.Tx, it items.Ref) error {
			if err := pending(ctx, tx, it); err != nil {
				return err
			}
			return c.Access.RecordAllowed(ctx, tx, coordinate(req.Repo, path, pc, authz.KindWrite, req.actions()...), dec)
		},
		BeginCommit: req.BeginCommit, Properties: req.Properties,
	}, nil
}

// deployed is the result of a deploy's commit: a path that appeared meanwhile while the caller holds `deploy` only is the refusal of
// `overwrite`, decided and audited as any other.
func deployed(ctx context.Context, c Caller, req DeployRequest, pc PathClass, res items.CommitResult, err error) (DeployResult, error) {
	if errors.Is(err, items.ErrOverwriteDenied) {
		if _, err = c.decide(ctx, req.Repo, req.Path.Path, pc, authz.KindWrite, authz.Deploy, authz.Overwrite); err == nil {
			err = errForbidden(authz.Overwrite, req.Repo, req.Path.Path)
		}
	}
	if err != nil {
		return DeployResult{}, err
	}
	return DeployResult{Created: res.Created, Overwritten: res.Overwritten, Item: res.Item}, nil
}

// mayOverwrite says whether the caller holds `overwrite` on the path, without an
// audit event: it is asked in case a concurrent upload makes the deploy an
// overwrite, which usually does not happen. PathsAllowed is the non-auditing
// evaluation.
func (c Caller) mayOverwrite(ctx context.Context, repo qname.Repo, path string, pc PathClass) (bool, error) {
	same := func(string) (string, string) { return pc.Package, pc.Version }
	ok, err := c.Access.PathsAllowed(ctx, coordinate(repo, path, pc, authz.KindWrite), authz.Overwrite, []string{path}, same)
	if err != nil {
		return false, err
	}
	return len(ok) == 1 && ok[0], nil
}

func (s *Service) deployFolder(ctx context.Context, c Caller, repo repository.Repository, req DeployRequest, pc PathClass, dec authz.Decision) (DeployResult, error) {
	if req.ContentLength != 0 {
		var one [1]byte
		if n, err := io.ReadFull(req.Body, one[:]); n > 0 || (err != nil && !errors.Is(err, io.EOF)) {
			return DeployResult{}, errs.E(errs.Invalid, errs.CodeInvalid, "A folder is created with an empty body.")
		}
	}
	res, err := s.items.CreateFolder(ctx, items.FolderSpec{
		Repo: repo, Path: req.Path.Path, CreateOnly: req.CreateOnly, Actor: c.Actor,
		Extra: c.recorder(req.Repo, req.Path.Path, pc, dec, authz.Deploy),
	})
	if err != nil {
		return DeployResult{}, err
	}
	return DeployResult{Created: res.Created, Item: res.Item}, nil
}

// actions are the actions a deploy needs: `deploy`, and `annotate` when it carries properties (R-STOR-009).
func (req DeployRequest) actions() []authz.Action {
	if len(req.Properties) > 0 {
		return []authz.Action{authz.Deploy, authz.Annotate}
	}
	return []authz.Action{authz.Deploy}
}

// Deployed reads the item a deploy through /files/ just stored where the repository's format served the deploy as its own publish
// (formats/npm.md R-NPM-036): the answer of that deploy describes it as the answer of every deploy does. It decides nothing: the
// deploy decided its write, and the item is the caller's own.
func (s *Service) Deployed(ctx context.Context, repoKey qname.Repo, path string) (items.Item, error) {
	repo, err := s.repos.ByName(ctx, repoKey)
	if err != nil {
		return items.Item{}, err
	}
	it, found, err := s.items.Live(ctx, items.RepoOf(repo), path)
	if err != nil {
		return items.Item{}, err
	}
	if !found {
		return items.Item{}, errs.E(errs.Internal, errs.CodeInternal, "The file the deploy stored is missing.")
	}
	return it, nil
}
