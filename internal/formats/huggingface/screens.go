package huggingface

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the screens show of a commit (R-HF-014), read from the documents the remote stores, without a request to the upstream: the
// branches and tags that resolve to it now, the size its listing declares, and with the version's own page its files.
//
// The branches and tags come from three kinds of stored document, the newest confirmation of a name winning: the refs (llama.cpp reads
// them; a dataset's converts are branches there), the model info of a revision a client named (huggingface_hub reads the model info at its
// revision), and the model info of the default branch, which is main on the Hub. A name that only a revision's model info names is a
// "revision": the stored documents do not say whether it is a branch or a tag.

// The kinds of a ref on the screens.
const (
	refBranch   = "branch"
	refTag      = "tag"
	refRevision = "revision"
	// refFormer is the ref a commit was stored through and that names another commit now (Q-HF-42): the screens say "formerly main".
	refFormer = "former"
	// defaultBranch is the Hub's default branch, which the model info of api/models/{id} resolves.
	defaultBranch = "main"
)

// MaxViewFiles bounds the files of one commit its page lists (Q-HF-39): a model holds tens of files; one of more lists the first by
// path and says how many it has.
const MaxViewFiles = 1_000

// screenRef is a branch or a tag of a model and the commit it resolves to, as of its document's confirmation.
type screenRef struct {
	name, kind, commit string
	at                 time.Time
}

// describe is the format's metadata of the given commits: refs and committedAt always, declaredSizeBytes and movedTo with ViewDetails, and
// with ViewFacts the files of the commit's listing (filePrefix, files, fileCount); the model card's part is addCard's. A commit whose listing
// the remote does not store has no declared size and no files.
func describe(ctx context.Context, st Store, vs []formats.ViewVersion, want formats.ViewFields) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	refsOf := map[string]map[string][]formats.VersionRef{}
	movedTo := map[string]string{} // the current ID of a renamed package, "" for one that did not move
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, int64(v.ID))
	}
	attrs, err := st.VersionAttributes(ctx, ids)
	if err != nil {
		return nil, err
	}
	// The host names a version's repository by its name alone, not its class: a version row that holds a local commit is a local
	// repository's.
	local, err := st.LocalCommitViews(ctx, ids)
	if err != nil {
		return nil, err
	}
	sizes, err := localSizes(ctx, st, local, want)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if lv, ok := local[int64(v.ID)]; ok {
			d, err := describeLocal(ctx, st, v, lv, attrs[int64(v.ID)], sizes[int64(v.ID)], want)
			if err != nil {
				return nil, err
			}
			out[v.ID] = d
			continue
		}
		// The host names a version's repository by its name alone: the documents are read through the version's row, the refs once per
		// repository and model.
		key := v.Repo.Name.String() + "\x00" + v.Package
		refs, ok := refsOf[key]
		if !ok {
			rs, err := modelRefs(ctx, st, int64(v.ID), v.Package)
			if err != nil {
				return nil, err
			}
			refs = refsByCommit(rs)
			refsOf[key] = refs
		}
		// A commit no ref names any more is named by the ref it was stored through (Q-HF-42); its date is the upstream's.
		a := attributesOf(attrs[int64(v.ID)])
		md := map[string]any{"refs": refList(a.refsOf(refs[v.Version]))}
		if a.CommittedAt != "" {
			md["committedAt"] = a.CommittedAt
		}
		if !want.Has(formats.ViewDetails) {
			out[v.ID] = formats.ViewData{Metadata: md}
			continue
		}
		l, err := storedListing(ctx, st, int64(v.ID), v.Package, v.Version)
		if err != nil {
			return nil, err
		}
		current, ok := movedTo[key]
		if !ok {
			if current, err = storedMove(ctx, st, int64(v.ID), v.Package); err != nil {
				return nil, err
			}
			movedTo[key] = current
		}
		if current != "" {
			md["movedTo"] = current
		}
		if l != nil {
			md["declaredSizeBytes"] = l.declaredSize()
			if want.Has(formats.ViewFacts) {
				files, count := l.screenFiles(MaxViewFiles)
				md["filePrefix"], md["files"], md["fileCount"] = FilePath(v.Package, v.Version, ""), files, count
			}
		}
		d := formats.ViewData{Metadata: md, ContentKey: contentKey(v)}
		if want.Has(formats.ViewFacts) || want.Has(formats.ViewReadme) {
			// A remote stores the files its clients fetched: a commit whose card it did not store may lack the card another copy holds
			// (ADR-805). A local commit holds every file of the commit, so it is never incomplete.
			stored, err := addCard(ctx, st, &d, v, want)
			if err != nil {
				return nil, err
			}
			d.Incomplete = !stored
		}
		out[v.ID] = d
	}
	return out, nil
}

