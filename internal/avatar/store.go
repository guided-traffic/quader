package avatar

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/workmem"
)

var (
	// ErrNotFound is an owner without a picture, an owner that is gone, a digest that is not the owner's icon, or one that is not a digest
	// at all.
	ErrNotFound = errors.New("avatar: there is no such picture")
	// ErrChanged is a change of the cut of a picture that is no longer the one the caller read.
	ErrChanged = errors.New("avatar: the picture was changed meanwhile")
)

// DB is the database the store reads and writes: the request pool with the retry of internal/meta/postgres.
type DB interface {
	Read(ctx context.Context, fn func(q.DBTX) error) error
	InTx(ctx context.Context, fn func(meta.Tx) error) error
}

// Blobs is the blob store the images live in.
type Blobs interface {
	Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error)
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	CommitAll(ctx context.Context, sps []*blob.Spooled, link blob.LinkFunc) ([]blob.CommitResult, error)
}

// Store keeps the pictures of users, projects and repositories: the two PNGs in the blob store (INV-4), their names and the numbers of
// the cut in the table avatars (R-API-055).
type Store struct {
	db    DB
	blobs Blobs
	rec   audit.Recorder
	proc  *Processor
}

// NewStore returns the store. proc bounds the decoding of this replica; a nil proc is a Processor with the defaults.
func NewStore(db DB, blobs Blobs, rec audit.Recorder, proc *Processor) *Store {
	if proc == nil {
		proc = NewProcessor()
	}
	return &Store{db: db, blobs: blobs, rec: rec, proc: proc}
}

// Kind is what a picture belongs to.
type Kind string

// The three kinds of owner.
const (
	KindUser       Kind = "user"
	KindProject    Kind = "project"
	KindRepository Kind = "repository"
)

// Owner is the user, the project or the repository a picture belongs to. ID is the immutable identifier: the principal's or the project's
// UUID, or the repository's number. Name is the username, the project's key or the repository's qualified name, and Project the key of the
// project of a project's or a repository's picture, for the audit event.
type Owner struct {
	Kind              Kind
	ID, Name, Project string
}

// key is the owner as the three parameters of the queries, of which one is set.
func (o Owner) key() (q.AvatarRowsParams, error) {
	var k q.AvatarRowsParams
	switch o.Kind {
	case KindUser:
		k.UserID.String, k.UserID.Valid = o.ID, true
	case KindProject:
		k.ProjectID.String, k.ProjectID.Valid = o.ID, true
	case KindRepository:
		id, err := strconv.ParseInt(o.ID, 10, 64)
		if err != nil {
			return k, fmt.Errorf("avatar: the ID of repository %s: %w", o.Name, err)
		}
		k.RepositoryID.Int64, k.RepositoryID.Valid = id, true
	default:
		return k, fmt.Errorf("avatar: no such kind of owner %q", o.Kind)
	}
	return k, nil
}

// Who is the caller of a change: the actor and source of the audit event, and whether a user changed their own picture.
type Who struct {
	Actor  audit.Actor
	Source audit.Source
	// Self is true when a user changes their own avatar.
	Self bool
}

func (w Who) via() string {
	if w.Self {
		return "self"
	}
	return "admin"
}

// Record is what is stored of a picture beside its pixels.
type Record struct {
	// SHA256 is the hex digest of the icon, which its address names.
	SHA256 string
	Cut    Cut
	// Width and Height are the size of the source in pixels.
	Width, Height int

	icon, source         blob.Digest
	iconSize, sourceSize int64
}

