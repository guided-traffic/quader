// Package sets is the administrator's property sets (storage.md R-STOR-021): named lists of property definitions, assigned to
// repositories, which the UI offers while someone annotates an item of such a repository. The server does not enforce them: an
// item's properties follow the rules of R-STOR-020 whatever the sets say. An instance administrator defines and assigns a set
// (repositories:write-config); the holder of `manage` on a repository chooses which sets that repository has; whoever reads the
// repository reads its sets, which the editor needs.
package sets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/properties"
)

// The bounds of a set (constants, sized for an enterprise's sets: a definition list that fills a screen many times over, a choice
// longer than anyone scrolls).
const (
	// MaxDefinitions is the most properties one set defines.
	MaxDefinitions = 200
	// MaxAllowedValues is the most allowed values of one definition.
	MaxAllowedValues = 1000
	// MaxDescription is the longest description, in characters.
	MaxDescription = 1024
	// MaxRepositories is the most repositories one write assigns a set to, and the most sets one repository takes.
	MaxRepositories = 1000
)

// The value types of a definition: how the editor offers the property.
const (
	// TypeAny is a free value.
	TypeAny = "any"
	// TypeSingle is one of the allowed values.
	TypeSingle = "single"
	// TypeMulti is several of the allowed values.
	TypeMulti = "multi"
)

// pgRestrictViolation is what PostgreSQL raises for a set an assignment still names (ON DELETE RESTRICT, 00216_property_sets.sql).
const pgRestrictViolation = "23001"

var nameRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Definition is one property of a set.
type Definition struct {
	Property  string   `json:"property"`
	ValueType string   `json:"valueType"`
	Default   *string  `json:"defaultValue"`
	Allowed   []string `json:"allowedValues"`
}

// Set is a property set.
type Set struct {
	Name        string
	Description string
	Properties  []Definition
	// Repositories are the qualified names (<projectKey>/<repoKey>) of the repositories the set is assigned to, in byte order.
	Repositories []string
	Revision     int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Database is what the service reads and writes; *postgres.DB implements it.
type Database interface {
	meta.Runner
	Read(ctx context.Context, fn func(q.DBTX) error) error
}

// Options configure [New].
type Options struct {
	DB    Database
	Audit audit.Recorder
	// Reserved returns the namespaces no client writes; a set defines no property there. nil reserves quader. alone.
	Reserved func() properties.Reserved
	Log      *slog.Logger
}

// Service is the property sets' service.
type Service struct{ o Options }

// New creates the service.
func New(o Options) *Service {
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Reserved == nil {
		o.Reserved = func() properties.Reserved { return properties.Reserved{} }
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{o: o}
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errors.New("sets: not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}

// List returns every set, by name.
func (s *Service) List(ctx context.Context) ([]Set, error) { return s.list(ctx, "", 0) }

// ForRepository returns the sets assigned to a repository, by name.
func (s *Service) ForRepository(ctx context.Context, repoID int64) ([]Set, error) {
	if repoID == 0 {
		return []Set{}, nil
	}
	return s.list(ctx, "", repoID)
}

// Get returns one set, or the 404 of a name no set has.
func (s *Service) Get(ctx context.Context, name string) (Set, error) {
	out, err := s.list(ctx, name, 0)
	if err != nil {
		return Set{}, err
	}
	if len(out) == 0 || name == "" {
		return Set{}, notFound(name)
	}
	return out[0], nil
}

func (s *Service) list(ctx context.Context, name string, repoID int64) ([]Set, error) {
	var out []Set
	err := s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		out, err = listOn(ctx, q.New(db), name, repoID)
		return err
	})
	return out, err
}

func listOn(ctx context.Context, qs *q.Queries, name string, repoID int64) ([]Set, error) {
	out := []Set{}
	err := func() error {
		rows, err := qs.ListPropertySets(ctx, q.ListPropertySetsParams{Name: name, RepoID: repoID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			set := Set{
				Name: r.Name, Description: r.Description, Revision: r.Revision, Repositories: r.Repositories,
				CreatedAt: r.CreatedAt.Time.UTC(), UpdatedAt: r.UpdatedAt.Time.UTC(),
			}
			if err := json.Unmarshal(r.Entries, &set.Properties); err != nil {
				return err
			}
			for i := range set.Properties {
				if set.Properties[i].Allowed == nil {
					set.Properties[i].Allowed = []string{}
				}
			}
			if set.Repositories == nil {
				set.Repositories = []string{}
			}
			out = append(out, set)
		}
		return nil
	}()
	return out, err
}

// Create stores a new set, with the repositories it names. A name a set has is the 409 already_exists.
func (s *Service) Create(ctx context.Context, actor audit.Actor, in Set) (Set, error) {
	var out Set
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) (err error) {
		out, err = s.CreateTx(ctx, tx, actor, in)
		return err
	})
	return out, err
}

// CreateTx is [Service.Create] in the caller's transaction (the idempotent create of R-API-014); the set it returns is read in
// that transaction.
func (s *Service) CreateTx(ctx context.Context, tx meta.Tx, actor audit.Actor, in Set) (Set, error) {
	if err := s.validate(in, true); err != nil {
		return Set{}, err
	}
	qs, err := queries(tx)
	if err != nil {
		return Set{}, err
	}
	err = func() error {
		n, err := qs.InsertPropertySet(ctx, q.InsertPropertySetParams{Name: in.Name, Description: in.Description, Actor: actor.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.E(errs.Conflict, errs.CodeAlreadyExists, fmt.Sprintf("A property set named %q exists; choose another name or change that set.", in.Name))
		}
		if err := writeEntries(ctx, qs, in.Name, in.Properties); err != nil {
			return err
		}
		if err := s.record(ctx, tx, actor, audit.EventPropertySetCreated, map[string]any{"name": in.Name}); err != nil {
			return err
		}
		return s.assignSet(ctx, tx, qs, actor, in.Name, in.Repositories)
	}()
	if err != nil {
		return Set{}, err
	}
	created, err := listOn(ctx, qs, in.Name, 0)
	if err != nil {
		return Set{}, err
	}
	if len(created) == 0 {
		return Set{}, notFound(in.Name)
	}
	return created[0], nil
}

// Replace replaces a set's description, definitions and repositories when its revision matches (the 412 of a stale one).
func (s *Service) Replace(ctx context.Context, actor audit.Actor, name string, revision int64, in Set) (Set, error) {
	in.Name = name
	if err := s.validate(in, false); err != nil {
		return Set{}, err
	}
	cur, err := s.Get(ctx, name)
	if err != nil {
		return Set{}, err
	}
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err := qs.UpdatePropertySet(ctx, q.UpdatePropertySetParams{Name: name, Description: in.Description, Actor: actor.ID, Revision: revision})
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The property set", cur.Revision)
		}
		if err := writeEntries(ctx, qs, name, in.Properties); err != nil {
			return err
		}
		if err := s.record(ctx, tx, actor, audit.EventPropertySetUpdated, map[string]any{"name": name}); err != nil {
			return err
		}
		return s.assignSet(ctx, tx, qs, actor, name, in.Repositories)
	})
	if err != nil {
		return Set{}, err
	}
	return s.Get(ctx, name)
}

