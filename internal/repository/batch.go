package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The batch operations on the repositories of one project (R-REPO-014). Every entry is the single call's write, with its
// validation, its audit event and its change-log row: batch-create and batch-update run their entries in one transaction, all or
// nothing (Q-REPO-574); batch-delete runs each key in a savepoint of one transaction, best effort (Q-REPO-576). An entry runs in a
// savepoint of its own, so a refused entry leaves nothing a later entry decides on, and the refused entries are reported together
// ([batchFailure]).

// DefaultBatchLimit is the default of repositories.batch_limit.
const DefaultBatchLimit = 100

// CheckBatchSize answers 400 batch_too_large for a batch of more than repositories.batch_limit entries and 422 for one without
// entries; member is the request's member that holds them, the pointer of the 422.
func (s *Service) CheckBatchSize(member string, n int) error {
	switch {
	case n > s.batchLimit:
		return errs.E(errs.Invalid, errs.CodeBatchTooLarge,
			fmt.Sprintf("The batch names %d entries; repositories.batch_limit allows %d.", n, s.batchLimit))
	case n == 0:
		return errs.E(errs.Invalid, errs.CodeValidation, "The batch names no entry.",
			errs.WithFields(errs.Required("/"+member, "at least one entry")))
	}
	return nil
}

// BatchCreate is one entry of batch-create: the document, or the refusal the caller found in the entry before (its body).
type BatchCreate struct {
	Body []byte
	Err  error
}

// BatchUpdate is one entry of batch-update: the bare key of the path's project, its precondition (the zero value is the missing
// ifMatch: 428), its merge patch, or the refusal the caller found in the entry before. Apply may run more than once (the lock pass, the
// entry, a second run of the transaction): it is a function of its input alone.
type BatchUpdate struct {
	Key   string
	Pre   Precondition
	Apply Patcher
	Err   error
}

// BatchDeleted is the outcome of one key of batch-delete: the single delete's result, or the refusal of the key.
type BatchDeleted struct {
	Key    string
	Result DeleteResult
	Err    *errs.Error
}

// BatchConfirm are the confirmations of a batch-create or a batch-update, by repository key: Shadowing that of an entry's shadowing
// (confirmShadowing, R-REPO-048), Terms that of the terms of the upstream an entry lets a remote use (termsAccepted, R-REPO-062).
type BatchConfirm struct {
	Shadowing map[string]string
	Terms     map[string]string
}

// of is the caller of the entry with key.
func (b BatchConfirm) of(c Caller, key string) Caller {
	c.ConfirmShadowing, c.TermsAccepted = b.Shadowing[key], b.Terms[key]
	return c
}

// BatchCreateTx creates the repositories of entries in project in tx, all or nothing (R-REPO-014). The local and remote repositories
// are created first and the virtual ones after them, each group in request order, so a virtual repository's members may be
// repositories of the same batch wherever they stand in it. confirm holds, by key, the confirmations of an entry (R-REPO-048,
// R-REPO-062). The answer is in request order; a refused entry fails the batch with the refusals of all entries, before a remote member is
// asked and before a confirmation is asked for ([batchFailure.end]).
func (s *Service) BatchCreateTx(ctx context.Context, tx meta.Tx, c Caller, project string, entries []BatchCreate, confirm BatchConfirm) ([]Stored, error) {
	if err := s.CheckBatchSize("repositories", len(entries)); err != nil {
		return nil, err
	}
	decoded := make([]Document, len(entries))
	fail := batchFailure{member: "repositories", total: len(entries), verb: "created"}
	for i, en := range entries {
		err := en.Err
		if err == nil {
			decoded[i], err = DecodeDocument(en.Body)
		}
		if err := fail.add(i, err); err != nil {
			return nil, err
		}
	}
	order := createOrder(decoded)
	out := make([]Stored, len(entries))
	for _, i := range order {
		if fail.failed(i) {
			continue
		}
		ec := fail.entry(confirm.of(c, decoded[i].Key), i)
		err := inEntry(ctx, tx, func() error {
			var err error
			out[i], err = s.createTx(ctx, tx, ec, project, decoded[i], "")
			return err
		})
		if err := fail.add(i, err); err != nil {
			return nil, err
		}
	}
	if err := fail.end(); err != nil {
		return nil, err
	}
	return out, nil
}