// Tag is the strong entity tag of the record: a hash of both digests and of the bits of the cut. The icon follows from the source and the
// cut, but another version of the scaler or the encoder makes another one of them, and the record names it.
func (r Record) Tag() string {
	b := append(r.source.Bytes(), r.icon.Bytes()...)
	for _, v := range []float64{r.Cut.Zoom, r.Cut.X, r.Cut.Y} {
		b = binary.BigEndian.AppendUint64(b, math.Float64bits(v))
	}
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// recordOf puts the two rows of a picture together; the source comes first. Two rows or none are what every writer leaves.
func recordOf(rows []q.AvatarRowsRow) (Record, error) {
	if len(rows) == 0 {
		return Record{}, ErrNotFound
	}
	if len(rows) != 2 || rows[0].Part != "source" || rows[1].Part != "icon" {
		return Record{}, fmt.Errorf("avatar: a picture has %d rows, want its source and its icon", len(rows))
	}
	source, icon := rows[0], rows[1]
	r := Record{
		Cut: Cut{Zoom: icon.Zoom, X: icon.X, Y: icon.Y}, Width: int(source.Width), Height: int(source.Height),
		iconSize: icon.Size, sourceSize: source.Size,
	}
	if copy(r.icon[:], icon.BlobSha256) != len(r.icon) || copy(r.source[:], source.BlobSha256) != len(r.source) {
		return Record{}, errors.New("avatar: a row names no SHA-256")
	}
	r.SHA256 = r.icon.Hex()
	return r, nil
}

// locked reads the picture with both rows locked, the source's first, in the transaction of a change.
func locked(ctx context.Context, qs *q.Queries, k q.AvatarRowsParams) (Record, error) {
	rows, err := qs.AvatarRowsLocked(ctx, q.AvatarRowsLockedParams(k))
	if err != nil {
		return Record{}, err
	}
	plain := make([]q.AvatarRowsRow, len(rows))
	for i, r := range rows {
		plain[i] = q.AvatarRowsRow(r)
	}
	return recordOf(plain)
}

// Record returns the picture of an owner, ErrNotFound when it has none.
func (s *Store) Record(ctx context.Context, o Owner) (Record, error) {
	k, err := o.key()
	if err != nil {
		return Record{}, err
	}
	var rows []q.AvatarRowsRow
	err = s.db.Read(ctx, func(tx q.DBTX) (err error) {
		rows, err = q.New(tx).AvatarRows(ctx, k)
		return err
	})
	if err != nil {
		return Record{}, fmt.Errorf("read the picture of %s %s: %w", o.Kind, o.Name, err)
	}
	return recordOf(rows)
}

// Put makes the picture of o out of an upload and a cut. Process refuses what is not an accepted image before anything is written. An
// upload that yields the picture and the cut the owner already has changes nothing and records nothing.
func (s *Store) Put(ctx context.Context, o Owner, who Who, declared string, body []byte, cut Cut) (Record, error) {
	k, err := o.key()
	if err != nil {
		return Record{}, err
	}
	pic, err := s.proc.Process(ctx, declared, body, cut)
	if err != nil {
		return Record{}, err
	}
	// The estimate of Process is given back with its slot; the source stays in memory until it is spooled.
	release, err := workmem.Charge(ctx, int64(cap(pic.Source)))
	if err != nil {
		return Record{}, err
	}
	source, err := s.spool(ctx, pic.Source, MaxSource)
	pic.Source = nil
	release()
	if err != nil {
		return Record{}, err
	}
	defer func() { _ = source.Close() }()
	icon, err := s.spool(ctx, pic.Icon, MaxUpload)
	if err != nil {
		return Record{}, err
	}
	defer func() { _ = icon.Close() }()

	want := Record{
		SHA256: icon.SHA256.Hex(), Cut: pic.Cut, Width: pic.Width, Height: pic.Height,
		icon: icon.SHA256, source: source.SHA256, iconSize: icon.Size, sourceSize: source.Size,
	}
	_, err = s.blobs.CommitAll(ctx, []*blob.Spooled{source, icon}, func(ctx context.Context, tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		change, err := write(ctx, qs, k, want)
		if err != nil || change == "" {
			return err
		}
		return s.recordSet(ctx, tx, o, who, want, change)
	})
	if err != nil {
		return Record{}, fmt.Errorf("commit the picture of %s %s: %w", o.Kind, o.Name, err)
	}
	return want, nil
}

// spool brings an image into the spool of the blob store.
func (s *Store) spool(ctx context.Context, img []byte, limit int64) (*blob.Spooled, error) {
	sp, err := s.blobs.Ingest(ctx, bytes.NewReader(img), blob.IngestOptions{ContentLength: int64(len(img)), MaxSize: limit})
	if err != nil {
		return nil, fmt.Errorf("spool the picture: %w", err)
	}
	return sp, nil
}

// What a change of a picture changed, the member change of the audit event.
const (
	changePicture = "picture"
	changeCut     = "cut"
)

// write makes want the picture of the owner and returns what that changed, "" when the owner has it already. The rows an owner has are
// locked first, so a change of the cut in another transaction is before or after this one, never between its two rows. An owner without
// a picture has no row to lock: the insert of the source then decides which of two first uploads is first, and the other starts again.
func write(ctx context.Context, qs *q.Queries, k q.AvatarRowsParams, want Record) (string, error) {
	const attempts = 5 // more than one takes an upload and a removal by others in between, every time
	for range attempts {
		have, err := locked(ctx, qs, k)
		if errors.Is(err, ErrNotFound) {
			var done bool
			if done, err = insert(ctx, qs, k, want); err == nil && !done {
				continue
			}
			return changePicture, err
		}
		if err != nil {
			return "", err
		}
		change := ""
		if have.source != want.source {
			change = changePicture
			if err := qs.AvatarSourceUpdate(ctx, q.AvatarSourceUpdateParams{
				BlobSha256: want.source.Bytes(), Size: want.sourceSize, Width: int32(want.Width), Height: int32(want.Height), //nolint:gosec // G115: at most MaxPixels
				UserID: k.UserID, ProjectID: k.ProjectID, RepositoryID: k.RepositoryID,
			}); err != nil {
				return "", err
			}
		}
		if have.icon != want.icon || have.Cut != want.Cut {
			if change == "" {
				change = changeCut
			}
			if err := qs.AvatarIconUpdate(ctx, iconUpdate(k, want)); err != nil {
				return "", err
			}
		}
		return change, nil
	}
	return "", ErrChanged
}

func iconUpdate(k q.AvatarRowsParams, r Record) q.AvatarIconUpdateParams {
	return q.AvatarIconUpdateParams{
		BlobSha256: r.icon.Bytes(), Size: r.iconSize, Zoom: r.Cut.Zoom, X: r.Cut.X, Y: r.Cut.Y,
		UserID: k.UserID, ProjectID: k.ProjectID, RepositoryID: k.RepositoryID,
	}
}

// insert writes the first picture of an owner; false: another request wrote one meanwhile. An owner that was deleted meanwhile is
// ErrNotFound.
func insert(ctx context.Context, qs *q.Queries, k q.AvatarRowsParams, r Record) (bool, error) {
	const foreignKeyViolation = "23503"
	n, err := qs.AvatarSourceInsert(ctx, q.AvatarSourceInsertParams{
		UserID: k.UserID, ProjectID: k.ProjectID, RepositoryID: k.RepositoryID,
		BlobSha256: r.source.Bytes(), Size: r.sourceSize, Width: int32(r.Width), Height: int32(r.Height), //nolint:gosec // G115: at most MaxPixels
	})
	if postgres.IsState(err, foreignKeyViolation) {
		return false, ErrNotFound
	}
	if err != nil || n == 0 {
		return false, err
	}
	err = qs.AvatarIconInsert(ctx, q.AvatarIconInsertParams{
		UserID: k.UserID, ProjectID: k.ProjectID, RepositoryID: k.RepositoryID,
		BlobSha256: r.icon.Bytes(), Size: r.iconSize, Zoom: r.Cut.Zoom, X: r.Cut.X, Y: r.Cut.Y,
	})
	return err == nil, err
}

// Recut cuts the icon of o anew out of the stored source. from is the record the caller read and compared with its If-Match: when the
// picture or its cut is another one by the time the change is written, nothing changes and the answer is ErrChanged. A cut that comes out
// as the present one changes nothing and records nothing.
func (s *Store) Recut(ctx context.Context, o Owner, who Who, from Record, cut Cut) (Record, error) {
	k, err := o.key()
	if err != nil {
		return Record{}, err
	}
	if len(cut.Refused()) > 0 {
		return Record{}, ErrCut
	}
	if _, made := cut.Place(from.Width, from.Height); made == from.Cut {
		return from, nil
	}
	source, release, err := s.read(ctx, from.source, from.sourceSize, MaxSource, true)
	if err != nil {
		return Record{}, err
	}
	icon, made, err := s.proc.Recut(ctx, source, cut)
	release()
	if err != nil {
		return Record{}, storedErr(err)
	}
	sp, err := s.spool(ctx, icon, MaxUpload)
	if err != nil {
		return Record{}, err
	}
	defer func() { _ = sp.Close() }()
	want := from
	want.SHA256, want.icon, want.iconSize, want.Cut = sp.SHA256.Hex(), sp.SHA256, sp.Size, made
	_, err = s.blobs.CommitAll(ctx, []*blob.Spooled{sp}, func(ctx context.Context, tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		have, err := locked(ctx, qs, k)
		if errors.Is(err, ErrNotFound) || err == nil && have.Tag() != from.Tag() {
			return ErrChanged
		}
		if err != nil {
			return err
		}
		if err := qs.AvatarIconUpdate(ctx, iconUpdate(k, want)); err != nil {
			return err
		}
		return s.recordSet(ctx, tx, o, who, want, changeCut)
	})
	if err != nil {
		return Record{}, fmt.Errorf("commit the cut of %s %s: %w", o.Kind, o.Name, err)
	}
	return want, nil
}

// storedErr is the error of cutting a stored source: a source this server wrote and checked by its digest is no upload to refuse. A decode
// that ran out of time is a replica without CPU to spare, and one that does not decode an object that is not what was stored.
func storedErr(err error) error {
	switch {
	case errors.Is(err, ErrComplex):
		return fmt.Errorf("%w: the stored picture: %w", ErrBusy, err)
	case errors.Is(err, ErrCorrupt), errors.Is(err, ErrDimensions):
		return fmt.Errorf("the stored picture: %w: %s", blob.ErrCorrupt, err.Error())
	}
	return err
}

// Remove deletes the picture of o and reports whether there was one. The blobs are queued for collection by the trigger of the table, and
// collected once no row references them (R-STOR-024).
func (s *Store) Remove(ctx context.Context, o Owner, who Who) (bool, error) {
	k, err := o.key()
	if err != nil {
		return false, err
	}
	var removed bool
	err = s.db.InTx(ctx, func(tx meta.Tx) error {
		removed = false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		have, err := locked(ctx, qs, k)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err == nil {
			err = qs.AvatarDelete(ctx, q.AvatarDeleteParams(k))
		}
		if err != nil {
			return err
		}
		removed = true
		details := map[string]any{"sha256": have.SHA256}
		if o.Kind != KindUser {
			details["size"] = have.iconSize
		}
		_, event := o.Kind.events()
		return s.record(ctx, tx, event, o, who, details)
	})
	if err != nil {
		return false, fmt.Errorf("remove the picture of %s %s: %w", o.Kind, o.Name, err)
	}
	return removed, nil
}

// events are the audit events of a picture that is set and removed, by the kind of its owner (R-OPS-016).
func (k Kind) events() (set, removed string) {
	switch k {
	case KindProject:
		return audit.EventProjectAvatarSet, audit.EventProjectAvatarRemoved
	case KindRepository:
		return audit.EventRepositoryAvatarSet, audit.EventRepositoryAvatarRemoved
	}
	return audit.EventUserAvatarSet, audit.EventUserAvatarRemoved
}

func (s *Store) recordSet(ctx context.Context, tx meta.Tx, o Owner, who Who, r Record, change string) error {
	event, _ := o.Kind.events()
	return s.record(ctx, tx, event, o, who, map[string]any{"sha256": r.SHA256, "size": r.iconSize, "change": change})
}

// record writes the audit event of a change in its transaction. It names the icon by its digest and holds no image bytes.
func (s *Store) record(ctx context.Context, tx meta.Tx, event string, o Owner, who Who, details map[string]any) error {
	switch o.Kind {
	case KindUser:
		details["source"] = who.via()
	case KindProject:
		details["project"], details["projectId"] = o.Project, o.ID
	case KindRepository:
		details["project"] = o.Project
	}
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return s.rec.RecordTx(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: who.Actor, Source: who.Source,
		Subject: audit.Subject{Kind: string(o.Kind), ID: o.ID, Name: o.Name}, Project: o.Project, Details: b,
	})
}