// localSizes are the sizes a list names its local commits with, read in one statement; the version's own page (ViewFacts) adds up the
// files it lists (Q-HF-56220).
func localSizes(ctx context.Context, st Store, local map[int64]rows.LocalView, want formats.ViewFields) (map[int64]int64, error) {
	if len(local) == 0 || !want.Has(formats.ViewDetails) || want.Has(formats.ViewFacts) {
		return nil, nil
	}
	return st.LocalCommitSizes(ctx, slices.Sorted(maps.Keys(local)))
}

// describeLocal is the format's metadata of a local commit (R-HF-037): the branches and tags that name it now, its summary and the time
// it was made always, and with ViewDetails the size of its files, with ViewFacts its files and the facts of its card, as describe gives
// a remote's. Without ViewFacts the size is the given one and no file is read. A commit no name names any more is named by its summary and
// date, not by the branch it was made on.
func describeLocal(ctx context.Context, st Store, v formats.ViewVersion, lv rows.LocalView, raw []byte, size int64, want formats.ViewFields) (formats.ViewData, error) {
	refs := make([]map[string]any, 0, len(lv.Names))
	for _, r := range lv.Names {
		refs = append(refs, map[string]any{"name": r.Name, "kind": r.Kind})
	}
	md := map[string]any{"refs": refs}
	if lv.Summary != "" {
		md["summary"] = lv.Summary
	}
	if a := attributesOf(raw); a.CommittedAt != "" {
		md["committedAt"] = a.CommittedAt
	}
	d := formats.ViewData{Metadata: md}
	if !want.Has(formats.ViewDetails) {
		return d, nil
	}
	d.ContentKey = contentKey(v)
	md["declaredSizeBytes"] = size
	if want.Has(formats.ViewFacts) {
		l, err := localCommitFiles(ctx, st, v)
		if err != nil {
			return formats.ViewData{}, err
		}
		files, count := l.screenFiles(MaxViewFiles)
		md["declaredSizeBytes"] = l.declaredSize()
		md["filePrefix"], md["files"], md["fileCount"] = FilePath(v.Package, v.Version, ""), files, count
	}
	if want.Has(formats.ViewFacts) || want.Has(formats.ViewReadme) {
		if _, err := addCard(ctx, st, &d, v, want); err != nil {
			return formats.ViewData{}, err
		}
	}
	return d, nil
}

// localCommitFiles is the listing of a local commit, as its page shows it.
func localCommitFiles(ctx context.Context, st Store, v formats.ViewVersion) (*Listing, error) {
	files, err := st.LocalFiles(ctx, int64(v.ID), MaxListingEntries)
	if err != nil {
		return nil, err
	}
	l := &Listing{Commit: v.Version, Entries: make([]Entry, 0, len(files))}
	for _, f := range files {
		e, err := localEntry(f)
		if err != nil {
			return nil, err
		}
		l.Entries = append(l.Entries, e)
	}
	return l, nil
}

// contentKey names a commit's content (formats.ViewData.ContentKey, api-and-ui.md Q-UI-2411): the version is the commit's hash, so every
// repository's copy of it holds the same files and one copy's card is every copy's.
func contentKey(v formats.ViewVersion) string { return "commit " + v.Version }

// addCard adds what a stored commit's card gives (R-HF-018, R-HF-019, R-HF-047): whether there is a card to show, with ViewReadme its
// body without the front matter, and with ViewFacts the facts of its front matter: the licence, a model's base models (baseModels) and
// task, a dataset's tasks and size category (sizeCategory). A commit without a card, or whose card is all front matter, has no README;
// its front matter's facts stand all the same. stored says that the copy holds a card; err is a replica without memory for the front
// matter's tree.
func addCard(ctx context.Context, st Store, d *formats.ViewData, v formats.ViewVersion, want formats.ViewFields) (stored bool, err error) {
	text, ok := storedCard(ctx, st, int64(v.ID), v.Package, v.Version)
	if !ok {
		return false, nil
	}
	front, _, _ := splitCard(text)
	if body := cardText(text); strings.TrimSpace(body) != "" {
		d.HasReadme = true
		if want.Has(formats.ViewReadme) {
			d.Readme, d.ReadmeFile, d.ReadmeBase = body, CardFile, FilePath(v.Package, v.Version, "")
		}
	}
	if !want.Has(formats.ViewFacts) {
		return true, nil
	}
	f, err := readCardFacts(ctx, front, nameOf(v.Package).typ)
	if err != nil {
		return true, err
	}
	d.Licenses = f.Licenses
	if len(f.BaseModels) > 0 {
		d.Metadata["baseModels"] = f.BaseModels
	}
	if f.Task != "" {
		d.Metadata["task"] = f.Task
	}
	if len(f.Tasks) > 0 {
		d.Metadata["tasks"] = f.Tasks
	}
	if f.SizeCategory != "" {
		d.Metadata["sizeCategory"] = f.SizeCategory
	}
	return true, nil
}

