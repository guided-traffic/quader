package huggingface

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// create_repo and delete_repo of a local repository (R-HF-022). A model is created with a first commit on main that holds no file
// (Q-HF-73), so its model info, its refs and a new branch work at once; it is removed with every commit, file and name in one trash
// operation (R-HF-036).

// errModelExists is the refusal of a create whose model exists: the route answers 409 with the model's URL.
var errModelExists = errors.New("huggingface: the model exists")

// codeModelExists is the code of the restore of a model whose ID was created again since (Q-HF-80).
const codeModelExists = "model_exists"

// firstSummary is the summary of a model's first commit, as the Hub names it.
const firstSummary = "initial commit"

// repoBody is the body of create_repo and delete_repo: the ID's two parts, the type, and the visibility a create asks.
type repoBody struct {
	Name         string `json:"name"`
	Organization string `json:"organization"`
	Type         string `json:"type"`
	Visibility   string `json:"visibility"`
}

// repoID places the model of a create or delete (R-HF-022, Q-HF-73): {organization}/{name}, and {username}/{name} without an
// organization, since the client refuses a URL of one segment. A type other than model, an ID outside R-HF-002's grammar or a name that
// ends in .git is 400 naming the form; a caller without a name and an organization is 401.
func repoID(rq *formats.Request, b repoBody) (string, error) {
	if b.Type != "" && b.Type != "model" {
		return "", errs.E(errs.Invalid, errs.CodeInvalid, "A Hugging Face repository of Quader holds models: the type "+quote(b.Type)+" is not offered.")
	}
	org := b.Organization
	if org == "" {
		if rq.Subject.Anonymous || rq.Subject.Name == "" {
			return "", errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "A model without an organization is created under the caller's name: sign in.")
		}
		org = rq.Subject.Name
	}
	id := org + "/" + b.Name
	if b.Name == "" || strings.Contains(b.Name, "/") || !ValidID(id) || strings.HasSuffix(strings.ToLower(b.Name), gitSuffix) {
		return "", errs.E(errs.Invalid, errs.CodeInvalid,
			"The model "+quote(id)+" is not of the form <org>/<name>: letters, digits, '.', '_' and '-', the name not ending in .git.")
	}
	return id, nil
}

// repoCreate is POST api/repos/create (R-HF-022): 200 with the model's URL, 409 with it for a model that exists, which the client with
// exist_ok passes; a private model asked of a repository others read is 400 (Q-HF-74).
func (f Format) repoCreate(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	var b repoBody
	if err := readSmallJSON(bodyOf(rq), &b); err != nil {
		return err
	}
	id, err := repoID(rq, b)
	if err != nil {
		return err
	}
	if err := authorizeModel(ctx, rq, id, formats.ActionDeploy); err != nil {
		return err
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	url := rq.Host.Links(rq).Registry(rq.Addressed()) + id
	exists, err := st.LocalModelExists(ctx, rq.RepoRef().ID, id)
	if err != nil {
		return err
	}
	if !exists {
		if b.Visibility == "private" && rq.Repo.Visibility.Artifacts != levelPrivate {
			return errs.E(errs.Invalid, errs.CodeInvalid, "Who reads a model is the repository's members and visibility, and this repository is "+
				rq.Repo.Visibility.Artifacts+": a private model goes into a private repository.")
		}
		var check formats.ShadowOutcome
		if check, err = shadowCheck(ctx, rq, id); err != nil {
			return err
		}
		lc := &LocalCommit{Commit: newCommitID(), Summary: firstSummary, Branch: defaultRevision}
		err = writeEmptyCommit(ctx, rq, st, id, lc, true, check)
	}
	if exists || errors.Is(err, errModelExists) {
		return writeJSON(w, http.StatusConflict, map[string]string{"error": "The model " + quote(id) + " exists already.", "url": url})
	}
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

// shadowCheck is the shadowing check of a model's first create (R-HF-022, R-REPO-048), with no transaction open: where a remote member of
// a virtual repository that holds the local one serves the model, a caller with deploy alone is refused 403 shadows_remote_package and a
// caller with manage creates it; a check that cannot decide refuses deploy alone with 503 shadow_check_unavailable and lets manage create.
// The outcome goes to the create's audit events: the pairs, and whether the check was undetermined (RecordPublished). A create through a
// virtual repository is checked for its deployment target (onTarget).
func shadowCheck(ctx context.Context, rq *formats.Request, id string) (formats.ShadowOutcome, error) {
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, id)
	if err != nil {
		return formats.ShadowOutcome{}, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return formats.ShadowOutcome{}, out.Refusal
		}
		return formats.ShadowOutcome{}, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether a remote repository serves the model "+quote(id)+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	return out, nil
}

// levelPrivate is the visibility level of a repository only its members read (R-AUTHZ-033).
const levelPrivate = "private"

// repoDelete is DELETE api/repos/delete (R-HF-022, R-HF-036): every file of the model goes in one removal, to the trash while it is
// enabled, its storage hook taking every commit with its version and the names on them. A commit that holds no file has no item to take:
// it goes to the trash with its names while a commit of its history holds a file there, and comes back and goes for good with them;
// otherwise (the trash can off, a model that never held a file) it is deleted with its row (Q-HF-126). An unknown model is 404
// RepoNotFound, which the client with missing_ok passes.
func (f Format) repoDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	var b repoBody
	if err := readSmallJSON(bodyOf(rq), &b); err != nil {
		return err
	}
	id, err := repoID(rq, b)
	if err != nil {
		return err
	}
	if err := authorizeModel(ctx, rq, id, formats.ActionDelete); err != nil {
		return err
	}
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	exists, err := st.LocalModelExists(ctx, rq.RepoRef().ID, id)
	if err != nil {
		return err
	}
	if !exists {
		return repoNotFound(id)
	}
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		pkg, _, err := pw.EnsureLocked(ctx, rq.RepoRef(), id, id)
		if err != nil {
			return err
		}
		if err := pw.DeleteItems(ctx, rq.RepoRef(), dirModels+"/"+id); err != nil {
			return err
		}
		if err := removeEmptyCommits(ctx, tx, pw, st, rq.RepoRef().ID, id, pkg); err != nil {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct{}{})
}

