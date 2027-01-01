package files

import (
	"bytes"
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// What the source of a copy or a move gives the caller (storage.md R-STOR-019, Q-STOR-865): content enters another repository by
// reference only when the caller could download it from the source at that moment. What the source keeps from the caller is left out of
// the plan (planSight), what the caller may not read, and in a version what is kept, is counted and never named (readUnits), and every
// other file is asked as its download would be (sourceGates).

// sees decides whether the caller may know the repository, before its class, its format or its existence is told (R-AUTHZ-016). dec is
// the decision on deploy at the coordinate at: a refused write is a 403 whatever else the caller holds, for a repository that does not
// exist too, so only the read of the repository says whether it is hidden. It is nil for a caller who may write there or manage it.
func (c Caller) sees(ctx context.Context, at authz.Coordinate, dec authz.Decision) error {
	if dec.Allowed() {
		return nil
	}
	if dec.Status() != 403 {
		return dec.Err()
	}
	return c.mayKnow(ctx, at)
}

// mayKnow is what sees asks of a caller who may not write at the coordinate: `manage` there, then the read of the repository. Both are
// asked without a record, because the answer only chooses what the caller is told (R-AUTHZ-029, Q-AUTHZ-134); a refused read is decided
// once more by Decide, which records it and says whether the caller may know the repository: only a 403 says so, a hidden repository is
// its 404 and a caller without a credential the 401 it gets for a missing one too. A question that is not answered goes on to that
// decision too.
func (c Caller) mayKnow(ctx context.Context, at authz.Coordinate) error {
	if ok, err := c.quietly(ctx, at, authz.Manage); err == nil && ok {
		return nil
	}
	read := authz.Coordinate{Repository: at.Repository, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}
	if ok, err := c.quietly(ctx, read, authz.Read); err == nil && ok {
		return nil
	}
	if d := c.Access.Decide(ctx, read); !d.Allowed() && d.Status() != 403 {
		return d.Err()
	}
	return nil
}

// quietly decides one action at the coordinate, its package and version included, without a record.
func (c Caller) quietly(ctx context.Context, at authz.Coordinate, a authz.Action) (bool, error) {
	ok, err := c.Access.PathsAllowed(ctx, at, a, []string{at.Path}, func(string) (string, string) { return at.Package, at.Version })
	return err == nil && len(ok) == 1 && ok[0], err
}

// writesOrKnows passes a caller who may deploy at the coordinate or may know its repository, without a record of the refused write, which
// is no answer to anybody; writes says which of the two it is. The error is the 404 of a missing repository, or that of a question that
// is not answered.
func (c Caller) writesOrKnows(ctx context.Context, at authz.Coordinate) (writes bool, err error) {
	if writes, err = c.quietly(ctx, at, authz.Deploy); err != nil || writes {
		return writes, err
	}
	return false, c.mayKnow(ctx, at)
}

// readable answers for each path of a repository whether the caller may read the file and find it in a listing: a copy and a
// deploy by checksum name and take nothing else.
func (s *Service) readable(ctx context.Context, c Caller, repo repository.Repository, name qname.Repo, paths []string) ([]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	ok, err := c.Access.PathsAllowed(ctx, authz.Coordinate{Repository: name, Kind: authz.KindArtifact}, authz.Read, paths, s.classifier(repo))
	if err != nil {
		return nil, err
	}
	listed, err := c.allowedPaths(ctx, name, authz.Read, paths, s.classifier(repo))
	if err != nil {
		return nil, err
	}
	for i := range ok {
		ok[i] = ok[i] && listed[i]
	}
	return ok, nil
}

// visible answers for each stored item of the repository of k whether a copy may name it to the caller: one the caller may read (readable)
// and the source does not keep from it (kept), asked in this order. The two answer alike, so a message never tells which it was.
func (s *Service) visible(ctx context.Context, c Caller, k *kept, name qname.Repo, rows []items.Child) ([]bool, error) {
	paths := make([]string, len(rows))
	for i, r := range rows {
		paths[i] = r.Abs
	}
	ok, err := s.readable(ctx, c, k.repo, name, paths)
	if err != nil {
		return nil, err
	}
	return ok, k.clear(ctx, rows, ok)
}

// planSight is what the plan of a copy does with each row of the source: a row the source keeps from the caller is left out, one the
// caller may not read is planned without a message that names it. held counts the rows that are not kept.
func (s *Service) planSight(c Caller, op copyOp, held *int) func(context.Context, []items.Child) ([]items.Sight, error) {
	return func(ctx context.Context, rows []items.Child) ([]items.Sight, error) {
		paths := make([]string, len(rows))
		shown := make([]bool, len(rows))
		for i, r := range rows {
			paths[i], shown[i] = r.Abs, true
		}
		if err := s.keptFrom(c, op.source, nil, serves).clear(ctx, rows, shown); err != nil {
			return nil, err
		}
		ok, err := s.readable(ctx, c, op.source, op.req.Source, paths)
		if err != nil {
			return nil, err
		}
		out := make([]items.Sight, len(rows))
		for i := range rows {
			switch {
			case !shown[i]:
				out[i] = items.SightKept
				continue
			case !ok[i]:
				out[i] = items.SightUnread
			}
			*held++
		}
		return out, nil
	}
}

// planned turns a plan into the result a copy starts with: its messages, and the versions whose format refused an item of the closure.
// Such a version that also holds a file the caller may not know (visible) is reported as readUnits reports one.
func (s *Service) planned(ctx context.Context, c Caller, op copyOp, plan items.CopyPlan) (items.CopyResult, error) {
	res := items.CopyResult{Messages: plan.Messages}
	var paths []string
	var rows []items.Child
	for _, r := range plan.Refused {
		for _, m := range r.Messages {
			paths, rows = append(paths, m.Path), append(rows, items.Child{Abs: m.Path, Kind: items.KindFile})
		}
	}
	ok, err := s.visible(ctx, c, s.keptFrom(c, op.source, nil, serves), op.req.Source, rows)
	if err != nil {
		return items.CopyResult{}, err
	}
	at := 0
	for _, r := range plan.Refused {
		n := len(r.Messages)
		if msgs, unread := unreadable(paths[at:at+n], ok[at:at+n]); unread > 0 {
			res.Unreadable += unread
			r.Messages = msgs
		}
		at += n
		res.Messages = append(res.Messages, r.Messages...)
		if len(r.Messages) > 0 {
			v := items.ClosureRefused(r.Version, r.Messages)
			v.Files = n
			res.Versions = append(res.Versions, v)
		}
	}
	return res, nil
}

// unreadable reports a unit that holds files the caller may not know (visible): how many, and for each file the caller may read a message
// that says so without naming the others.
func unreadable(paths []string, ok []bool) (msgs []items.CopyMessage, unread int) {
	seen := make(map[string]bool, len(paths))
	for i, p := range paths {
		if seen[p] {
			continue // a source path a closure names twice
		}
		seen[p] = true
		if !ok[i] {
			unread++
			continue
		}
		msgs = append(msgs, items.CopyMessage{
			Level: "error", Path: p, Code: errs.CodeForbidden, Text: "Not copied: the version holds a file you may not read.",
		})
	}
	return msgs, unread
}

// readUnits decides `read` on every source path of the units, for a copy and for a move (R-STOR-019), and what the source keeps from the
// caller (k), before anything else is asked of them or fetched for them: next are the units the caller may know whole, and unread counts
// the files and folders it may not, which no message names (SR-136, Q-STOR-90180). Under stopOnError the units after the first refused one
// go nowhere.
func (s *Service) readUnits(ctx context.Context, c Caller, op copyOp, k *kept, units []items.CopyUnit) (next []items.CopyUnit, msgs []items.CopyMessage, unread int, err error) {
	var paths []string
	var rows []items.Child
	for _, u := range units {
		kind := items.KindFile
		if len(u.Files) == 0 {
			kind = items.KindFolder
		}
		for _, p := range sourcePaths(u) {
			paths, rows = append(paths, p), append(rows, items.Child{Abs: p, Kind: kind})
		}
	}
	ok, err := s.visible(ctx, c, k, op.req.Source, rows)
	if err != nil {
		return nil, nil, 0, err
	}
	at := 0
	for _, u := range units {
		n := len(sourcePaths(u))
		of, may := paths[at:at+n], ok[at:at+n]
		at += n
		if u.Unread {
			// Its closure was never asked for (items.CopyUnit.Unread): it runs under no circumstances.
			may = make([]bool, n)
		}
		if !slices.Contains(may, false) {
			next = append(next, u)
			continue
		}
		m, bad := unreadable(of, may)
		msgs, unread = append(msgs, m...), unread+bad
		if op.req.StopOnError {
			break
		}
	}
	return next, msgs, unread, nil
}

// sourcePaths are the source paths of a unit: its files', or the folder's of a unit that is an explicit folder.
func sourcePaths(u items.CopyUnit) []string {
	if len(u.Files) == 0 && len(u.Folders) > 0 {
		return []string{u.Key}
	}
	return sourceFiles([]items.CopyUnit{u})
}

// asDownload asks of a stored file, as the caller's lookup found it ([kept.live], [kept.lookAll]), what its download would answer the caller
// now, by the checks of Stat after that lookup and in their order: the patterns of the repository, whether a stored copy of its bytes can
// be read, the format's serve check and the gates, asked without a wait and without a record (Hold); ask has a check that is still pending
// asked for as that download would (HoldAsking). code is the code of the refusal. mayWrite, when set, answers the writer's pass of the
// signature gate (signatures.md Q-SIG-211).
func (s *Service) asDownload(ctx context.Context, c Caller, repo repository.Repository, path string, it items.Item, mayWrite func(context.Context) (bool, error), ask bool) (_ items.Item, code string, err error) {
	class := s.classify(repo, path, false)
	if !admits(repo, path, false, class) {
		return it, errs.CodeNotFound, nil
	}
	if it, code, err = s.storedCopy(ctx, repo, path, it); code != "" || err != nil {
		return it, code, err
	}
	if s.formats != nil {
		if err := s.formats.ServeCheck(ctx, repo, it); err != nil {
			// A refusal is an answer: the format hides the file, or holds it back for a moment. A failure ends the request.
			if e, ok := errs.As(err); ok && e.Kind != errs.Internal {
				return it, e.Code, nil
			}
			return items.Item{}, "", err
		}
	}
	srv, err := s.serveOf(ctx, c, repo.Name, repo, repo, it, class)
	if err != nil {
		return items.Item{}, "", err
	}
	srv.SignaturesOf.MayWrite = mayWrite
	hold := srv.Hold
	if ask {
		hold = srv.HoldAsking
	}
	code, err = hold(ctx)
	return it, code, err
}

// storedCopy asks whether a stored copy of the file's bytes can be read, as a download does ([items.Store.Usable]); code is the code its
// download answers where none can. The cause, which names the digest and the copies, is logged as a download's is: the caller reads the
// code alone.
func (s *Service) storedCopy(ctx context.Context, repo repository.Repository, path string, it items.Item) (usable items.Item, code string, err error) {
	usable, err = s.items.Usable(ctx, it)
	e, ok := errs.As(err)
	if !ok || !items.ContentLost(err) {
		return usable, "", err
	}
	observability.LoggerFrom(ctx).Error("a file is not copied: no stored copy of it can be read", "request_id", observability.RequestID(ctx),
		"repository", repo.Name.String(), "path", path, "code", e.Code, "cause", e.Err)
	return usable, e.Code, nil
}

// sourceGates asks the source's gates for the files of one run of a copy: what is kept is read once, the items are looked up together
// ([sourceGates.readAll]), and a file two units share (a layer of two tags) is asked once.
type sourceGates struct {
	s     *Service
	c     Caller
	kept  *kept
	write func(path string) func(context.Context) (bool, error)
	// found are the items looked up so far, by their path; a path of read that is none of them holds nothing the caller is told of.
	read  map[string]bool
	found map[string]items.Item
	asked map[string]heldFile
	// checks is how many files' pending checks the run may still ask for (maxCopyChecks), nil for a run that asks for none.
	checks *int
}

// maxCopyChecks is for how many files one run of a copy or a move asks for the checks the source has not made yet, every batch of a job
// counted: a version is asked for whole, and a folder of any size does not go before everybody's downloads (storage.md Q-STOR-90170). The
// other files are checked in their turn.
const maxCopyChecks = 100

// heldFile is what the source answered of a file: the digest it holds now, "" for a file that is gone, and the code that refuses it.
type heldFile struct {
	digest []byte
	code   string
}

// gatesOf are the gates of a run of op whose question what the source keeps from the caller is k.
func (s *Service) gatesOf(c Caller, op copyOp, k *kept) *sourceGates {
	g := &sourceGates{s: s, c: c, kept: k, read: map[string]bool{}, found: map[string]items.Item{}, asked: map[string]heldFile{}, checks: op.checks}
	if s.facts(op.source).ReadToSign {
		g.write = func(path string) func(context.Context) (bool, error) {
			return func(ctx context.Context) (bool, error) {
				ok, err := c.allowedPaths(ctx, op.req.Source, authz.Deploy, []string{path}, s.classifier(op.source))
				return err == nil && len(ok) == 1 && ok[0], err
			}
		}
	}
	return g
}

// readAll looks the files up that were not yet, all at once, with what the source keeps from the caller. A document is no item.
func (g *sourceGates) readAll(ctx context.Context, files []items.CopyFile) error {
	var keys []items.LiveKey
	repo := g.kept.repo
	ref := g.s.liveRef(repo, "", true)
	for _, f := range files {
		if f.Document || g.read[f.Source] {
			continue
		}
		g.read[f.Source] = true
		keys = append(keys, items.LiveKey{Path: f.Source, Facts: g.s.liveRef(repo, f.Source, true).Facts})
	}
	if len(keys) == 0 {
		return nil
	}
	found, err := g.kept.lookAll(ctx, ref, keys)
	maps.Copy(g.found, found)
	return err
}

// asks says that the run may ask for one more file's pending checks.
func (g *sourceGates) asks() bool { return g.checks != nil && *g.checks > 0 }

// askRest asks for the pending checks of the files, the rest of a unit refused over one: the copy that is repeated then finds the whole
// unit checked. What the source answers of them is not told.
func (g *sourceGates) askRest(ctx context.Context, files []items.CopyFile) error {
	for _, f := range files {
		if !g.asks() {
			return nil
		}
		if _, _, err := g.refusal(ctx, f); err != nil {
			return err
		}
	}
	return nil
}

// refusal is the code and the text the file is refused with, "" for one the source serves the caller now. A file that is gone, kept from
// the caller or replaced since it was planned is source_gone: it was planned with other bytes, or the caller is not told that it is there.
// A document of a remote is no item: no check holds it and its download was decided by the read of its path, so the repository's patterns
// and its stored bytes alone are asked, and the transaction finds one that was replaced (Q-STOR-36070).
func (g *sourceGates) refusal(ctx context.Context, f items.CopyFile) (code, text string, err error) {
	if f.Document {
		repo := g.kept.repo
		if !admits(repo, f.Source, false, g.s.classify(repo, f.Source, false)) {
			code = errs.CodeNotFound
		} else {
			it := items.Item{Path: f.Source, Kind: items.KindFile, Size: f.Size, ContentStatus: f.ContentStatus}
			copy(it.Digest[:], f.SHA256)
			_, code, err = g.s.storedCopy(ctx, repo, f.Source, it)
		}
		return code, refusalText(code), err
	}
	h, ok := g.asked[f.Source]
	if !ok {
		var mayWrite func(context.Context) (bool, error)
		if g.write != nil {
			mayWrite = g.write(f.Source)
		}
		if err := g.readAll(ctx, []items.CopyFile{f}); err != nil {
			return "", "", err
		}
		if it, found := g.found[f.Source]; found && it.Kind == items.KindFile {
			ask := g.asks()
			it, code, err := g.s.asDownload(ctx, g.c, g.kept.repo, f.Source, it, mayWrite, ask)
			if err != nil {
				return "", "", err
			}
			if ask && sgate.Pends(code) {
				*g.checks--
			}
			h = heldFile{digest: it.Digest[:], code: code}
		}
		g.asked[f.Source] = h
	}
	if !bytes.Equal(h.digest, f.SHA256) {
		return items.CopySourceGone, "The source was removed or replaced while the copy ran.", nil
	}
	return h.code, refusalText(h.code), nil
}

// refusalText is the sentence of a refusal's code, "" without one.
func refusalText(code string) string {
	switch {
	case code == "":
		return ""
	case sgate.Pends(code) || code == errs.CodeUnavailable:
		return "The source is still checking this file; try again shortly."
	case code == errs.CodeContentUnavailable:
		return "No stored copy of this file can be read in the source now, so it is not copied."
	case code == errs.CodeBlobUnreadable:
		return "Every stored copy of this file is damaged in the source, so it is not copied."
	}
	return "The source does not serve you this file now, so it is not copied."
}