// HasIcon reports whether the image whose SHA-256 is hexDigest is the icon of o (ErrNotFound if not). An owner of the kind user without
// an ID stands for whichever user has it: the address of a user's image names none. It reads one row and not the blob, so a conditional
// request that matches is answered without the object store.
func (s *Store) HasIcon(ctx context.Context, o Owner, hexDigest string) error {
	_, _, err := s.lookup(ctx, o, hexDigest)
	return err
}

func (s *Store) lookup(ctx context.Context, o Owner, hexDigest string) (blob.Digest, int64, error) {
	d, ok := blob.ParseDigest(hexDigest)
	if !ok {
		return d, 0, ErrNotFound
	}
	var k q.AvatarRowsParams
	anyUser := o.Kind == KindUser && o.ID == ""
	if !anyUser {
		var err error
		if k, err = o.key(); err != nil {
			return d, 0, err
		}
	}
	var sizes []int64
	err := s.db.Read(ctx, func(tx q.DBTX) (err error) {
		if anyUser {
			sizes, err = q.New(tx).AvatarIconOfAnyUser(ctx, d.Bytes())
			return err
		}
		sizes, err = q.New(tx).AvatarIconOfOwner(ctx, q.AvatarIconOfOwnerParams{
			BlobSha256: d.Bytes(), UserID: k.UserID, ProjectID: k.ProjectID, RepositoryID: k.RepositoryID,
		})
		return err
	})
	if err != nil {
		return d, 0, fmt.Errorf("look up the picture: %w", err)
	}
	if len(sizes) == 0 {
		return d, 0, ErrNotFound
	}
	return d, sizes[0], nil
}

