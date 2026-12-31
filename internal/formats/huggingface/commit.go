package huggingface

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// The commit of a local repository (R-HF-025): huggingface_hub's NDJSON lines, a header and then one operation per line. The listing
// of the new commit is the head's, less the deletions, plus the files; every file of it is an item of the commit's version (Q-HF-78),
// a new regular file spooled from its line, a kept or LFS file linked to the blob the model stores by its digests (Ingestor.Stored).
// One ingest commit writes them all with the commit's rows and moves the branch; a commit that lists no file is written by Host.Write.
//
//	NDJSON body ──▶ header, ops ──▶ head's listing ± ops ──▶ lead + companions ──▶ OnCommit: version, commit, listing, branch
//	(bounded as it   (each regular    (re-read when the branch moved, Q-HF-76)
//	 arrives)         file spooled once)

// The bounds of a commit (R-HF-038).
const (
	maxCommitLine       = 16 << 20
	maxCommitOperations = 100_000
	// maxRegularFile bounds a regular file's decoded content: preupload sends a larger file by LFS (R-HF-023).
	maxRegularFile = 10_000_000
	maxSummary     = 1 << 10
	maxDescription = 64 << 10
	// maxFolderWalk bounds the files the deletedFolder lines of a commit walk, each the whole listing (Q-HF-731): 1,000 folders of a model
	// of 100,000 files, and any number a commit may name on one of 1,000.
	maxFolderWalk = 100_000_000
	// commitAttempts bounds how often a commit without parentCommit is built again on a branch that moved meanwhile.
	commitAttempts = 3
	// decisionBatch is how many of a commit's files are decided at once (PathsAllowed).
	decisionBatch = 1_000
)

// The keys of a commit's lines.
const (
	keyHeader        = "header"
	keyFile          = "file"
	keyLFSFile       = "lfsFile"
	keyDeletedFile   = "deletedFile"
	keyDeletedFolder = "deletedFolder"
)

// commitHeader is a commit's first line: its summary, description and the parent the client built it on ("" for none).
type commitHeader struct {
	Summary, Description, Parent string
}

// opKind is the kind of an operation of a commit.
type opKind int

const (
	opFile opKind = iota + 1
	opLFSFile
	opDeleteFile
	opDeleteFolder
)

// commitOp is one operation of a commit: a regular file with its content, an LFS file by its SHA-256 and the size the client named
// (-1 for none: a copy within the repository), or a path or folder to delete.
type commitOp struct {
	kind    opKind
	path    string
	content []byte
	oid     [32]byte
	size    int64
}

// commitReader reads a commit's NDJSON body line by line within R-HF-038's bounds: one line of at most 16 MiB, the header first and once,
// at most 100,000 operations.
type commitReader struct {
	r    *bufio.Reader
	line int
	ops  int
	head bool
	// maxLine and maxFile are maxCommitLine and maxRegularFile; a unit test lowers them to reach the bounds with little data.
	maxLine, maxFile int
}

func newCommitReader(r io.Reader) *commitReader {
	return &commitReader{r: bufio.NewReaderSize(r, 64<<10), maxLine: maxCommitLine, maxFile: maxRegularFile}
}

// commitLine is a line as the client writes it.
type commitLine struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// refuseCommit is the 400 of a commit the format refuses: nothing is written.
func refuseCommit(format string, a ...any) error {
	return errs.E(errs.Invalid, errs.CodeInvalid, "The commit is refused: "+fmt.Sprintf(format, a...)+".")
}

// readLine reads the next line that holds more than white space, without its line break; io.EOF at the end.
func (cr *commitReader) readLine() ([]byte, error) {
	for {
		var buf []byte
		for {
			chunk, err := cr.r.ReadSlice('\n')
			if len(buf)+len(chunk) > cr.maxLine+1 {
				return nil, refuseCommit("the line %d is longer than %d bytes", cr.line+1, cr.maxLine)
			}
			buf = append(buf, chunk...)
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			if err != nil && len(buf) == 0 {
				return nil, io.EOF
			}
			break
		}
		cr.line++
		if b := bytes.TrimSpace(buf); len(b) > 0 {
			return b, nil
		}
	}
}