// Delete removes a set when its revision matches. A set assigned to a repository is the 409 property_set_in_use, which names them.
func (s *Service) Delete(ctx context.Context, actor audit.Actor, name string, revision int64) error {
	cur, err := s.Get(ctx, name)
	if err != nil {
		return err
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if _, err := lockSets(ctx, qs, []string{name}); err != nil {
			return err
		}
		repos, err := qs.PropertySetRepositories(ctx, name)
		if err != nil {
			return err
		}
		if len(repos) > 0 {
			return inUse(name, repos)
		}
		if err := qs.DeletePropertySetEntries(ctx, name); err != nil {
			return err
		}
		n, err := qs.DeletePropertySet(ctx, q.DeletePropertySetParams{Name: name, Revision: revision})
		// The lock on the set's row keeps a new assignment out until this transaction ends; the reference behind it is the backstop.
		if postgres.IsState(err, pgRestrictViolation) {
			return inUse(name, nil)
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return errs.Stale("The property set", cur.Revision)
		}
		return s.record(ctx, tx, actor, audit.EventPropertySetDeleted, map[string]any{"name": name})
	})
}

// lockSets locks the sets of names that exist, for the change of their revision.
func lockSets(ctx context.Context, qs *q.Queries, names []string) ([]string, error) {
	return postgres.TakeRows(ctx, postgres.ChangeWait(postgres.WaitedForPropertySet, "A property set or the repositories it is assigned to are being changed"),
		func() ([]string, error) { return qs.PropertySetNamesLocked(ctx, names) })
}

