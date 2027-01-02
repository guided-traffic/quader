package catalogue

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Doc is a document ready to be kept: its path, the SHA-256 and the size of its raw bytes, and the bytes gzip-compressed (Q-BAS-346).
type Doc struct {
	Path   string
	SHA256 [32]byte
	Size   int
	Gzip   []byte
}

// NewDoc compresses raw and names it.
func NewDoc(path string, raw []byte) (Doc, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return Doc{}, err
	}
	if err := zw.Close(); err != nil {
		return Doc{}, err
	}
	return Doc{Path: path, SHA256: sha256.Sum256(raw), Size: len(raw), Gzip: buf.Bytes()}, nil
}

// Unit is what the builder keeps of a unit between runs: the fingerprint it was rendered at, the signature objects it names, and the
// failure of its last render, nil for a unit that stands whole.
type Unit struct {
	Fingerprint []byte
	Refs        []string
	Failure     *Failure
}

// State is the builder's state of a registration.
type State struct {
	// Floor is the first number of the change list; Seq the last one handed out.
	Floor, Seq int64
	Salt       []byte
	BaseURL    string
	// Stopped is why the builder stopped for the registration (CodeBaseURLUnknown), empty when it did not.
	Stopped            string
	Public             iface.CataloguePublic
	BuiltAt, CheckedAt time.Time
}

// Registered is a registration as the builder lists them.
type Registered struct {
	ID, Name string
}

// PackageKey names a package by its format and its normalized name.
type PackageKey struct{ Format, Name string }

// Facts are what a unit is fingerprinted with (R-BAS-105): Content, what changes its documents and is no time, Checks, the malware
// checks of its files (when, under which set and its date), which its lists and its versions' states carry (malware-scanning.md Q-MAL-133
// as revised), and Scans, the scans of an image's manifests (when and against which database), which only its versions' states carry
// (Q-BAS-44950).
type Facts struct{ Content, Checks, Scans string }

// Stored is a kept document: the SHA-256 and the size of its raw bytes and its compressed bytes.
type Stored struct {
	SHA256 string
	Size   int64
	Gzip   []byte
}

// Store is the builder's door to the tables of 00146; [DB] implements it over PostgreSQL.
type Store interface {
	Reader
	// Documents answers the live documents of the paths that the catalogue holds.
	Documents(ctx context.Context, id string, paths []string) (map[string]Stored, error)
	Registrations(ctx context.Context) ([]Registered, error)
	// Held lists the registrations that hold a state.
	Held(ctx context.Context) ([]string, error)
	State(ctx context.Context, id string) (State, bool, error)
	// Begin creates the state of a registration's first build with the change list starting at floor.
	Begin(ctx context.Context, id string, floor int64) error
	Stop(ctx context.Context, id, reason string, floor int64) error
	// Drop deletes the registration's catalogue whole.
	Drop(ctx context.Context, id string) error
	Units(ctx context.Context, id string) (map[string]Unit, error)
	// LiveUnits lists the units that hold a live row.
	LiveUnits(ctx context.Context, id string) ([]string, error)
	// UnitRows answers the paths of a unit with the hex SHA-256 of their documents, "" for a deleted one, and the highest number of the
	// change list among them, 0 without one.
	UnitRows(ctx context.Context, id, unit string) (map[string]string, int64, error)
	// Put keeps some of a unit's documents and marks the paths del deleted, ahead of the rest, under numbers of one block of the change
	// list, in one transaction. The unit keeps its signature objects and loses its fingerprint until Write sets it: a unit whose render ended in between is rendered again at
	// the next run, also when its facts are again the ones it was rendered at before. last is the highest number the caller knows the
	// unit to hold; Put answers the one to hand to the next write: its own last number, or last where somebody else wrote the unit since,
	// so that Write sees it too.
	Put(ctx context.Context, id, unit string, put []Doc, del []string, last int64) (int64, error)
	// Write keeps the documents put and marks the paths del deleted, all under numbers of one block of the change list, and sets
	// the unit's fingerprint (nil u deletes the unit), in one transaction. Where the unit holds a number above last, somebody else wrote
	// it since: the unit then stands without a fingerprint, and Write answers false.
	Write(ctx context.Context, id, unit string, put []Doc, del []string, last int64, u *Unit) (bool, error)
	// Fail keeps the failure of a unit whose documents, fingerprint and signature objects stay as they are.
	Fail(ctx context.Context, id, unit string, f Failure) error
	// Finish records what a run leaves, and at its start the public set without what it lost, with the salt and the base URL of before.
	Finish(ctx context.Context, id string, salt []byte, base string, public iface.CataloguePublic, changed bool) error
	// Sweep deletes the documents no row names.
	Sweep(ctx context.Context) (int64, error)
	// PackageFacts answers the facts of every package by its format and name, over every repository that holds it.
	PackageFacts(ctx context.Context) (map[PackageKey]Facts, error)
	// AdvisorySyncs answers when the advisory data of each OSV ecosystem was synchronised last: the time of the check of every version
	// matched by name (vulnerability-scanning.md R-VULN-039).
	AdvisorySyncs(ctx context.Context) (map[string]time.Time, error)
	// RepositoryFacts answers the facts of every repository of the formats by its qualified name.
	RepositoryFacts(ctx context.Context, formats []string) (map[string]Facts, error)
	// TerraformDocFacts answers the fingerprint of every Terraform version's documentation (a provider's set, a module's views) by
	// the package's name and the version (Q-BAS-586): what the unit of the version's documentation is rendered by.
	TerraformDocFacts(ctx context.Context) (map[string]map[string]string, error)
	// DocSearchWords answers the words of the search vector of every entry of a version's documentation in the repository
	// "<project>/<repo>" by "<type>/<name>" (formats/ansible.md R-ANS-036): what the tree's searchWords are made of (R-BAS-124).
	DocSearchWords(ctx context.Context, repository, name, version string) (map[string][]string, error)
}

