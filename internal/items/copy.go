package items

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The copy and the move of items between repositories (storage.md R-STOR-019, R-STOR-119, Q-STOR-741 to Q-STOR-743): the units are
// planned from the source's rows ([Store.PlanCopy], [Store.PlanVersion]), the generic layer decides them, and [Store.Copy] links each
// unit's target items to the source's blobs in a savepoint of its own, runs the target format's copier, and for a move removes the
// sources with the reason "move", all in one transaction. No byte is read: the guard trigger of the items table holds each blob live.

// The per-item codes of a copy that are no error of a request (R-STOR-019).
const (
	CopyExists        = "exists"
	CopyTypeConflict  = "type_conflict"
	CopyNotInAVersion = "not_in_a_version"
	CopySourceGone    = "source_gone"
	// CopyKeptInSource is the info of a moved version's item the move leaves in the source, since something there still names it
	// (Q-STOR-778).
	CopyKeptInSource = "kept_in_source"
)

// reasonMove is the reason of the source's removal in a move (Q-STOR-743).
const reasonMove = "move"

// CopyFile is one file of a unit: the source item and the path it takes in the target.
type CopyFile struct {
	ID        int64
	Source    string
	Target    string
	SHA256    []byte
	Size      int64
	Version   int64
	Generated bool
	// Document says that the source is no item but a document a remote stores (ClosurePath.Document); ID and Version are 0.
	Document bool
	// ContentStatus is the state of the document's stored bytes as of an item ([Item.ContentStatus]); "" for an item, whose own is asked.
	ContentStatus string
	// Read is what the closure read for the target's copier (ClosurePath.Read).
	Read any `json:"-"`
}

// CopyVersion names the version a unit is: the source's normalized package and version, and the ones it takes in the target. Path is the
// source path the copy names, "" for a copy of the version itself, and Target the repository it goes to: what the closure question of a
// format whose version holds parts reads (formats.CopyVersion, Q-ARCH-1403).
type CopyVersion struct {
	ID                           int64
	Package, Version             string
	TargetPackage, TargetVersion string
	Path                         string  `json:"-"`
	Target                       RepoRef `json:"-"`
}

// IsUpstreams reports whether a copy of v out of a repository of the class source brings the target a version of an upstream's
// (repositories-and-proxy.md R-REPO-023, Q-REPO-5380): one a remote repository fetched, or one its source holds with the upstream mark
// (marked, package_versions.upstream), under its own name and its own version. The name is then the upstream's, not the target's own.
// A copy under another name or another version (Descriptor.CopyRenames) is no version of the upstream's, and neither is a unit that is no
// version (nil). With the source version's mark package_versions.fetched as marked it reports whether the copy brings files a remote
// fetched, also where files of the source's own lie beside them (vulnerability-scanning.md R-VULN-010).
func (v *CopyVersion) IsUpstreams(source string, marked bool) bool {
	return v != nil && v.TargetPackage == v.Package && v.TargetVersion == v.Version && (source == string(repository.Remote) || marked)
}

// CopyUnit is what a copy takes whole or not at all (Q-STOR-742): a version with its closure, or one file (or explicit folder) of a
// copy that is no version's.
type CopyUnit struct {
	// Key names the unit in a job's checkpoint and in its messages: "v<version id>" or the source path.
	Key   string
	Files []CopyFile
	// Folders are the target paths of explicit folders the unit creates (a folder's copy into a generic repository).
	Folders []string
	// Version is the version the unit is; nil for a file.
	Version *CopyVersion
	// Shadow is what the shadowing check of the target found of the version's package name (R-STOR-019, R-REPO-048): the zero value
	// for a target without claims, and for a name the check let pass without shadowing anything.
	Shadow ShadowNote
	// Unread marks a version whose every row the caller may not read (SightUnread): Files are those rows alone, its format was not asked
	// for its closure, and it is counted, never named and never run.
	Unread bool
	// Upstream is the source version's upstream mark (package_versions.upstream), which CopyVersion.IsUpstreams reads.
	Upstream bool
}

// ShadowNote is the outcome of a shadowing check that let a unit pass (Q-STOR-761): the pairs (virtual, remote) in which a remote
// serves the name, which the copy records as repository.remote_package_shadowed once per package and operation, and whether a remote
// could not be asked (Undetermined), which artifact.copied records.
type ShadowNote struct {
	Package      string
	Shadowed     []ShadowPair
	Undetermined bool
	// InFront is what the caller is told of the pairs (Q-REPO-219780), nil where the unit shadows nothing.
	InFront *repository.InFront
}

// ShadowPair names a virtual repository and its remote member that serves a package, by qualified name.
type ShadowPair struct{ Virtual, Remote string }

// CopyMessage is one per-item outcome of a copy: level error or info, the source path, the code and its text; Fetch where the item was
// refused because its version lacks a file the source remote could not fetch.
type CopyMessage struct {
	Level string            `json:"level"`
	Path  string            `json:"path"`
	Code  string            `json:"code"`
	Text  string            `json:"text"`
	Fetch *CopyFetchFailure `json:"fetch,omitempty"`
}

// CopyPlan is what a path of the source stands for: its units in path order, and the messages of the items no unit takes.
type CopyPlan struct {
	Units    []CopyUnit
	Messages []CopyMessage
	// Refused are the versions whose closure the format refused an item of: no unit runs them.
	Refused []ClosureRefusal
	// Items counts the files and folders of the units, the measure storage.delete.max_sync_items bounds.
	Items int
}

// ClosureRefusal is a version whose closure its format refused an item of (ClosurePath.Refusal), with a message per source path of the
// closure, the refused items first ([ClosureRefused] makes its result).
type ClosureRefusal struct {
	Version  *CopyVersion
	Messages []CopyMessage
}

// Sight is what the caller of a copy may know of a row of the source.
type Sight int

const (
	// SightShown is a row the caller may read.
	SightShown Sight = iota
	// SightUnread is a row the caller may not read: no message of the plan names it.
	SightUnread
	// SightKept is a row the source keeps from the caller: planned as if the path held nothing.
	SightKept
)

// PlanSpec is the path of a copy whose units [Store.PlanCopy] cuts.
type PlanSpec struct {
	Repo RepoRef
	// Path is the source path, not the root; TargetPath where its subtree lands in Target.
	Path, TargetPath string
	Target           RepoRef
	// Versions cuts the units by version (a target of the source's format with package names): each version with a file under the
	// path goes with its closure, at its own paths; an item of no version is skipped with not_in_a_version. Without it every
	// file and explicit folder is a unit of its own, at TargetPath plus its path below Path.
	Versions bool
	// See answers what the caller may know of each row before a unit is cut; it is asked once, of every row. Nil shows every row.
	See func(ctx context.Context, rows []Child) ([]Sight, error)
}

// CopyVersionKey is the closure question of a unit put to the source's format (formats.VersionCopier).
type CopyVersionKey struct {
	Package, Version             string
	TargetPackage, TargetVersion string
	Path                         string
	Target                       RepoRef
}

// ClosurePath is one item of a version's closure: the source path and its target path. A source path may stand more than once with
// other targets. Refusal is the format's refusal of an item the source cannot give (formats.ClosureItem.Refusal): the unit is reported
// refused, per item, and not copied; Fetch is the failed request behind the refusal, nil for a refusal without one. Document names a stored
// document of a remote in place of an item (formats.ClosureItem.Document, Q-STOR-36070).
type ClosurePath struct {
	Source, Target string
	Document       bool
	Refusal        error
	Fetch          *CopyFetchFailure
	// Read is what the format read of the source's stored documents before the transaction (formats.ClosureItem.Read); it reaches the
	// target's copier with the item. A copier that finds one replaced since answers errs.DocumentChanged, which ends the copy: the generic
	// layer plans it again.
	Read any
}

