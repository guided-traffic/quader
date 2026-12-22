package huggingface

import (
	"context"
	"crypto/sha1" //nolint:gosec // git's object ids of a commit's files
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The class local (R-HF-020): a model is a package, a commit its version, and every file of a commit an item of that version at
// models/{id}/{commit}/{path} (Q-HF-78). The commit, its listing and its model's branches and tags are rows of the data port (migration
// 00268) on the commit's version row: a trashed version hides them, a restored one shows them again. The read routes of L1 answer from
// those rows; a branch or a tag resolves at each request, a commit for good.
//
//	commit route (R-HF-025)          OnCommit, one transaction                     reads
//	files + LocalCommit payload ──▶  version row, items, commit row, listing,  ──▶  model info, tree, paths-info,
//	                                 the branch moved, the claim, rev_seq           refs, resolve

// LocalCommit is the payload of the first file of a local commit, the lead of the ingest commit that writes every file of it: what the
// commit route decided (R-HF-025). Every further file of the commit is a companion of the lead and joins the commit's version. Files
// lists the whole listing of the commit, the lead's own file among it.
type LocalCommit struct {
	Commit, Parent       string
	Summary, Description string
	// Branch is the branch the commit moves.
	Branch string
	Files  []rows.LocalFile
}

// isLocal reports whether a request reads a local repository.
func isLocal(rq *formats.Request) bool { return rq.Repo != nil && rq.Repo.Class == formats.Local }

// onLocalCommit records a file of a local commit. The lead carries the commit: it raises the version, records the commit with its
// listing, moves the branch, decides the claim of the write (R-AUTHZ-018) and raises the package's revision; a companion joins the
// version. A file that comes without a commit (the files API's upload) is refused: a model's file exists only in a commit its client
// made.
func onLocalCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	s, ok := parseStored(c.Path.Path)
	if !ok || s.kind != kindFile {
		return refuseLocalFile()
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, s.id, s.id)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if c.Lead != (formats.ItemRef{}) {
		for _, v := range live {
			if v.Version == s.commit {
				return c.Packages.LinkItem(ctx, c.Item, v.ID, false)
			}
		}
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a file of a commit arrived without the commit's version")
	}
	lc, ok := c.Payload.(*LocalCommit)
	seeded := false
	if !ok {
		lc, seeded = seededCommit(c.Payload)
		ok = seeded
	}
	if !ok || lc == nil {
		return refuseLocalFile()
	}
	if err := checkLocalCommit(lc, s); err != nil {
		return err
	}
	st, ok := c.Data.(Store)
	if !ok || st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	lw := localWrite{w: c.Packages, st: st, repo: c.Repo, pkg: pkg, live: live, actor: c.Actor, seeded: seeded}
	if !seeded {
		if lw.claim, err = claimCommit(ctx, c.Packages, s.id, s.commit, c.Path.Path, len(live) == 0); err != nil {
			return err
		}
	}
	lead := c.Item
	return recordLocalCommit(ctx, tx, lw, s.id, lc, &lead)
}

// localWrite is what the transaction of a local commit, branch or tag holds: the writer, the port, the repository and the model's
// package row, locked, with its live versions; for a commit what its publish is recorded with (Q-HF-117): the auto claim's outcome and
// the shadowing check of a model's create, and seeded for a commit a test or a command seeds, which records none.
type localWrite struct {
	w      formats.PackageWriter
	st     Store
	repo   formats.RepoRef
	pkg    formats.PackageRef
	live   []formats.VersionRow
	actor  string
	claim  string
	shadow formats.ShadowOutcome
	seeded bool
}

// errHeadMoved is the cause of the refusal of a commit whose branch moved since its listing was built: the commit route builds the
// listing again on the new head, or answers 412 to a client that named the parent (R-HF-025, Q-HF-76).
var errHeadMoved = errors.New("huggingface: the branch moved since the commit was built")