// OpenIcon returns the icon of o when its SHA-256 is hexDigest, by the rule of HasIcon: the routes are no way to read any other blob.
func (s *Store) OpenIcon(ctx context.Context, o Owner, hexDigest string) ([]byte, error) {
	d, size, err := s.lookup(ctx, o, hexDigest)
	if err != nil {
		return nil, err
	}
	data, _, err := s.read(ctx, d, size, MaxUpload, false)
	return data, err
}

// OpenSource returns the whole stored picture of o and its hex SHA-256. It is charged with its size to the memory guard until the caller,
// which has sent it by then, calls release.
func (s *Store) OpenSource(ctx context.Context, o Owner) (data []byte, hexDigest string, release func(), err error) {
	r, err := s.Record(ctx, o)
	if err != nil {
		return nil, "", nil, err
	}
	data, release, err = s.read(ctx, r.source, r.sourceSize, MaxSource, true)
	return data, r.source.Hex(), release, err
}

// read returns the bytes of a blob a row names, at most limit. They are read through the verifying path of the blob store and compared
// with the digest once more, so an object changed in the bucket is never served.
func (s *Store) read(ctx context.Context, d blob.Digest, size, limit int64, charge bool) (data []byte, release func(), err error) {
	if size <= 0 || size > limit {
		return nil, nil, fmt.Errorf("picture %s: the row names %d bytes", d.Hex(), size)
	}
	release = func() {}
	if charge {
		if release, err = workmem.Charge(ctx, size); err != nil {
			return nil, nil, err
		}
		defer func() {
			if err != nil {
				release()
			}
		}()
	}
	body, err := s.blobs.Open(ctx, d, size, blob.OpenOptions{Verify: true})
	if err != nil {
		return nil, nil, fmt.Errorf("open the picture: %w", err)
	}
	defer func() { _ = body.Close() }()
	data = make([]byte, size)
	if _, err := io.ReadFull(body, data); err != nil {
		return nil, nil, fmt.Errorf("read the picture: %w", err)
	}
	if sha256.Sum256(data) != d {
		return nil, nil, fmt.Errorf("read the picture: %w: the bytes are not the row's", blob.ErrCorrupt)
	}
	return data, release, nil
}

// RepositoryIcons returns the hex digests of the icons of a page of repositories, by repository ID, in one statement.
func (s *Store) RepositoryIcons(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	nums := make([]int64, len(ids))
	for i, id := range ids {
		k, err := Owner{Kind: KindRepository, ID: id, Name: id}.key()
		if err != nil {
			return nil, err
		}
		nums[i] = k.RepositoryID.Int64
	}
	out := map[string]string{}
	err := s.db.Read(ctx, func(tx q.DBTX) error {
		rows, err := q.New(tx).AvatarDigestsOfRepositories(ctx, nums)
		for _, r := range rows {
			out[strconv.FormatInt(r.RepositoryID, 10)] = hex.EncodeToString(r.BlobSha256)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the icons of the repositories: %w", err)
	}
	return out, nil
}

// queries returns the sqlc queries on the transaction behind tx.
func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("avatar: the transaction is not one of internal/meta/postgres")
	}
	return q.New(ptx), nil
}