// createOrder is the order of a batch's creates: the entries that are not virtual repositories first, then the virtual ones, each
// in request order. A virtual repository's members are local and remote repositories (R-REPO-017).
func createOrder(docs []Document) []int {
	order := make([]int, 0, len(docs))
	for i, d := range docs {
		if d.Class != Virtual {
			order = append(order, i)
		}
	}
	for i, d := range docs {
		if d.Class == Virtual {
			order = append(order, i)
		}
	}
	return order
}

// BatchUpdateTx applies the merge patches of updates to repositories of project in tx, in request order and all or nothing
// (R-REPO-014). An entry without a precondition answers 428 and one that names a key twice 422; a batch in the project upstream
// fails every entry with 409 managed_by_product (R-REPO-069), although an administrator patches such a repository one at a time. The locks
// of the entries that are not refused before are taken first (lockBatch). The run ends as one of BatchCreateTx does.
func (s *Service) BatchUpdateTx(ctx context.Context, tx meta.Tx, c Caller, project string, updates []BatchUpdate, confirm BatchConfirm) ([]Stored, error) {
	if err := s.CheckBatchSize("updates", len(updates)); err != nil {
		return nil, err
	}
	refused := refusedUpdates(project, updates)
	var entries []batchEntry
	for i, u := range updates {
		if refused[i] == nil {
			entries = append(entries, batchEntry{key: u.Key, apply: u.Apply})
		}
	}
	held, err := s.lockEntries(ctx, tx, c, project, entries)
	if err != nil {
		return nil, err
	}
	fail := batchFailure{member: "updates", total: len(updates), verb: "changed"}
	out := make([]Stored, len(updates))
	for i, u := range updates {
		err := refused[i]
		if err == nil {
			ec := fail.entry(confirm.of(c, u.Key), i)
			err = inEntry(ctx, tx, func() error {
				var err error
				out[i], err = s.updateHeldTx(ctx, tx, held, ec, qname.Repo{Project: project, Key: u.Key}, u.Pre,
					func(cur Document) (Document, error) { return patchedDocument(cur, u.Apply) })
				return err
			})
		}
		if err := fail.add(i, err); err != nil {
			return nil, err
		}
	}
	if err := fail.end(); err != nil {
		return nil, err
	}
	return out, nil
}

// refusedUpdates are the refusals of the entries of a batch-update that the request alone decides, by index: nil for an entry that is run.
func refusedUpdates(project string, updates []BatchUpdate) []error {
	out := make([]error, len(updates))
	seen := make(map[string]bool, len(updates))
	for i, u := range updates {
		switch {
		case u.Err != nil:
			out[i] = u.Err
		case wellknown.IsProject(project):
			out[i] = managedByProduct("A batch changes no repository of the project upstream: change one at a time with a merge patch.")
		case seen[u.Key]:
			out[i] = errs.E(errs.Invalid, errs.CodeValidation, "The batch names the key twice.",
				errs.WithFields(errs.Duplicate("/key", "the batch names the key twice")))
		case !u.Pre.Any && u.Pre.Version < 1:
			out[i] = errs.E(errs.PreconditionRequired, errs.CodePreconditionRequired,
				"Every entry of a batch-update needs ifMatch: the config_version you loaded, or * to overwrite deliberately.",
				errs.WithFields(errs.Required("/ifMatch", "the entry needs ifMatch")))
		}
		seen[u.Key] = true
	}
	return out
}