// CopyHooks is an optional interface of [Hooks]: the format side of a copy. VersionClosure names the closure of a version when the
// repository's format names one (formats.VersionCopier), ok false otherwise; OnItemsCopied runs the target's copier
// (formats.ItemsCopier) in the unit's savepoint, after the target items were linked; KeptByMove names the source paths of a moved unit
// that the source format keeps because something there still names them (formats.MoveKeeper, Q-STOR-778), none for a format without
// it. internal/formathost implements it.
type CopyHooks interface {
	VersionClosure(ctx context.Context, repo RepoRef, v CopyVersionKey) (closure []ClosurePath, ok bool, err error)
	OnItemsCopied(ctx context.Context, tx meta.Tx, e CopiedEvent) error
	KeptByMove(ctx context.Context, tx meta.Tx, repo RepoRef, paths []string) ([]string, error)
}

// CopyHooksOf hands a copy's hooks through a wrapper of [Hooks] (the scanning's, the evaluation's): the wrapped hooks' CopyHooks, or
// hooks that name no closure and copy no rows when they have none. A wrapper implements CopyHooks with it, so that a copy reaches the
// formats' copiers through every wrapper (R-STOR-019).
func CopyHooksOf(inner Hooks) CopyHooks {
	if h, ok := inner.(CopyHooks); ok {
		return h
	}
	return noCopyHooks{}
}

type noCopyHooks struct{}

func (noCopyHooks) VersionClosure(context.Context, RepoRef, CopyVersionKey) ([]ClosurePath, bool, error) {
	return nil, false, nil
}

func (noCopyHooks) OnItemsCopied(context.Context, meta.Tx, CopiedEvent) error { return nil }

func (noCopyHooks) KeptByMove(context.Context, meta.Tx, RepoRef, []string) ([]string, error) {
	return nil, nil
}

// CopiedEvent is one unit as the target's format meets it.
type CopiedEvent struct {
	Source, Target RepoRef
	Items          []CopiedItem
	// Version is the unit's version, nil for a file; SourceVersion its row, read in the transaction.
	Version       *CopyVersion
	SourceVersion *VersionRow
	Actor         string
	// Binding is CopySpec.Binding: the generic layer's binding of the target's writer to the caller, untouched here.
	Binding any
	// Note takes what the target's copier says of the version it took (formats.CopyEvent.Note).
	Note func(CopyNote)
}

// CopiedItem is one file of a copied unit. Replaced is the SHA-256 the target held at the path before an overwrite replaced it.
type CopiedItem struct {
	Source    Ref
	Target    Ref
	Version   int64
	SHA256    []byte
	Size      int64
	Unchanged bool
	Replaced  []byte
	Read      any // CopyFile.Read
	// entry is the journal's entry of the overwrite that replaced Replaced (Q-STOR-800), which the file's artifact.copied or
	// artifact.moved carries; nil for none.
	entry json.RawMessage
}

// VersionRow is a live version with its package, as a copy reads it.
type VersionRow struct {
	ID, PackageID       int64
	Version, Display    string
	LeadItem            int64
	Attributes          json.RawMessage
	CreatedAt           time.Time
	CreatedBy           string
	Package, PackageDis string
	PackageAttributes   json.RawMessage
	// Upstream is the version's mark (package_versions.upstream): a copy brought it here as a remote repository had fetched it, also over
	// several copies. A remote's own row does not carry it.
	Upstream bool
	// Fetched says that a copy brought files of the version out of a remote repository (package_versions.fetched), also once files of the
	// repository's own lie beside them, which end Upstream. A remote's own row does not carry it.
	Fetched bool
}

// PlanCopy reads the units of a copy of the subtree at spec.Path (Q-STOR-742).
func (s *Store) PlanCopy(ctx context.Context, spec PlanSpec) (CopyPlan, error) {
	if spec.Path == "" {
		return CopyPlan{}, errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root cannot be copied or moved as an item.")
	}
	var rows []q.ListCopyItemsRow
	if err := s.read(ctx, func(qs *q.Queries) error {
		var err error
		rows, err = listCopyItems(ctx, qs, spec.Repo.ID, spec.Path)
		return err
	}); err != nil {
		return CopyPlan{}, err
	}
	seen, err := sighted(ctx, spec, rows)
	if err != nil {
		return CopyPlan{}, err
	}
	if !spec.Versions {
		return planFiles(spec, seen)
	}
	return s.planVersions(ctx, spec, seen)
}

// sourceRow is a row of the source as the caller may know it.
type sourceRow struct {
	q.ListCopyItemsRow
	unread bool
}

// sighted asks spec.See of the rows and leaves out those the source keeps from the caller.
func sighted(ctx context.Context, spec PlanSpec, rows []q.ListCopyItemsRow) ([]sourceRow, error) {
	var sight []Sight
	if spec.See != nil {
		asked := make([]Child, len(rows))
		for i, r := range rows {
			asked[i] = Child{Abs: r.Path, Path: r.Path, Kind: r.Kind}
		}
		var err error
		if sight, err = spec.See(ctx, asked); err != nil {
			return nil, err
		}
	}
	out := make([]sourceRow, 0, len(rows))
	for i, r := range rows {
		if sight == nil || sight[i] != SightKept {
			out = append(out, sourceRow{r, sight != nil && sight[i] == SightUnread})
		}
	}
	return out, nil
}

// listCopyItems reads the files and explicit folders of the subtree in keyset batches.
func listCopyItems(ctx context.Context, qs *q.Queries, rid int64, path string) ([]q.ListCopyItemsRow, error) {
	lo, hi := subtreeBounds(path)
	var out []q.ListCopyItemsRow
	after := ""
	for {
		rows, err := qs.ListCopyItems(ctx, q.ListCopyItemsParams{RepoID: rid, Path: path, Lo: lo, Hi: hi, After: after, RowLimit: 1000})
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < 1000 {
			return out, nil
		}
		after = rows[len(rows)-1].Path
	}
}

// TargetOf maps a source path below from onto the subtree at to: the path itself lands at to, a path below it keeps its rest.
func TargetOf(from, to, p string) string {
	if p == from {
		return to
	}
	return to + p[len(from):]
}

// planFiles cuts one unit per file and explicit folder. A file Quader generates from rows is never copied (Q-STOR-742): the target
// builds its own. One target no request could name refuses the whole plan and names its source (Q-STOR-3800); a row the caller may not
// read is not copied, and so not asked.
func planFiles(spec PlanSpec, rows []sourceRow) (CopyPlan, error) {
	var p CopyPlan
	for _, r := range rows {
		target := TargetOf(spec.Path, spec.TargetPath, r.Path)
		if !r.unread && !r.Generated {
			if err := checkTarget(r.Path, target); err != nil {
				return CopyPlan{}, err
			}
		}
		switch {
		case r.Kind == KindFolder:
			p.Units = append(p.Units, CopyUnit{Key: r.Path, Folders: []string{target}})
		case r.Generated:
			if !r.unread {
				p.Messages = append(p.Messages, generatedSkipped(r.Path))
			}
			continue
		default:
			p.Units = append(p.Units, CopyUnit{Key: r.Path, Files: []CopyFile{{
				ID: r.ID, Source: r.Path, Target: target, SHA256: r.BlobSha256, Size: r.Size, Version: r.VersionID,
			}}})
		}
		p.Items++
	}
	return p, nil
}

// checkTarget holds the path a copy writes to the rules of a request's own path, as checkFilePath does a commit's; of names what would be
// stored there. The target's path and the rest below it are each valid, so what breaks a rule is their length together; the problem's
// member rule stays.
func checkTarget(of, target string) error {
	err := repository.CheckPath(target)
	if e, ok := errs.As(err); ok {
		refused := *e
		refused.Detail = "The target path of " + of + " is not valid: " + e.Detail
		return &refused
	}
	return err
}

// checkVersionTargets is checkTarget for the files of a version's unit. It names the version and no file of its closure: whether the caller
// may read each is not decided yet, as in closureFiles.
func checkVersionTargets(v CopyVersion, files []CopyFile) error {
	for _, f := range files {
		if err := checkTarget("a file of version "+v.Version+" of "+v.Package, f.Target); err != nil {
			return err
		}
	}
	return nil
}