// removeEmptyCommits removes the commits a model's removal of its files left, those that hold no file (Q-HF-126): to the trash, with the
// names on them, where the trash now holds a file of a commit of their history, which their restore and their purge follow; for good
// otherwise.
func removeEmptyCommits(ctx context.Context, tx formats.Tx, pw formats.PackageWriter, st Store, repoID int64, id string, pkg formats.PackageRef) error {
	empty, err := pw.Versions(ctx, pkg)
	if err != nil || len(empty) == 0 {
		return err
	}
	kept, err := st.TrashedHistories(ctx, tx, repoID, id)
	if err != nil {
		return err
	}
	for _, v := range empty {
		if err := pw.TrashOrDeleteVersion(ctx, v.ID, !slices.Contains(kept, attributesOf(v.Attributes).Root)); err != nil {
			return err
		}
	}
	return nil
}

// OnItemsRestored runs in the transaction that restored files of a local repository from the trash (R-HF-036, R-STOR-023): the item
// store made their commits' versions live again, and with them the commits, listings and names that hang on those rows; the commits of
// their history that hold no file, which a model's delete trashed with them, come back here with their names (Q-HF-126). A commit of a
// model whose ID was created again since descends from another first commit than a live commit of the model: the restore of its unit is
// refused with 409 model_exists, so two histories never mix (Q-HF-80). The package's revision rises.
func (Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	restored := map[string][]formats.VersionID{}
	for _, it := range e.Items {
		if s, ok := parseStored(it.Item.Path); ok && s.kind == kindFile && it.Version != 0 {
			restored[s.id] = append(restored[s.id], it.Version)
		}
	}
	for _, id := range sortedKeys(restored) {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, id, id)
		if err != nil {
			return err
		}
		live, err := e.Packages.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if err := sameHistory(id, live, restored[id]); err != nil {
			return err
		}
		if err := restoreEmptyCommits(ctx, tx, e, id, live, restored[id]); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// restoreEmptyCommits brings back the trashed commits of the model that hold no file and descend from the first commit of a restored one
// (Q-HF-126).
func restoreEmptyCommits(ctx context.Context, tx formats.Tx, e formats.ItemsEvent, id string, live []formats.VersionRow, restored []formats.VersionID) error {
	var roots []string
	for _, v := range live {
		if root := attributesOf(v.Attributes).Root; root != "" && slices.Contains(restored, v.ID) && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	if len(roots) == 0 {
		return nil
	}
	st, ok := e.Data.(Store)
	if !ok || st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	_, err := st.RestoreEmptyCommits(ctx, tx, e.Repo.ID, id, roots)
	return err
}

// sameHistory refuses a restore whose commits descend from another first commit than a live commit of the model it does not restore.
func sameHistory(id string, live []formats.VersionRow, restored []formats.VersionID) error {
	roots := map[bool]map[string]bool{true: {}, false: {}}
	for _, v := range live {
		in := false
		for _, r := range restored {
			in = in || r == v.ID
		}
		if root := attributesOf(v.Attributes).Root; root != "" {
			roots[in][root] = true
		}
	}
	for root := range roots[true] {
		for other := range roots[false] {
			if other != root {
				return errs.E(errs.Conflict, codeModelExists, "The model "+quote(id)+" was created again since its commits went to the trash: "+
					"delete it first to restore them.")
			}
		}
	}
	return nil
}

// sortedKeys are a map's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