// Reader is what the catalogue routes of the Bastion interface read (R-BAS-101).
type Reader interface {
	// Changes answers the change list after the cursor, at most limit entries (clamped by the caller).
	Changes(ctx context.Context, id string, after int64, limit int) (iface.CatalogueChanges, error)
	// Batch answers the documents of the leading paths in their order, the zero Stored for a path the catalogue does not hold. It ends
	// before the first document that would take the compressed bytes above maxBytes, but never before the first document; the bytes of
	// what it leaves out are not read.
	Batch(ctx context.Context, id string, paths []string, maxBytes int64) ([]Stored, error)
	// Public answers the public set of the registration's catalogue, empty before its first build.
	Public(ctx context.Context, id string) (iface.CataloguePublic, error)
}

// DB is the [Store] over PostgreSQL.
type DB struct{ db *postgres.DB }

// NewDB returns the store over db.
func NewDB(db *postgres.DB) *DB { return &DB{db: db} }

var _ Store = (*DB)(nil)

func (s *DB) read(ctx context.Context, fn func(*q.Queries) error) error {
	return s.db.Read(ctx, func(d q.DBTX) error { return fn(q.New(d)) })
}

func (s *DB) tx(ctx context.Context, fn func(*q.Queries) error) error {
	return s.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errors.New("catalogue: not a PostgreSQL transaction")
		}
		return fn(q.New(ptx))
	})
}

// Registrations implements [Store].
func (s *DB) Registrations(ctx context.Context) ([]Registered, error) {
	var out []Registered
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueRegistrations(ctx)
		out = make([]Registered, 0, len(rows))
		for _, r := range rows {
			out = append(out, Registered{ID: r.ID, Name: r.Name})
		}
		return err
	})
	return out, err
}

// Held implements [Store].
func (s *DB) Held(ctx context.Context) (out []string, err error) {
	err = s.read(ctx, func(qs *q.Queries) error {
		out, err = qs.BastionCatalogueHasState(ctx)
		return err
	})
	return out, err
}