// checkUnitTargets asks the same in the transaction, before anything of the unit is written: the plan refused such a target already, so it
// answers only for a unit cut otherwise.
func checkUnitTargets(u CopyUnit) error {
	check := func(source, target string) error {
		if e, ok := errs.As(repository.CheckPath(target)); ok {
			return &unitRefusal{path: source, code: e.Code, text: e.Detail}
		}
		return nil
	}
	for _, f := range u.Folders {
		if err := check(u.Key, f); err != nil {
			return err
		}
	}
	for _, f := range u.Files {
		if err := check(f.Source, f.Target); err != nil {
			return err
		}
	}
	return nil
}

func generatedSkipped(path string) CopyMessage {
	return CopyMessage{
		Level: "info", Path: path, Code: errs.CodeGeneratedItem,
		Text: "The file is generated by Quader from the repository's rows; the target builds its own.",
	}
}

// planVersions cuts one unit per version with a file under the path, each with its closure: by the package's name, and the versions of a
// name in the order of their first files. So a batch of a job holds a name's versions together, and every copy takes the package rows in
// one order (Q-CONDA-87330); the units of a format without package names keep the order of the files. A version of whose rows the caller may read none is cut from those rows alone (CopyUnit.Unread): its closure is not asked for, whose refusals would
// name it.
func (s *Store) planVersions(ctx context.Context, spec PlanSpec, rows []sourceRow) (CopyPlan, error) {
	var p CopyPlan
	var order []int64
	first := map[int64]sourceRow{}
	unread := map[int64][]CopyFile{}
	for _, r := range rows {
		switch {
		case r.Kind == KindFolder:
		case r.VersionID != 0:
			at, known := first[r.VersionID]
			if !known {
				order = append(order, r.VersionID)
			}
			if !known || at.unread && !r.unread {
				first[r.VersionID] = r
			}
			if r.unread {
				unread[r.VersionID] = append(unread[r.VersionID], CopyFile{ID: r.ID, Source: r.Path, Target: r.Path, SHA256: r.BlobSha256, Size: r.Size, Version: r.VersionID})
			}
		case r.unread: // no version takes it, and a message would name it
		case r.Generated:
			p.Messages = append(p.Messages, generatedSkipped(r.Path))
		default:
			p.Messages = append(p.Messages, CopyMessage{
				Level: "info", Path: r.Path, Code: CopyNotInAVersion,
				Text: "The file belongs to no version, and a copy into a repository of this format takes whole versions.",
			})
		}
	}
	slices.SortStableFunc(order, func(a, b int64) int { return cmp.Compare(first[a].Package, first[b].Package) })
	for _, id := range order {
		r := first[id]
		v := CopyVersion{
			ID: id, Package: r.Package, Version: r.Version, TargetPackage: r.Package, TargetVersion: r.Version, Path: spec.Path, Target: spec.Target,
		}
		if r.unread {
			p.Units = append(p.Units, CopyUnit{Key: versionKey(v), Version: &v, Files: unread[id], Unread: true})
			p.Items += len(unread[id])
			continue
		}
		u, refused, err := s.versionUnit(ctx, spec.Repo, v, r.Upstream)
		if err != nil {
			return CopyPlan{}, err
		}
		if len(refused) > 0 {
			p.Refused = append(p.Refused, ClosureRefusal{Version: u.Version, Messages: refused})
			continue
		}
		p.Units = append(p.Units, u)
		p.Items += len(u.Files)
	}
	p.Messages = takenDropped(p.Messages, p.Units)
	return p, nil
}

// takenDropped leaves out the not_in_a_version message of an item a planned unit's closure takes (a PyPI wheel's core metadata, an OCI
// blob of a copied tag): it is copied with its version, and the message is for an item no copied version takes.
func takenDropped(msgs []CopyMessage, units []CopyUnit) []CopyMessage {
	taken := map[string]bool{}
	for _, u := range units {
		for _, f := range u.Files {
			taken[f.Source] = true
		}
	}
	out := msgs[:0]
	for _, m := range msgs {
		if m.Code != CopyNotInAVersion || !taken[m.Path] {
			out = append(out, m)
		}
	}
	return out
}

// PlanVersion reads the unit of one version (R-STOR-119): v names the source's package and version and the target's; a version the
// repository does not hold is a 404. A version the source keeps no row of (an OCI remote's tag) is found by its format's closure; a
// unit the format refuses an item of comes back as the plan's refusal, without the unit.
func (s *Store) PlanVersion(ctx context.Context, repo RepoRef, v CopyVersion) (CopyPlan, error) {
	var found []q.FindCopyVersionRow
	if err := s.read(ctx, func(qs *q.Queries) error {
		var err error
		found, err = qs.FindCopyVersion(ctx, q.FindCopyVersionParams{RepoID: repo.ID, Name: v.Package, Version: v.Version})
		return err
	}); err != nil {
		return CopyPlan{}, err
	}
	marked := false
	if len(found) > 0 {
		v.ID, marked = found[0].ID, found[0].Upstream
	}
	u, refused, err := s.versionUnit(ctx, repo, v, marked)
	if err != nil {
		return CopyPlan{}, err
	}
	if len(refused) > 0 {
		return CopyPlan{Refused: []ClosureRefusal{{Version: u.Version, Messages: refused}}}, nil
	}
	return CopyPlan{Units: []CopyUnit{u}, Items: len(u.Files)}, nil
}

// versionUnit reads a version's closure: the one its format names (formats.VersionCopier), else the files of its row at their own
// paths. A format without a closure renames nothing (422 rename_not_supported) and copies no version without a row (404). refused are
// the messages of a unit whose closure the format refused an item of: the refused items with their codes, every other item as not
// copied; the unit then names the version and holds no file. marked is the upstream mark of the version's row.
func (s *Store) versionUnit(ctx context.Context, repo RepoRef, v CopyVersion, marked bool) (CopyUnit, []CopyMessage, error) {
	u := CopyUnit{Key: versionKey(v), Version: &v, Upstream: marked}
	var closure []ClosurePath
	named := false
	if h, ok := s.hooks.(CopyHooks); ok {
		var err error
		closure, named, err = h.VersionClosure(ctx, repo, CopyVersionKey{
			Package: v.Package, Version: v.Version, TargetPackage: v.TargetPackage, TargetVersion: v.TargetVersion, Path: v.Path, Target: v.Target,
		})
		if err != nil {
			return CopyUnit{}, nil, err
		}
	}
	switch {
	case !named && v.ID == 0:
		return CopyUnit{}, nil, errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no version "+v.Version+" of "+v.Package+".")
	case !named && (v.TargetPackage != v.Package || v.TargetVersion != v.Version):
		return CopyUnit{}, nil, errs.E(errs.Unprocessable, errs.CodeRenameNotSupported,
			"A version of this format is copied under its own name and version; the format cannot rename it.")
	case named:
		if refused := refusedClosure(closure); len(refused) > 0 {
			return u, refused, nil
		}
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		if !named {
			rows, err := qs.ListVersionItems(ctx, q.ListVersionItemsParams{RepoID: repo.ID, VersionID: v.ID})
			for _, r := range rows {
				u.Files = append(u.Files, CopyFile{ID: r.ID, Source: r.Path, Target: r.Path, SHA256: r.BlobSha256, Size: r.Size, Version: v.ID, Generated: r.Generated})
			}
			return err
		}
		files, err := closureFiles(ctx, qs, repo, v, closure)
		u.Files = files
		return err
	})
	if err == nil {
		err = checkVersionTargets(v, u.Files)
	}
	return u, nil, err
}

// versionKey is the key of a version's unit, by its name for a version the source keeps no row of.
func versionKey(v CopyVersion) string {
	if v.ID == 0 {
		return "v:" + v.Package + "@" + v.Version
	}
	return "v" + strconv.FormatInt(v.ID, 10)
}