// headMoved reports whether err is the refusal of a moved head.
func headMoved(err error) bool { return errors.Is(err, errHeadMoved) }

// recordLocalCommit records a commit in the transaction that holds its model's package row (R-HF-020): the branch must still name the
// parent the listing was built on, which the lock keeps until the commit, so two commits on one branch never lose one; then the version
// row (with lead, the commit's first file; nil for a commit that holds no file), the commit with its listing, the branch moved, the
// package's revision raised and the commit's publish recorded (package.published, Q-HF-117). The version records the model's first commit
// as its root, which tells a model created again from the one a restore brings back (Q-HF-80).
func recordLocalCommit(ctx context.Context, tx formats.Tx, lw localWrite, id string, lc *LocalCommit, lead *formats.ItemRef) error {
	if slices.ContainsFunc(lw.live, func(v formats.VersionRow) bool { return v.Version == lc.Commit }) {
		return errs.E(errs.Conflict, errs.CodeConflict, upperFirst(named(id))+" already has the commit "+lc.Commit+".")
	}
	head, found, err := lw.st.LocalRefIn(ctx, tx, lw.repo.ID, id, lc.Branch)
	switch {
	case err != nil:
		return err
	case found && head.Kind != rows.KindBranch:
		return errs.E(errs.Invalid, errs.CodeInvalid, "The revision "+quote(lc.Branch)+" of "+named(id)+" is a tag: a commit goes on a branch.")
	case head.Commit != lc.Parent:
		return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
			"The branch "+quote(lc.Branch)+" of "+named(id)+" moved to "+head.Commit+".", errs.WithCause(errHeadMoved))
	}
	attrs, err := json.Marshal(versionAttributes{
		Kind: "commit", StoredAs: lc.Branch, CommittedAt: time.Now().UTC().Format(time.RFC3339), Root: rootOf(lw.live, lc),
	})
	if err != nil {
		return err
	}
	v, err := lw.w.InsertVersion(ctx, lw.pkg, formats.NewVersion{
		Version: lc.Commit, DisplayVersion: lc.Commit, LeadItem: lead, Attributes: attrs, CreatedBy: lw.actor,
	})
	if err != nil {
		return err
	}
	if err := lw.st.PutLocalCommit(ctx, tx, rows.NewLocalCommit{
		RepoID: lw.repo.ID, VersionID: int64(v), Package: id, Commit: lc.Commit, Parent: lc.Parent,
		Summary: lc.Summary, Description: lc.Description, Files: lc.Files,
	}); err != nil {
		return err
	}
	if err := lw.st.SetLocalRef(ctx, tx, lw.repo.ID, id, rows.LocalRef{Name: lc.Branch, Kind: rows.KindBranch, VersionID: int64(v)}); err != nil {
		return err
	}
	if _, _, err := lw.w.BumpRevision(ctx, lw.pkg); err != nil || lw.seeded {
		return err
	}
	p := rows.Published{
		RepoKey: lw.repo.Name.String(), Package: id, Commit: lc.Commit, Actor: lw.actor, Files: lc.Files, Claim: lw.claim,
		ShadowUndetermined: lw.shadow.Undetermined,
	}
	for _, s := range lw.shadow.Shadowed {
		p.Shadowed = append(p.Shadowed, rows.ShadowPair{Virtual: s.Virtual, Remote: s.Remote})
	}
	return lw.st.RecordPublished(ctx, tx, p)
}

// rootOf is the model's first commit a new commit descends from: the commit itself for a first commit, its parent's root otherwise.
func rootOf(live []formats.VersionRow, lc *LocalCommit) string {
	if lc.Parent == "" {
		return lc.Commit
	}
	for _, v := range live {
		if v.Version == lc.Parent {
			if r := attributesOf(v.Attributes).Root; r != "" {
				return r
			}
		}
	}
	return lc.Parent
}