// State implements [Store].
func (s *DB) State(ctx context.Context, id string) (State, bool, error) {
	var (
		st State
		ok bool
	)
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueState(ctx, id)
		if err != nil || len(rows) == 0 {
			return err
		}
		r := rows[0]
		ok = true
		st = State{Floor: r.Floor, Seq: r.Seq, Salt: r.Salt, BaseURL: r.BaseUrl, Stopped: r.Stopped, BuiltAt: r.BuiltAt.Time, CheckedAt: r.CheckedAt.Time}
		return json.Unmarshal(r.Public, &st.Public)
	})
	return st, ok, err
}

// Begin implements [Store].
func (s *DB) Begin(ctx context.Context, id string, floor int64) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.BastionCatalogueStateInit(ctx, q.BastionCatalogueStateInitParams{BastionID: id, Floor: floor})
	})
}

// Stop implements [Store].
func (s *DB) Stop(ctx context.Context, id, reason string, floor int64) error {
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.BastionCatalogueStop(ctx, q.BastionCatalogueStopParams{BastionID: id, Floor: floor, Stopped: reason})
	})
}

// Drop implements [Store].
func (s *DB) Drop(ctx context.Context, id string) error {
	return s.tx(ctx, func(qs *q.Queries) error { return qs.BastionCatalogueDrop(ctx, id) })
}

// Units implements [Store].
func (s *DB) Units(ctx context.Context, id string) (map[string]Unit, error) {
	out := map[string]Unit{}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueUnits(ctx, id)
		for _, r := range rows {
			u := Unit{Fingerprint: r.Fingerprint, Refs: r.Refs}
			if r.Failure != "" {
				u.Failure = &Failure{
					State: Standing(r.Failure), Since: r.FailedAt.Time, StateAt: r.StateAt.Time, Until: r.UntilAt.Time, TriedAt: r.TriedAt.Time,
					Attempts: int(r.Attempts), Reason: r.Reason, Code: r.Code, Target: r.Target, Status: int(r.Status), Print: r.FailedPrint,
				}
				if err := json.Unmarshal(r.Subject, &u.Failure.Subject); err != nil {
					return err
				}
			}
			out[r.Unit] = u
		}
		return err
	})
	return out, err
}

// LiveUnits implements [Store].
func (s *DB) LiveUnits(ctx context.Context, id string) (out []string, err error) {
	err = s.read(ctx, func(qs *q.Queries) error {
		out, err = qs.BastionCatalogueLiveUnits(ctx, id)
		return err
	})
	return out, err
}

// UnitRows implements [Store].
func (s *DB) UnitRows(ctx context.Context, id, unit string) (map[string]string, int64, error) {
	out, last := map[string]string{}, int64(0)
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueUnitRows(ctx, q.BastionCatalogueUnitRowsParams{BastionID: id, Unit: unit})
		for _, r := range rows {
			out[r.Path], last = hex.EncodeToString(r.Sha256), max(last, r.Seq)
		}
		return err
	})
	return out, last, err
}

// Put implements [Store].
func (s *DB) Put(ctx context.Context, id, unit string, put []Doc, del []string, last int64) (next int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		own, alone, err := writeRows(ctx, qs, id, unit, put, del, last)
		if err != nil {
			return err
		}
		if next = last; alone {
			next = own
		}
		return qs.BastionCatalogueUnitOpen(ctx, q.BastionCatalogueUnitOpenParams{BastionID: id, Unit: unit})
	})
	return next, err
}

// Write implements [Store].
func (s *DB) Write(ctx context.Context, id, unit string, put []Doc, del []string, last int64, u *Unit) (alone bool, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		if _, alone, err = writeRows(ctx, qs, id, unit, put, del, last); err != nil {
			return err
		}
		if u == nil {
			return qs.BastionCatalogueUnitDelete(ctx, q.BastionCatalogueUnitDeleteParams{BastionID: id, Unit: unit})
		}
		refs := u.Refs
		if refs == nil {
			refs = []string{}
		}
		fp := u.Fingerprint
		if !alone {
			fp = []byte{}
		}
		f, err := failureRow(id, unit, u.Failure)
		if err != nil {
			return err
		}
		return qs.BastionCatalogueUnitSet(ctx, q.BastionCatalogueUnitSetParams{
			BastionID: id, Unit: unit, Fingerprint: fp, Refs: refs, Failure: f.Failure, FailedAt: f.FailedAt, StateAt: f.StateAt, UntilAt: f.UntilAt,
			TriedAt: f.TriedAt, Attempts: f.Attempts, Reason: f.Reason, Code: f.Code, Target: f.Target, Status: f.Status,
			FailedPrint: f.FailedPrint, Subject: f.Subject,
		})
	})
	return alone, err
}