// closureFiles reads the source items a format's closure names, in the closure's order; a source path may stand more than once. An item
// the closure names that the source does not hold (removed since the format read it) is a 409, which does not name it: whether the caller
// may read it is not decided yet.
func closureFiles(ctx context.Context, qs *q.Queries, repo RepoRef, v CopyVersion, closure []ClosurePath) ([]CopyFile, error) {
	var paths, documents []string
	seen := make(map[string]bool, len(closure))
	for _, c := range closure {
		if seen[c.Source] {
			continue
		}
		seen[c.Source] = true
		if c.Document {
			documents = append(documents, c.Source)
		} else {
			paths = append(paths, c.Source)
		}
	}
	at := make(map[string]CopyFile, len(seen))
	rows, err := qs.ItemsAtPaths(ctx, q.ItemsAtPathsParams{RepoID: repo.ID, Paths: paths})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		at[r.Path] = CopyFile{ID: r.ID, Source: r.Path, SHA256: r.BlobSha256, Size: r.Size, Version: r.VersionID, Generated: r.Generated}
	}
	if len(documents) > 0 {
		rows, err := qs.DocumentsAtPaths(ctx, q.DocumentsAtPathsParams{RepoID: repo.ID, Paths: documents})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			at[r.Path] = CopyFile{Source: r.Path, SHA256: r.BlobSha256, Size: r.Size, Document: true, ContentStatus: r.ContentStatus}
		}
	}
	files := make([]CopyFile, 0, len(closure))
	for _, c := range closure {
		f, ok := at[c.Source]
		if !ok {
			return nil, errs.E(errs.Conflict, errs.CodeConflict, "The version "+v.Version+" of "+v.Package+" is not whole in the source: a file its format names is missing.")
		}
		f.Target, f.Read = c.Target, c.Read
		files = append(files, f)
	}
	return files, nil
}

// refusedClosure reports a closure the format refused items of: each refused item with its code and text, every other item as not
// copied with the first refusal's code; nil when the format refused none.
func refusedClosure(closure []ClosurePath) []CopyMessage {
	var msgs []CopyMessage
	first := ""
	code := ""
	for _, c := range closure {
		if c.Refusal == nil {
			continue
		}
		cd, text := errs.CodeConflict, c.Refusal.Error()
		if e, ok := errs.As(c.Refusal); ok {
			cd, text = e.Code, e.Detail
		}
		if first == "" {
			first, code = c.Source, cd
		}
		msgs = append(msgs, CopyMessage{Level: "error", Path: c.Source, Code: cd, Text: text, Fetch: c.Fetch})
	}
	if len(msgs) == 0 {
		return nil
	}
	named := map[string]bool{}
	for _, m := range msgs {
		named[m.Path] = true
	}
	for _, c := range closure {
		if !named[c.Source] {
			named[c.Source] = true
			msgs = append(msgs, CopyMessage{Level: "error", Path: c.Source, Code: code, Text: "Not copied: " + first + " of the same version was refused."})
		}
	}
	return msgs
}

// CopySpec is one transaction of a copy or a move: the units the generic layer decided.
type CopySpec struct {
	From, To RepoRef
	Units    []CopyUnit
	// Move removes each unit's sources with the reason "move" in its savepoint (Q-STOR-743).
	Move bool
	// DryRun rolls the whole transaction back: it reports what a real run would and changes nothing (R-STOR-019).
	DryRun bool
	// StopOnError ends the transaction's units at the first refused one; the units before it stay.
	StopOnError bool
	// Overwrite is the request's; MayOverwrite whether the caller holds `overwrite` on a target path (nil: on none).
	Overwrite    bool
	MayOverwrite func(target string) bool
	// CopyProperties copies the source's properties outside Reserved (the namespaces Quader and the formats write). Keep are the
	// namespaces copied whatever it says: the format's own in a copy between repositories of the format, which describe the bytes.
	CopyProperties bool
	Reserved       []string
	Keep           []string
	Actor          audit.Actor
	Source         audit.Source
	Endpoint       string
	// Extra runs first in the transaction: the generic layer records the allowed writes and holds a job's credential with it.
	Extra func(ctx context.Context, tx meta.Tx) error
	// Binding binds the target's writer to the caller (files.CopyBinding, Q-STOR-762): the item store hands it to
	// CopyHooks.OnItemsCopied untouched, so that the format decides ownership and its auto claim as a publish does.
	Binding any
	// WakeTrust wakes the job signature-trust in the copy's transaction once the copy forgot a trust row of the installation that its
	// attachments in the target may change (Q-STOR-764); nil wakes nothing.
	WakeTrust func(ctx context.Context, tx meta.Tx) error
}

// CopyResult counts what a copy did: the files linked in the target, the folders it created, the files the target held with the same
// bytes, the bytes linked, and the per-item messages. Stopped says StopOnError ended it.
type CopyResult struct {
	Files     int           `json:"files"`
	Folders   int           `json:"folders"`
	Unchanged int           `json:"unchanged"`
	Bytes     int64         `json:"bytes"`
	Messages  []CopyMessage `json:"messages"`
	// Versions is what the copy did with each version unit (copy_report.go); empty for a copy of files.
	Versions []CopyVersionResult `json:"versions"`
	// Unreadable counts the source's files and folders that were not taken because the caller may not read them; no message names them.
	Unreadable int  `json:"unreadable"`
	Stopped    bool `json:"-"`
	// Note is what the target's copier said of the one unit the result is of, which VersionResult puts at its version.
	Note *CopyNote `json:"-"`
}

// Add adds the counts and messages of o.
func (r *CopyResult) Add(o CopyResult) {
	r.Files += o.Files
	r.Folders += o.Folders
	r.Unchanged += o.Unchanged
	r.Bytes += o.Bytes
	r.Messages = append(r.Messages, o.Messages...)
	r.Versions = append(r.Versions, o.Versions...)
	r.Unreadable += o.Unreadable
	r.Stopped = r.Stopped || o.Stopped
}

// errDryRun rolls back the transaction of a dry run.
var errDryRun = errors.New("items: dry run")

// unitRefusal is a refusal of one unit: the item it concerns and its code, reported for every file of the unit.
type unitRefusal struct {
	path, code, text string
}

func (u *unitRefusal) Error() string { return u.code + ": " + u.path }