// attributesOf reads a version's attributes; what does not read is the zero value.
func attributesOf(raw json.RawMessage) versionAttributes {
	var a versionAttributes
	_ = json.Unmarshal(raw, &a)
	return a
}

// claimCommit decides the ownership of a commit's write (R-AUTHZ-018): the claim of the model as a publish, and the repository's auto claim
// with the model's first commit, whose outcome it returns for the create's event ("" for any other commit).
func claimCommit(ctx context.Context, w formats.PackageWriter, id, commit, path string, first bool) (string, error) {
	target := formats.Target{Package: id, Version: commit, Path: path, Actions: []formats.Action{formats.ActionDeploy}}
	if err := w.Claim(ctx, target, formats.OwnershipWrite{Publish: true, FirstVersion: first}); err != nil {
		return "", err
	}
	if !first {
		return "", nil
	}
	res, err := w.AutoClaim(ctx, id)
	if err != nil {
		return "", err
	}
	return res.String(), nil
}

// refuseLocalFile is the answer to a file of a local repository that no commit brings.
func refuseLocalFile() error {
	return errs.E(errs.Conflict, errs.CodeConflict, "A file of a local Hugging Face repository is written by a commit of its client, such as hf upload.")
}

// checkLocalCommit holds the commit route's payload to the rules of R-HF-020: the lead's commit, a parent of the same form, a branch
// name, a summary, and a listing that names the lead's file once among valid paths.
func checkLocalCommit(lc *LocalCommit, s stored) error {
	switch {
	case lc.Commit != s.commit:
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: the commit of a file is not the commit of its payload")
	case lc.Parent != "" && !IsCommit(lc.Parent):
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: the parent of a commit is no commit")
	case !ValidRevision(lc.Branch) || IsCommit(lc.Branch):
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a commit moves no branch")
	case len(lc.Files) > MaxListingEntries:
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a commit lists more files than a listing holds")
	}
	seen := make(map[string]bool, len(lc.Files))
	for _, f := range lc.Files {
		if !ValidFilePath(f.Path) || seen[f.Path] || f.Size < 0 || f.Size > MaxSize {
			return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a commit lists a path twice or a path or size out of bounds")
		}
		seen[f.Path] = true
	}
	if !seen[s.file] {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a commit's listing lacks the file that carries it")
	}
	return nil
}