// modelRefs reads the branches and tags of a model from the stored refs and model infos of the remote that holds the version, each name
// once, at the commit its newest stored document names. A stored document that does not parse names nothing.
func modelRefs(ctx context.Context, st Store, versionID int64, id string) ([]screenRef, error) {
	docs, err := st.Documents(ctx, versionID, InfoPath(id), namingDocument(id, false))
	if err != nil {
		return nil, unreadable(err)
	}
	m := readMeter(ctx)
	defer m.Release()
	return refsFrom(m, docs)
}

// storedMove is the ID the upstream has the package under now, from the name the remote stored for a former one (R-HF-002), whatever its
// age; "" where it stored none, one that does not read, or the package's own.
func storedMove(ctx context.Context, st Store, versionID int64, pkg string) (string, error) {
	path := NamePath(pkg)
	docs, err := st.Documents(ctx, versionID, path, func(p, variant string) bool { return p == path && variant == "" })
	if err != nil {
		return "", unreadable(err)
	}
	for _, d := range docs {
		if current, err := checkName(pkg, d.Body); err == nil && current != pkg {
			return nameOf(current).id, nil
		}
	}
	return "", nil
}

// namingDocument keeps the stored documents of model id that name its commits: the refs, the default branch's model info and the
// model info of a revision by name; with atCommit also the model info of a commit, which names no ref but carries the commit's date.
func namingDocument(id string, atCommit bool) func(p, variant string) bool {
	return func(p, variant string) bool {
		s, ok := parseStored(p)
		return ok && variant == "" && s.id == id &&
			(s.kind == kindModelInfo || s.kind == kindRefs || (s.kind == kindRevisionInfo && (s.commit == "" || atCommit)))
	}
}

// originDocument keeps the stored documents that can name the commit of s: those that name the model's commits, and of the infos asked by a
// commit its own.
func originDocument(s stored) func(p, variant string) bool {
	names := namingDocument(s.id, true)
	return func(p, variant string) bool {
		if !names(p, variant) {
			return false
		}
		d, _ := parseStored(p)
		return d.commit == "" || d.commit == s.commit
	}
}

// refsFrom are the branches and tags the given documents name, each name once, at the commit its newest document names. A document that does
// not parse names nothing; the one error is that of a read m finds no room for.
func refsFrom(m *workmem.Meter, docs []rows.Document) ([]screenRef, error) {
	byName, kinds, err := namesOf(m, docs)
	if err != nil {
		return nil, err
	}
	out := make([]screenRef, 0, len(byName))
	for _, r := range byName {
		if k, ok := kinds[r.name]; ok {
			r.kind = k
		}
		out = append(out, r)
	}
	return out, nil
}