// Copy runs the units of spec in one transaction, each in a savepoint (Q-STOR-742): a refused unit leaves nothing and is reported
// per item; dryRun rolls everything back. The package rows of all units come first ([Store.inPackageOrder]). What does not differ from
// file to file is asked once (Q-STOR-192680): the sources' rows and locks ([shareSources]), the target's folders
// ([sharedFolders]) and the audit's rows, which one call records at the end.
func (s *Store) Copy(ctx context.Context, spec CopySpec) (CopyResult, error) {
	var res CopyResult
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		res = CopyResult{}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if spec.Extra != nil {
			if err := spec.Extra(ctx, tx); err != nil {
				return err
			}
		}
		if err := s.inPackageOrder(ctx, tx, copyPaths(spec), func() error { return s.copyUnits(ctx, tx, qs, spec, &res) }); err != nil {
			return err
		}
		if spec.DryRun {
			return errDryRun
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	if err != nil {
		return CopyResult{}, err
	}
	if !spec.DryRun {
		s.touch(spec.To.ID)
	}
	return res, nil
}

// copyRun is what the units of one copy's transaction share.
type copyRun struct {
	// sources are the sources of every unit, held before the first savepoint; nil where each unit holds its own ([shareSources]).
	sources map[string]copySource
	// noted are the packages whose repository.remote_package_shadowed a released unit recorded.
	noted map[string]bool
	// events are the audit events of the released units, in the units' order.
	events []audit.Event
}

// copyUnits runs the units of spec, each in its savepoint, adds what they did to res and records the events of the released ones;
// StopOnError ends them at the first refused one. A dry run records nothing: its transaction never commits.
func (s *Store) copyUnits(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, res *CopyResult) error {
	sources, err := shareSources(ctx, qs, spec)
	if err != nil {
		return err
	}
	run := &copyRun{sources: sources, noted: map[string]bool{}}
	for _, u := range spec.Units {
		out, err := s.copyUnit(ctx, tx, qs, spec, u, run)
		if err != nil {
			return err
		}
		if v, ok := VersionResult(u, out, spec.Move); ok {
			out.Versions = []CopyVersionResult{v}
		}
		res.Add(out)
		if out.Stopped {
			break
		}
	}
	if spec.DryRun || len(run.events) == 0 {
		return nil
	}
	return audit.RecordAllTx(ctx, s.rec, tx, run.events)
}

// copyUnit runs one unit in its savepoint. A refused unit leaves nothing in run.
func (s *Store) copyUnit(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, u CopyUnit, run *copyRun) (CopyResult, error) {
	var out CopyResult
	var events []audit.Event
	refusal, err := inUnit(ctx, tx, unitSavepoint{qs}, func() error {
		var err error
		out, events, err = s.linkUnit(ctx, tx, qs, spec, u, run)
		return err
	})
	switch {
	case err != nil:
		return CopyResult{}, err
	case refusal != nil:
		return CopyResult{Messages: refusedUnit(u, refusal), Stopped: spec.StopOnError}, nil
	}
	run.events = append(run.events, events...)
	if p := u.Shadow.Package; len(u.Shadow.Shadowed) > 0 {
		run.noted[p] = true
	}
	return out, nil
}

// savepoint is the savepoint of one unit; unitSavepoint is the statements of copy.sql.
type savepoint interface {
	Begin(ctx context.Context) error
	Rollback(ctx context.Context) error
	Release(ctx context.Context) error
}

type unitSavepoint struct{ qs *q.Queries }

func (u unitSavepoint) Begin(ctx context.Context) error    { return u.qs.SavepointCopyUnit(ctx) }
func (u unitSavepoint) Rollback(ctx context.Context) error { return u.qs.RollbackCopyUnit(ctx) }
func (u unitSavepoint) Release(ctx context.Context) error  { return u.qs.ReleaseCopyUnit(ctx) }

// hookScope is what a transaction of internal/meta/postgres offers to undo the hooks and values of work rolled back to a savepoint
// (meta.TxState.Mark, Discard).
type hookScope interface {
	Mark() meta.HookMark
	Discard(meta.HookMark)
}

// inUnit runs fn in a savepoint of tx. A refusal of the unit rolls the savepoint back and with it the hooks and values fn registered
// (Q-STOR-763): a refused unit's auto claim, audit records and signals never reach the commit. Any other error is returned as it is.
func inUnit(ctx context.Context, tx meta.Tx, sp savepoint, fn func() error) (*unitRefusal, error) {
	scope, ok := tx.(hookScope)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "items: a copy needs a transaction whose hooks a savepoint can undo")
	}
	if err := sp.Begin(ctx); err != nil {
		return nil, err
	}
	mark := scope.Mark()
	err := fn()
	var refusal *unitRefusal
	if !errors.As(err, &refusal) {
		if err != nil {
			return nil, err
		}
		return nil, sp.Release(ctx)
	}
	if err := sp.Rollback(ctx); err != nil {
		return nil, err
	}
	scope.Discard(mark)
	return refusal, nil
}

// refusedUnit reports a refused unit: the item the refusal concerns with its code, every other item of the unit with the same code
// and a text that names it, so that a whole version reads as refused.
func refusedUnit(u CopyUnit, r *unitRefusal) []CopyMessage {
	msgs := []CopyMessage{{Level: "error", Path: r.path, Code: r.code, Text: r.text}}
	for _, f := range u.Files {
		if f.Source != r.path {
			msgs = append(msgs, CopyMessage{Level: "error", Path: f.Source, Code: r.code, Text: "Not copied: " + r.path + " of the same version was refused."})
		}
	}
	return msgs
}

// linkUnit links a unit's target items, runs the target's copier and, for a move, removes the sources. It returns the unit's audit events:
// what the shadowing check let pass, then each file's artifact.copied or artifact.moved, whose entry of the journal ([ChangeEntry]) holds
// a move's removal of its source too (Q-STOR-801).
func (s *Store) linkUnit(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, u CopyUnit, run *copyRun) (CopyResult, []audit.Event, error) {
	var out CopyResult
	if err := checkUnitTargets(u); err != nil {
		return CopyResult{}, nil, err
	}
	actor := actorID(spec.Actor)
	for _, f := range u.Folders {
		n, err := s.copyFolder(ctx, qs, spec.To.ID, actor, f)
		if err != nil {
			return CopyResult{}, nil, err
		}
		out.Folders += n
	}
	if len(u.Files) == 0 {
		return out, nil, nil
	}
	sources, err := unitSources(ctx, qs, spec, u, run.sources)
	if err != nil {
		return CopyResult{}, nil, err
	}
	ev := CopiedEvent{Source: spec.From, Target: spec.To, Version: u.Version, Actor: actor, Binding: spec.Binding}
	ev.Note = func(n CopyNote) { out.Note = &n }
	var recs []copiedRecord
	for _, f := range u.Files {
		src := sources[f.Source]
		it, n, err := s.linkCopy(ctx, tx, qs, spec, f, src, actor)
		if err != nil {
			return CopyResult{}, nil, err
		}
		out.Folders += n
		if it.Unchanged {
			out.Unchanged++
		} else {
			out.Files++
			out.Bytes += src.Size
		}
		ev.Items = append(ev.Items, it)
		if !it.Unchanged || spec.Move {
			recs = append(recs, copiedRecord{source: f.Source, target: f.Target, digest: src.BlobSha256, size: src.Size, replaced: it.entry, unchanged: it.Unchanged})
		}
	}
	if err := s.copied(ctx, tx, qs, ev); err != nil {
		return CopyResult{}, nil, err
	}
	if err := copySignatures(ctx, tx, qs, spec, u, sources, ev.Items); err != nil {
		return CopyResult{}, nil, err
	}
	var removed map[string]json.RawMessage
	if spec.Move {
		kept, entries, err := s.moveSources(ctx, tx, qs, spec, u, sources)
		if err != nil {
			return CopyResult{}, nil, err
		}
		out.Messages = append(out.Messages, kept...)
		removed = entries
	}
	events, err := s.unitEvents(spec, u, recs, removed, run.noted)
	if err != nil {
		return CopyResult{}, nil, err
	}
	return out, events, nil
}

