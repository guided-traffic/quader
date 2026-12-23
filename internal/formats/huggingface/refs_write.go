package huggingface

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// The branches and tags of a local model (R-HF-026, Q-HF-77): rows that name a commit, written under the model's package row lock with
// its revision raised, so a name read on any replica is the one the write left. One name is one branch or one tag; main stays; a tag
// never moves, it is deleted and created again. A name holds no content, so a deleted one goes to no trash (R-HF-036).

// maxRefBody bounds the body of a branch's or a tag's write, and of create_repo and delete_repo (R-HF-038).
const maxRefBody = 64 << 10

// maxTagMessage bounds a tag's message (R-HF-038, Q-HF-186).
const maxTagMessage = 4 << 10

// validRefName reports whether name may name a new branch or tag (Q-HF-77, Q-HF-184): a revision of R-HF-002 that is not 40 hexadecimal
// characters, which names a commit, does not start with refs/ and keeps the rules of a request's path, which every read and the delete
// of the name carry it in; a tag's name comes in a body.
func validRefName(name string) bool {
	_, isCommit := CommitOf(name)
	return ValidRevision(name) && !isCommit && !strings.HasPrefix(name, "refs/") && formats.CheckPath(name) == nil
}

// plainText reports whether a text a client writes beside its files, a summary, a description or a tag's message, holds no control
// character but tab, line feed and carriage return (R-HF-038, Q-HF-186): the database takes no U+0000, and a terminal that prints a
// commit's text obeys the others.
func plainText(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' })
}

// readSmallJSON reads a write's JSON body of at most maxRefBody bytes into v: a larger one is 413, an empty one leaves v as it is, and
// one that is no JSON object is 400.
func readSmallJSON(r io.Reader, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r, maxRefBody+1))
	if err != nil {
		return err
	}
	if len(raw) > maxRefBody {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, "The body is larger than 64 KiB.")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The body is no JSON object of this request.")
	}
	return nil
}

// refusedName is the 400 of a name that cannot name a branch or a tag.
func refusedName(name string) error {
	return errs.E(errs.Invalid, errs.CodeInvalid,
		"The name "+quote(name)+" cannot name a branch or a tag: at most 255 bytes, not 40 hexadecimal characters, not starting with refs/, "+
			"no empty, . or .. segment, no backslash, no control and no bidirectional character.")
}

// nameTaken is the 409 of a name the model has already, as a branch or a tag; huggingface_hub with exist_ok passes it.
func nameTaken(id, name string) error {
	return errs.E(errs.Conflict, errs.CodeConflict, upperFirst(named(id))+" has a branch or a tag "+quote(name)+" already.")
}

// checkNames holds a model's number of branches and tags to rows.MaxLocalRefs (Q-HF-185), which its refs route and a cleanup run read:
// held names under the package row's lock, with the one a write is about to add among them.
func checkNames(id string, held int) error {
	if held <= rows.MaxLocalRefs {
		return nil
	}
	return errs.E(errs.Unprocessable, errs.CodeHuggingFaceTooManyRefs,
		fmt.Sprintf("%s holds at most %d branches and tags. Delete some, then try again.", upperFirst(named(id)), rows.MaxLocalRefs))
}

// refWrite runs fn under the model's package row lock, after the caller's action on the model was decided, the model was found and
// read (nil for none) took the body; fn changes the names, and the package's revision rises with it.
func refWrite(ctx context.Context, rq *formats.Request, a formats.Action, read func() error, fn func(tx formats.Tx, lw localWrite, id string) error) error {
	if err := refusePullRequest(rq); err != nil {
		return err
	}
	id := rq.Params.Get(paramModel)
	if err := authorizeModel(ctx, rq, id, a); err != nil {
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
	if read != nil {
		if err := read(); err != nil {
			return err
		}
	}
	return rq.Host.Write(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		pkg, _, err := w.EnsureLocked(ctx, rq.RepoRef(), id, id)
		if err != nil {
			return err
		}
		// A name is a change of the model, not a publish: an owner or a writer moves it, and it claims nothing (R-AUTHZ-018).
		if err := w.Claim(ctx, modelTarget(id, a), formats.OwnershipWrite{}); err != nil {
			return err
		}
		if err := fn(tx, localWrite{w: w, st: st, repo: rq.RepoRef(), pkg: pkg, actor: rq.Subject.ID}, id); err != nil {
			return err
		}
		_, _, err = w.BumpRevision(ctx, pkg)
		return err
	})
}

// resolveIn resolves a revision of a model to its live commit in the write's transaction: a branch or a tag by its row, a commit by its
// ID; anything else is 404 RevisionNotFound.
func resolveIn(ctx context.Context, tx formats.Tx, lw localWrite, id, rev string) (rows.LocalCommit, error) {
	commit, isCommit := CommitOf(rev)
	if !isCommit {
		ref, found, err := lw.st.LocalRefIn(ctx, tx, lw.repo.ID, id, rev)
		if err != nil {
			return rows.LocalCommit{}, err
		}
		if !found {
			return rows.LocalCommit{}, revisionNotFound(id, rev)
		}
		commit = ref.Commit
	}
	lc, found, err := lw.st.LocalCommit(ctx, lw.repo.ID, id, commit)
	if err != nil {
		return rows.LocalCommit{}, err
	}
	if !found {
		return rows.LocalCommit{}, revisionNotFound(id, rev)
	}
	return lc, nil
}