// onLocalItemsRemoved runs in the transaction that removed files of a local repository (R-HF-036): a commit goes as a whole, with its
// version row, which hides its listing and the names on it; a removal that takes some files of a commit and leaves others answers 409,
// since the commit's listing would name files it no longer holds (Q-HF-86). A commit a branch or a tag names is not removed alone
// (Q-HF-80): the removal must take every commit of the model, as a model's removal does, and the names go with the commits; the removal
// that takes the model's last file takes its commits that hold no file too (Q-HF-128). The purge of the trash deletes the version rows the
// trash kept, and their commits with them. A file a later event of the same removal takes counts as gone (ItemsEvent.InScope).
func onLocalItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	byModel := map[string][]formats.VersionID{}
	for _, it := range e.Items {
		s, ok := parseStored(it.Item.Path)
		if !ok || s.kind != kindFile || it.Version == 0 || slices.Contains(byModel[s.id], it.Version) {
			continue
		}
		byModel[s.id] = append(byModel[s.id], it.Version)
	}
	if len(byModel) == 0 {
		return nil
	}
	st, ok := e.Data.(Store)
	if !ok || st == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	models := make([]string, 0, len(byModel))
	for id := range byModel {
		models = append(models, id)
	}
	slices.Sort(models)
	permanent := e.Reason != "trash"
	for _, id := range models {
		pkg, _, err := e.Packages.EnsureLocked(ctx, e.Repo, id, id)
		if err != nil {
			return err
		}
		gone, err := commitsGone(ctx, tx, st, e, id, byModel[id])
		if err != nil {
			return err
		}
		if len(gone) == 0 {
			continue
		}
		if e.Reason != "purge" {
			if err := refuseNamedCommits(ctx, tx, st, e, pkg, id, gone); err != nil {
				return err
			}
		}
		if !permanent {
			if err := keepNames(ctx, tx, e.Packages, st, pkg, gone); err != nil {
				return err
			}
		}
		for _, v := range gone {
			if err := e.Packages.TrashOrDeleteVersion(ctx, v, permanent); err != nil {
				return err
			}
		}
		if err := emptyCommitsFollow(ctx, tx, st, e, pkg, id); err != nil {
			return err
		}
		if _, _, err := e.Packages.BumpRevision(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}

// emptyCommitsFollow takes a model's commits that hold no file with the removal that took its last file, the way delete_repo takes them
// (removeEmptyCommits, Q-HF-128): the screen removes a model by its files, a backup's replay withholds a deletion by its files, and both
// pass here. A removal that leaves a commit with a file leaves them live. The purge of the trash deletes those whose history has no
// trashed file left (Q-HF-126).
func emptyCommitsFollow(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, pkg formats.PackageRef, id string) error {
	if e.Reason == "purge" {
		return purgeEmptyCommits(ctx, tx, st, e, id)
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, v := range live {
		if v.LeadItem != 0 { // a commit that holds a file (Q-HF-92): the model keeps its files and its empty commits
			return nil
		}
	}
	return removeEmptyCommits(ctx, tx, e.Packages, st, e.Repo.ID, pkg, id, live)
}

// purgeEmptyCommits deletes the trashed commits of a model that hold no file once the purge took the last trashed commit of their history
// that holds one (Q-HF-126): they went to the trash with a model's delete and follow its files.
func purgeEmptyCommits(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, id string) error {
	orphaned, err := st.EmptyCommitsWithoutHistory(ctx, tx, e.Repo.ID, id)
	if err != nil {
		return err
	}
	for _, v := range orphaned {
		if err := e.Packages.TrashOrDeleteVersion(ctx, formats.VersionID(v), true); err != nil {
			return err
		}
	}
	return nil
}

// commitsGone are the versions of the event whose every file the removal takes: those whose live files this event removed, or whose
// remaining files a later event of the same removal takes. A version with a remaining file the removal does not take refuses it.
func commitsGone(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, id string, vs []formats.VersionID) ([]formats.VersionID, error) {
	var gone []formats.VersionID
	for _, v := range vs {
		left, err := st.LiveVersionFiles(ctx, tx, int64(v), MaxListingEntries+1)
		if err != nil {
			return nil, err
		}
		for _, p := range left {
			in, err := inScope(ctx, e, p)
			if err != nil {
				return nil, err
			}
			if !in {
				s, _ := parseStored(p)
				return nil, errs.E(errs.Conflict, errs.CodeConflict, fmt.Sprintf(
					"The files of the commit %s of %s are removed together: remove the commit, not some of its files.", s.commit, named(id)))
			}
		}
		if len(left) == 0 {
			gone = append(gone, v)
		}
	}
	return gone, nil
}

// refuseNamedCommits answers 409 naming the branches and tags of a commit the removal takes while it leaves another commit of the model:
// a name never points at a commit that is gone (Q-HF-80). One remaining file of each other live commit tells whether the removal takes
// it, since a removal takes a commit's files together (commitsGone).
func refuseNamedCommits(ctx context.Context, tx formats.Tx, st Store, e formats.ItemsEvent, pkg formats.PackageRef, id string, gone []formats.VersionID) error {
	ids := make([]int64, len(gone))
	for i, v := range gone {
		ids[i] = int64(v)
	}
	names, err := st.LocalNames(ctx, tx, ids)
	if err != nil {
		return err
	}
	var taken []string
	for _, v := range ids {
		for _, r := range names[v] {
			taken = append(taken, r.Name)
		}
	}
	if len(taken) == 0 {
		return nil
	}
	live, err := e.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	for _, w := range live {
		if slices.Contains(gone, w.ID) {
			continue
		}
		left, err := st.LiveVersionFiles(ctx, tx, int64(w.ID), 1)
		if err != nil {
			return err
		}
		if len(left) == 0 {
			continue
		}
		if in, err := inScope(ctx, e, left[0]); err != nil || !in {
			if err != nil {
				return err
			}
			slices.Sort(taken)
			return errs.E(errs.Conflict, errs.CodeConflict, fmt.Sprintf(
				"A commit of %s is named by %s: delete or move those names first, or remove the whole %s.", named(id), strings.Join(taken, ", "),
				nameOf(id).typ.word()))
		}
	}
	return nil
}

// inScope reports whether the removal of the event takes the live file at p.
func inScope(ctx context.Context, e formats.ItemsEvent, p string) (bool, error) {
	if e.InScope == nil {
		return false, nil
	}
	return e.InScope(ctx, p)
}

// localStore is the format's port of a request.
func localStore(rq *formats.Request) (Store, error) {
	st, ok := rq.Host.FormatData(ID).(Store)
	if !ok || st == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	return st, nil
}

// localRevision resolves a revision of a local model to its live commit (R-HF-020): none names main, a commit resolves for good, a branch
// or a tag by its row now. A model without a live commit is 404 RepoNotFound, a revision it does not have 404 RevisionNotFound.
func localRevision(ctx context.Context, st Store, repoID int64, id, rev string) (rows.LocalCommit, error) {
	name := rev
	if name == "" {
		name = defaultRevision
	}
	commit, isCommit := CommitOf(name)
	if !isCommit {
		ref, found, err := st.LocalRef(ctx, repoID, id, name)
		if err != nil {
			return rows.LocalCommit{}, err
		}
		if found {
			commit = ref.Commit
		}
	}
	if commit != "" {
		lc, found, err := st.LocalCommit(ctx, repoID, id, commit)
		if err != nil || found {
			return lc, err
		}
	}
	exists, err := st.LocalPackageExists(ctx, repoID, id)
	switch {
	case err != nil:
		return rows.LocalCommit{}, err
	case !exists:
		return rows.LocalCommit{}, repoNotFound(id)
	}
	return rows.LocalCommit{}, revisionNotFound(id, name)
}

// localCommitOf resolves the revision of a request on a local repository.
func localCommitOf(ctx context.Context, rq *formats.Request, id, rev string) (Store, rows.LocalCommit, error) {
	st, err := localStore(rq)
	if err != nil {
		return nil, rows.LocalCommit{}, err
	}
	lc, err := localRevision(ctx, st, rq.RepoRef().ID, id, rev)
	return st, lc, err
}

// The LFS pointer of a file (R-HF-020): what git keeps in the tree for an LFS file, whose git blob SHA-1 the Hub names as the entry's oid.
const lfsPointerVersion = "version https://git-lfs.github.com/spec/v1"

// lfsPointer is the pointer of an LFS file of the SHA-256 sum and size.
func lfsPointer(sum [32]byte, size int64) []byte {
	return []byte(lfsPointerVersion + "\noid sha256:" + hex.EncodeToString(sum[:]) + "\nsize " + strconv.FormatInt(size, 10) + "\n")
}

// gitOIDOf is the git blob SHA-1 of b: SHA-1 over "blob <size>\0" and the content.
func gitOIDOf(b []byte) string {
	h := sha1.New() //nolint:gosec // git's object id, not a security digest
	h.Write([]byte("blob " + strconv.Itoa(len(b)) + "\x00"))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// localEntry is the listing entry of a stored file (R-HF-005's shape): a regular file names its git blob SHA-1, an LFS file the git blob
// SHA-1 of its pointer as oid and its SHA-256, size and pointer size as lfs.
func localEntry(f rows.LocalFile) Entry {
	if f.GitSHA1 != nil {
		return Entry{Type: entryFile, OID: hex.EncodeToString(f.GitSHA1[:]), Size: f.Size, Path: f.Path}
	}
	pointer := lfsPointer(f.SHA256, f.Size)
	return Entry{
		Type: entryFile, OID: gitOIDOf(pointer), Size: f.Size, Path: f.Path,
		LFS: &LFS{OID: hex.EncodeToString(f.SHA256[:]), Size: f.Size, PointerSize: int64(len(pointer))},
	}
}

// localListing reads the listing of a local commit: from the replica's cache of listings, else from its rows. A commit never changes,
// so the cache keeps it as a remote's.
func localListing(ctx context.Context, rq *formats.Request, st Store, id string, lc rows.LocalCommit) (*Listing, error) {
	key := listingKey(rq.Repo.ID, id, lc.Commit)
	if l, ok := cachedListing(st, key); ok {
		return l, nil
	}
	files, err := st.LocalFiles(ctx, lc.VersionID, MaxListingEntries+1)
	if err != nil {
		return nil, err
	}
	if len(files) > MaxListingEntries {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a stored commit lists more files than a listing holds")
	}
	l := &Listing{Commit: lc.Commit, Entries: make([]Entry, 0, len(files)), byPath: make(map[string]int, len(files))}
	for _, f := range files {
		e := localEntry(f)
		l.byPath[e.Path] = len(l.Entries)
		l.Entries = append(l.Entries, e)
		l.bytes += int64(len(e.Path)) + 160
	}
	cacheListing(st, key, l)
	return l, nil
}

// localInfo is the model or dataset info of a local commit (R-HF-020, R-HF-045): a dataset's has no modelId.
type localInfo struct {
	ID           string         `json:"id"`
	ModelID      string         `json:"modelId,omitempty"`
	Author       string         `json:"author"`
	SHA          string         `json:"sha"`
	LastModified string         `json:"lastModified"`
	CreatedAt    string         `json:"createdAt"`
	Private      bool           `json:"private"`
	Disabled     bool           `json:"disabled"`
	Gated        bool           `json:"gated"`
	Downloads    int            `json:"downloads"`
	Likes        int            `json:"likes"`
	Tags         []string       `json:"tags"`
	Siblings     []localSibling `json:"siblings"`
}

type localSibling struct {
	RFilename string `json:"rfilename"`
}

// hubTimeOf is a time as the Hub writes it.
func hubTimeOf(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// localModelInfo renders the info of a local commit of a model or a dataset: its id the ID without the type's prefix, its author the
// ID's first segment, its file names the commit's listing, private whether a caller without a credential may not read the repository the
// client addressed.
func localModelInfo(pkg string, lc rows.LocalCommit, l *Listing, private bool) ([]byte, error) {
	n := nameOf(pkg)
	author, _, _ := strings.Cut(n.id, "/")
	modelID := n.id
	if n.typ == typeDataset {
		modelID = ""
	}
	info := localInfo{
		ID: n.id, ModelID: modelID, Author: author, SHA: lc.Commit, LastModified: hubTimeOf(lc.CreatedAt), CreatedAt: hubTimeOf(lc.PackageCreatedAt),
		Private: private, Tags: []string{}, Siblings: make([]localSibling, 0, len(l.Entries)),
	}
	for _, e := range l.Entries {
		if e.IsFile() {
			info.Siblings = append(info.Siblings, localSibling{RFilename: e.Path})
		}
	}
	b, err := json.Marshal(info)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a model info does not encode", errs.WithCause(err))
	}
	return b, nil
}

// localModel answers the model info of a local repository.
func localModel(ctx context.Context, rq *formats.Request, w http.ResponseWriter, id, rev string) error {
	st, lc, err := localCommitOf(ctx, rq, id, rev)
	if err != nil {
		return err
	}
	l, err := localListing(ctx, rq, st, id, lc)
	if err != nil {
		return err
	}
	// Private as the Hub means it: a client without a token is refused, on this endpoint and through the repository it addressed, a
	// public virtual one over a member that is not public included (R-AUTHZ-009 rule 6).
	body, err := localModelInfo(id, lc, l, !rq.Host.ReadableAnonymously(ctx, rq))
	if err != nil {
		return err
	}
	return writeDocument(rq, w, body, lc.Commit)
}

// localRefsDoc are the refs of a local model (R-HF-020): its branches and tags, no converts, and no pull requests with include_prs=1.
type localRefsDoc struct {
	Branches     []refEntry  `json:"branches"`
	Tags         []refEntry  `json:"tags"`
	Converts     []refEntry  `json:"converts"`
	PullRequests *[]refEntry `json:"pullRequests,omitempty"`
}

// localRefs answers the refs of a local model.
func localRefs(ctx context.Context, rq *formats.Request, w http.ResponseWriter, id string) error {
	st, err := localStore(rq)
	if err != nil {
		return err
	}
	repoID := rq.RepoRef().ID
	refs, err := st.LocalRefs(ctx, repoID, id)
	if err != nil {
		return err
	}
	if len(refs) > rows.MaxLocalRefs {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("%s has more than %d branches and tags.", upperFirst(named(id)), rows.MaxLocalRefs))
	}
	if len(refs) == 0 {
		exists, err := st.LocalPackageExists(ctx, repoID, id)
		if err != nil {
			return err
		}
		if !exists {
			return repoNotFound(id)
		}
	}
	doc := localRefsDoc{Branches: []refEntry{}, Tags: []refEntry{}, Converts: []refEntry{}}
	for _, r := range refs {
		switch r.Kind {
		case rows.KindBranch:
			doc.Branches = append(doc.Branches, refEntry{Name: r.Name, Ref: "refs/heads/" + r.Name, TargetCommit: r.Commit})
		case rows.KindTag:
			doc.Tags = append(doc.Tags, refEntry{Name: r.Name, Ref: "refs/tags/" + r.Name, TargetCommit: r.Commit})
		}
	}
	if prs, _ := strconv.ParseBool(rq.URL.Query().Get("include_prs")); prs {
		doc.PullRequests = &[]refEntry{}
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: refs do not encode", errs.WithCause(err))
	}
	return writeDocument(rq, w, body, "")
}

// localListingOf resolves the revision of a request on a local repository and reads its commit's listing.
func localListingOf(ctx context.Context, rq *formats.Request, id, rev string) (*Listing, error) {
	st, lc, err := localCommitOf(ctx, rq, id, rev)
	if err != nil {
		return nil, err
	}
	return localListing(ctx, rq, st, id, lc)
}

// localFile answers GET and HEAD of a file of a local commit (R-HF-006): a HEAD from the listing, a GET with the stored item. A file the
// commit lists and the repository does not hold answers as a file the commit lacks.
func (f Format) localFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, id, rev, file string) error {
	l, err := localListingOf(ctx, rq, id, rev)
	if err != nil {
		return err
	}
	commit := l.Commit
	stored := FilePath(id, commit, file)
	if err := authorize(ctx, rq, id, commit, stored, rules.KindArtifact); err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return entryNotFound(commit, file)
		}
		return err
	}
	e, ok := l.Find(file)
	if !ok || !e.IsFile() {
		return entryNotFound(commit, file)
	}
	if rq.Method == http.MethodHead {
		f.writeFileHeaders(rq, w, id, commit, e)
		w.WriteHeader(http.StatusOK)
		return nil
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: stored})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return entryNotFound(commit, file)
	}
	cw := &commitWriter{ResponseWriter: w, commit: commit, entry: func(h http.Header) { f.writeEntryHeaders(rq, h, id, commit, e) }}
	return rq.Host.Items().Serve(ctx, rq, cw, it, formats.ServeStored)
}