// BatchGet reads the repositories of project that keys name, in one transaction (R-REPO-010 per key). A key without a repository
// is absent from the answer; the caller reports it as missing, as it does a key the caller may not see. No key reads nothing: the
// caller passes the keys its caller may see, which may be none.
func (s *Service) BatchGet(ctx context.Context, project string, keys []string) (map[string]Stored, error) {
	out := make(map[string]Stored, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	if err := s.CheckBatchSize("keys", len(keys)); err != nil {
		return nil, err
	}
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		clear(out)
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		for _, k := range keys {
			if _, done := out[k]; done {
				continue
			}
			rows, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: project, Key: k})
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				continue
			}
			if out[k], err = s.stored(ctx, qs, rows[0], project, nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BatchDeleteTx deletes the repositories of project that keys name, in request order and best effort (R-REPO-014): each key is the
// single delete (DeleteTx, without If-Match) in a savepoint of tx, and a refused key is rolled back alone and reported with its
// refusal. As the single delete, it bypasses the trash can: the deletion job removes the items for good (R-REPO-013). An error
// that is no refusal of the key (the database) fails the whole batch, and the questions of the keys' shadowing checks end the run together
// once every key has had its turn. The locks of all keys are taken first (lockBatch).
func (s *Service) BatchDeleteTx(ctx context.Context, tx meta.Tx, c Caller, project string, keys []string, detach bool, confirm map[string]string) ([]BatchDeleted, error) {
	if err := s.CheckBatchSize("keys", len(keys)); err != nil {
		return nil, err
	}
	var entries []batchEntry
	if !wellknown.IsProject(project) { // whose repositories are never deleted: every key is refused
		entries = make([]batchEntry, len(keys))
		for i, k := range keys {
			entries[i].key = k
		}
	}
	held, err := s.lockEntries(ctx, tx, c, project, entries)
	if err != nil {
		return nil, err
	}
	out := make([]BatchDeleted, len(keys))
	asked := shadowBatch{each: true}
	for i, k := range keys {
		ec := c
		ec.ConfirmShadowing, ec.batch = confirm[k], &asked
		parts, learn := len(asked.parts), len(asked.learn)
		out[i].Key = k
		err := inEntry(ctx, tx, func() error {
			var err error
			out[i].Result, err = s.deleteTx(ctx, tx, held, ec, qname.Repo{Project: project, Key: k}, detach, nil)
			return err
		})
		if err == nil {
			continue
		}
		refusal, ok := entryRefusal(err)
		if !ok {
			return nil, err
		}
		out[i].Err = refusal
		asked.parts, asked.learn = asked.parts[:parts], asked.learn[:learn] // nobody is asked for a key that is refused
	}
	if err := asked.ask(); err != nil {
		return nil, err
	}
	return out, nil
}

// entryHooks is what a transaction of internal/meta/postgres offers to undo the hooks and values of an entry rolled back to its
// savepoint (meta.TxState.Mark, Discard).
type entryHooks interface {
	Mark() meta.HookMark
	Discard(meta.HookMark)
}

// inEntry runs fn in a savepoint of tx. When fn fails, what it wrote is rolled back to the savepoint, the hooks and values it
// registered with it (its audit events, its change-log rows, a pending claim), and tx goes on.
func inEntry(ctx context.Context, tx meta.Tx, fn func() error) error {
	ptx, ok := postgres.Unwrap(tx)
	scope, scoped := tx.(entryHooks)
	if !ok || !scoped {
		return errForeignTx
	}
	sp, err := ptx.Begin(ctx)
	if err != nil {
		return err
	}
	mark := scope.Mark()
	if err := fn(); err != nil {
		if rerr := sp.Rollback(ctx); rerr != nil {
			return rerr
		}
		scope.Discard(mark)
		return err
	}
	return sp.Commit(ctx)
}

// entryRefusal reports whether err is the refusal of one entry, which the batch reports beside the other entries: a problem of
// status 4xx that is neither the caller's authentication (401, the recent sign-in a raised level asks, R-API-007) nor a rate
// limit (429). Anything else ends the batch.
func entryRefusal(err error) (*errs.Error, bool) {
	e, ok := errs.As(err)
	if !ok {
		return nil, false
	}
	switch st := e.Status(); {
	case st < 400 || st >= 500, st == 401, st == 429:
		return nil, false
	}
	return e, true
}

// batchFailure collects the refused entries of an all-or-nothing batch and what the shadowing checks of its entries leave to its end.
type batchFailure struct {
	member string // the request's member that holds the entries: repositories, updates
	total  int
	verb   string // what nothing was: created, changed
	// bases are the pointers of the entries where they are not /<member>/<index>: the parts of a quick setup (/local, /remote,
	// /virtual).
	bases  []string
	byIdx  map[int]*errs.Error
	shadow shadowBatch
}

// entry is c as the caller of entry i, whose shadowing check leaves its question and its refusal to the end of the run.
func (f *batchFailure) entry(c Caller, i int) Caller {
	f.shadow.entry = i
	c.batch = &f.shadow
	return c
}

// end is the end of a run that evaluated every entry, nil only where the batch may be stored: the refusals of the entries, else the
// questions of all of them in one asking, else the first change that is not confirmed, whose confirmation is the caller's way on. So a
// batch that cannot succeed asks no remote member and for no confirmation (R-REPO-014, R-REPO-048).
func (f *batchFailure) end() error {
	if err := f.err(); err != nil {
		return err
	}
	if err := f.shadow.ask(); err != nil {
		return err
	}
	if f.shadow.unconfirmed != nil {
		return f.at(f.shadow.at, f.shadow.unconfirmed)
	}
	return nil
}

// base is the pointer of entry i.
func (f *batchFailure) base(i int) string {
	if f.bases != nil {
		return f.bases[i]
	}
	return "/" + f.member + "/" + strconv.Itoa(i)
}

// add records err as the refusal of entry i. It returns err itself, which ends the run at once, when err is no refusal of an entry
// ([entryRefusal]); a check that needs the lock of virtual membership (shadowSerial) is none, also behind a refused entry: the run under
// the lock names every refused entry.
func (f *batchFailure) add(i int, err error) error {
	if err == nil {
		return nil
	}
	e, ok := entryRefusal(err)
	if !ok {
		return err
	}
	if f.byIdx == nil {
		f.byIdx = map[int]*errs.Error{}
	}
	f.byIdx[i] = e
	return nil
}

func (f *batchFailure) failed(i int) bool { _, ok := f.byIdx[i]; return ok }

// at is e as the refusal of entry i of the batch: its field errors point into the entry, and a refusal without one names the
// entry itself, refused with its problem code and detail (errs.Refused).
func (f *batchFailure) at(i int, e *errs.Error) *errs.Error {
	cp := *e
	cp.Fields = f.fields(i, e)
	return &cp
}

// entryCodes are the codes this package refuses an entry of a batch with as a whole, a refusal that names no member, which fields
// hands on at the entry: the census of the screens' words (TestR_API_009_EveryRefusalHasTheScreensWords of internal/errs) holds each
// to a sentence, and TestR_API_009_AnEntryRefusedAsAWholeIsListed holds the list to every such refusal of this package. A function,
// not a package variable (R-ARCH-032).
func entryCodes() []string {
	return []string{
		errs.CodeInvalid, errs.CodeNotFound, errs.CodeConflict, errs.CodeRepositoryNotFound, errs.CodeRepositoryDisabled,
		errs.CodeAlreadyExists, errs.CodeRepositoryReferenced, errs.CodeManagedByProduct, errs.CodeManagedByConfig,
		errs.CodeUpstreamRetired, errs.CodeUpstreamTermsRequired, errs.CodePreconditionRequired, errs.CodeNoDeployTarget,
		errs.CodeNotApplicable, errs.CodeInvalidPath, errs.CodeVulnerabilityWeakeningRefused, errs.CodeSignatureWeakeningRefused,
		errs.CodeMalwareWeakeningRefused, errs.CodeRepositoryLimitReached, errs.CodeForbidden,
	}
}

// fields are the field errors of entry i's refusal e, their pointers prefixed with the entry's.
func (f *batchFailure) fields(i int, e *errs.Error) []errs.FieldError {
	base := f.base(i)
	if len(e.Fields) == 0 {
		return []errs.FieldError{errs.Refused(base, e.Code, e.Detail)}
	}
	out := make([]errs.FieldError, len(e.Fields))
	for j, fe := range e.Fields {
		fe.Pointer = base + fe.Pointer
		out[j] = fe
	}
	return out
}

// err is the batch's answer when an entry was refused: the status and the code of the first refused entry, the field errors of
// every refused entry pointing into it, and a detail that names the entries. Nil when none was refused.
func (f *batchFailure) err() error {
	if len(f.byIdx) == 0 {
		return nil
	}
	idx := make([]int, 0, len(f.byIdx))
	for i := range f.byIdx {
		idx = append(idx, i)
	}
	slices.Sort(idx)
	first := f.byIdx[idx[0]]
	names := make([]string, len(idx))
	var fields []errs.FieldError
	for j, i := range idx {
		names[j] = strconv.Itoa(i)
		fields = append(fields, f.fields(i, f.byIdx[i])...)
	}
	detail := fmt.Sprintf("Nothing was %s: %d of the %d entries were refused (%s %s). %s", f.verb, len(idx), f.total,
		plural(len(idx), "entry", "entries"), strings.Join(names, ", "), first.Detail)
	if f.bases != nil {
		for j, i := range idx {
			names[j] = strings.TrimPrefix(f.bases[i], "/")
		}
		detail = fmt.Sprintf("Nothing was %s: the %s %s refused. %s", f.verb, strings.Join(names, " and the "),
			plural(len(idx), "repository was", "repository were"), first.Detail)
	}
	opts := []errs.Option{errs.WithFields(fields...)}
	if first.Status() == 400 {
		opts = append(opts, errs.WithBadRequest())
	}
	if refused, ok := audit.RefusedBy(first); ok { // what the audit records of the answer, and no other cause
		opts = append(opts, errs.WithCause(refused))
	}
	return errs.E(first.Kind, first.Code, detail, opts...)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