// Fail implements [Store].
func (s *DB) Fail(ctx context.Context, id, unit string, f Failure) error {
	row, err := failureRow(id, unit, &f)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(qs *q.Queries) error { return qs.BastionCatalogueUnitFail(ctx, row) })
}

// failureRow is a unit's failure as its columns hold it, those of a unit that stands whole for nil.
func failureRow(id, unit string, f *Failure) (q.BastionCatalogueUnitFailParams, error) {
	if f == nil {
		return q.BastionCatalogueUnitFailParams{BastionID: id, Unit: unit, FailedPrint: []byte{}, Subject: json.RawMessage("{}")}, nil
	}
	subject, err := json.Marshal(f.Subject)
	row := q.BastionCatalogueUnitFailParams{
		BastionID: id, Unit: unit, Failure: string(f.State), Attempts: int32(min(f.Attempts, math.MaxInt32)), Reason: f.Reason, Code: f.Code, //nolint:gosec // G115: bounded
		Target: f.Target, Status: int32(f.Status), FailedPrint: append([]byte{}, f.Print...), Subject: subject, //nolint:gosec // G115: an HTTP status
	}
	row.FailedAt.Time, row.FailedAt.Valid = f.Since, !f.Since.IsZero()
	row.StateAt.Time, row.StateAt.Valid = f.StateAt, !f.StateAt.IsZero()
	row.UntilAt.Time, row.UntilAt.Valid = f.Until, !f.Until.IsZero()
	row.TriedAt.Time, row.TriedAt.Valid = f.TriedAt, !f.TriedAt.IsZero()
	return row, err
}

// Failing are the units of a registration's catalogue whose last render failed, for its card (api-and-ui.md R-UI-240).
type Failing struct {
	// Count is the number of all of them, Since the first failure among them.
	Count int
	Since time.Time
	// First are the first failingShown by their first failure.
	First []Failure
}

// failingShown is how many failing units a registration names: what fails is a database or one package, and the card is no report.
const failingShown = 20

// FailingUnits are the failing units of the registrations, by registration; one without any has no entry.
func FailingUnits(ctx context.Context, qs *q.Queries, registrations ...string) (map[string]*Failing, error) {
	if len(registrations) == 0 {
		return nil, nil
	}
	rows, err := qs.BastionCatalogueUnitsFailing(ctx, q.BastionCatalogueUnitsFailingParams{BastionIds: registrations, PerBastion: failingShown})
	if err != nil {
		return nil, err
	}
	out := map[string]*Failing{}
	for _, x := range rows {
		f := Failure{
			State: Standing(x.Failure), Since: x.FailedAt.Time, StateAt: x.StateAt.Time, Until: x.UntilAt.Time, TriedAt: x.TriedAt.Time,
			Attempts: int(x.Attempts), Reason: x.Reason, Code: x.Code, Target: x.Target, Status: int(x.Status),
		}
		if err := json.Unmarshal(x.Subject, &f.Subject); err != nil {
			return nil, err
		}
		r := out[x.BastionID]
		if r == nil {
			r = &Failing{Count: int(x.Total), Since: f.Since}
			out[x.BastionID] = r
		}
		r.First = append(r.First, f)
	}
	return out, nil
}