// next reads the next line as its key and value.
func (cr *commitReader) next() (commitLine, error) {
	b, err := cr.readLine()
	if err != nil {
		return commitLine{}, err
	}
	var l commitLine
	if err := json.Unmarshal(b, &l); err != nil || l.Key == "" || len(l.Value) == 0 {
		return commitLine{}, refuseCommit("the line %d is no object of a key and a value", cr.line)
	}
	return l, nil
}

// Header reads the first line, which must be the header (R-HF-025).
func (cr *commitReader) Header() (commitHeader, error) {
	l, err := cr.next()
	if errors.Is(err, io.EOF) {
		return commitHeader{}, refuseCommit("the body holds no header")
	}
	if err != nil {
		return commitHeader{}, err
	}
	if l.Key != keyHeader {
		return commitHeader{}, refuseCommit("the first line is %s, not the header", quote(l.Key))
	}
	cr.head = true
	var v struct {
		Summary      *string `json:"summary"`
		Description  string  `json:"description"`
		ParentCommit *string `json:"parentCommit"`
	}
	if err := json.Unmarshal(l.Value, &v); err != nil {
		return commitHeader{}, refuseCommit("the header is no object of summary, description and parentCommit")
	}
	switch {
	case v.Summary == nil || strings.TrimSpace(*v.Summary) == "":
		return commitHeader{}, refuseCommit("the header names no summary")
	case len(*v.Summary) > maxSummary:
		return commitHeader{}, refuseCommit("the summary is longer than %d bytes", maxSummary)
	case len(v.Description) > maxDescription:
		return commitHeader{}, refuseCommit("the description is longer than %d bytes", maxDescription)
	case !plainText(*v.Summary):
		return commitHeader{}, refuseCommit("the summary holds a control character other than tab, line feed and carriage return")
	case !plainText(v.Description):
		return commitHeader{}, refuseCommit("the description holds a control character other than tab, line feed and carriage return")
	}
	h := commitHeader{Summary: *v.Summary, Description: v.Description}
	if v.ParentCommit != nil {
		p := strings.ToLower(*v.ParentCommit)
		if len(p) < 5 || len(p) > CommitLength || strings.Trim(p, "0123456789abcdef") != "" {
			return commitHeader{}, refuseCommit("parentCommit %s is not 5 to 40 hexadecimal characters", quote(*v.ParentCommit))
		}
		h.Parent = p
	}
	return h, nil
}

// Next reads the next operation; ok is false at the end of the body.
func (cr *commitReader) Next() (commitOp, bool, error) {
	l, err := cr.next()
	if errors.Is(err, io.EOF) {
		return commitOp{}, false, nil
	}
	if err != nil {
		return commitOp{}, false, err
	}
	cr.ops++
	if cr.ops > maxCommitOperations {
		return commitOp{}, false, refuseCommit("it has more than %d operations", maxCommitOperations)
	}
	var v struct {
		Path     string  `json:"path"`
		Content  *string `json:"content"`
		Encoding string  `json:"encoding"`
		Algo     string  `json:"algo"`
		OID      string  `json:"oid"`
		Size     *int64  `json:"size"`
	}
	if err := json.Unmarshal(l.Value, &v); err != nil {
		return commitOp{}, false, refuseCommit("the value of the line %d is no object", cr.line)
	}
	switch l.Key {
	case keyHeader:
		return commitOp{}, false, refuseCommit("the line %d is a second header", cr.line)
	case keyFile:
		return cr.file(v.Path, v.Content, v.Encoding)
	case keyLFSFile:
		return cr.lfsFile(v.Path, v.Algo, v.OID, v.Size)
	case keyDeletedFile:
		if err := checkCommitPath(v.Path); err != nil {
			return commitOp{}, false, err
		}
		return commitOp{kind: opDeleteFile, path: v.Path}, true, nil
	case keyDeletedFolder:
		p := strings.TrimSuffix(v.Path, "/")
		if err := checkCommitPath(p); err != nil {
			return commitOp{}, false, err
		}
		return commitOp{kind: opDeleteFolder, path: p}, true, nil
	}
	return commitOp{}, false, refuseCommit("the line %d has the unknown key %s", cr.line, quote(l.Key))
}

