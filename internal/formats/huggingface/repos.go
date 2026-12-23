package huggingface

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// create_repo and delete_repo of a local repository (R-HF-022, R-HF-045). The body's type names the package: a model, or a dataset,
// datasets/{id}. A package is created with a first commit on main that holds no file (Q-HF-73), so its info, its refs and a new branch
// work at once; it is removed with every commit, file and name in one trash operation (R-HF-036). A model and a dataset of one ID are
// two packages, created and removed apart.

// errPackageExists is the refusal of a create whose package exists: the route answers 409 with the package's URL.
var errPackageExists = errors.New("huggingface: the package exists")

// codePackageExists is the code of the restore of a model or a dataset whose ID was created again since (Q-HF-80).
const codePackageExists = errs.CodePackageExists

// firstSummary is the summary of a model's first commit, as the Hub names it.
const firstSummary = "initial commit"

// repoBody is the body of create_repo and delete_repo: the ID's two parts, the type, and the visibility a create asks.
type repoBody struct {
	Name         string `json:"name"`
	Organization string `json:"organization"`
	Type         string `json:"type"`
	Visibility   string `json:"visibility"`
}

// repoTypeOf is the repository type the body of create_repo or delete_repo names (R-HF-045): none or "model" a model, "dataset" a
// dataset; any other (space, kernel) is 400.
func repoTypeOf(t string) (repoType, error) {
	switch t {
	case "", "model":
		return typeModel, nil
	case "dataset":
		return typeDataset, nil
	}
	return 0, errs.E(errs.Invalid, errs.CodeInvalid,
		"A Hugging Face repository of Quader holds models and datasets: the type "+quote(t)+" is not offered.")
}

// repoID places the package of a create or delete (R-HF-022, R-HF-045, Q-HF-73): {organization}/{name}, and {username}/{name} without
// an organization, since the client refuses a URL of one segment, as the model's ID or with datasets/ as the dataset's package name. A
// type other than model or dataset, an ID outside R-HF-002's grammar or a name that ends in .git is 400 naming the form; a caller
// without a name and an organization is 401.
func repoID(rq *formats.Request, b repoBody) (string, error) {
	typ, err := repoTypeOf(b.Type)
	if err != nil {
		return "", err
	}
	org := b.Organization
	if org == "" {
		if rq.Subject.Anonymous || rq.Subject.Name == "" {
			return "", errs.E(errs.Unauthenticated, errs.CodeUnauthenticated,
				"A "+typ.word()+" without an organization is created under the caller's name: sign in.")
		}
		org = rq.Subject.Name
	}
	id := org + "/" + b.Name
	if b.Name == "" || strings.Contains(b.Name, "/") || !ValidID(id) || strings.HasSuffix(strings.ToLower(b.Name), gitSuffix) {
		return "", errs.E(errs.Invalid, errs.CodeInvalid, upperFirst(named(typ.pkg(id)))+
			" is not of the form <org>/<name>: letters, digits, '.', '_' and '-', the name not ending in .git.")
	}
	return typ.pkg(id), nil
}

// upperFirst is a sentence's start: s with its first letter upper case.
func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// repoCreate is POST api/repos/create (R-HF-022, R-HF-045): 200 with the package's URL (<repo URL>/{id} of a model,
// <repo URL>/datasets/{id} of a dataset, which the client parses by the type's prefix), 409 with it for a package that exists, which the
// client with exist_ok passes; a private package asked of a repository others read is 400 (Q-HF-74).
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
	exists, err := st.LocalPackageExists(ctx, rq.RepoRef().ID, id)
	if err != nil {
		return err
	}
	if !exists {
		if b.Visibility == "private" && rq.Repo.Visibility.Artifacts != levelPrivate {
			kind := nameOf(id).typ.word()
			return errs.E(errs.Invalid, errs.CodeInvalid, "Who reads a "+kind+" is the repository's members and visibility, and this repository is "+
				rq.Repo.Visibility.Artifacts+": a private "+kind+" goes into a private repository.")
		}
		var check formats.ShadowOutcome
		if check, err = shadowCheck(ctx, rq, id); err != nil {
			return err
		}
		lc := &LocalCommit{Commit: newCommitID(), Summary: firstSummary, Branch: defaultRevision}
		err = writeEmptyCommit(ctx, rq, st, id, lc, true, check)
	}
	if exists || errors.Is(err, errPackageExists) {
		return writeJSON(w, http.StatusConflict, map[string]string{"error": upperFirst(named(id)) + " exists already.", "url": url})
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
			"Whether a remote repository serves "+named(id)+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	return out, nil
}

// levelPrivate is the visibility level of a repository only its members read (R-AUTHZ-033).
const levelPrivate = "private"