// writeRows keeps the documents put and marks the paths del deleted. The number block is reserved on the registration's state row in the
// same transaction, so the transactions of one registration commit in the order of their numbers and a reader of the change list never
// sees a number below one it has seen arrive later. The row is taken also without a document to write: whoever holds it reads the unit as
// every write before left it, and alone is false where the unit holds a number above last. own is the block's last number.
func writeRows(ctx context.Context, qs *q.Queries, id, unit string, put []Doc, del []string, last int64) (own int64, alone bool, err error) {
	n := int64(len(put) + len(del))
	if own, err = qs.BastionCatalogueReserve(ctx, q.BastionCatalogueReserveParams{BastionID: id, N: n}); err != nil {
		return 0, false, err
	}
	held, err := qs.BastionCatalogueUnitLast(ctx, q.BastionCatalogueUnitLastParams{BastionID: id, Unit: unit})
	if err != nil {
		return 0, false, err
	}
	return own, held <= last, putRows(ctx, qs, id, unit, put, del, own-n)
}

// putRows writes the rows of writeRows under the numbers after seq.
func putRows(ctx context.Context, qs *q.Queries, id, unit string, put []Doc, del []string, seq int64) error {
	for _, d := range put {
		seq++
		if err := qs.BastionCatalogueDocumentPut(ctx, q.BastionCatalogueDocumentPutParams{Sha256: d.SHA256[:], Size: int32(d.Size), Gzip: d.Gzip}); err != nil { //nolint:gosec // G115: a document is at most cataloguebounds.DocumentMaxBytes
			return err
		}
		if err := qs.BastionCatalogueUpsert(ctx, q.BastionCatalogueUpsertParams{
			BastionID: id, Path: d.Path, Unit: unit, Sha256: d.SHA256[:], Size: int32(d.Size), Seq: seq, //nolint:gosec // G115: as above
		}); err != nil {
			return err
		}
	}
	for _, p := range del {
		seq++
		if err := qs.BastionCatalogueUpsert(ctx, q.BastionCatalogueUpsertParams{BastionID: id, Path: p, Unit: unit, Seq: seq}); err != nil {
			return err
		}
	}
	return nil
}

// Finish implements [Store].
func (s *DB) Finish(ctx context.Context, id string, salt []byte, base string, public iface.CataloguePublic, changed bool) error {
	pub, err := json.Marshal(public)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(qs *q.Queries) error {
		return qs.BastionCatalogueStateSet(ctx, q.BastionCatalogueStateSetParams{
			BastionID: id, Salt: salt, BaseUrl: base, Stopped: "", Public: pub, Changed: changed,
		})
	})
}

// Sweep implements [Store].
func (s *DB) Sweep(ctx context.Context) (n int64, err error) {
	err = s.tx(ctx, func(qs *q.Queries) error {
		n, err = qs.BastionCatalogueSweep(ctx)
		return err
	})
	return n, err
}

// PackageFacts implements [Store].
func (s *DB) PackageFacts(ctx context.Context) (map[PackageKey]Facts, error) {
	out := map[PackageKey]Facts{}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCataloguePackageFacts(ctx)
		for _, r := range rows {
			out[PackageKey{Format: r.Format, Name: r.Name}] = Facts{Content: r.Fingerprint, Checks: r.Checks, Scans: r.Scans}
		}
		return err
	})
	return out, err
}

// AdvisorySyncs implements [Store].
func (s *DB) AdvisorySyncs(ctx context.Context) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueAdvisorySyncs(ctx)
		for _, r := range rows {
			out[r.Ecosystem] = time.UnixMicro(r.SyncedUs).UTC()
		}
		return err
	})
	return out, err
}

// RepositoryFacts implements [Store].
func (s *DB) RepositoryFacts(ctx context.Context, formats []string) (map[string]Facts, error) {
	out := map[string]Facts{}
	if len(formats) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueRepositoryFacts(ctx, formats)
		for _, r := range rows {
			out[r.Repository] = Facts{Content: r.Fingerprint, Checks: r.Checks}
		}
		return err
	})
	return out, err
}

// TerraformDocFacts implements [Store].
func (s *DB) TerraformDocFacts(ctx context.Context) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueTerraformDocFacts(ctx)
		for _, r := range rows {
			if out[r.Name] == nil {
				out[r.Name] = map[string]string{}
			}
			out[r.Name][r.Version] = r.Fingerprint
		}
		return err
	})
	return out, err
}

