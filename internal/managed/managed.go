// Package managed is the marker of what a provisioning pipeline writes (terraform-provider.md R-TFP-013, Q-TFP-11, Q-TFP-29):
// an object a pipeline's Terraform run creates or updates is marked with the pipeline and the time of the write, the screens say
// that the pipeline's next run undoes a change made there, and the acts that restrict such an object name the pipeline in their
// confirmation (Q-TFP-12). The marker locks nothing and grants nothing: no write is refused because of it and no decision of
// authorization reads it.
//
// Who marks is decided once, at the edge, by [WriterOf]: a request that carries the provider's header [Header] with the value
// [HeaderTerraform] and authenticates with the CI token of a provisioning choice (ci-federation.md R-CI-040). The edge puts the
// [Writer] into the request's context ([WithWriter]); the writers (projects, their members, repositories, policies, CI mappings,
// the installation's theme) call [MarkTx] in the transaction of each create and update, which does nothing for a context without a
// writer. The marker goes with its object and with its writer's principal through the cascading keys of the table managed_marker
// (migrations 00231 and 00394), so no delete path names it.
package managed

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Header is the request header the Terraform provider sends on every request (R-TFP-013); HeaderTerraform is its value. The answer to a
// request whose writes mark carries the same header with the reference of the writer (Q-TFP-7800).
const (
	Header          = "Quader-Managed-By"
	HeaderTerraform = "terraform"
)

// Kind is the kind of a marked object.
type Kind string

// The kinds a pipeline marks: the provider's resources (R-TFP-005 to R-TFP-009, api-and-ui.md R-UI-294).
const (
	KindProject    Kind = "project"
	KindMember     Kind = "member"
	KindRepository Kind = "repository"
	KindPolicy     Kind = "policy"
	KindCIMapping  Kind = "ci_mapping"
	KindTheme      Kind = "theme"
)

// Object names one marked object by its kind and its stored identity: the project's, repository's, policy's or mapping's ID, a
// member's "<project ID>/<principal ID>", "" for the installation's one theme. It is comparable, so a read's answer is keyed by it.
type Object struct {
	Kind Kind
	Key  string
}

// Project is the project with the ID.
func Project(id string) Object { return Object{Kind: KindProject, Key: id} }

// Member is the member principalID of the project projectID.
func Member(projectID, principalID string) Object {
	return Object{Kind: KindMember, Key: projectID + "/" + principalID}
}

// Repository is the repository with the ID, its decimal form.
func Repository(id string) Object { return Object{Kind: KindRepository, Key: id} }

// Policy is the policy with the ID.
func Policy(id string) Object { return Object{Kind: KindPolicy, Key: id} }

// CIMapping is the CI mapping with the ID.
func CIMapping(id string) Object { return Object{Kind: KindCIMapping, Key: id} }

// Theme is the installation's theme.
func Theme() Object { return Object{Kind: KindTheme} }

// Writer is who marks the writes of a request: the principal of the provisioning choice whose token the request carries.
type Writer struct {
	PrincipalID string
}

// WriterOf decides whether a request's writes mark (Q-TFP-29): header is the value of [Header], principalID the request's
// principal and provisioning whether it authenticated with a provisioning choice's token whose scope asks for admin. Only the
// pair marks: the header of any other caller is a claim nothing checks, and a provisioning token without the header is a script of
// the pipeline, not the code its next run applies again.
func WriterOf(header, principalID string, provisioning bool) (Writer, bool) {
	if header != HeaderTerraform || !provisioning || principalID == "" {
		return Writer{}, false
	}
	return Writer{PrincipalID: principalID}, true
}

type writerKey struct{}

// WithWriter returns ctx carrying the writer whose writes mark.
func WithWriter(ctx context.Context, w Writer) context.Context {
	return context.WithValue(ctx, writerKey{}, w)
}

// WriterFrom returns the writer of ctx; ok is false for a context whose writes do not mark.
func WriterFrom(ctx context.Context) (Writer, bool) {
	w, ok := ctx.Value(writerKey{}).(Writer)
	return w, ok && w.PrincipalID != ""
}