// unitEvents are the audit events of a unit: repository.remote_package_shadowed for the first unit of a package that is none of noted, and
// an event for each of recs. removed are the journal's entries of a move's removals, by the source's path.
func (s *Store) unitEvents(spec CopySpec, u CopyUnit, recs []copiedRecord, removed map[string]json.RawMessage, noted map[string]bool) ([]audit.Event, error) {
	events := make([]audit.Event, 0, len(recs)+1)
	if sh := u.Shadow; len(sh.Shadowed) > 0 && !noted[sh.Package] {
		ev, err := shadowedEvent(spec, sh)
		if err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	for _, r := range recs {
		entry := ChangeEntry{Removed: removed[r.source], Replaced: r.replaced}
		delete(removed, r.source) // a source a closure names twice carries its removal's entry once
		var err error
		if !r.unchanged {
			if entry.Stored, err = s.storedEntry(spec.To, r.target, true, r.digest, spec.Actor); err != nil {
				return nil, err
			}
		}
		if r.entry, err = entry.raw(); err != nil {
			return nil, err
		}
		ev, err := copiedEvent(spec, u.Shadow, r)
		if err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, nil
}

// copiedRecord is one file's artifact.copied or artifact.moved: the source's and the target's path, the bytes, the journal's entry of the
// overwrite (Q-STOR-800), whether the target held the same bytes already, and the journal's entry the event carries, a [ChangeEntry], nil
// for none.
type copiedRecord struct {
	source, target string
	digest         []byte
	size           int64
	replaced       json.RawMessage
	unchanged      bool
	entry          json.RawMessage
}

// copySignatures attaches the signatures of a unit's sources to the target items linked to the same blobs (Q-STOR-764): the target reads
// the signatures and the verdicts of their checks that the content has, as its signature gate reads those of a publish. Before that
// ([ReopenVerdicts]) a signature a named key refuted is due again, which the next run of signature-verify takes: a key of the target's
// project may verify it; and while a project's anchor is in force the trust rows of the installation that the target's project may judge
// otherwise go, and the trust step is woken to compute them again. Only the sources that had an attachment when they were read are asked about.
func copySignatures(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, u CopyUnit, sources map[string]copySource, copied []CopiedItem) error {
	p := q.CopySignatureAttachmentsParams{SourceRepoID: spec.From.ID, TargetRepoID: spec.To.ID}
	if v := u.Version; v != nil {
		p.SourceName, p.TargetName = v.Package, v.TargetPackage
	}
	for _, it := range copied {
		if !sources[it.Source.Path].Signed {
			continue
		}
		p.SourceItems = append(p.SourceItems, it.Source.ID)
		p.SourcePaths = append(p.SourcePaths, it.Source.Path)
		p.TargetItems = append(p.TargetItems, it.Target.ID)
		p.TargetPaths = append(p.TargetPaths, it.Target.Path)
	}
	if len(p.SourceItems) == 0 {
		return nil
	}
	forgot, err := ReopenVerdicts(ctx, qs, spec.From.ID, p.SourceItems, spec.To.ID)
	if err != nil {
		return err
	}
	if _, err := qs.CopySignatureAttachments(ctx, p); err != nil {
		return err
	}
	if forgot > 0 && spec.WakeTrust != nil {
		return spec.WakeTrust(ctx, tx)
	}
	return nil
}

// ReopenVerdicts has the signatures of the source items judged again with the projects of the target, before a copy attaches them there, and
// answers how many trust rows it removed. It holds the signatures the target attaches none of yet before it deletes a trust row, the order
// of a check and of the trust step, and so waits for a job that judges one while it holds nothing that job needs.
func ReopenVerdicts(ctx context.Context, qs *q.Queries, source int64, items []int64, target int64) (forgot int64, err error) {
	if _, err = qs.CopyRecheckMismatch(ctx, q.CopyRecheckMismatchParams{SourceRepoID: source, SourceItems: items, TargetRepoID: target}); err != nil {
		return 0, err
	}
	return qs.CopyForgetTrust(ctx, q.CopyForgetTrustParams{SourceRepoID: source, SourceItems: items, TargetRepoID: target})
}

// copySource is a source file as the copy's transaction holds it; ID is 0 for a remote's document, which has neither properties nor
// signatures of its own. Properties and Signed say whether the item has any.
type copySource struct {
	ID         int64
	Path       string
	BlobSha256 []byte
	Size       int64
	Version    int64
	Properties bool
	Signed     bool
}

// shareSources reads and holds the sources of all units before the first of them runs, one statement whatever their number, so that a
// refused unit's rollback lets none of them go. It returns nil where the transaction writes the repository it reads, which a move and a
// copy within one repository do: a unit there may remove or replace what a later one copies, so each unit reads its own ([unitSources]).
func shareSources(ctx context.Context, qs *q.Queries, spec CopySpec) (map[string]copySource, error) {
	if spec.Move || spec.From.ID == spec.To.ID {
		return nil, nil
	}
	var files []CopyFile
	for _, u := range spec.Units {
		files = append(files, u.Files...)
	}
	return lockSources(ctx, qs, spec, files)
}

// unitSources are the sources of a unit: those of shared, or for a nil shared read and held now. A source that is gone, or that holds other
// bytes than the generic layer asked the source's gates about, refuses the unit.
func unitSources(ctx context.Context, qs *q.Queries, spec CopySpec, u CopyUnit, shared map[string]copySource) (map[string]copySource, error) {
	sources := shared
	if sources == nil {
		var err error
		if sources, err = lockSources(ctx, qs, spec, u.Files); err != nil {
			return nil, err
		}
	}
	for _, f := range u.Files {
		if src, ok := sources[f.Source]; !ok || src.ID != f.ID || !bytes.Equal(src.BlobSha256, f.SHA256) {
			return nil, &unitRefusal{path: f.Source, code: CopySourceGone, text: "The source was removed or replaced while the copy ran."}
		}
	}
	return sources, nil
}

// lockSources reads the files again in the transaction, FOR SHARE (FOR UPDATE for a move, whose sources are items), and returns those that
// are there by their path.
func lockSources(ctx context.Context, qs *q.Queries, spec CopySpec, files []CopyFile) (map[string]copySource, error) {
	var ids []int64
	var documents []string
	for _, f := range files {
		if f.Document {
			documents = append(documents, f.Source)
		} else {
			ids = append(ids, f.ID)
		}
	}
	out := make(map[string]copySource, len(files))
	switch {
	case len(ids) == 0:
	case spec.Move:
		rows, err := qs.LockMoveSources(ctx, q.LockMoveSourcesParams{Ids: ids, RepoID: spec.From.ID})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Path] = copySource{r.ID, r.Path, r.BlobSha256, r.Size, r.VersionID, r.HasProperties, r.HasSignatures}
		}
	default:
		rows, err := qs.ShareCopySources(ctx, q.ShareCopySourcesParams{Ids: ids, RepoID: spec.From.ID})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Path] = copySource{r.ID, r.Path, r.BlobSha256, r.Size, r.VersionID, r.HasProperties, r.HasSignatures}
		}
	}
	if len(documents) > 0 {
		rows, err := qs.ShareCopyDocuments(ctx, q.ShareCopyDocumentsParams{RepoID: spec.From.ID, Paths: documents})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.Path] = copySource{Path: r.Path, BlobSha256: r.BlobSha256, Size: r.Size}
		}
	}
	return out, nil
}

// sharedFolders are the folders of one repository that the copy's transaction created or found and holds FOR SHARE: no other transaction
// removes one before this one ends, so a further file below them needs no statement for them. They stand in the transaction's slot,
// where a unit's rollback, which lets the locks the unit took go, takes the unit's folders out again ([meta.Rewindable]), and where a
// removal in the same transaction takes out the folder it empties ([Store.removeEmptied]).
type sharedFolders struct {
	at    map[string]bool
	order []string
}

// sharedFoldersKey is the slot's key of the sharedFolders of a repository.
type sharedFoldersKey struct{ repo int64 }

// sharedFoldersOf are the folders the transaction holds of the repository.
func sharedFoldersOf(tx meta.Tx, repo int64) *sharedFolders {
	f, _ := tx.Value(sharedFoldersKey{repo}).(*sharedFolders)
	if f == nil {
		f = &sharedFolders{at: map[string]bool{}}
		tx.SetValue(sharedFoldersKey{repo}, f)
	}
	return f
}

// hold adds the ancestors of path.
func (f *sharedFolders) hold(path string) {
	for _, a := range ancestors(path) {
		if !f.at[a] {
			f.at[a] = true
			f.order = append(f.order, a)
		}
	}
}

// holds reports whether every ancestor of path is held.
func (f *sharedFolders) holds(path string) bool {
	for _, a := range ancestors(path) {
		if !f.at[a] {
			return false
		}
	}
	return true
}

// dropShared takes a folder out that the transaction removed. The order is written anew, since a checkpoint may hold the one before.
func dropShared(tx meta.Tx, repo int64, path string) {
	f, _ := tx.Value(sharedFoldersKey{repo}).(*sharedFolders)
	if f == nil || !f.at[path] {
		return
	}
	delete(f.at, path)
	f.order = slices.DeleteFunc(slices.Clone(f.order), func(a string) bool { return a == path })
}

// Checkpoint implements [meta.Rewindable]. hold only appends to the order, so its present part is the checkpoint.
func (f *sharedFolders) Checkpoint() func() {
	order := slices.Clip(f.order)
	return func() {
		f.order = order
		clear(f.at)
		for _, a := range order {
			f.at[a] = true
		}
	}
}

// holdFolders creates the missing ancestors of a target's path and holds them all until the transaction ends; it returns how many it
// created. Ancestors the transaction holds already cost nothing.
func holdFolders(ctx context.Context, tx meta.Tx, qs *q.Queries, rid int64, actor, path string) (int, error) {
	held := sharedFoldersOf(tx, rid)
	if held.holds(path) {
		return 0, nil
	}
	n, err := ensureParentsN(ctx, qs, rid, actor, path)
	if err != nil {
		return 0, err
	}
	locked, err := lockAncestors(ctx, qs, rid, path)
	if err != nil {
		return 0, err
	}
	if !locked {
		return 0, errs.E(errs.Unavailable, errs.CodeUnavailable, "The target path is being changed by concurrent requests; retry.", errs.WithRetryAfter(retryAfter))
	}
	held.hold(path)
	return n, nil
}