// file reads a regular file's line: its content in base64, decoded at most 10,000,000 bytes.
func (cr *commitReader) file(path string, content *string, encoding string) (commitOp, bool, error) {
	if err := checkCommitPath(path); err != nil {
		return commitOp{}, false, err
	}
	switch {
	case content == nil:
		return commitOp{}, false, refuseCommit("the file %s has no content", quote(path))
	case encoding != "base64":
		return commitOp{}, false, refuseCommit("the file %s is not encoded in base64", quote(path))
	case base64.StdEncoding.DecodedLen(len(*content)) > cr.maxFile+2:
		return commitOp{}, false, refuseCommit("the file %s is larger than %d bytes: send it by LFS", quote(path), cr.maxFile)
	}
	b, err := base64.StdEncoding.DecodeString(*content)
	if err != nil {
		return commitOp{}, false, refuseCommit("the content of the file %s is no base64", quote(path))
	}
	if len(b) > cr.maxFile {
		return commitOp{}, false, refuseCommit("the file %s is larger than %d bytes: send it by LFS", quote(path), cr.maxFile)
	}
	return commitOp{kind: opFile, path: path, content: b}, true, nil
}

// lfsFile reads an LFS file's line: its SHA-256 as 64 lower-case hexadecimal characters, and its size where the client names one.
func (cr *commitReader) lfsFile(path, algo, oid string, size *int64) (commitOp, bool, error) {
	if err := checkCommitPath(path); err != nil {
		return commitOp{}, false, err
	}
	switch {
	case algo != "sha256":
		return commitOp{}, false, refuseCommit("the LFS file %s names the algorithm %s, not sha256", quote(path), quote(algo))
	case !hexOf(oid, 64):
		return commitOp{}, false, refuseCommit("the LFS file %s names an oid that is no SHA-256", quote(path))
	case size != nil && (*size < 0 || *size > MaxSize):
		return commitOp{}, false, refuseCommit("the LFS file %s names a size out of bounds", quote(path))
	}
	op := commitOp{kind: opLFSFile, path: path, size: -1}
	if _, err := hex.Decode(op.oid[:], []byte(oid)); err != nil {
		return commitOp{}, false, refuseCommit("the LFS file %s names an oid that is no SHA-256", quote(path))
	}
	if size != nil {
		op.size = *size
	}
	return op, true, nil
}

// checkCommitPath holds a path of a commit to R-HF-002 and to the client's rule that no segment is .git (R-HF-025).
func checkCommitPath(p string) error {
	if !ValidFilePath(p) {
		return refuseCommit("the path %s is no path of a file", quote(p))
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == gitSuffix {
			return refuseCommit("the path %s has a segment .git", quote(p))
		}
	}
	return nil
}

// newCommitID draws a commit's ID: 40 hexadecimal characters at random (Q-HF-76).
func newCommitID() string {
	var b [CommitLength / 2]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// listed is a file of the listing a commit builds: its row, and where its content comes from, a new regular file's spool or the
// stored path of a file the model holds.
type listed struct {
	file rows.LocalFile
	sp   formats.Spooled
	from string
}

// pendingCommit is a commit read from its body, to be built on the head of its branch: the header and the operations, each regular
// file spooled once, each LFS file resolved once to a file the model stores.
type pendingCommit struct {
	id, branch string
	header     commitHeader
	ops        []pendingOp
	// maxWalk is maxFolderWalk; a unit test lowers it to reach the bound with little data.
	maxWalk int
}

type pendingOp struct {
	commitOp
	entry listed
}

// commit is POST api/models/{org}/{name}/commit/{rev} (R-HF-025).
func (f Format) commit(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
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
	if _, err := localBranch(ctx, st, rq.RepoRef().ID, id, rev, true); err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, modelTarget(id, formats.ActionDeploy), formats.OwnershipWrite{Publish: true}); err != nil {
		return err
	}
	pc, err := readPendingCommit(ctx, rq, st, id, rev)
	if err != nil {
		return err
	}
	var commit string
	for attempt := 1; ; attempt++ {
		commit, err = buildCommit(ctx, rq, st, pc)
		if err == nil || !headMoved(err) || pc.header.Parent != "" || attempt == commitAttempts {
			break
		}
	}
	if err != nil {
		return err
	}
	base := rq.Host.Links(rq).Registry(rq.Addressed())
	return writeJSON(w, http.StatusOK, map[string]string{"commitUrl": base + id + "/" + opCommit + "/" + commit, "commitOid": commit})
}