// DocSearchWords implements [Store].
func (s *DB) DocSearchWords(ctx context.Context, repository, name, version string) (map[string][]string, error) {
	out := map[string][]string{}
	project, repo, ok := strings.Cut(repository, "/")
	if !ok {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueDocSearchWords(ctx, q.BastionCatalogueDocSearchWordsParams{
			Project: project, Repository: repo, Name: name, Version: version,
		})
		for _, r := range rows {
			out[r.ContentType+"/"+r.ContentName] = r.Words
		}
		return err
	})
	return out, err
}

// Changes implements [Reader]: the entries after the cursor, or, for a cursor the catalogue does not continue (one of an earlier
// catalogue of the registration, a restored or a dropped one), the whole list with reset (R-BAS-101). A list read from the start
// leaves the deleted paths out: a Bastion that holds nothing has nothing to delete.
func (s *DB) Changes(ctx context.Context, id string, after int64, limit int) (iface.CatalogueChanges, error) {
	ans := iface.CatalogueChanges{Cursor: after}
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueState(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if after > 0 {
				ans.Reset, ans.Cursor = true, 0
			}
			return nil
		}
		st := rows[0]
		from := after
		if after != 0 && (after < st.Floor-1 || after > st.Seq) {
			ans.Reset, from, ans.Cursor = true, 0, 0
		}
		list, err := qs.BastionCatalogueChanges(ctx, q.BastionCatalogueChangesParams{
			BastionID: id, After: from, LiveOnly: from == 0, MaxRows: int32(limit + 1), //nolint:gosec // G115: a limit of ClampLimit
		})
		if err != nil {
			return err
		}
		if len(list) > limit {
			list, ans.More = list[:limit], true
		}
		ans.Entries = make([]iface.CatalogueChange, 0, len(list))
		for _, r := range list {
			e := iface.CatalogueChange{Path: r.Path, Seq: r.Seq, Deleted: r.Sha256 == nil}
			if !e.Deleted {
				e.SHA256, e.Size = hex.EncodeToString(r.Sha256), int64(r.Size)
			}
			ans.Entries = append(ans.Entries, e)
			ans.Cursor = r.Seq
		}
		return nil
	})
	return ans, err
}

// Documents implements [Store].
func (s *DB) Documents(ctx context.Context, id string, paths []string) (map[string]Stored, error) {
	out := make(map[string]Stored, len(paths))
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.BastionCatalogueDocuments(ctx, q.BastionCatalogueDocumentsParams{BastionID: id, Paths: paths})
		for _, r := range rows {
			out[r.Path] = Stored{SHA256: hex.EncodeToString(r.Sha256), Size: int64(r.Size), Gzip: r.Gzip}
		}
		return err
	})
	return out, err
}

// Batch implements [Reader].
func (s *DB) Batch(ctx context.Context, id string, paths []string, maxBytes int64) ([]Stored, error) {
	var out []Stored
	if len(paths) == 0 {
		return out, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		out = make([]Stored, len(paths))
		rows, err := qs.BastionCatalogueBatch(ctx, q.BastionCatalogueBatchParams{BastionID: id, Paths: paths, MaxBytes: maxBytes})
		if err != nil {
			return err
		}
		for _, r := range rows {
			i := int(r.Place) - 1
			if r.Gzip == nil { // past the bound
				out = out[:i]
				break
			}
			out[i] = Stored{SHA256: hex.EncodeToString(r.Sha256), Size: int64(r.Size), Gzip: r.Gzip}
		}
		return nil
	})
	return out, err
}

// Public implements [Reader].
func (s *DB) Public(ctx context.Context, id string) (iface.CataloguePublic, error) {
	st, ok, err := s.State(ctx, id)
	if err != nil || !ok {
		return iface.CataloguePublic{}, err
	}
	return st.Public, nil
}

// ClampLimit is the change list's limit of a request: the page without one, at most the bound (R-BAS-101).
func ClampLimit(limit *int) int {
	switch {
	case limit == nil:
		return cataloguebounds.ChangesPage
	case *limit > cataloguebounds.ChangesPageMax:
		return cataloguebounds.ChangesPageMax
	}
	return *limit
}