// repoDelete is DELETE api/repos/delete (R-HF-022, R-HF-036, R-HF-045): every file of the package the body's type names goes in one
// removal, to the trash while it is enabled, its storage hook taking every commit with its version and the names on them, and with the
// last file the commits that hold no file (emptyCommitsFollow, Q-HF-128); a model and a dataset of one ID are removed apart. A package
// that holds no file gives the hook nothing: its empty commits are removed here. Its owners decide it as every removal of the package
// (R-AUTHZ-018). An unknown package is 404 RepoNotFound, which the client with missing_ok passes.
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
	exists, err := st.LocalPackageExists(ctx, rq.RepoRef().ID, id)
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
		if err := pw.Claim(ctx, modelTarget(id, formats.ActionDelete), formats.OwnershipWrite{}); err != nil {
			return err
		}
		if err := pw.DeleteItems(ctx, rq.RepoRef(), packageDir(id)); err != nil {
			return err
		}
		empty, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if err := removeEmptyCommits(ctx, tx, pw, st, rq.RepoRef().ID, pkg, id, empty); err != nil {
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

// removeEmptyCommits removes the commits a model's removal of its files left, empty, those that hold no file (Q-HF-126): to the trash,
// with the names on them, where the trash now holds a file of a commit of their history, which their restore and their purge follow; for
// good otherwise (the trash can off, a model that never held a file).
func removeEmptyCommits(ctx context.Context, tx formats.Tx, pw formats.PackageWriter, st Store, repoID int64, pkg formats.PackageRef, id string,
	empty []formats.VersionRow,
) error {
	if len(empty) == 0 {
		return nil
	}
	kept, err := st.TrashedHistories(ctx, tx, repoID, id)
	if err != nil {
		return err
	}
	for _, v := range empty {
		permanent := !slices.Contains(kept, attributesOf(v.Attributes).Root)
		if !permanent {
			if err := keepNames(ctx, tx, pw, st, pkg, []formats.VersionID{v.ID}); err != nil {
				return err
			}
		}
		if err := pw.TrashOrDeleteVersion(ctx, v.ID, permanent); err != nil {
			return err
		}
	}
	return nil
}

// keepNames writes the branches and tags of live commits that go to the trash into their versions' attributes (R-HF-036): a name is one
// row of the package, so a model created again under the ID takes the row of main with its first commit, and removing that model for
// good deletes it. The restore puts them back (giveNamesBack).
func keepNames(ctx context.Context, tx formats.Tx, pw formats.PackageWriter, st Store, pkg formats.PackageRef, going []formats.VersionID) error {
	ids := make([]int64, len(going))
	for i, v := range going {
		ids[i] = int64(v)
	}
	names, err := st.LocalNames(ctx, tx, ids)
	if err != nil || len(names) == 0 {
		return err
	}
	live, err := pw.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		held := names[int64(v.ID)]
		if len(held) == 0 || !slices.Contains(going, v.ID) {
			continue
		}
		a := attributesOf(v.Attributes)
		a.Names = make([]trashedName, len(held))
		for i, r := range held {
			a.Names[i] = trashedName{Name: r.Name, Kind: r.Kind, Message: r.Message}
		}
		if err := setAttributes(ctx, pw, v.ID, a); err != nil {
			return err
		}
	}
	return nil
}

// giveNamesBack points the branches and tags the package's restored commits kept in the trash at them again, but for a name a live
// commit holds, and takes them out of the attributes. A restore that brings the model above its bound of names is refused whole with 422
// (Q-HF-185): the person deletes names and restores again, and none is left out unseen.
func giveNamesBack(ctx context.Context, tx formats.Tx, e formats.ItemsEvent, st Store, pkg formats.PackageRef, id string) error {
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		a := attributesOf(v.Attributes)
		if len(a.Names) == 0 {
			continue
		}
		for _, n := range a.Names {
			if _, held, err := st.LocalRefIn(ctx, tx, e.Repo.ID, id, n.Name); err != nil {
				return err
			} else if held {
				continue
			}
			// The row of a name another deleted model of the ID took goes, whatever its kind, as createName replaces it.
			if _, err := st.DeleteLocalRef(ctx, tx, e.Repo.ID, id, n.Name); err != nil {
				return err
			}
			r := rows.LocalRef{Name: n.Name, Kind: n.Kind, VersionID: int64(v.ID), Message: n.Message}
			if err := st.SetLocalRef(ctx, tx, e.Repo.ID, id, r); err != nil {
				return err
			}
		}
		a.Names = nil
		if err := setAttributes(ctx, e.Packages, v.ID, a); err != nil {
			return err
		}
	}
	held, err := st.CountLocalRefs(ctx, tx, e.Repo.ID, id)
	if err != nil {
		return err
	}
	return checkNames(id, held)
}

// setAttributes replaces a commit's attributes.
func setAttributes(ctx context.Context, pw formats.PackageWriter, v formats.VersionID, a versionAttributes) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return pw.SetVersionAttributes(ctx, v, raw)
}

// OnItemsRestored runs in the transaction that restored files of a local repository from the trash (R-HF-036, R-STOR-023): the item
// store made their commits' versions live again, and with them the commits, listings and names that hang on those rows; the commits of
// their history that hold no file, which a model's delete trashed with them, come back here (Q-HF-126), and every restored
// commit gets the names it had, which a model created again in between had taken (giveNamesBack). A commit of a
// model whose ID was created again since descends from another first commit than a live commit of the model: the restore of its unit is
// refused with 409 package_exists, so two histories never mix (Q-HF-80). The package's revision rises.
func (Format) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	if e.Repo.Class != formats.Local {
		return nil
	}
	st, ok := e.Data.(Store)
	if !ok || st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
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
		if err := restoreEmptyCommits(ctx, tx, e, st, id, live, restored[id]); err != nil {
			return err
		}
		if err := giveNamesBack(ctx, tx, e, st, pkg, id); err != nil {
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
func restoreEmptyCommits(ctx context.Context, tx formats.Tx, e formats.ItemsEvent, st Store, id string, live []formats.VersionRow,
	restored []formats.VersionID,
) error {
	var roots []string
	for _, v := range live {
		if root := attributesOf(v.Attributes).Root; root != "" && slices.Contains(restored, v.ID) && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	if len(roots) == 0 {
		return nil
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
				return errs.E(errs.Conflict, codePackageExists, upperFirst(named(id))+" was created again since its commits went to the trash: "+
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