// readPendingCommit reads the commit's body line by line as it arrives, held to the repository's and the system's upload limit as its
// bytes arrive (Ingestor.Bound, 413); each regular file is spooled once, from its line, each LFS file resolved to a file the model
// stores. Nothing of the body is staged but its regular files.
func readPendingCommit(ctx context.Context, rq *formats.Request, st Store, id, rev string) (*pendingCommit, error) {
	body, err := rq.Host.Ingest().Bound(ctx, rq, bodyOf(rq), rq.ContentLength)
	if err != nil {
		return nil, err
	}
	cr := newCommitReader(body)
	pc := &pendingCommit{id: id, branch: rev, maxWalk: maxFolderWalk}
	if pc.header, err = cr.Header(); err != nil {
		return nil, err
	}
	stored := map[[32]byte]listed{}
	for {
		op, ok, err := cr.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			return pc, nil
		}
		p := pendingOp{commitOp: op}
		switch op.kind {
		case opFile:
			if p.entry, err = spoolRegular(ctx, rq, op); err != nil {
				return nil, err
			}
			p.content = nil
		case opLFSFile:
			e, ok := stored[op.oid]
			if !ok {
				if e, err = storedLFS(ctx, rq, st, id, op); err != nil {
					return nil, err
				}
				stored[op.oid] = e
			}
			if op.size >= 0 && op.size != e.file.Size {
				return nil, refuseCommit("the LFS file %s names the size %d, the stored file has %d bytes", quote(op.path), op.size, e.file.Size)
			}
			e.file.Path, e.file.GitSHA1 = op.path, nil
			p.entry = e
		}
		pc.ops = append(pc.ops, p)
	}
}

// spoolRegular spools a regular file of a commit and computes its row: its size, SHA-256 and git blob SHA-1.
func spoolRegular(ctx context.Context, rq *formats.Request, op commitOp) (listed, error) {
	oid, err := gitBlobOID(bytes.NewReader(op.content), int64(len(op.content)))
	switch {
	case errors.Is(err, errMadeToCollide):
		return listed{}, refuseCommit("the file %s cannot be stored: %v", quote(op.path), err)
	case err != nil:
		return listed{}, err
	}
	git, err := hex.DecodeString(oid)
	if err != nil {
		return listed{}, err
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(op.content), formats.IngestOptions{Length: int64(len(op.content))})
	if err != nil {
		return listed{}, err
	}
	sum := sp.Digests().SHA256
	if len(sum) != 32 {
		return listed{}, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a spooled file has no SHA-256")
	}
	g := [20]byte(git)
	return listed{file: rows.LocalFile{Path: op.path, Size: int64(len(op.content)), SHA256: [32]byte(sum), GitSHA1: &g}, sp: sp}, nil
}

// storedLFS resolves an LFS file of a commit (R-HF-025): first to the caller's own upload of its SHA-256 for the model, assembled
// (R-HF-028, ADR-537), which the commit links and so ends; else to a file of a live commit of the model with that SHA-256, which the
// caller may read (Q-HF-75, Q-HF-65). Anything else answers 400 naming the path.
func storedLFS(ctx context.Context, rq *formats.Request, st Store, id string, op commitOp) (listed, error) {
	missing := refuseCommit("the LFS file %s names content neither uploaded for this model nor stored in it", quote(op.path))
	s, found, err := rq.Host.Uploads().Find(ctx, rq, id, op.oid)
	if err != nil {
		return listed{}, err
	}
	if found && s.Assembled {
		sp, err := rq.Host.Uploads().Held(ctx, rq, formats.SessionRef{ID: s.ID, Binding: id})
		if err != nil {
			return listed{}, err
		}
		return listed{file: rows.LocalFile{Size: s.Received, SHA256: op.oid}, sp: sp}, nil
	}
	size, from, ok, err := modelStores(ctx, rq, st, id, op.oid)
	if err != nil {
		return listed{}, err
	}
	if !ok {
		return listed{}, missing
	}
	return listed{file: rows.LocalFile{Size: size, SHA256: op.oid}, from: from}, nil
}

// authorizeFiles decides deploy on the stored path each file of a commit has or would have, and refuses the first one the caller may not
// deploy to (Q-HF-732).
func authorizeFiles(ctx context.Context, rq *formats.Request, id, commit string, files []string) error {
	for batch := range slices.Chunk(files, decisionBatch) {
		if err := ctx.Err(); err != nil {
			return err
		}
		paths := make([]string, len(batch))
		for i, p := range batch {
			paths[i] = FilePath(id, commit, p)
		}
		allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionDeploy, paths)
		if err != nil {
			return err
		}
		for i, p := range paths {
			if allowed[i] {
				continue
			}
			t := formats.Target{Package: id, Version: commit, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
			if err := rq.Host.Authorize(ctx, rq, t); err != nil {
				return err
			}
		}
	}
	return nil
}