// MarkTx marks the object with the writer of ctx, in the transaction of the write qs is bound to; nothing for a context without a
// writer. The marker's time is the transaction's.
func MarkTx(ctx context.Context, qs *q.Queries, o Object) error {
	w, ok := WriterFrom(ctx)
	if !ok {
		return nil
	}
	switch o.Kind {
	case KindProject:
		return qs.ManagedMarkProject(ctx, q.ManagedMarkProjectParams{ProjectID: o.Key, WriterID: w.PrincipalID})
	case KindMember:
		project, principal, found := strings.Cut(o.Key, "/")
		if !found {
			return errors.New("managed: a member's key is <project ID>/<principal ID>")
		}
		return qs.ManagedMarkMember(ctx, q.ManagedMarkMemberParams{ProjectID: project, PrincipalID: principal, WriterID: w.PrincipalID})
	case KindRepository:
		id, err := strconv.ParseInt(o.Key, 10, 64)
		if err != nil {
			return errors.New("managed: a repository's key is its ID")
		}
		return qs.ManagedMarkRepository(ctx, q.ManagedMarkRepositoryParams{RepositoryID: id, WriterID: w.PrincipalID})
	case KindPolicy:
		return qs.ManagedMarkPolicy(ctx, q.ManagedMarkPolicyParams{PolicyID: o.Key, WriterID: w.PrincipalID})
	case KindCIMapping:
		return qs.ManagedMarkCiMapping(ctx, q.ManagedMarkCiMappingParams{CiMappingID: o.Key, WriterID: w.PrincipalID})
	case KindTheme:
		return qs.ManagedMarkTheme(ctx, w.PrincipalID)
	}
	return errors.New("managed: an object of an unknown kind")
}

// Marker is what a read answers of a marked object: the reference of the principal that wrote it last ("ci:<issuer>/provisioning:
// <name>") and the time of that write.
type Marker struct {
	Principal string    `json:"principal"`
	LastWrite time.Time `json:"lastWrite"`
}

// Database reads on the request pool (*postgres.DB).
type Database interface {
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Reader reads the markers of the objects a read answers.
type Reader struct{ db Database }

// NewReader returns the reader over the database.
func NewReader(db Database) *Reader { return &Reader{db: db} }

// Of returns the markers of the projects, repositories, policies and CI mappings named and of the theme, keyed by object; an unmarked
// object has no entry. A member's marker is read with [Reader.Members].
func (r *Reader) Of(ctx context.Context, objs ...Object) (map[Object]Marker, error) {
	p := q.ManagedMarkersParams{Projects: []string{}, Repositories: []int64{}, Policies: []string{}, CiMappings: []string{}}
	for _, o := range objs {
		switch o.Kind {
		case KindProject:
			p.Projects = append(p.Projects, o.Key)
		case KindRepository:
			id, err := strconv.ParseInt(o.Key, 10, 64)
			if err != nil {
				return nil, errors.New("managed: a repository's key is its ID")
			}
			p.Repositories = append(p.Repositories, id)
		case KindPolicy:
			p.Policies = append(p.Policies, o.Key)
		case KindCIMapping:
			p.CiMappings = append(p.CiMappings, o.Key)
		case KindTheme:
			p.Theme = true
		default:
			return nil, errors.New("managed: Of reads no member: Members does")
		}
	}
	out := map[Object]Marker{}
	if len(objs) == 0 {
		return out, nil
	}
	err := r.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).ManagedMarkers(ctx, p)
		if err != nil {
			return err
		}
		for _, row := range rows {
			out[Object{Kind: Kind(row.Kind), Key: row.ObjectKey}] = markerOf(row.WriterKind, row.WriterName, row.WrittenUs)
		}
		return nil
	})
	return out, err
}

// One returns the marker of one object, nil for an unmarked one.
func (r *Reader) One(ctx context.Context, o Object) (*Marker, error) {
	ms, err := r.Of(ctx, o)
	if err != nil {
		return nil, err
	}
	if m, ok := ms[o]; ok {
		return &m, nil
	}
	return nil, nil
}

// Members returns the markers of the members of the project with the key, by the member's principal ID.
func (r *Reader) Members(ctx context.Context, projectKey string) (map[string]Marker, error) {
	out := map[string]Marker{}
	err := r.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).ManagedMemberMarkers(ctx, projectKey)
		if err != nil {
			return err
		}
		for _, row := range rows {
			out[row.PrincipalID] = markerOf(row.WriterKind, row.WriterName, row.WrittenUs)
		}
		return nil
	})
	return out, err
}

func markerOf(kind, name string, us int64) Marker {
	return Marker{Principal: Ref(kind, name), LastWrite: time.UnixMicro(us).UTC()}
}

// Ref is the principal reference of a principal-table row (R-AUTHZ-002): "ci:<name>" for a CI mapping, "sa:<name>" for a service
// account, "<kind>:<name>" for the others.
func Ref(kind, name string) string {
	switch kind {
	case "service_account":
		return "sa:" + name
	case "ci_mapping":
		return "ci:" + name
	}
	return kind + ":" + name
}

// OneTx returns the marker of one object as the transaction tx sees it, nil for an unmarked one: the answer of a create, which is
// built before the create commits.
func OneTx(ctx context.Context, tx meta.Tx, o Object) (*Marker, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("managed: the transaction does not come from the PostgreSQL store")
	}
	return (&Reader{db: txReader{db: ptx}}).One(ctx, o)
}

// txReader reads on a transaction.
type txReader struct{ db q.DBTX }

func (t txReader) Read(_ context.Context, fn func(q.DBTX) error) error { return fn(t.db) }