// linkCopy links one target item to the source's blob: a new row, the row the target holds with the same bytes (unchanged), or the
// row it holds with other bytes when overwrite is asked and held. The new row is written first, and only a path that is taken is read. It
// returns the folders it created.
func (s *Store) linkCopy(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, f CopyFile, src copySource, actor string) (CopiedItem, int, error) {
	it := CopiedItem{
		Source: Ref{ID: src.ID, Repo: spec.From, Path: src.Path}, Target: Ref{Repo: spec.To, Path: f.Target},
		Version: src.Version, SHA256: src.BlobSha256, Size: src.Size, Read: f.Read,
	}
	n, err := holdFolders(ctx, tx, qs, spec.To.ID, actor, f.Target)
	if codeOf(err) == errs.CodePathConflict {
		return CopiedItem{}, 0, &unitRefusal{path: f.Source, code: CopyTypeConflict, text: "A file of the target is where this file's folder would be."}
	}
	if err != nil {
		return CopiedItem{}, 0, err
	}
	ids, err := insertCopy(ctx, qs, spec, f, src, actor)
	if err != nil {
		return CopiedItem{}, 0, err
	}
	if len(ids) == 1 {
		it.Target.ID = ids[0]
	} else if err := s.linkTaken(ctx, qs, spec, f, src, actor, &it); err != nil || it.Unchanged {
		return it, n, err
	}
	if src.Properties && (spec.CopyProperties || len(spec.Keep) > 0) {
		if _, err := qs.CopyItemProperties(ctx, q.CopyItemPropertiesParams{
			TargetID: it.Target.ID, SourceID: src.ID, UserKeys: spec.CopyProperties,
			Reserved: spec.Reserved, Keep: spec.Keep,
		}); err != nil {
			return CopiedItem{}, 0, err
		}
	}
	return it, n, nil
}

// insertCopy writes the target's row on the source's blob; no ID comes back when the path is taken.
func insertCopy(ctx context.Context, qs *q.Queries, spec CopySpec, f CopyFile, src copySource, actor string) ([]int64, error) {
	if f.Document {
		return qs.InsertCopiedDocument(ctx, q.InsertCopiedDocumentParams{
			RepoID: spec.To.ID, Path: f.Target, Parent: ParentOf(f.Target),
			NameFold: NameFold(f.Target), Actor: actor, SourceRepoID: spec.From.ID, SourcePath: src.Path,
		})
	}
	return qs.InsertCopiedFile(ctx, q.InsertCopiedFileParams{
		RepoID: spec.To.ID, Path: f.Target, Parent: ParentOf(f.Target),
		NameFold: NameFold(f.Target), Actor: actor, SourceID: src.ID,
	})
}

// linkTaken links a target path that holds an item: the same bytes stay as they are (it.Unchanged), other bytes are replaced when
// overwrite is asked and held, everything else refuses the unit.
func (s *Store) linkTaken(ctx context.Context, qs *q.Queries, spec CopySpec, f CopyFile, src copySource, actor string, it *CopiedItem) error {
	refuse := func(code, text string) error { return &unitRefusal{path: f.Source, code: code, text: text} }
	rows, err := qs.LockLiveItem(ctx, q.LockLiveItemParams{RepoID: spec.To.ID, Path: f.Target})
	if err != nil {
		return err
	}
	switch {
	case len(rows) == 0:
		return refuse(CopyExists, "A concurrent write took the target path.")
	case rows[0].Kind != KindFile:
		return refuse(CopyTypeConflict, "The target path is a folder; a folder is never replaced by a file.")
	case bytes.Equal(rows[0].BlobSha256, src.BlobSha256):
		// The same bytes, a generated item of the same version copied before included: nothing is replaced.
		it.Target.ID, it.Unchanged = rows[0].ID, true
		return nil
	case rows[0].Generated:
		return refuse(errs.CodeGeneratedItem, "The target is generated by Quader from the repository's rows; a copy never replaces it.")
	case !spec.Overwrite:
		return refuse(CopyExists, "The target exists with other content and overwrite is false.")
	case spec.MayOverwrite == nil || !spec.MayOverwrite(f.Target):
		return refuse(errs.CodeForbidden, "Replacing the target needs overwrite on it.")
	default:
		// The replaced content goes to the trash can as an entry of its own, as a person's overwrite through /files/ does (Q-STOR-746),
		// and the journal's entry of the overwrite names it (Q-STOR-800).
		op := ""
		if trash, err := trashFor(ctx, qs, spec.To, true); err != nil {
			return err
		} else if trash {
			if op, err = s.trashReplaced(ctx, qs, spec.To, rows[0].ID, f.Target, spec.Actor); err != nil {
				return err
			}
		}
		if it.entry, err = s.overwriteEntry(spec.To, true, op, f.Target, rows[0].BlobSha256, spec.Actor); err != nil {
			return err
		}
		if f.Document {
			_, err = qs.ReplaceWithDocument(ctx, q.ReplaceWithDocumentParams{ID: rows[0].ID, SourceRepoID: spec.From.ID, SourcePath: src.Path, Actor: actor})
		} else {
			_, err = qs.ReplaceWithCopy(ctx, q.ReplaceWithCopyParams{ID: rows[0].ID, SourceID: src.ID, Actor: actor})
		}
		if err != nil {
			return err
		}
		it.Target.ID, it.Replaced = rows[0].ID, rows[0].BlobSha256
		if err := qs.DeleteCopiedProperties(ctx, q.DeleteCopiedPropertiesParams{ItemID: it.Target.ID, Reserved: spec.Reserved, Keep: spec.Keep}); err != nil {
			return err
		}
	}
	return nil
}

// copyFolder creates an explicit folder of a copy with its ancestors, and counts the folders it created; a file at the path refuses
// the unit, a folder there is merged into.
func (s *Store) copyFolder(ctx context.Context, qs *q.Queries, rid int64, actor, path string) (int, error) {
	n, err := ensureParentsN(ctx, qs, rid, actor, path)
	if codeOf(err) == errs.CodePathConflict {
		return 0, &unitRefusal{path: path, code: CopyTypeConflict, text: "A file of the target is where this folder would be."}
	}
	if err != nil {
		return 0, err
	}
	ids, err := qs.InsertExplicitFolder(ctx, q.InsertExplicitFolderParams{RepoID: rid, Path: path, Parent: ParentOf(path), Actor: actor})
	if err != nil {
		return 0, err
	}
	if len(ids) == 1 {
		return n + 1, nil
	}
	kinds, err := qs.ListItemKinds(ctx, q.ListItemKindsParams{RepoID: rid, Paths: []string{path}})
	if err != nil {
		return 0, err
	}
	if len(kinds) == 1 && kinds[0].Kind != KindFolder {
		return 0, &unitRefusal{path: path, code: CopyTypeConflict, text: "The target path is a file; a file is never replaced by a folder."}
	}
	return n, nil
}