// buildCommit builds the commit on the head its branch names now, decides every file the commit changes (Q-HF-732) and writes it; a branch that moved before the transaction answers
// headMoved, and 412 to a client whose parentCommit the head no longer starts with (Q-HF-76).
func buildCommit(ctx context.Context, rq *formats.Request, st Store, pc *pendingCommit) (string, error) {
	head, err := localBranch(ctx, st, rq.RepoRef().ID, pc.id, pc.branch, true)
	if err != nil {
		return "", err
	}
	if pc.header.Parent != "" && !strings.HasPrefix(head.Commit, pc.header.Parent) {
		return "", errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
			"The parent commit "+pc.header.Parent+" is not the head of "+quote(pc.branch)+", which is "+head.Commit+".")
	}
	listing, changed, err := applyOps(ctx, st, pc, head)
	if err != nil {
		return "", err
	}
	lc := &LocalCommit{
		Commit: newCommitID(), Parent: head.Commit, Summary: pc.header.Summary, Description: pc.header.Description, Branch: pc.branch,
	}
	if err := authorizeFiles(ctx, rq, pc.id, lc.Commit, slices.Sorted(maps.Keys(changed))); err != nil {
		return "", err
	}
	paths := make([]string, 0, len(listing))
	for p := range listing {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		lc.Files = append(lc.Files, listing[p].file)
	}
	if len(paths) == 0 {
		return lc.Commit, writeEmptyCommit(ctx, rq, st, pc.id, lc, false, formats.ShadowOutcome{})
	}
	spools := make([]formats.Spooled, len(paths))
	for i, p := range paths {
		if spools[i], err = spoolOf(ctx, rq, listing[p]); err != nil {
			return "", err
		}
	}
	c := formats.Commit{Path: formats.Path{Path: FilePath(pc.id, lc.Commit, paths[0])}, MediaType: mediaOctet, CreateOnly: true, Payload: lc}
	for i, p := range paths[1:] {
		c.Companions = append(c.Companions, formats.Companion{
			Spooled: spools[i+1], Path: formats.Path{Path: FilePath(pc.id, lc.Commit, p)}, MediaType: mediaOctet,
		})
	}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, spools[0], c); err != nil {
		return "", err
	}
	return lc.Commit, nil
}

// mediaOctet is the media type of a stored file of a commit.
const mediaOctet = "application/octet-stream"

// applyOps is the head's listing with the commit's operations applied in order: a later line for a path wins, a deleted path must be
// listed, a deleted folder must hold a path (404 EntryNotFound with the head's commit), and the result holds at most R-HF-016's entries.
// A deleted folder walks the listing: the walks of one commit are bounded together (pc.maxWalk, Q-HF-731), and a request that has ended
// ends them. changed are the paths the operations add, replace or remove, each path below a deleted folder among them; a file the commit
// carries over from the head is not.
func applyOps(ctx context.Context, st Store, pc *pendingCommit, head rows.LocalCommit) (listing map[string]listed, changed map[string]bool, err error) {
	files, err := st.LocalFiles(ctx, head.VersionID, MaxListingEntries+1)
	if err != nil {
		return nil, nil, err
	}
	listing, changed = make(map[string]listed, len(files)+len(pc.ops)), make(map[string]bool, len(pc.ops))
	for _, f := range files {
		listing[f.Path] = listed{file: f, from: FilePath(pc.id, head.Commit, f.Path)}
	}
	walked := 0
	for _, op := range pc.ops {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		switch op.kind {
		case opFile, opLFSFile:
			listing[op.path], changed[op.path] = op.entry, true
		case opDeleteFile:
			if _, ok := listing[op.path]; !ok {
				return nil, nil, entryNotFound(head.Commit, op.path)
			}
			delete(listing, op.path)
			changed[op.path] = true
		case opDeleteFolder:
			n := len(listing)
			if walked += n; walked > pc.maxWalk {
				return nil, nil, refuseCommit("its folder deletions walk more than %d files; delete fewer folders per commit", pc.maxWalk)
			}
			deletePrefix(listing, op.path+"/", changed)
			if len(listing) == n {
				return nil, nil, entryNotFound(head.Commit, op.path)
			}
		}
		if len(listing) > MaxListingEntries {
			return nil, nil, refuseCommit("its listing holds more than %d files", MaxListingEntries)
		}
	}
	return listing, changed, nil
}

