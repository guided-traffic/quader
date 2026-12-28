package v1

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/properties/sets"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The properties of files and folders (storage.md R-STOR-020, api-and-ui.md R-API-026) and the property sets (R-STOR-021). The
// operations on an item's properties declare `read` on the path, which the shared step decides before the handler runs; the files
// service decides `annotate` for a write, so that a caller who reads a virtual repository is told 405 rather than 403. The sets'
// operations declare repositories:read-config and repositories:write-config; a repository's own sets `read` and `manage` on it.

// itemPropertiesPath validates the path of a properties operation: a file or folder, never the root.
func itemPropertiesPath(p string) (string, error) {
	if p == "" {
		return "", errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root has no properties; name a file or a folder.")
	}
	return CheckItemPath(p, PathOptions{})
}

// GetItemProperties implements GET …/repositories/{repoKey}/properties (R-STOR-020).
func (s *Server) GetItemProperties(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetItemPropertiesParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPropertiesPath(params.Path)
	}
	var keys []string
	if err == nil && params.Keys != nil {
		keys, err = properties.ParseKeys(*params.Keys)
	}
	var view files.PropertiesView
	if err == nil {
		var c files.Caller
		if c, err = s.filesCaller(r, repoKey); err == nil {
			view, err = svc.Properties(r.Context(), c, repoKey, path, keys)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.ItemProperties{
		Path: view.Path, Properties: map[string][]string(view.Properties), ReservedPrefixes: view.Reserved,
		FileKeys: catalog.Default().FileProperties(),
	}
	if out.Properties == nil {
		out.Properties = map[string][]string{}
	}
	if view.ResolvedFrom != "" {
		from := view.ResolvedFrom
		out.ResolvedFrom = &from
	}
	writeJSON(w, r, http.StatusOK, out)
}

// PatchItemProperties implements PATCH …/repositories/{repoKey}/properties (R-STOR-020): a JSON merge patch.
func (s *Server) PatchItemProperties(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.PatchItemPropertiesParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPropertiesPath(params.Path)
	}
	var body []byte
	if err == nil {
		body, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var ch properties.Change
	if err == nil {
		ch, err = properties.ParsePatch(body, svc.Reserved())
	}
	if err == nil {
		err = s.changeProperties(r, svc, repoKey, path, params.Recursive, ch)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteItemProperties implements DELETE …/repositories/{repoKey}/properties (R-STOR-020): a merge patch that sets each key to null.
func (s *Server) DeleteItemProperties(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.DeleteItemPropertiesParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPropertiesPath(params.Path)
	}
	var keys []string
	if err == nil {
		keys, err = properties.ParseKeys(params.Keys)
	}
	if err == nil && len(keys) == 0 {
		err = refusedParam(errs.Required("keys", "names at least one key to remove"))
	}
	ch := properties.Change{Remove: keys}
	if err == nil {
		err = ch.CheckReserved(svc.Reserved())
	}
	if err == nil {
		err = s.changeProperties(r, svc, repoKey, path, params.Recursive, ch)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changeProperties(r *http.Request, svc *files.Service, repoKey qname.Repo, path string, recursive *bool, ch properties.Change) error {
	c, err := s.filesCaller(r, repoKey)
	if err != nil {
		return err
	}
	_, err = svc.ChangeProperties(r.Context(), c, files.PropertiesRequest{
		Repo: repoKey, Path: path, Recursive: recursive != nil && *recursive, Change: ch,
	})
	return err
}

// GetItemPropertiesReach implements GET …/repositories/{repoKey}/properties/reach (R-STOR-020): how many items a recursive change writes.
func (s *Server) GetItemPropertiesReach(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetItemPropertiesReachParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPropertiesPath(params.Path)
	}
	var reach items.PropertiesReach
	if err == nil {
		var c files.Caller
		if c, err = s.filesCaller(r, repoKey); err == nil {
			reach, err = svc.PropertiesReach(r.Context(), c, repoKey, path)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, gen.ItemPropertiesReach{Path: path, Items: reach.Items, Limit: reach.Limit, TooMany: reach.TooMany})
}

// propertySets returns the sets' service, or the 503 of a replica without it.
func (s *Server) propertySets() (*sets.Service, error) {
	if s.o.PropertySets == nil {
		return nil, unavailable("The property sets")
	}
	return s.o.PropertySets, nil
}

func propertySetRep(in sets.Set) gen.PropertySet {
	return gen.PropertySet{
		Name: in.Name, Description: in.Description, Repositories: in.Repositories, Revision: in.Revision,
		CreatedAt: in.CreatedAt, UpdatedAt: in.UpdatedAt, Properties: propertyDefinitions(in.Properties),
	}
}

func propertyDefinitions(in []sets.Definition) []gen.PropertyDefinition {
	out := make([]gen.PropertyDefinition, len(in))
	for i, d := range in {
		out[i] = gen.PropertyDefinition{
			Property: d.Property, ValueType: gen.PropertyDefinitionValueType(d.ValueType), DefaultValue: d.Default, AllowedValues: d.Allowed,
		}
	}
	return out
}

// repositoryPropertySetList is a repository's own answer to its readers and its managers (Q-STOR-873, Q-STOR-51500): what the editor
// offers, and neither the repositories a set is assigned to nor its revision, which are the administrator's.
func repositoryPropertySetList(in []sets.Set) gen.RepositoryPropertySetList {
	out := gen.RepositoryPropertySetList{Items: make([]gen.RepositoryPropertySet, len(in))}
	for i, set := range in {
		out.Items[i] = gen.RepositoryPropertySet{Name: set.Name, Description: set.Description, Properties: propertyDefinitions(set.Properties)}
	}
	return out
}

func propertySetList(in []sets.Set) gen.PropertySetList {
	out := gen.PropertySetList{Items: make([]gen.PropertySet, len(in))}
	for i, set := range in {
		out.Items[i] = propertySetRep(set)
	}
	return out
}

func propertySetIn(in gen.PropertySetInput) sets.Set {
	out := sets.Set{Name: in.Name, Properties: make([]sets.Definition, len(in.Properties))}
	if in.Description != nil {
		out.Description = *in.Description
	}
	if in.Repositories != nil {
		out.Repositories = *in.Repositories
	}
	for i, d := range in.Properties {
		allowed := d.AllowedValues
		if allowed == nil {
			allowed = []string{}
		}
		out.Properties[i] = sets.Definition{Property: d.Property, ValueType: string(d.ValueType), Default: d.DefaultValue, Allowed: allowed}
	}
	return out
}

// ListPropertySets implements GET /api/v1/property-sets.
func (s *Server) ListPropertySets(w http.ResponseWriter, r *http.Request) {
	svc, err := s.propertySets()
	var list []sets.Set
	if err == nil {
		list, err = svc.List(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, propertySetList(list))
}

// CreatePropertySet implements POST /api/v1/property-sets.
func (s *Server) CreatePropertySet(w http.ResponseWriter, r *http.Request, _ gen.CreatePropertySetParams) {
	svc, err := s.propertySets()
	var body []byte
	if err == nil {
		body, err = ReadBody(w, r, MediaJSON, s.bodyLimit())
	}
	var in gen.PropertySetInput
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		// Idempotent with Idempotency-Key (R-API-014).
		actor := edge.ActorFrom(httpcaller.PrincipalFrom(r.Context()))
		base := httpserver.InfoFrom(r.Context()).BaseURL
		err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			set, err := svc.CreateTx(ctx, tx, actor, propertySetIn(in))
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{
				Status: http.StatusCreated, Body: propertySetRep(set),
				Header: map[string]string{"ETag": ETag(set.Revision, ""), "Location": base + "/api/v1/property-sets/" + url.PathEscape(set.Name)},
			}, nil
		}})
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// GetPropertySet implements GET /api/v1/property-sets/{name}.
func (s *Server) GetPropertySet(w http.ResponseWriter, r *http.Request, name string) {
	svc, err := s.propertySets()
	var set sets.Set
	if err == nil {
		set, err = svc.Get(r.Context(), name)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, set.Revision, "")
	writeJSON(w, r, http.StatusOK, propertySetRep(set))
}

// ReplacePropertySet implements PUT /api/v1/property-sets/{name}.
func (s *Server) ReplacePropertySet(w http.ResponseWriter, r *http.Request, name string, _ gen.ReplacePropertySetParams) {
	svc, err := s.propertySets()
	var rev int64
	if err == nil {
		rev, err = s.propertySetRevision(r, svc, name, true)
	}
	var in gen.PropertySetInput
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var set sets.Set
	if err == nil {
		set, err = svc.Replace(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), name, rev, propertySetIn(in))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, set.Revision, "")
	writeJSON(w, r, http.StatusOK, propertySetRep(set))
}

// DeletePropertySet implements DELETE /api/v1/property-sets/{name}.
func (s *Server) DeletePropertySet(w http.ResponseWriter, r *http.Request, name string, _ gen.DeletePropertySetParams) {
	svc, err := s.propertySets()
	var rev int64
	if err == nil {
		rev, err = s.propertySetRevision(r, svc, name, false)
	}
	if err == nil {
		err = svc.Delete(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), name, rev)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// propertySetRevision is the revision a write of a set names: its If-Match, `*` and an absent header on a delete standing for the
// current one; a tag that names no revision of it is the 412 of a stale one.
func (s *Server) propertySetRevision(r *http.Request, svc *sets.Service, name string, required bool) (int64, error) {
	pre, err := ParseIfMatch(r)
	if err != nil {
		return 0, err
	}
	if required {
		if err := pre.Require(); err != nil {
			return 0, err
		}
	}
	cur, err := svc.Get(r.Context(), name)
	if err != nil {
		return 0, err
	}
	if !pre.Present {
		return cur.Revision, nil
	}
	if !pre.Matches(cur.Revision, "") {
		return 0, Failed(cur.Revision)
	}
	if rev, ok := pre.Revision(""); ok {
		return rev, nil
	}
	return cur.Revision, nil // If-Match: *
}

// repositoryOfSets is the repository a request names for its sets, read from the replica's snapshot after the shared step decided
// the action of the declaration; one that is being deleted is the 404 of a missing one.
func (s *Server) repositoryOfSets(r *http.Request, key qname.Repo) (repository.Repository, error) {
	if s.o.Repositories.Reader == nil {
		return repository.Repository{}, unavailable("The repository snapshot")
	}
	repo, err := s.o.Repositories.Reader.ByName(r.Context(), key)
	if err != nil {
		return repository.Repository{}, err
	}
	if repo.Lifecycle != repository.Active {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	}
	return repo, nil
}

// ListRepositoryPropertySets implements GET …/repositories/{repoKey}/property-sets.
func (s *Server) ListRepositoryPropertySets(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	svc, err := s.propertySets()
	var repo repository.Repository
	if err == nil {
		repo, err = s.repositoryOfSets(r, qname.Repo{Project: projectKey, Key: repoKey})
	}
	var list []sets.Set
	if err == nil {
		list, err = svc.ForRepository(r.Context(), repo.NumericID())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, repositoryPropertySetList(list))
}

// ListAvailableRepositoryPropertySets implements GET …/repositories/{repoKey}/property-sets/available (Q-STOR-51500): every set of the
// installation as the repository's own list shows one, for whoever chooses its sets. A virtual repository takes none.
func (s *Server) ListAvailableRepositoryPropertySets(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	svc, err := s.propertySets()
	var repo repository.Repository
	if err == nil {
		repo, err = s.repositoryOfSets(r, qname.Repo{Project: projectKey, Key: repoKey})
	}
	var list []sets.Set
	if err == nil && repo.Class != repository.Virtual {
		list, err = svc.List(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, repositoryPropertySetList(list))
}

// SetRepositoryPropertySets implements PUT …/repositories/{repoKey}/property-sets.
func (s *Server) SetRepositoryPropertySets(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	svc, err := s.propertySets()
	var repo repository.Repository
	if err == nil {
		repo, err = s.repositoryOfSets(r, qname.Repo{Project: projectKey, Key: repoKey})
	}
	if err == nil && repo.Class == repository.Virtual {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"A virtual repository's properties are read only, so it takes no property sets; assign them to its members.")
	}
	var in gen.RepositoryPropertySetsInput
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var list []sets.Set
	if err == nil {
		list, err = svc.AssignRepository(r.Context(), edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), repo.NumericID(), repo.Name.String(), in.Sets)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, repositoryPropertySetList(list))
}