// AssignRepository replaces the sets a repository has (the repository's settings, `manage` on it): each set it adds or removes
// takes a new revision and records property_set.repositories_changed. A name no set has is a 422.
func (s *Service) AssignRepository(ctx context.Context, actor audit.Actor, repoID int64, repoName string, names []string) ([]Set, error) {
	names = uniqueSorted(names)
	if len(names) > MaxRepositories {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "Too many property sets.", errs.WithFields(errs.AtMost("/sets", MaxRepositories, errs.UnitEntries)))
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		have, err := qs.RepositoryPropertySets(ctx, repoID)
		if err != nil {
			return err
		}
		found, err := lockSets(ctx, qs, slices.Concat(names, have))
		if err != nil {
			return err
		}
		var fields []errs.FieldError
		for i, n := range names {
			if !slices.Contains(found, n) {
				fields = append(fields, errs.InvalidValue("/sets/"+strconv.Itoa(i), errs.ReasonUnknown, fmt.Sprintf("no property set is named %q", n)))
			}
		}
		if len(fields) > 0 {
			return errs.E(errs.Invalid, errs.CodeValidation, "A property set the request names does not exist.", errs.WithFields(fields...))
		}
		added, removed := diff(have, names)
		if len(added) == 0 && len(removed) == 0 {
			return nil
		}
		if err := qs.DeleteRepositoryPropertySets(ctx, repoID); err != nil {
			return err
		}
		if err := qs.InsertRepositoryPropertySets(ctx, q.InsertRepositoryPropertySetsParams{Names: names, RepoID: repoID}); err != nil {
			return err
		}
		if err := qs.RaisePropertySetRevisions(ctx, q.RaisePropertySetRevisionsParams{Names: slices.Concat(added, removed), Actor: actor.ID}); err != nil {
			return err
		}
		for _, n := range added {
			if err := s.repositoriesChanged(ctx, tx, actor, n, []string{repoName}, nil); err != nil {
				return err
			}
		}
		for _, n := range removed {
			if err := s.repositoriesChanged(ctx, tx, actor, n, nil, []string{repoName}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.ForRepository(ctx, repoID)
}

// assignSet replaces the repositories of a set by qualified names; a name no active repository has, and a virtual repository, are a
// 422 with one entry per offender.
func (s *Service) assignSet(ctx context.Context, tx meta.Tx, qs *q.Queries, actor audit.Actor, name string, repos []string) error {
	repos = uniqueSorted(repos)
	rows, err := qs.RepositoryIDsByQualifiedName(ctx, repos)
	if err != nil {
		return err
	}
	ids := map[string]int64{}
	var fields []errs.FieldError
	for _, r := range rows {
		ids[r.Repository] = r.ID
		if r.Class == "virtual" {
			fields = append(fields, errs.InvalidValue("/repositories", errs.ReasonVirtual,
				r.Repository+" is a virtual repository, whose properties are read only; assign the set to its members"))
		}
	}
	for i, n := range repos {
		if _, ok := ids[n]; !ok {
			fields = append(fields, errs.InvalidValue("/repositories/"+strconv.Itoa(i), errs.ReasonUnknown,
				"no repository is named "+strconv.Quote(n)+" (<projectKey>/<repoKey>)"))
		}
	}
	if len(fields) > 0 {
		return errs.E(errs.Invalid, errs.CodeValidation, "A repository the set names cannot take it.", errs.WithFields(fields...))
	}
	have, err := qs.PropertySetRepositories(ctx, name)
	if err != nil {
		return err
	}
	added, removed := diff(have, repos)
	if len(added) == 0 && len(removed) == 0 {
		return nil
	}
	if err := qs.DeletePropertySetRepositories(ctx, name); err != nil {
		return err
	}
	list := make([]int64, 0, len(repos))
	for _, n := range repos {
		list = append(list, ids[n])
	}
	if err := qs.InsertPropertySetRepositories(ctx, q.InsertPropertySetRepositoriesParams{Name: name, RepoIds: list}); err != nil {
		return err
	}
	return s.repositoriesChanged(ctx, tx, actor, name, added, removed)
}

func (s *Service) repositoriesChanged(ctx context.Context, tx meta.Tx, actor audit.Actor, name string, added, removed []string) error {
	if added == nil {
		added = []string{}
	}
	if removed == nil {
		removed = []string{}
	}
	return s.record(ctx, tx, actor, audit.EventPropertySetRepositoriesChanged, map[string]any{"name": name, "added": added, "removed": removed})
}

func (s *Service) record(ctx context.Context, tx meta.Tx, actor audit.Actor, event string, data map[string]any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.o.Audit.RecordTx(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: actor, Subject: audit.Subject{Kind: "property_set", Name: data["name"].(string)}, Details: raw,
	})
}

func writeEntries(ctx context.Context, qs *q.Queries, name string, defs []Definition) error {
	if err := qs.DeletePropertySetEntries(ctx, name); err != nil {
		return err
	}
	if len(defs) == 0 {
		return nil
	}
	raw, err := json.Marshal(defs)
	if err != nil {
		return err
	}
	return qs.InsertPropertySetEntries(ctx, q.InsertPropertySetEntriesParams{Name: name, Entries: string(raw)})
}

// validate holds a set to its rules, with one entry per offender: the name (on a create), the description, each definition (a
// valid key outside the reserved namespaces, once per set; a known value type; allowed values for single and multi only, each a
// valid value without a bidirectional control, once; a default that is a valid value and, where there is a choice, one of it), and the
// bounds.
func (s *Service) validate(in Set, create bool) error {
	var fields []errs.FieldError
	put := func(f errs.FieldError) { fields = append(fields, f) }
	if create && !nameRE.MatchString(in.Name) {
		put(errs.InvalidValue("/name", errs.ReasonName, "is 1 to 64 letters, digits, dots, hyphens and underscores"))
	}
	if utf8.RuneCountInString(in.Description) > MaxDescription {
		put(errs.AtMost("/description", MaxDescription, errs.UnitCharacters))
	}
	if len(in.Properties) > MaxDefinitions {
		put(errs.AtMost("/properties", MaxDefinitions, errs.UnitEntries))
	}
	if len(in.Repositories) > MaxRepositories {
		put(errs.AtMost("/repositories", MaxRepositories, errs.UnitEntries).Saying("a set is assigned to at most " + strconv.Itoa(MaxRepositories) + " repositories in one write"))
	}
	reserved := s.o.Reserved()
	seen := map[string]bool{}
	for i, d := range in.Properties {
		ptr := "/properties/" + strconv.Itoa(i)
		switch why := properties.CheckKey(d.Property); {
		case why != "":
			put(errs.InvalidValue(ptr+"/property", errs.ReasonKey, "the key "+why))
		case seen[d.Property]:
			put(errs.Duplicate(ptr+"/property", "the set defines "+strconv.Quote(d.Property)+" twice"))
		default:
			if _, owner, ok := reserved.Owner(d.Property); ok {
				put(errs.InvalidValue(ptr+"/property", errs.ReasonReserved, "the key is below a namespace "+owner+" writes; no client sets it"))
			}
		}
		seen[d.Property] = true
		switch d.ValueType {
		case TypeAny:
			if len(d.Allowed) > 0 {
				put(errs.InvalidValue(ptr+"/allowedValues", errs.ReasonNotForKind, "a property of type any takes no allowed values; choose single or multi"))
			}
		case TypeSingle, TypeMulti:
			if len(d.Allowed) == 0 {
				put(errs.Required(ptr+"/allowedValues", "a property of type "+d.ValueType+" offers at least one allowed value"))
			}
		default:
			put(errs.NotOneOf(ptr+"/valueType", TypeAny, TypeSingle, TypeMulti))
		}
		if len(d.Allowed) > MaxAllowedValues {
			put(errs.AtMost(ptr+"/allowedValues", MaxAllowedValues, errs.UnitEntries))
		}
		vals := map[string]bool{}
		for j, v := range d.Allowed {
			if f, bad := properties.ValueField(ptr+"/allowedValues/"+strconv.Itoa(j), v); bad {
				put(f)
			} else if bidi.Contains(v) {
				// A browser draws a choice as plain text, where no mark can show the control as it does in a value (Q-STOR-80000).
				put(errs.InvalidValue(ptr+"/allowedValues/"+strconv.Itoa(j), errs.ReasonPlainText, "the value holds an invisible character that changes the direction of the text"))
			} else if vals[v] {
				put(errs.Duplicate(ptr+"/allowedValues/"+strconv.Itoa(j), "the value "+strconv.Quote(v)+" is allowed twice"))
			}
			vals[v] = true
		}
		if d.Default != nil {
			if f, bad := properties.ValueField(ptr+"/defaultValue", *d.Default); bad {
				put(f)
			} else if len(d.Allowed) > 0 && !vals[*d.Default] {
				put(errs.NotOneOf(ptr+"/defaultValue", d.Allowed...))
			}
		}
	}
	if len(fields) > 0 {
		return errs.E(errs.Invalid, errs.CodeValidation, "The property set breaks one or more rules.", errs.WithFields(fields...))
	}
	return nil
}

func notFound(name string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("No property set is named %q.", name))
}

func inUse(name string, repos []string) error {
	return errs.E(errs.Conflict, errs.CodePropertySetInUse,
		fmt.Sprintf("The property set %q is assigned to %d repositories; remove it from them first.", name, len(repos)),
		errs.WithExtension("repositories", repos))
}

func uniqueSorted(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return slices.Compact(out)
}

// diff returns the names of want that have lacks and those of have that want lacks.
func diff(have, want []string) (added, removed []string) {
	for _, w := range want {
		if !slices.Contains(have, w) {
			added = append(added, w)
		}
	}
	for _, h := range have {
		if !slices.Contains(want, h) {
			removed = append(removed, h)
		}
	}
	return added, removed
}