// deletePrefix deletes every path of the listing below a folder and notes it as changed.
func deletePrefix(listing map[string]listed, prefix string, changed map[string]bool) {
	for p := range listing {
		if strings.HasPrefix(p, prefix) {
			delete(listing, p)
			changed[p] = true
		}
	}
}

// spoolOf is the spool of a file of the listing: a new regular file's own, else the digests of the stored file it keeps.
func spoolOf(ctx context.Context, rq *formats.Request, e listed) (formats.Spooled, error) {
	if e.sp != nil {
		return e.sp, nil
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: e.from})
	if err != nil {
		return nil, err
	}
	if !found || it.Folder {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a listed file of a live commit is not stored: "+e.from)
	}
	return rq.Host.Ingest().Stored(ctx, rq, it)
}

// writeEmptyCommit writes a commit that lists no file (R-HF-020): the version row without an item, the commit and the branch, in one
// transaction of its own, with the claim of the write; first is a model's first commit (create_repo), which claims the model and is
// recorded with the outcome of its shadowing check (RecordPublished, R-REPO-048).
func writeEmptyCommit(ctx context.Context, rq *formats.Request, st Store, id string, lc *LocalCommit, first bool, check formats.ShadowOutcome) error {
	return rq.Host.Write(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, rq.RepoRef(), id, id)
		if err != nil {
			return err
		}
		live, err := w.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if first && len(live) > 0 {
			return errPackageExists
		}
		lw := localWrite{w: w, st: st, repo: rq.RepoRef(), pkg: pkg, live: live, actor: rq.Subject.ID, shadow: check}
		if lw.claim, err = claimCommit(ctx, w, id, lc.Commit, InfoPath(id), len(live) == 0); err != nil {
			return err
		}
		return recordLocalCommit(ctx, tx, lw, id, lc, nil)
	})
}

// localBranch resolves a branch of an existing local model to its head (R-HF-024, R-HF-025): an unknown model is 404 RepoNotFound, a
// revision that is no branch of it 404 RevisionNotFound, and with commit (the commit route) a tag or a commit 400.
func localBranch(ctx context.Context, st Store, repoID int64, id, rev string, commit bool) (rows.LocalCommit, error) {
	exists, err := st.LocalPackageExists(ctx, repoID, id)
	switch {
	case err != nil:
		return rows.LocalCommit{}, err
	case !exists:
		return rows.LocalCommit{}, repoNotFound(id)
	}
	notBranch := revisionNotFound(id, rev)
	if commit {
		notBranch = errs.E(errs.Invalid, errs.CodeInvalid, "A commit goes on a branch, and "+quote(rev)+" is a tag or a commit.")
	}
	if _, isCommit := CommitOf(rev); isCommit {
		return rows.LocalCommit{}, notBranch
	}
	ref, found, err := st.LocalRef(ctx, repoID, id, rev)
	switch {
	case err != nil:
		return rows.LocalCommit{}, err
	case !found:
		return rows.LocalCommit{}, revisionNotFound(id, rev)
	case ref.Kind != rows.KindBranch:
		return rows.LocalCommit{}, notBranch
	}
	lc, found, err := st.LocalCommit(ctx, repoID, id, ref.Commit)
	if err != nil {
		return rows.LocalCommit{}, err
	}
	if !found {
		return rows.LocalCommit{}, revisionNotFound(id, rev)
	}
	return lc, nil
}

// modelTarget is the target of a write of a local model: the model at its model info's path (R-AUTHZ-005).
func modelTarget(id string, a formats.Action) formats.Target {
	return formats.Target{Package: id, Path: InfoPath(id), Actions: []formats.Action{a}}
}

// authorizeModel decides an action on a local model for the request's caller.
func authorizeModel(ctx context.Context, rq *formats.Request, id string, a formats.Action) error {
	return rq.Host.Authorize(ctx, rq, modelTarget(id, a))
}

// writeJSON writes a JSON answer of a write route.
func writeJSON(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: an answer does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return nil
}