// namesOf reads the names of the given documents as refsFrom says, by name, and beside them the names the stored refs list, each with
// its kind: none where no refs are stored or they do not parse.
func namesOf(m *workmem.Meter, docs []rows.Document) (byName map[string]screenRef, listed map[string]string, err error) {
	byName, listed = map[string]screenRef{}, map[string]string{}
	put := func(r screenRef) {
		if old, ok := byName[r.name]; !ok || r.at.After(old.at) {
			byName[r.name] = r
		}
	}
	for _, d := range docs {
		s, _ := parseStored(d.Path)
		switch s.kind {
		case kindRefs:
			r, err := parseRefs(m, d.Body)
			if isBroken(err) {
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			for _, b := range r.Branches {
				listed[b.Name] = refBranch
				put(screenRef{name: b.Name, kind: refBranch, commit: commitText(b.TargetCommit), at: d.ValidatedAt})
			}
			for _, t := range r.Tags {
				listed[t.Name] = refTag
				put(screenRef{name: t.Name, kind: refTag, commit: commitText(t.TargetCommit), at: d.ValidatedAt})
			}
			// A convert ref is a branch of the Hub's converter, named as a client asks for it (refs/convert/parquet, Q-HF-142); the
			// screens name its commit by the convert (R-HF-049).
			for _, c := range r.Converts {
				name := convertRefName(c)
				listed[name] = refBranch
				put(screenRef{name: name, kind: refBranch, commit: commitText(c.TargetCommit), at: d.ValidatedAt})
			}
		case kindModelInfo, kindRevisionInfo:
			if s.commit != "" {
				continue // the model info at a commit names no ref
			}
			commit, err := infoCommit(d.Body)
			if err != nil {
				continue
			}
			name, kind := s.rev, refRevision
			if s.kind == kindModelInfo || name == defaultBranch {
				name, kind = defaultBranch, refBranch
			}
			put(screenRef{name: name, kind: kind, commit: commit, at: d.ValidatedAt})
		}
	}
	return byName, listed, nil
}

// convertRefName is the name of a convert of the refs as a client asks for it: its ref, refs/convert/{name} where the upstream wrote none.
func convertRefName(c refEntry) string {
	if c.Ref != "" {
		return c.Ref
	}
	return "refs/convert/" + c.Name
}

// origin is what a commit's version records when the remote stores its first file (R-HF-014, Q-HF-42): the ref through which it was
// stored, the one whose newest stored document named the commit last (the revision the client had just resolved), "" when none did (a
// client asked for the commit itself); and the commit's date, the lastModified of a stored model info that names it, the one at the
// commit first. Both are read from what the remote stored before, without a request to the upstream. The one error is that of a read the
// memory guard finds no room for.
func origin(ctx context.Context, docs []rows.Document, commit string) (versionAttributes, error) {
	a := versionAttributes{Kind: "commit"}
	var named screenRef
	m := readMeter(ctx)
	defer m.Release()
	refs, err := refsFrom(m, docs)
	if err != nil {
		return a, err
	}
	for _, r := range refs {
		if r.commit == commit && (named.name == "" || r.at.After(named.at) || (r.at.Equal(named.at) && r.name < named.name)) {
			named = r
		}
	}
	a.StoredAs = named.name
	a.CommittedAt = commitDates(docs)[commit]
	return a, nil
}

// commitDates are the dates of the commits the given documents name, in UTC (RFC 3339), by commit: the lastModified of a stored model info
// that names the commit, the one asked at the commit first, else the one confirmed last. Each info is read once, whatever the commits.
func commitDates(docs []rows.Document) map[string]string {
	type dated struct {
		confirmed time.Time
		atCommit  bool
	}
	out, from := map[string]string{}, map[string]dated{}
	for _, d := range docs {
		s, _ := parseStored(d.Path)
		if s.kind != kindModelInfo && s.kind != kindRevisionInfo {
			continue
		}
		var mi modelInfo
		if readInfo(d.Body, &mi) != nil {
			continue
		}
		commit, ok := CommitOf(mi.SHA)
		at, err := time.Parse(time.RFC3339, mi.LastModified)
		if !ok || err != nil {
			continue
		}
		mine := s.commit == commit
		old, named := from[commit]
		if !named || (mine && !old.atCommit) || (mine == old.atCommit && d.ValidatedAt.After(old.confirmed)) {
			out[commit], from[commit] = at.UTC().Format(time.RFC3339), dated{confirmed: d.ValidatedAt, atCommit: mine}
		}
	}
	return out
}

// refsByCommit groups the refs by their commit, branches before tags before revisions, each kind by name.
func refsByCommit(rs []screenRef) map[string][]formats.VersionRef {
	rank := map[string]int{refBranch: 0, refTag: 1, refRevision: 2}
	slices.SortFunc(rs, func(a, b screenRef) int {
		if c := cmp.Compare(rank[a.kind], rank[b.kind]); c != 0 {
			return c
		}
		return cmp.Compare(a.name, b.name)
	})
	out := map[string][]formats.VersionRef{}
	for _, r := range rs {
		out[r.commit] = append(out[r.commit], formats.VersionRef{Name: r.name, Kind: r.kind})
	}
	return out
}

// refsOf are the refs a commit reads by (Q-HF-42): those that name it now, else the one it was stored through, which its version recorded
// and which names another commit since; none for a commit no ref names and none was stored through.
func (a versionAttributes) refsOf(current []formats.VersionRef) []formats.VersionRef {
	if len(current) == 0 && a.StoredAs != "" {
		return []formats.VersionRef{{Name: a.StoredAs, Kind: refFormer}}
	}
	return current
}

// refList are refs as the screens' metadata holds them: a list that encodes as [] when it holds nothing.
func refList(refs []formats.VersionRef) []map[string]any {
	out := make([]map[string]any, 0, len(refs))
	for _, r := range refs {
		out = append(out, map[string]any{"name": r.Name, "kind": r.Kind})
	}
	return out
}

// storedListing reads a commit's listing from the pages the remote that holds the version stores, through the replica's cache of
// listings under a key of the version's row; nil when a page is missing or does not parse: the remote has not read the whole listing.
func storedListing(ctx context.Context, st Store, versionID int64, id, commit string) (*Listing, error) {
	key := listingKey("version "+strconv.FormatInt(versionID, 10), id, commit)
	if l, ok := cachedListing(st, key); ok {
		return l, nil
	}
	path := ListingPath(id, commit)
	docs, err := st.Documents(ctx, versionID, path, pageOf(path))
	if err != nil {
		return nil, unreadable(err)
	}
	l, err := mergeStored(ctx, docs, commit)
	if l != nil {
		cacheListing(st, key, l)
	}
	return l, err
}

// pageOf keeps the stored pages of the listing at path.
func pageOf(path string) func(p, variant string) bool {
	return func(p, variant string) bool {
		_, ok := cursorOf(variant)
		return p == path && ok
	}
}

// mergeStored merges the stored pages of a commit's listing; nil when a page is missing or does not parse.
func mergeStored(ctx context.Context, docs []rows.Document, commit string) (*Listing, error) {
	pages := make(map[string][]byte, len(docs))
	for _, d := range docs {
		pages[d.Variant] = d.Body
	}
	m := readMeter(ctx)
	defer m.Release()
	b := newListingBuilder(commit)
	for cursor := ""; ; {
		page, ok := pages[pageVariant(cursor)]
		if !ok {
			return nil, nil
		}
		next, err := b.add(m, page)
		switch {
		case isBroken(err):
			return nil, nil
		case err != nil:
			return nil, err
		case next == "":
			return b.l, nil
		}
		cursor = next
	}
}

// unreadable keeps an error of the bounds out of the page: a model whose stored documents exceed what the screens read shows nothing
// of them; any other error fails the read.
func unreadable(err error) error {
	if errs.KindOf(err) == errs.TooLarge {
		return nil
	}
	return err
}

// declaredSize is the sum of the sizes the listing declares of its files.
func (l *Listing) declaredSize() int64 {
	var n int64
	for _, e := range l.Entries {
		if e.IsFile() {
			n += e.FileSize()
		}
	}
	return n
}

// screenFiles are the listing's files by path, at most limit, each with its size and its digest: the SHA-256 of an LFS file, the git
// blob SHA-1 of a file in git (R-HF-007); count is how many files the listing has.
func (l *Listing) screenFiles(limit int) (files []map[string]any, count int) {
	es := make([]Entry, 0, len(l.Entries))
	for _, e := range l.Entries {
		if e.IsFile() {
			es = append(es, e)
		}
	}
	slices.SortFunc(es, func(a, b Entry) int { return cmp.Compare(a.Path, b.Path) })
	files = make([]map[string]any, 0, min(len(es), limit))
	for _, e := range es[:min(len(es), limit)] {
		f := map[string]any{"path": e.Path, "sizeBytes": e.FileSize(), "digest": e.OID, "digestKind": "git-sha1"}
		if e.LFS != nil {
			f["digest"], f["digestKind"] = e.LFS.OID, "sha256"
		}
		files = append(files, f)
	}
	return files, len(es)
}

// commitText is a ref's target as the versions name it: in lower case.
func commitText(target string) string {
	c, _ := CommitOf(target)
	return c
}

var _ formats.ScreenPublisher = Format{}

// ScreenPublish names the routes of the screen's Upload files (R-HF-037): the repository's protocol base, below which the browser asks
// preupload how each chosen file travels, sends the LFS files through the batch and makes one commit of them all, as huggingface_hub
// does (huggingface-api.ts). The commit's routes run every check of a client's upload.
func (Format) ScreenPublish() (pkg, symbols string) { return "", "" }

var _ formats.DownloadPather = Format{}

// DownloadPath is the path a client downloads a stored file of a commit at (R-HF-005, ADR-543): {id}/resolve/{commit}/{file}, the
// route huggingface_hub reads a file by its commit; a stored path that is no file of a commit (a document) has none.
func (Format) DownloadPath(p string) (string, bool) {
	s, ok := parseStored(p)
	if !ok || s.kind != kindFile {
		return "", false
	}
	return s.id + "/" + opResolve + "/" + s.commit + "/" + s.file, true
}