// copied runs the target format's copier for the unit; a refusal of kind Conflict, Unprocessable, Forbidden, Invalid (a look-alike
// name) or InsufficientStorage refuses the unit with its code, any other error ends the copy.
func (s *Store) copied(ctx context.Context, tx meta.Tx, qs *q.Queries, ev CopiedEvent) error {
	h, ok := s.hooks.(CopyHooks)
	if !ok {
		return nil
	}
	if ev.Version != nil && ev.Version.ID != 0 {
		rows, err := qs.CopyVersionByID(ctx, ev.Version.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return &unitRefusal{path: ev.Items[0].Source.Path, code: CopySourceGone, text: "The source's version was removed while the copy ran."}
		}
		r := rows[0]
		ev.SourceVersion = &VersionRow{
			ID: r.ID, PackageID: r.PackageID, Version: r.Version, Display: r.DisplayVersion, LeadItem: r.LeadItemID,
			Attributes: r.Attributes, CreatedAt: r.CreatedAt.Time, CreatedBy: r.CreatedBy, Package: r.Name, PackageDis: r.DisplayName,
			PackageAttributes: r.PackageAttributes, Upstream: r.Upstream, Fetched: r.Fetched,
		}
	}
	err := h.OnItemsCopied(ctx, tx, ev)
	if e, ok := errs.As(err); ok {
		switch e.Kind {
		case errs.Conflict, errs.Unprocessable, errs.Forbidden, errs.Invalid, errs.InsufficientStorage:
			return &unitRefusal{path: ev.Items[0].Source.Path, code: e.Code, text: e.Detail}
		}
	}
	return err
}

// moveSources removes a moved unit's sources with the reason "move" (Q-STOR-743): the source format's removal hook runs, and the
// implicit folders the sources leave empty go. What the source format keeps, because something the move leaves in the source still
// names it (another tag, a manifest of another version), stays and is reported at level info (Q-STOR-778). A conflict the source's
// removal answers (a concurrent write that named a source after the format looked) refuses the unit, as a refusal of the target's
// copier does, instead of the whole operation. The removal is journaled as a person's removal for good (Q-STOR-801): the entries,
// a version's files together, come back by the path of the source whose artifact.moved carries each.
func (s *Store) moveSources(ctx context.Context, tx meta.Tx, qs *q.Queries, spec CopySpec, u CopyUnit, sources map[string]copySource) ([]CopyMessage, map[string]json.RawMessage, error) {
	keep, err := s.keptByMove(ctx, tx, spec.From, u, sources)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]subtreeRow, 0, len(u.Files))
	parents := map[string]bool{}
	removed := make(map[int64]bool, len(u.Files))
	var msgs []CopyMessage
	for _, f := range u.Files {
		src := sources[f.Source]
		if removed[src.ID] {
			continue // a source a closure names twice is removed once
		}
		removed[src.ID] = true
		if keep[src.Path] {
			msgs = append(msgs, CopyMessage{
				Level: "info", Path: src.Path, Code: CopyKeptInSource,
				Text: "Copied and left in the source: another version there still uses it.",
			})
			continue
		}
		rows = append(rows, subtreeRow{ID: src.ID, Path: src.Path, Kind: KindFile, Digest: src.BlobSha256, Size: src.Size, VersionID: src.Version})
		parents[ParentOf(src.Path)] = true
	}
	if len(rows) == 0 {
		return msgs, nil, nil
	}
	w := who{
		actor: spec.Actor, source: spec.Source, endpoint: spec.Endpoint, reason: reasonMove,
		journal: s.journals(spec.From, true), moved: map[string]json.RawMessage{},
	}
	if err := s.removeRows(ctx, tx, qs, w, spec.From, rows, scopeOf(rows)); err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Conflict {
			return nil, nil, &unitRefusal{path: rows[0].Path, code: e.Code, text: e.Detail}
		}
		return nil, nil, err
	}
	ps := make([]string, 0, len(parents))
	for p := range parents {
		ps = append(ps, p)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ps)))
	for _, p := range ps {
		if err := s.sweepAncestors(ctx, tx, qs, spec.From.ID, p); err != nil {
			return nil, nil, err
		}
	}
	return msgs, w.moved, nil
}

// keptByMove asks the source format which of a version unit's sources the move leaves (formats.MoveKeeper); a unit of files keeps none.
func (s *Store) keptByMove(ctx context.Context, tx meta.Tx, from RepoRef, u CopyUnit, sources map[string]copySource) (map[string]bool, error) {
	h, ok := s.hooks.(CopyHooks)
	if !ok || u.Version == nil {
		return nil, nil
	}
	paths := make([]string, 0, len(u.Files))
	for _, f := range u.Files {
		paths = append(paths, sources[f.Source].Path)
	}
	kept, err := h.KeptByMove(ctx, tx, from, paths)
	if err != nil || len(kept) == 0 {
		return nil, err
	}
	out := make(map[string]bool, len(kept))
	for _, p := range kept {
		out[p] = true
	}
	return out, nil
}

// copiedEvent is artifact.copied, or artifact.moved for a move, for one file: the source's repository and path are the event's,
// the target's are in its data (operations-and-observability.md R-OPS-037), and `shadowCheck: undetermined` when the unit passed a
// shadowing check that could not ask a remote, on the strength of manage (R-REPO-048); the record's entry is the journal's
// ([ChangeEntry]).
func copiedEvent(spec CopySpec, sh ShadowNote, r copiedRecord) (audit.Event, error) {
	typ := audit.EventArtifactCopied
	if spec.Move {
		typ = audit.EventArtifactMoved
	}
	details := map[string]any{
		"source": map[string]string{"repository": spec.From.Name.String(), "path": r.source},
		"target": map[string]string{"repository": spec.To.Name.String(), "path": r.target},
		"sha256": hex.EncodeToString(r.digest), "size": r.size,
	}
	if sh.Undetermined {
		details["shadowCheck"] = "undetermined"
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return audit.Event{}, err
	}
	name := spec.From.Name
	return audit.Event{
		Type: typ, Actor: spec.Actor, Outcome: audit.Success, Source: spec.Source, Endpoint: spec.Endpoint,
		Subject: audit.Subject{Kind: "repository", Name: name.String()}, Repository: name.String(), Project: name.Project, Path: r.source, Details: raw,
		Journal: r.entry,
	}, nil
}

// shadowedEvent is repository.remote_package_shadowed for a unit that gives the target a name a remote serves, on the strength of manage
// (R-STOR-019, R-REPO-048).
func shadowedEvent(spec CopySpec, sh ShadowNote) (audit.Event, error) {
	exposure := make([]map[string]string, len(sh.Shadowed))
	for i, p := range sh.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err := json.Marshal(map[string]any{"package": sh.Package, "exposure": exposure})
	if err != nil {
		return audit.Event{}, err
	}
	name := spec.To.Name
	return audit.Event{
		Type: audit.EventRepositoryRemotePackageShadowed, Actor: spec.Actor, Outcome: audit.Success, Source: spec.Source, Endpoint: spec.Endpoint,
		Subject: audit.Subject{Kind: "package", Name: name.String() + "/" + sh.Package}, Repository: name.String(), Project: name.Project,
		Path: sh.Package, Details: raw,
	}, nil
}

// codeOf is the code of the first errs.Error in err's chain, "" for none.
func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// The job kinds of a copy and a move above storage.delete.max_sync_items items (R-STOR-019). The generic layer runs them
// (files.Service.RunCopyJob): it plans and decides every batch again on what the subject that asked holds then.
const (
	CopyJobKind = "items-copy"
	MoveJobKind = "items-move"
)

// CopyJobSpec is the registration of both kinds: exclusive per request and caller (jobs.RequestKey, Q-STOR-867), so that the same
// request queued twice answers with the job that runs.
func CopyJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Handler: h, DedupMode: jobs.Exclusive}
}

// MaxSyncItems is storage.delete.max_sync_items: above it a copy, a move and a delete run as a job.
func (s *Store) MaxSyncItems() int { return s.cfg.Delete.MaxSyncItems }

// BatchSize is storage.delete.batch_size: the items of one transaction of such a job.
func (s *Store) BatchSize() int { return max(s.cfg.Delete.BatchSize, 1) }

// EnqueueJob queues a job in a transaction of its own and answers it as a delete's job is answered (202 with the job).
func (s *Store) EnqueueJob(ctx context.Context, e jobs.EnqueueSpec) (DeleteResult, error) {
	if s.jobs == nil {
		return DeleteResult{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "An operation this large runs as a job, and this replica has no job queue.")
	}
	var res DeleteResult
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		job, err := s.jobs.Enqueue(ctx, tx, e)
		if err != nil {
			return err
		}
		res = DeleteResult{JobID: job.Job.ID, JobState: job.Job.State}
		return nil
	})
	return res, err
}