// createName points a new name at the commit rev resolves to: a name the model has is 409, one past the model's bound 422. A row of the
// name left by a trashed commit is replaced: it named a commit no route shows.
func createName(ctx context.Context, tx formats.Tx, lw localWrite, id, name, kind, rev, message string) error {
	if _, found, err := lw.st.LocalRefIn(ctx, tx, lw.repo.ID, id, name); err != nil || found {
		if err != nil {
			return err
		}
		return nameTaken(id, name)
	}
	target, err := resolveIn(ctx, tx, lw, id, rev)
	if err != nil {
		return err
	}
	held, err := lw.st.CountLocalRefs(ctx, tx, lw.repo.ID, id)
	if err != nil {
		return err
	}
	if err := checkNames(id, held+1); err != nil {
		return err
	}
	if _, err := lw.st.DeleteLocalRef(ctx, tx, lw.repo.ID, id, name); err != nil {
		return err
	}
	return lw.st.SetLocalRef(ctx, tx, lw.repo.ID, id, rows.LocalRef{Name: name, Kind: kind, VersionID: target.VersionID, Message: message})
}

// deleteName deletes a name of the kind: one the model does not have as that kind is 404 RevisionNotFound.
func deleteName(ctx context.Context, tx formats.Tx, lw localWrite, id, name, kind string) error {
	ref, found, err := lw.st.LocalRefIn(ctx, tx, lw.repo.ID, id, name)
	if err != nil {
		return err
	}
	if !found || ref.Kind != kind {
		return revisionNotFound(id, name)
	}
	_, err = lw.st.DeleteLocalRef(ctx, tx, lw.repo.ID, id, name)
	return err
}

// branchCreate is POST api/models/{org}/{name}/branch/{branch} with {"startingPoint"}: the branch at the commit the starting point
// resolves to, main's head without one.
func (f Format) branchCreate(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get(paramRev)
	if !validRefName(name) {
		return refusedName(name)
	}
	var body struct {
		StartingPoint string `json:"startingPoint"`
	}
	read := func() error { return readSmallJSON(bodyOf(rq), &body) }
	if err := refWrite(ctx, rq, formats.ActionDeploy, read, func(tx formats.Tx, lw localWrite, id string) error {
		from := body.StartingPoint
		if from == "" {
			from = defaultRevision
		}
		return createName(ctx, tx, lw, id, name, rows.KindBranch, from, "")
	}); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct{}{})
}

// branchDelete is DELETE api/models/{org}/{name}/branch/{branch}: main stays (409).
func (f Format) branchDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get(paramRev)
	if err := refWrite(ctx, rq, formats.ActionDelete, nil, func(tx formats.Tx, lw localWrite, id string) error {
		if name == defaultRevision {
			return errs.E(errs.Conflict, errs.CodeConflict, "The branch main of a model stays.")
		}
		return deleteName(ctx, tx, lw, id, name, rows.KindBranch)
	}); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct{}{})
}

// tagCreate is POST api/models/{org}/{name}/tag/{rev} with {"tag", "message"}: the tag, with its message, at the commit {rev} resolves
// to.
func (f Format) tagCreate(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rev := rq.Params.Get(paramRev)
	var body struct {
		Tag     string `json:"tag"`
		Message string `json:"message"`
	}
	read := func() error {
		if err := readSmallJSON(bodyOf(rq), &body); err != nil {
			return err
		}
		if !validRefName(body.Tag) {
			return refusedName(body.Tag)
		}
		if len(body.Message) > maxTagMessage {
			return errs.E(errs.Invalid, errs.CodeInvalid, "The message of a tag is at most 4 KiB.")
		}
		if !plainText(body.Message) {
			return errs.E(errs.Invalid, errs.CodeInvalid, "The message of a tag holds a control character other than tab, line feed and carriage return.")
		}
		return nil
	}
	if err := refWrite(ctx, rq, formats.ActionDeploy, read, func(tx formats.Tx, lw localWrite, id string) error {
		return createName(ctx, tx, lw, id, body.Tag, rows.KindTag, rev, body.Message)
	}); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct{}{})
}

// tagDelete is DELETE api/models/{org}/{name}/tag/{tag}.
func (f Format) tagDelete(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get(paramRev)
	if err := refWrite(ctx, rq, formats.ActionDelete, nil, func(tx formats.Tx, lw localWrite, id string) error {
		return deleteName(ctx, tx, lw, id, name, rows.KindTag)
	}); err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, struct{}{})
}

// bodyOf is the request's body, an empty one when it has none.
func bodyOf(rq *formats.Request) io.Reader {
	if rq.Body == nil {
		return http.NoBody
	}
	return rq.Body
}
