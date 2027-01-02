package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The repository operations of R-REPO-003 and R-REPO-009 to R-REPO-013. The
// handlers are thin: the domain service validates, writes and records
// (internal/repository); this file turns the HTTP conventions (strict bodies,
// ETag and If-Match, merge patch, idempotency keys, cursors) into its inputs and
// its results into the representation. The write operations declare
// repositories:write-config; the reads decide in the handler what the caller may
// see, because that depends on the repository (R-AUTHZ-016).

// RepositoryServices are what the repository operations need beyond the common
// services.
type RepositoryServices struct {
	// Service is the write side of the repository model; nil disables the
	// operations with 503.
	Service *repository.Service
	// Authz is the decision point for the reads that depend on what the caller may
	// read: the repository read and the list. It decides per request; nil answers 503.
	Authz authz.Decider
	// Reader is the replica's snapshot of the repositories. The read of a
	// repository looks an unknown key up before it decides, so that a repository
	// created through another replica is usable at once (R-ARCH-011 step 2).
	Reader repository.Reader
	// PublicContent reports whether an anonymous caller reads anything: some repository's artifacts are `public` and the
	// caller's endpoint admits requests without a credential (R-AUTH-037, R-AUTHZ-003). An anonymous caller is answered 401
	// while it is false. Nil means no gate here (a unit test without a decision point).
	PublicContent func(ctx context.Context) bool
	// Credentials is this replica's background check of the credentials read from files (R-REPO-033, Q-REPO-497): the read of a
	// repository shows its state as credentialCheck. Nil shows none.
	Credentials CredentialChecks
}

// capabilityReadConfig is the capability of reading configuration and
// capabilityWriteConfig that of writing it (R-AUTHZ-010). An Owner of a project administers the
// repositories of its project without them (Q-AUTHZ-208).
const (
	capabilityReadConfig  = string(authz.RepositoriesRead)
	capabilityWriteConfig = string(authz.RepositoriesWrite)
)

// consumerView is the view part of the ETag of a read by a caller without
// repositories:read-config (R-API-012): the representation depends on the view.
const consumerView = "consumer"

func (s *Server) repositoryService() (*repository.Service, error) {
	if s.o.Repositories.Service == nil {
		return nil, unavailable("The repository service")
	}
	return s.o.Repositories.Service, nil
}

// anonymousGate answers 401 for an anonymous caller while no `public` level opens anything to it.
func (s *Server) anonymousGate(ctx context.Context) error {
	gate := s.o.Repositories.PublicContent
	if !httpcaller.PrincipalFrom(ctx).Anonymous || gate == nil {
		return nil
	}
	if !gate(ctx) {
		return authz.Unauthenticated()
	}
	return nil
}

// repositoryCaller is the actor and the origin of a write, for the audit event, what the shadowing check of the write names to the
// caller (R-REPO-048, Q-REPO-15350), and what records the change it refuses (Q-AUTHZ-15550).
func (s *Server) repositoryCaller(r *http.Request) repository.Caller {
	names := s.shadowNames(r.Context())
	return repository.Caller{
		Actor: ActorFrom(httpcaller.PrincipalFrom(r.Context())), Source: auditSource(r), Endpoint: SubjectFrom(r.Context()).Endpoint,
		Told: names.told, Learn: names.learn, Refused: names.refused,
	}
}

// writeCaller is the caller of a write of a repository document (create, replace, patch). The declaration
// of these operations admits a holder of repositories:write-config and an Owner of the project; a caller that
// does not hold the capability is allowed by the role owner alone and is Restricted (R-AUTHZ-026: the upstream
// rules of Q-REPO-127, Q-REPO-128, Q-REPO-142 and Q-REPO-193). It may weaken the member vulnerabilities only
// with vulnerabilities:triage (Q-VULN-69). The questions are asked without an audit event.
func (s *Server) writeCaller(r *http.Request) (repository.Caller, error) {
	c := s.repositoryCaller(r)
	ctx := r.Context()
	cfg, err := s.holds(ctx, capabilityWriteConfig)
	if err != nil {
		return repository.Caller{}, err
	}
	c.Restricted = !cfg
	if c.MayWeakenVulnerabilities, err = s.holds(ctx, string(authz.VulnerabilitiesTriage)); err != nil {
		return repository.Caller{}, err
	}
	// An administrator chooses a level the installation restricts (R-AUTHZ-037, Q-AUTHZ-283).
	if c.MayChooseRestricted, err = s.holds(ctx, string(authz.SecuritySettingsWrite)); err != nil {
		return repository.Caller{}, err
	}
	// A write that raises a level or widens (another upstream, a weaker gate, a further Bastion) asks for a recent authentication
	// (R-AUTHZ-033 rule 4, R-API-057): the service calls this, in the transaction of the write, when it finds one.
	c.RaiseGate = func(context.Context) error { return s.requireRecentAuth(r) }
	return c, nil
}

// deleteCaller is the writeCaller of a delete. A delete ends the repository's claims, and one of scope global holds in every project: a
// provisioning choice narrowed to projects, which has repositories:write-config within them, is Restricted there as an Owner is
// (Q-AUTHZ-15370).
func (s *Server) deleteCaller(r *http.Request) (repository.Caller, error) {
	c, err := s.writeCaller(r)
	if prov, ok := provisioningOf(httpcaller.PrincipalFrom(r.Context())); ok && !prov.All {
		c.Restricted = true
	}
	return c, err
}

// repositoryRep is the representation of a repository: the configuration document
// and the members the server adds. The request type is the response type, so a
// body obtained by GET can be sent back; the read-only members are ignored on the
// way in (readOnlyMembers).
type repositoryRep struct {
	repository.Document
	// Project is the key of the project the repository belongs to (Q-AUTHZ-206). It is read-only: the path
	// names the project, and a body that names another answers 422.
	Project        *string    `json:"project"`
	Lifecycle      string     `json:"lifecycle"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	LastActivityAt *time.Time `json:"lastActivityAt"`
	// AvatarURL is the path of the repository's icon, null without one (R-API-055).
	AvatarURL *string               `json:"avatarUrl"`
	Warnings  *[]repository.Warning `json:"warnings,omitempty"`
	// CredentialCheck is the answering replica's state of a credential read from a file (R-REPO-033, Q-REPO-497); only the read
	// of one repository carries it.
	CredentialCheck *credentialCheckRep `json:"credentialCheck,omitempty"`
	// ManagedBy is the pipeline that wrote the repository last (terraform-provider.md R-TFP-013); the read of one repository and
	// the answer of its save carry it.
	ManagedBy *gen.ManagedBy `json:"managedBy,omitempty"`
	// TermsConfirmation is who confirmed the terms of the provider of a remote's upstream (R-REPO-062, Q-REPO-121420); the read of one
	// repository and the answer of its save carry it (termsConfirmation).
	TermsConfirmation *gen.RepositoryTermsConfirmation `json:"termsConfirmation,omitempty"`
	// BoundHost is the host the clients' endpoint (clientsHost) binds to the repository (endpoints.<name>.hostRoots), with the port of
	// the endpoint's base URL when it has one; only the read of one repository carries it, and only when a host is bound
	// (formats/terraform.md R-TF-013, Q-REPO-533).
	BoundHost string `json:"boundHost,omitempty"`
	// Addresses are the client addresses, as the list and the consumer view name them, each on the host that serves it (Q-EP-65420).
	Addresses []string `json:"addresses"`
}

// MarshalJSON renders the document by its own MarshalJSON (a remote reads back without include and exclude patterns,
// remote-curation.md R-CUR-002) followed by the members the server adds. Without it the document's method is promoted to the
// representation and drops those members.
func (r repositoryRep) MarshalJSON() ([]byte, error) {
	d := r.Document
	d.Project = "" // the representation's own project member stands for it
	doc, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	added, err := json.Marshal(struct {
		Project           *string                          `json:"project"`
		Lifecycle         string                           `json:"lifecycle"`
		CreatedAt         time.Time                        `json:"createdAt"`
		UpdatedAt         time.Time                        `json:"updatedAt"`
		LastActivityAt    *time.Time                       `json:"lastActivityAt"`
		AvatarURL         *string                          `json:"avatarUrl"`
		Warnings          *[]repository.Warning            `json:"warnings,omitempty"`
		CredentialCheck   *credentialCheckRep              `json:"credentialCheck,omitempty"`
		ManagedBy         *gen.ManagedBy                   `json:"managedBy,omitempty"`
		TermsConfirmation *gen.RepositoryTermsConfirmation `json:"termsConfirmation,omitempty"`
		BoundHost         string                           `json:"boundHost,omitempty"`
		Addresses         []string                         `json:"addresses"`
	}{
		r.Project, r.Lifecycle, r.CreatedAt, r.UpdatedAt, r.LastActivityAt, r.AvatarURL, r.Warnings, r.CredentialCheck, r.ManagedBy,
		r.TermsConfirmation, r.BoundHost, r.Addresses,
	})
	if err != nil {
		return nil, err
	}
	if len(doc) < 2 || doc[len(doc)-1] != '}' || len(added) < 2 || added[0] != '{' {
		return nil, fmt.Errorf("api: the document of %s is no JSON object", r.Key)
	}
	out := append(doc[:len(doc)-1:len(doc)-1], ',')
	if len(doc) == 2 { // "{}": no member to follow
		out = out[:1]
	}
	return append(out, added[1:]...), nil
}

// readOnlyMembers are the members of the representation that the server adds.
func readOnlyMembers() []string {
	return []string{"lifecycle", "createdAt", "updatedAt", "lastActivityAt", "avatarUrl", "warnings", "credentialCheck", "managedBy", "termsConfirmation", "boundHost", "addresses"}
}

// toRep renders a stored repository. A caller without repositories:read-config
// does not see the notes (R-REPO-004). icon is the digest of the repository's icon, "" without one; withWarnings adds the findings of a write.
func toRep(bases addressBases, st repository.Stored, icon string, notes, withWarnings bool) repositoryRep {
	d := st.Document
	if !notes {
		d = d.WithoutAdminNotes()
	}
	rep := repositoryRep{
		Document: d, Project: optString(st.Repository.Name.Project), Lifecycle: string(st.Repository.Lifecycle),
		CreatedAt: st.Repository.CreatedAt.UTC(), UpdatedAt: st.Repository.UpdatedAt.UTC(),
		AvatarURL: repositoryAvatarURL(st.Repository.Name, icon), Addresses: bases.addresses(st.Repository.Name, st.Document),
	}
	if t := st.Repository.LastActivityAt; !t.IsZero() {
		u := t.UTC()
		rep.LastActivityAt = &u
	}
	if withWarnings {
		w := st.Warnings
		if w == nil {
			w = []repository.Warning{}
		}
		rep.Warnings = &w
	}
	return rep
}

// termsConfirmation is the member of st's representation of the same name: for a reader of the configuration, nil without a
// confirmation. Who confirmed is named to an internal caller alone (names, Q-API-652).
func termsConfirmation(st repository.Stored, cfg, names bool) *gen.RepositoryTermsConfirmation {
	if !cfg || st.Terms == nil {
		return nil
	}
	t := st.Terms
	return &gen.RepositoryTermsConfirmation{
		Preset: t.Preset, Version: t.Version, Url: t.URL, ConfirmedAt: t.ConfirmedAt, ConfirmedBy: nameFor(names, t.ConfirmedBy),
	}
}

// protocolBase returns the client address template of a format.
func protocolBase(format string) string {
	if f, ok := formats.Lookup(format); ok {
		return f.Descriptor().ProtocolBasePath
	}
	return ""
}

// summaryRep is an entry of the default list view (R-REPO-012).
type summaryRep struct {
	Key            string     `json:"key"`
	Class          string     `json:"class"`
	Format         string     `json:"format"`
	Description    string     `json:"description"`
	Addresses      []string   `json:"addresses"`
	Disabled       bool       `json:"disabled"`
	Lifecycle      string     `json:"lifecycle,omitempty"`
	LastActivityAt *time.Time `json:"lastActivityAt"`
	Project        *string    `json:"project"`
	// AvatarURL is the path of the repository's icon, null without one (R-API-055).
	AvatarURL *string `json:"avatarUrl"`
	// Visibility is how open the repository is (R-API-057), shown in every view so that every reader sees it.
	Visibility repository.Visibility `json:"visibility"`
	// Bastions are the Bastions that distribute the repository (bastion.md R-BAS-134), shown beside its level in every view.
	Bastions []repository.BastionRef `json:"bastions"`
	// LogicalBytes is the gross size of the repository's files (storage.md R-STOR-049): the folded counter plus the deltas the
	// fold has not taken yet, the number its storage quota is measured against.
	LogicalBytes int64 `json:"logicalBytes"`
	// QuotaBytes is the repository's own storage quota (storage.quota, R-STOR-029); absent while it has none.
	QuotaBytes *int64 `json:"quotaBytes,omitempty"`
	// DeployTarget is a virtual repository's deployment target, `<project>/<key>`, for a caller who may deploy through it (Q-API-550:
	// the copy dialog leaves out a target that writes into the source); absent otherwise (deployTargets).
	DeployTarget *string `json:"deployTarget,omitempty"`
	// SimilarNames are the names that are only like q, when no name the caller sees holds it (Q-API-7501).
	SimilarNames *[]string `json:"similarNames,omitempty"`
}

func toSummary(bases addressBases, st repository.Stored, icon string, showLifecycle bool) summaryRep {
	r := summaryRep{
		Key: st.Document.Key, Class: string(st.Document.Class), Format: st.Document.Format,
		Description: st.Document.Description, Addresses: bases.addresses(st.Repository.Name, st.Document), Disabled: st.Repository.Disabled,
		Project: optString(st.Repository.Name.Project), Visibility: st.Document.Visibility, Bastions: st.Document.Bastions,
		AvatarURL: repositoryAvatarURL(st.Repository.Name, icon),
	}
	if r.Bastions == nil {
		r.Bastions = []repository.BastionRef{}
	}
	if t := st.Repository.LastActivityAt; !t.IsZero() {
		u := t.UTC()
		r.LastActivityAt = &u
	}
	if showLifecycle && st.Repository.Lifecycle != repository.Active {
		r.Lifecycle = string(st.Repository.Lifecycle)
	}
	if q := repository.QuotaOf(st.Repository); q > 0 {
		r.QuotaBytes = &q
	}
	return r
}

// consumerRep is the view of a caller who may read a repository but not its
// configuration (R-REPO-010).
func consumerRep(bases addressBases, st repository.Stored) repository.ConsumerView {
	v := st.Document.ConsumerView(protocolBase(st.Document.Format), st.Repository.Name)
	v.Addresses = bases.addresses(st.Repository.Name, st.Document)
	v.Disabled = st.Repository.Disabled
	return v
}

// consumerViewRep is the read of one repository by a caller who may not read its configuration: the view, the path of its icon and the
// host the clients' endpoint binds to it (repositoryRep.BoundHost).
type consumerViewRep struct {
	repository.ConsumerView
	AvatarURL *string `json:"avatarUrl"`
	BoundHost string  `json:"boundHost,omitempty"`
}

// stripReadOnly removes the members the server adds from a body that was obtained
// by GET, after the syntax was checked, so that an unknown member can still be
// told from a read-only one.
func stripReadOnly(body []byte) ([]byte, error) {
	if err := checkSyntax(body); err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, malformed("", errs.ReasonType, "the body must be a JSON object", err)
	}
	for _, k := range readOnlyMembers() {
		delete(m, k)
	}
	return json.Marshal(m)
}

// takeProject removes the "project" member from a document body and returns it:
// nil when the body has none, the key for a string, "" for null. The member is not
// part of the configuration; the handler compares it with the project of the path
// ([sameProject]).
func takeProject(doc []byte) ([]byte, *string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, nil, malformed("", errs.ReasonType, "the body must be a JSON object", err)
	}
	raw, ok := m["project"]
	if !ok {
		return doc, nil, nil
	}
	delete(m, "project")
	var key *string
	if err := json.Unmarshal(raw, &key); err != nil {
		return nil, nil, malformed("/project", errs.ReasonType, "the project is a key or null", err)
	}
	project := derefString(key)
	rest, err := json.Marshal(m)
	return rest, &project, err
}

// documentBody reads the configuration document of a create or a replace
// strictly: JSON, bounded, no duplicate and no unknown member, the read-only
// members ignored. The "project" member is returned apart.
func (s *Server) documentBody(w http.ResponseWriter, r *http.Request) (raw, doc []byte, project *string, err error) {
	raw, err = ReadBody(w, r, MediaJSON, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	if err != nil {
		return nil, nil, nil, err
	}
	doc, err = stripReadOnly(raw)
	if err == nil {
		doc, project, err = takeProject(doc)
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if err := StrictUnmarshal(doc, &repository.Document{}); err != nil {
		return nil, nil, nil, err
	}
	return raw, doc, project, nil
}

// patchBody reads a merge patch of a repository document: an object without
// duplicate members whose members the document knows, the read-only ones ignored.
func (s *Server) patchBody(w http.ResponseWriter, r *http.Request) (doc []byte, project *string, err error) {
	raw, err := ReadMergePatch(w, r, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	if err != nil {
		return nil, nil, err
	}
	doc, err = stripReadOnly(raw)
	if err == nil {
		doc, project, err = takeProject(doc)
	}
	if err != nil {
		return nil, nil, err
	}
	var probe any
	if json.Unmarshal(doc, &probe) == nil {
		if p, ok := unknownMember(probe, reflect.TypeFor[repository.Document](), ""); ok {
			return nil, nil, malformed(p, errs.ReasonUnknownMember, "the member is not part of the resource", nil)
		}
	}
	return doc, project, nil
}

// sameProject is the 422 of a body that names another project than the path does (Q-AUTHZ-206): the
// repository stays in the project of its path, and the move operation changes it.
func sameProject(body *string, path string) error {
	if body == nil || *body == path {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeValidation, "The project of a repository is the one of the path; the move operation changes it.",
		errs.WithFields(errs.InvalidValue("/project", errs.ReasonFixedValue, "the project is the one of the path")))
}

// repositoryPrecondition turns the parsed If-Match into the service's input. A tag
// that was never issued, such as "0", matches nothing: the service then answers
// 412 with the current tag.
func repositoryPrecondition(p Precondition) repository.Precondition {
	if p.Any {
		return repository.MatchAny()
	}
	rev, _ := withoutActivity(p).Revision("")
	if rev < 1 {
		return repository.MatchVersion(math.MaxInt64)
	}
	return repository.MatchVersion(rev)
}

// repositoryETag is the tag of a read of one repository. The representation
// carries lastActivityAt, credentialCheck and avatarUrl, which change without a new revision, and a strong
// validator must change with every observable change of the representation
// (RFC 9110 section 8.8.1): the tag is the revision, then the activity time as
// ".<microseconds>" when there is one; with a credential check, the activity time (0 without one) and the check's
// ".<mark>" (credentialCheckRep.mark); with a host the endpoint binds to the repository, a hash of the host; with an
// icon, a hash of its digest. A write answers the
// plain revision tag, and a write accepts every form; the suffix is not part of the concurrency check, because a download or a
// replica's check or another picture is no conflict with an edit (R-API-012, Q-API-623).
func repositoryETag(st repository.Stored, view string, check *credentialCheckRep, bound, icon string) string {
	tag := ETag(st.Repository.Version, view)
	t := st.Repository.LastActivityAt
	if t.IsZero() && check == nil && bound == "" && icon == "" {
		return tag
	}
	var activity int64
	if !t.IsZero() {
		activity = t.UnixMicro()
	}
	suffix := "." + strconv.FormatInt(activity, 10)
	if check != nil {
		suffix += "." + strconv.FormatInt(check.mark(), 10)
	}
	if bound != "" {
		// The bound host changes with the endpoint's configuration, not with the repository: a read revalidated after a change of
		// hostRoots gets the new host (repositoryRep.BoundHost).
		suffix += hashPart(bound)
	}
	if icon != "" {
		suffix += hashPart("avatar:" + icon)
	}
	return tag[:len(tag)-1] + suffix + `"`
}

// withConfirmer adds who confirmed the terms to the tag of a read: the name goes with a deleted account and depends on who asks, neither of
// which is a new revision. The rest of the confirmation changes with the revision of its write.
func withConfirmer(tag string, t *gen.RepositoryTermsConfirmation) string {
	if t == nil || t.ConfirmedBy == nil {
		return tag
	}
	return tag[:len(tag)-1] + hashPart("terms:"+*t.ConfirmedBy) + `"`
}

// withAddresses adds the client addresses to the tag of a read through a further endpoint: they follow the endpoint of the request and who
// asks, neither of which is a new revision. On the default endpoint they join it where another host is named.
func withAddresses(ctx context.Context, tag string, addresses []string) string {
	own := strings.TrimSuffix(httpserver.InfoFrom(ctx).BaseURL, "/")
	elsewhere := func(a string) bool { return !strings.HasPrefix(a, own+"/") }
	if ep := httpserver.EndpointFrom(ctx); ep == nil || ep.IsDefault() && len(addresses) > 0 && !slices.ContainsFunc(addresses, elsewhere) {
		return tag
	}
	if !strings.Contains(tag, ".") { // the activity time comes first (repositoryETag)
		tag = tag[:len(tag)-1] + `.0"`
	}
	return tag[:len(tag)-1] + hashPart("addresses:"+strings.Join(addresses, " ")) + `"`
}

// hashPart is a part of the suffix of repositoryETag that follows a text: withoutActivity takes decimal numbers alone.
func hashPart(text string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	return "." + strconv.FormatUint(uint64(h.Sum32()), 10)
}

// withoutActivity removes the suffix of repositoryETag (the activity time and the hashes beside it) from an If-Match
// tag, so that the tag of a read is the revision of the write.
func withoutActivity(p Precondition) Precondition {
	if !p.Present || p.Any {
		return p
	}
	inner := p.Tag[1 : len(p.Tag)-1]
	head, rest, ok := strings.Cut(inner, ".")
	if !ok || head == "" {
		return p
	}
	for part := range strings.SplitSeq(rest, ".") {
		if _, err := strconv.ParseInt(part, 10, 64); err != nil {
			return p
		}
	}
	p.Tag = `"` + head + `"`
	return p
}

func repositoryURL(r *http.Request, name qname.Repo) string {
	return strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/") + "/api/v1/projects/" + url.PathEscape(name.Project) + "/repositories/" + url.PathEscape(name.Key)
}

// ListFormats implements GET /api/v1/formats (R-REPO-003).
func (s *Server) ListFormats(w http.ResponseWriter, r *http.Request) {
	if err := s.anonymousGate(r.Context()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	type client struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}
	type descriptor struct {
		Name             string   `json:"name"`
		DisplayName      string   `json:"displayName"`
		Classes          []string `json:"classes"`
		Clients          []client `json:"clients"`
		Layout           string   `json:"layout"`
		ProtocolBasePath string   `json:"protocolBasePath"`
		// UpstreamPresets are the catalog's well-known upstreams of the format, in its order (R-REPO-062).
		UpstreamPresets           []gen.UpstreamPreset `json:"upstreamPresets"`
		DefaultMetadataTTLSeconds *int                 `json:"defaultMetadataTtlSeconds"`
		DefaultNotFoundTTLSeconds *int                 `json:"defaultNotFoundTtlSeconds"`
		// DefaultMaxArtifactBytes is the catalog fact Facts.DefaultMaxArtifactBytes: the artifact limit a remote of the format stores
		// when its document omits it (Q-HF-11), the value the creation form puts in the field.
		DefaultMaxArtifactBytes *int64 `json:"defaultMaxArtifactBytes"`
		PatternSubject          string `json:"patternSubject"`
		// PackageNames is the catalog fact Facts.PackageNames: the format's content has package names; a remote of a format without
		// them delivers by path sections and refuses what names a package (Q-REPO-545).
		PackageNames bool `json:"packageNames"`
		// FolderProbe is Facts.ProbeBelow: the file the upstream test asks in a folder below the URL a person names, with its place holder
		// (formats/rpm.md Q-RPM-27630, formats/debian.md Q-DEB-76160); null for every other format.
		FolderProbe *string `json:"folderProbe"`
		// SourceAccess is the catalog fact Facts.SourceAccess: a remote of the format has remote.sources (formats/terraform.md R-TF-017).
		SourceAccess    bool `json:"sourceAccess"`
		PriorityMembers bool `json:"priorityMembers"`
		PinsAndClaims   bool `json:"pinsAndClaims"`
		// ChecksumSidecars is the catalog fact Facts.ChecksumSidecars: the format answers and checks checksum files beside a file (R-STOR-010).
		ChecksumSidecars bool `json:"checksumSidecars"`
		// VulnerabilityScanning says whether the format is scanned, by the vulnerability adapter (R-VULN-009) or the image scanning (R-VULN-033), so the screens know whether a repository
		// of it can have findings at all (R-UI-052).
		VulnerabilityScanning bool `json:"vulnerabilityScanning"`
		// Yanks says whether the format's versions can be yanked (formats.Yanker, R-API-085), so a version's page offers the act only
		// where the operation is not refused as not applicable.
		Yanks bool `json:"yanks"`
		// Copies says whether a version of the format is copied into another repository of it (formats.ItemsCopier, R-STOR-119), so
		// a version's page offers Copy to… only where the copy is not refused as not supported.
		Copies bool `json:"copies"`
		// Renames says whether a version's copy may name another package or version (formats.Descriptor.CopyRenames, R-STOR-119,
		// Q-STOR-771), so the dialog offers them under Advanced only where they are not refused.
		Renames bool `json:"renames"`
		// Mirror is the catalog fact Entry.Mirror: a remote of the format can run in mode mirror (R-UI-021).
		Mirror bool `json:"mirror"`
		// MirrorReach is what the lines of the mirror's scope reach (discover.Lister.MirrorReach); null for a format that does not mirror.
		MirrorReach *string `json:"mirrorReach"`
		// PassThrough is the catalog fact Facts.PassThrough: a remote of the format can pass artifacts through unstored (R-REPO-044).
		PassThrough bool `json:"passThrough"`
		// Wiki is the catalog fact Facts.Wiki: the format has wiki content, so the wiki level of its repositories is worth setting
		// (R-AUTHZ-034).
		Wiki bool `json:"wiki"`
		// Unlistable is the catalog fact Facts.Unlistable: a repository of the format may be unlisted (R-GENERIC-018).
		Unlistable bool `json:"unlistable"`
		// PathPatterns is false for a format whose packages have no path (catalog.Facts.NoPackageDocument): a path pattern that
		// restricts is refused on its repositories (Q-AUTHZ-343).
		PathPatterns bool `json:"pathPatterns"`
		// SystemOnly is the catalog fact Facts.SystemOnly: only the product declares a repository of the format, so no creation form
		// offers it (R-CLAMAV-001).
		SystemOnly bool `json:"systemOnly"`
		// Namespaces is the catalog fact Facts.Namespaces: how the format's names group into namespaces with a page each (R-UI-220).
		Namespaces *gen.FormatNamespaces `json:"namespaces"`
		// SignatureKinds are the kinds of the format's signature declaration (R-SIG-002, R-SIG-022): what a version without a signature
		// names in its details (R-SIG-009); empty for a format without signatures.
		SignatureKinds []gen.FormatSignatureKind `json:"signatureKinds"`
		// SigningKeys is Descriptor.SigningKeys: the kind and the rotation of the keys the format's local and virtual repositories sign
		// their index with (R-REPO-080), and whether its remotes have keys too (Q-HEX-4), so the repository page shows the keys' panel;
		// null for a format that signs no index.
		SigningKeys *gen.FormatSigningKeys `json:"signingKeys"`
		// IndexState says whether the format builds its index in units whose state GET …/index reads (R-API-090): the composition
		// root offers its read (Options.IndexStates), so the repository page shows the index panel.
		IndexState bool `json:"indexState"`
		// Reindex says whether the format has a reindex (R-REPO-016): the composition root offers its data port (Options.Reindexers).
		// Which of its repositories it rebuilds is GET …/reindex's answer per repository, so a screen asks that only for such a format
		// (api-and-ui.md Q-UI-2407).
		Reindex bool `json:"reindex"`
		// UpstreamSignatures says whether GET …/upstream-signatures reads what the format's remotes stored of their upstream's
		// signatures (Q-UI-2379): the composition root offers its read (Options.UpstreamSignatures).
		UpstreamSignatures bool `json:"upstreamSignatures"`
		// ScreenUpload says whether the endpoint of the request takes the format's upload from the screen, and which hosts do where it
		// does not (R-EP-005, Q-EP-25990); null for a format whose packages are not uploaded on the screen.
		ScreenUpload *gen.FormatScreenUpload `json:"screenUpload"`
		// RefusedKeys and RefusedKeysReason are the catalog facts of the same names: the keys a repository of the format cannot carry
		// and why, the detail of the create's 422 reserved_name (R-REPO-002, Q-REPO-650), so the creation form refuses such a key before
		// it is sent (Q-API-612).
		RefusedKeys       []string `json:"refusedKeys"`
		RefusedKeysReason *string  `json:"refusedKeysReason"`
		// ClientsBaseURL is the base URL the format's clients use, without a trailing slash: the member baseUrl of the answer where the
		// endpoint of the request serves them, else that of the host the client setup names (R-EP-005, Q-EP-65420); null where the
		// caller is told of none.
		ClientsBaseURL *string `json:"clientsBaseUrl"`
		// SettingsSchema is the JSON Schema of the format's settings member; null for
		// a format without settings.
		SettingsSchema json.RawMessage `json:"settingsSchema"`
	}
	out := struct {
		Formats []descriptor `json:"formats"`
		BaseURL *string      `json:"baseUrl"`
	}{Formats: []descriptor{}}
	// The configured base URL of the endpoint, never one built from the Host header
	// (Q-UI-75): a caller needs no permission to learn the address it was given.
	if info := httpserver.InfoFrom(r.Context()); info.BaseURLSource == "config" && info.BaseURL != "" {
		b := strings.TrimSuffix(info.BaseURL, "/")
		out.BaseURL = &b
	}
	for _, d := range formats.Descriptors() {
		x := descriptor{
			Name: string(d.ID), DisplayName: d.DisplayName, Classes: []string{}, Clients: []client{}, Layout: d.Layout,
			UpstreamPresets:  presetsOf(d.UpstreamPresets),
			ProtocolBasePath: d.ProtocolBasePath, DefaultMetadataTTLSeconds: d.DefaultMetadataTTLSeconds,
			DefaultNotFoundTTLSeconds: d.DefaultNotFoundTTLSeconds, DefaultMaxArtifactBytes: d.DefaultMaxArtifactBytes, PatternSubject: string(d.PatternSubject), PackageNames: d.PackageNames, SourceAccess: d.SourceAccess, PathPatterns: d.NoPackageDocument == "",
			PriorityMembers: d.PriorityMembers, PinsAndClaims: d.PinsAndClaims, ChecksumSidecars: d.ChecksumSidecars, PassThrough: d.PassThrough, Wiki: d.Wiki, Unlistable: d.Unlistable, SystemOnly: d.SystemOnly, SettingsSchema: json.RawMessage("null"),
			SignatureKinds: []gen.FormatSignatureKind{}, RefusedKeys: append([]string{}, d.RefusedKeys...),
		}
		if d.ProbeBelow != "" {
			x.FolderProbe = &d.ProbeBelow
		}
		if d.RefusedKeysReason != "" {
			x.RefusedKeysReason = &d.RefusedKeysReason
		}
		if len(d.SettingsSchema) > 0 {
			x.SettingsSchema = d.SettingsSchema
		}
		x.Mirror = mirrorFact(catalog.Default(), string(d.ID))
		x.IndexState = s.o.IndexStates[string(d.ID)] != nil
		x.Reindex = s.o.Reindexers[string(d.ID)] != nil
		x.UpstreamSignatures = s.o.UpstreamSignatures[string(d.ID)] != nil
		if sk := d.SigningKeys; sk != nil {
			x.SigningKeys = &gen.FormatSigningKeys{
				Kind: gen.FormatSigningKeysKind(sk.Kind), Rotation: gen.FormatSigningKeysRotation(sk.Rotation), Remotes: sk.Remotes,
			}
		}
		if n := d.Namespaces; n != nil {
			x.Namespaces = &gen.FormatNamespaces{Kind: gen.FormatNamespacesKind(n.Kind), Separator: n.Separator, Marker: n.Marker, Nested: n.Nested}
		}
		if f, ok := formats.Lookup(string(d.ID)); ok {
			caps := formats.CapabilitiesOf(f)
			x.VulnerabilityScanning = caps.Vulnerability != nil || caps.ImageScanned != nil
			x.Yanks = caps.Yanker != nil
			x.Copies, x.Renames = caps.ItemsCopier != nil, d.CopyRenames
			x.ScreenUpload = s.screenUpload(r.Context(), f, caps)
			switch h := s.clientsHost(r.Context(), f, qname.Repo{}); {
			case h.other != nil:
				x.ClientsBaseURL = optString(strings.TrimSuffix(h.other.BaseURL, "/"))
			case !h.none:
				x.ClientsBaseURL = out.BaseURL
			}
			x.SignatureKinds = signatureKindsOf(f)
			if m := caps.Remote.Mirror; m != nil {
				reach := string(m.MirrorReach())
				x.MirrorReach = &reach
			}
		}
		for _, c := range d.Classes {
			x.Classes = append(x.Classes, string(c))
		}
		for _, c := range d.Clients {
			x.Clients = append(x.Clients, client{ID: c.ID, DisplayName: c.DisplayName})
		}
		out.Formats = append(out.Formats, x)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// signatureKindsOf lists the kinds of a format's signature declaration (R-SIG-022) as the format descriptor serves them: every kind once by
// its name and role, in the declaration's order; none for a format that declares none.
func signatureKindsOf(f formats.Format) []gen.FormatSignatureKind {
	out := []gen.FormatSignatureKind{}
	adapter := f.Signatures()
	if adapter == nil {
		return out
	}
	for _, k := range adapter.Declaration().Kinds {
		out = append(out, gen.FormatSignatureKind{Name: k.Name, Role: gen.SignatureRole(k.Role)})
	}
	return out
}

// presetsOf renders a format's upstream presets as the API serves them (R-REPO-062): every member present, an empty list
// for a preset without hosts, and the names of the settings the preset carries, whose values [Server.GetUpstreamPresetSettings] answers.
func presetsOf(in []catalog.UpstreamPreset) []gen.UpstreamPreset {
	out := make([]gen.UpstreamPreset, 0, len(in))
	for _, p := range in {
		hosts := make([]gen.UpstreamPresetHost, 0, len(p.ExtraHosts))
		for _, h := range p.ExtraHosts {
			hosts = append(hosts, gen.UpstreamPresetHost{Pattern: h.Pattern, SendCredentials: h.SendCredentials})
		}
		preset := gen.UpstreamPreset{
			Id: p.ID, DisplayName: p.DisplayName, Url: p.URL, ExtraHosts: hosts, Default: p.Default, Terms: genTerms(p.Terms),
			MaxUpstreamRequestsPerMinute: genPace(p.UpstreamRequestsPerMinute), OldReleases: oldReleasesRep(wellknown.OldReleases(p.ID)),
		}
		if names := slices.Sorted(maps.Keys(presetMembers(p.Settings))); len(names) > 0 {
			preset.SettingNames = &names
		}
		if defaults := presetMembers(p.SettingDefaults); len(defaults) > 0 {
			preset.SettingDefaults = &defaults
		}
		if len(p.DeliverOnly) > 0 {
			sections := slices.Clone(p.DeliverOnly)
			preset.DeliverOnly = &sections
		}
		out = append(out, preset)
	}
	return out
}

// presetMembers are the members of a preset's Settings or SettingDefaults, empty for none. Register validated both against the format's
// schema, so they are objects (catalog.checkPresetSettings).
func presetMembers(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) > 0 && json.Unmarshal(raw, &out) != nil {
		return map[string]any{}
	}
	return out
}

// GetUpstreamPresetSettings implements GET /api/v1/formats/{format}/upstream-presets/{preset}/settings (R-REPO-062): the settings the
// preset carries, which the creation form shows in their fields (R-UI-084). Whoever may read the list of formats reads them: they are of
// the catalog in the binary, and nothing an installation entered.
func (s *Server) GetUpstreamPresetSettings(w http.ResponseWriter, r *http.Request, format, preset string) {
	if err := s.anonymousGate(r.Context()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	e, ok := catalog.Default().Lookup(format)
	if !ok {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No format has this name; GET /api/v1/formats lists the formats."))
		return
	}
	i := slices.IndexFunc(e.UpstreamPresets, func(p catalog.UpstreamPreset) bool { return p.ID == preset })
	if i < 0 {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No upstream preset of the format has this id; GET /api/v1/formats lists them."))
		return
	}
	writeJSON(w, r, http.StatusOK, presetMembers(e.UpstreamPresets[i].Settings))
}

// oldReleasesRep is the member oldReleases: true, or absent.
func oldReleasesRep(old bool) *bool {
	if !old {
		return nil
	}
	return &old
}

// genTerms are the terms of a preset's provider (R-REPO-062), nil for a preset without.
func genTerms(t *catalog.PresetTerms) *gen.UpstreamPresetTerms {
	if t == nil {
		return nil
	}
	return &gen.UpstreamPresetTerms{Url: t.URL, Note: gen.UpstreamPresetTermsNote(t.Note), Version: t.Version}
}

// mirrorFact is the catalog fact Entry.Mirror of a format: whether a remote repository of it can run in mode mirror
// (R-REPO-050, R-UI-021). A format the catalog does not know cannot.
func mirrorFact(reg *catalog.Registry, format string) bool {
	e, ok := reg.Lookup(format)
	return ok && e.Mirror
}

// repositoryListSpec declares what the list accepts; the instance-wide list takes `name` besides (R-API-063).
func repositoryListSpec(instanceWide bool) ListSpec {
	filters := []string{"class", "format", "q", "state", "project", "view", "visibility"}
	if instanceWide {
		filters = append(filters, "name")
	}
	return ListSpec{Filters: filters}
}

// maxListNames bounds the names one request of the repository list may name (R-API-063, Q-API-278).
const maxListNames = 50

// repositoryNames reads the filter `name` of the list: qualified names, repeated or comma-separated, at most maxListNames. A
// malformed name and a longer list are refused at name.
func repositoryNames(lq ListQuery) ([]qname.Repo, error) {
	texts := splitValues(lq.Filter["name"])
	if len(texts) > maxListNames {
		return nil, refusedParam(errs.AtMost("name", maxListNames, errs.UnitEntries))
	}
	out := make([]qname.Repo, 0, len(texts))
	for _, t := range texts {
		n, err := qname.ParseRepo(t)
		if err != nil {
			return nil, refusedParam(errs.InvalidValue("name", errs.ReasonPattern, "has the value "+strconv.Quote(t)+", which is no name <project>/<key>"))
		}
		out = append(out, n)
	}
	return out, nil
}

// splitValues flattens repeated and comma-separated values of a filter.
func splitValues(vals []string) []string {
	var out []string
	for _, v := range vals {
		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

// unreadParam is the 400 malformed_request of a query parameter that cannot be read ([edge.UnreadParam]).
func unreadParam(name string, reason errs.Reason, why string) error {
	return edge.UnreadParam(name, reason, why)
}

// refusedParam is the 422 validation_failed of a query parameter whose value was read and is refused ([edge.RefusedParam]).
func refusedParam(f errs.FieldError) error { return edge.RefusedParam(f) }

// ListRepositories implements GET /api/v1/repositories (R-REPO-012): every repository of the installation the
// caller may see, ordered by project key and key, with the project of each.
func (s *Server) ListRepositories(w http.ResponseWriter, r *http.Request, _ gen.ListRepositoriesParams) {
	s.listRepositories(w, r, "")
}

// ListProjectRepositories implements GET /api/v1/projects/{projectKey}/repositories.
func (s *Server) ListProjectRepositories(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.ListProjectRepositoriesParams) {
	s.listRepositories(w, r, projectKey)
}

// listRepositories is the list of both operations; project narrows it to one project, "" lists all.
func (s *Server) listRepositories(w http.ResponseWriter, r *http.Request, project string) {
	ctx := r.Context()
	svc, err := s.repositoryService()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	lq, err := ParseList(r, repositoryListSpec(project == ""), s.o.API.Paging)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	f, view, err := repositoryFilter(lq)
	if err == nil {
		f.Names, err = repositoryNames(lq)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if project != "" {
		f.Projects = []string{project}
	}
	if len(lq.After) > 1 {
		httpserver.Problem(w, r, invalidCursor())
		return
	}
	if len(lq.After) == 1 {
		after, perr := qname.ParseRepo(lq.After[0])
		if perr != nil {
			httpserver.Problem(w, r, invalidCursor())
			return
		}
		f.After = after
	}
	if err := s.anonymousGate(ctx); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz)
	var own *configScope
	if err == nil {
		own, err = s.configScope(ctx)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if view == "full" && !own.global && !own.anyOwned() {
		httpserver.Problem(w, r, errs.E(errs.Forbidden, errs.CodeForbidden, "view=full needs the permission "+capabilityReadConfig+"."))
		return
	}
	f.IncludeDeleting = own.global || own.anyOwned()
	rows, err := s.visibleRepositories(ctx, acc, svc, f, own, view == "full")
	if err == nil && len(rows) == 0 && textfold.HasSimilar(textfold.Fold(f.Query)) {
		// No repository the caller sees holds the text: those with a name like it (Q-API-7501).
		f.Similar = true
		rows, err = s.visibleRepositories(ctx, acc, svc, f, own, view == "full")
	}
	if err == nil && project != "" && len(rows) == 0 {
		err = s.projectSeen(ctx, acc, svc, project, own)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	bases := s.addressBases(ctx)
	page := NewPage(lq, rows, func(st repository.Stored) []string { return []string{st.Repository.Name.String()} })
	icons, err := s.repositoryIcons(ctx, page.Items...)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if view == "full" {
		WritePage(w, r, MapPage(page, func(st repository.Stored) any {
			return toRep(bases, s.listedBastions(st), icons[st.Repository.ID], true, false)
		}))
		return
	}
	// The gross size of the page's repositories, one read by primary key (R-REPO-012, R-STOR-049): never a sum over items.
	listed := make([]repository.Repository, 0, len(page.Items))
	for _, st := range page.Items {
		listed = append(listed, st.Repository)
	}
	sizes, err := svc.LogicalBytes(ctx, listed)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	targets, err := deployTargets(acc, page.Items)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	like := textfold.NewLikeness(textfold.Fold(f.Query))
	WritePage(w, r, MapPage(page, func(st repository.Stored) any {
		out := toSummary(bases, s.listedBastions(st), icons[st.Repository.ID], own.sees(st.Repository.Name.Project))
		out.LogicalBytes = sizes[st.Repository.ID]
		if t, ok := targets[st.Repository.Name]; ok {
			out.DeployTarget = &t
		}
		if f.Similar {
			out.SimilarNames = similarRepositoryNames(like, st.Repository.Name)
		}
		return out
	}))
}

// deployTargets are the deployment targets of the page's virtual repositories that the caller may deploy through (R-REPO-012,
// Q-API-550): the check of R-AUTHZ-023 that names neither package nor path, `deploy` anywhere in the repository, which a write through
// a virtual repository is decided on its target. One decision per virtual row on the request's index, in chunks of authz.MaxChecks; no
// database read. A caller who may not deploy through one learns nothing of its configuration.
func deployTargets(acc *edge.Access, rows []repository.Stored) (map[qname.Repo]string, error) {
	out := map[qname.Repo]string{}
	if acc == nil || acc.Subject.Anonymous {
		return out, nil // an anonymous caller deploys nowhere, and the check refuses it
	}
	var names []qname.Repo
	var checks []authz.CheckItem
	targets := map[qname.Repo]string{}
	for _, st := range rows {
		v := st.Document.Virtual
		if st.Document.Class != repository.Virtual || v == nil || v.DeployTarget == nil || *v.DeployTarget == "" {
			continue
		}
		names = append(names, st.Repository.Name)
		checks = append(checks, authz.CheckItem{Repository: st.Repository.Name, Action: authz.Deploy})
		targets[st.Repository.Name] = qname.Repo{Project: st.Repository.Name.Project, Key: *v.DeployTarget}.String()
	}
	for lo := 0; lo < len(checks); lo += authz.MaxChecks {
		hi := min(lo+authz.MaxChecks, len(checks))
		got, err := acc.Check(checks[lo:hi])
		if err != nil {
			return nil, err
		}
		for i, ok := range got {
			if ok {
				out[names[lo+i]] = targets[names[lo+i]]
			}
		}
	}
	return out, nil
}

// projectSeen decides the empty list of a project's repositories (R-REPO-012) as hideProject decides a refusal
// (R-AUTHZ-016): 404 for a project that does not exist, and for one the caller cannot see, so that the answer tells
// the two apart for nobody. A caller sees the project when it holds projects:read or repositories:read-config, is a
// member of it (as far as its token's scope reaches, Q-AUTHZ-215), or reads one of its repositories whatever the
// filters and the cursor of the request; to the others the project answers like an unknown one. It runs only for an
// empty page, so a list that shows a repository costs nothing more.
func (s *Server) projectSeen(ctx context.Context, acc *edge.Access, svc *repository.Service, project string, own *configScope) error {
	missing := errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The project %q does not exist.", project))
	sees := own.global || own.owned[project]
	if !sees {
		held, err := s.holds(ctx, string(authz.ProjectsRead))
		if err != nil {
			return err
		}
		sees = held
	}
	if pa, ok := s.o.Access.(ProjectAccess); ok && !sees {
		members, err := pa.Memberships(ctx)
		if err != nil {
			return err
		}
		for _, m := range members {
			sees = sees || m.Key == project
		}
	}
	if sees {
		// The index of the request holds every project, so a member and a holder of a capability learn whether it
		// exists on the same index their decisions are made on.
		if acc == nil || !acc.Index().HasProject(project) {
			return missing
		}
		return nil
	}
	rows, err := s.visibleRepositories(ctx, acc, svc, repository.ListFilter{Projects: []string{project}}, own, false)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return missing
	}
	return nil
}

// configScope is what the caller sees of the configuration: all of it with repositories:read-config, otherwise
// that of the projects it is an Owner of (Q-AUTHZ-208).
type configScope struct {
	global bool
	owned  map[string]bool
}

func (c *configScope) anyOwned() bool { return len(c.owned) > 0 }

// sees reports whether the caller sees the configuration of the repositories of the project.
func (c *configScope) sees(project string) bool { return c.global || c.owned[project] }

// configScope reads the scope on the request's index.
func (s *Server) configScope(ctx context.Context) (*configScope, error) {
	held, err := s.holds(ctx, capabilityReadConfig)
	if err != nil {
		return nil, err
	}
	c := &configScope{global: held, owned: map[string]bool{}}
	pa, ok := s.o.Access.(ProjectAccess)
	if held || !ok {
		return c, nil
	}
	members, err := pa.Memberships(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.Role != authz.ProjectRoleOwner {
			continue
		}
		if owns, err := pa.Owns(ctx, m.Key); err != nil {
			return nil, err
		} else if owns {
			c.owned[m.Key] = true
		}
	}
	return c, nil
}

// levelFilter reads the filter visibility of a list, one or more levels (R-API-057).
func levelFilter(lq ListQuery) ([]string, error) {
	levels := splitValues(lq.Filter["visibility"])
	for _, l := range levels {
		if _, ok := authz.ParseLevel(l); !ok {
			return nil, refusedParam(errs.NotOneOf("visibility", "private", "internal", "public"))
		}
	}
	return levels, nil
}

// repositoryFilter reads the filters of the list.
func repositoryFilter(lq ListQuery) (repository.ListFilter, string, error) {
	f := repository.ListFilter{
		Classes: splitValues(lq.Filter["class"]), Formats: splitValues(lq.Filter["format"]),
		Query: lq.First("q"), State: lq.First("state"),
	}
	var err error
	if f.Visibility, err = levelFilter(lq); err != nil {
		return f, "", err
	}
	if p := lq.First("project"); p != "" {
		f.Projects = []string{p}
	}
	for _, c := range f.Classes {
		if c != "local" && c != "remote" && c != "virtual" {
			return f, "", refusedParam(errs.NotOneOf("class", "local", "remote", "virtual"))
		}
	}
	if f.State != "" && f.State != "inactive" {
		return f, "", refusedParam(errs.NotOneOf("state", "inactive"))
	}
	view := lq.First("view")
	if view == "" {
		view = "summary"
	}
	if view != "summary" && view != "full" {
		return f, "", refusedParam(errs.NotOneOf("view", "summary", "full"))
	}
	return f, view, nil
}

// visibleRepositories reads the page of repositories the caller may see: for a
// holder of repositories:read-config every repository the endpoint exposes,
// else those it may read, which the exposure narrows as well (R-AUTHZ-016,
// R-EP-014). An Owner of a project sees the repositories of its project in the same
// way, those being deleted included (Q-AUTHZ-208); full documents (view=full) are those
// of such repositories only. A registry of the project upstream that is not switched on is listed to nobody (Q-UI-2396), and
// any other repository of it that does not serve only to a holder of repositories:read-config (Q-AUTHZ-306). The filtering runs over
// the rows after the cursor, in
// (project, key) order, so the cursor stays the name of the last row of the page.
func (s *Server) visibleRepositories(ctx context.Context, acc *edge.Access, svc *repository.Service, f repository.ListFilter, own *configScope, full bool) ([]repository.Stored, error) {
	res, err := svc.List(ctx, f)
	if err != nil {
		return nil, err
	}
	rows := res.Items
	var names, owned []qname.Repo
	for _, st := range rows {
		names = append(names, st.Repository.Name)
		if !own.global && own.sees(st.Repository.Name.Project) {
			owned = append(owned, st.Repository.Name)
		}
	}
	visible, err := s.visibleKeys(ctx, acc, names, own.global)
	if err == nil && len(owned) > 0 {
		var extra []qname.Repo
		if extra, err = s.visibleKeys(ctx, acc, owned, true); err == nil {
			visible = append(visible, extra...)
		}
	}
	if err != nil {
		return nil, err
	}
	allowed := make(map[qname.Repo]bool, len(visible))
	for _, k := range visible {
		allowed[k] = true
	}
	kept := rows[:0:0]
	for _, st := range rows {
		mine := own.sees(st.Repository.Name.Project)
		switch {
		case !allowed[st.Repository.Name]:
		case !listedInMainArea(st.Repository, own.global): // Q-AUTHZ-306, Q-UI-2396
		case !mine && (full || st.Repository.Lifecycle != repository.Active):
		default:
			kept = append(kept, st)
		}
	}
	return kept, nil
}

// visibleKeys filters repository names for the subject of the request, on the
// index the request holds. A holder of repositories:read-config needs no read
// grant, but the exposure ceiling of the request's endpoint binds it like every
// subject (R-EP-013, Q-EP-12): config selects the view, never what the endpoint
// shows. Without a holder no decision point is wired and nothing is shown.
func (s *Server) visibleKeys(ctx context.Context, acc *edge.Access, keys []qname.Repo, cfg bool) ([]qname.Repo, error) {
	if acc == nil {
		return nil, errNoDecisionPoint()
	}
	if !cfg {
		return acc.Readable(ctx, keys)
	}
	return acc.Exposed(keys), nil
}

// CreateRepository implements POST /api/v1/repositories (R-REPO-009). The old unscoped route is gone: the
// path names the project (see [Server.CreateProjectRepository]).

// CreateProjectRepository implements POST /api/v1/projects/{projectKey}/repositories (R-REPO-009).
func (s *Server) CreateProjectRepository(w http.ResponseWriter, r *http.Request, projectKey string, params gen.CreateProjectRepositoryParams) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var raw, doc []byte
	var project *string
	if err == nil {
		raw, doc, project, err = s.documentBody(w, r)
	}
	if err == nil {
		err = sameProject(project, projectKey)
	}
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(r.Context(), projectKey)
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.writeCaller(r)
		caller.ConfirmShadowing, caller.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// A create of a virtual repository whose shadowing check asks the remote members runs again once they answered (R-REPO-048):
	// the run that asked rolled back, the Idempotency-Key included.
	err = svc.WithShadowing(r.Context(), caller, func(caller repository.Caller) error {
		return s.idem.Do(w, r, raw, IdempotentOp{Hold: repository.HoldCreate(doc), Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			st, err := svc.CreateTx(ctx, tx, caller, projectKey, doc)
			if err != nil {
				return Outcome{}, err
			}
			rep := toRep(s.uncommittedBases(ctx), s.listedBastions(st), "", cfg, true) // a new repository has no picture
			rep.TermsConfirmation = termsConfirmation(st, cfg, internalCaller(ctx))
			// The create has not committed: its marker is read in its transaction (R-TFP-013).
			if rep.ManagedBy, err = markerInTx(ctx, tx, managed.Repository(st.Repository.ID)); err != nil {
				return Outcome{}, err
			}
			return Outcome{
				Status: http.StatusCreated,
				Header: map[string]string{"Location": repositoryURL(r, st.Repository.Name), "ETag": ETag(st.Repository.Version, "")},
				Body:   rep,
			}, nil
		}})
	})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// readsConfig reports whether the caller sees the full configuration of the repositories of the
// project: it holds repositories:read-config, or it is an Owner of the project (Q-AUTHZ-208).
func (s *Server) readsConfig(ctx context.Context, project string) (bool, error) {
	held, err := s.holds(ctx, capabilityReadConfig)
	if err != nil || held {
		return held, err
	}
	pa, ok := s.o.Access.(ProjectAccess)
	if !ok {
		return false, nil
	}
	return pa.Owns(ctx, project)
}

// repositoryInSight reads a repository for a caller who may read its record, and says whether the caller reads the configuration. The
// order is that of every read that names a repository and is public in the declaration: the anonymous gate, then the authorization, then
// the repository. So a caller without a credential is answered 401 while nothing is public, before anything is looked up, and one answer
// stands for a repository the caller may not read and for one that does not exist (R-AUTHZ-016). ctx holds the request's access for what
// follows.
func (s *Server) repositoryInSight(r *http.Request, key qname.Repo) (ctx context.Context, st repository.Stored, cfg bool, err error) {
	ctx = r.Context()
	svc, err := s.repositoryService()
	if err == nil {
		err = s.anonymousGate(ctx)
	}
	if err != nil {
		return ctx, st, false, err
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err == nil {
		cfg, err = s.readsConfig(ctx, key.Project)
	}
	if err != nil {
		return ctx, st, false, err
	}
	if !cfg {
		// Authorization first, then the lookup: the decision point looks an unknown key
		// up itself (authz.Decider.Begin) and answers before the result is used, so a
		// repository the caller may not read is answered like a missing one.
		if acc == nil {
			return ctx, st, false, errNoDecisionPoint()
		}
		c := authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}
		if d := acc.Decide(ctx, c); !d.Allowed() {
			return ctx, st, false, d.Err()
		}
	} else {
		// The ceiling binds a configuration reader too, before the lookup, so a
		// repository the endpoint does not expose answers like a missing one
		// (R-EP-013, R-EP-014).
		exposed, err := s.visibleKeys(ctx, acc, []qname.Repo{key}, true)
		if err != nil {
			return ctx, st, false, err
		}
		if len(exposed) == 0 {
			return ctx, st, false, authz.NotFound()
		}
	}
	st, err = svc.Get(ctx, key)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Code == errs.CodeRepositoryNotFound && !cfg {
			err = authz.NotFound() // the same bytes as a repository the caller may not read
		}
		return ctx, st, false, err
	}
	if !cfg && st.Repository.Lifecycle != repository.Active {
		return ctx, st, false, authz.NotFound()
	}
	return ctx, st, cfg, nil
}

// GetRepository implements GET /api/v1/projects/{projectKey}/repositories/{repoKey} (R-REPO-010): the full
// document for a holder of repositories:read-config, the consumer view for a
// caller who may read the repository, and one 404 for everyone else, whether the
// repository exists or not (R-AUTHZ-016).
func (s *Server) GetRepository(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, _ gen.GetRepositoryParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, st, cfg, err := s.repositoryInSight(r, key)
	var icons map[string]string
	if err == nil {
		icons, err = s.repositoryIcons(ctx, st)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	icon := icons[st.Repository.ID]
	view := ""
	if !cfg {
		view = consumerView
	}
	var check *credentialCheckRep
	if cfg {
		check = s.credentialCheck(st)
	}
	// The host is the clients' endpoint's, not the repository's: the same repository may be bound on one endpoint and not on another.
	bound := ""
	if f, ok := formats.Lookup(st.Repository.Format); ok {
		bound = s.boundHost(ctx, s.clientsHost(ctx, f, key), key)
	}
	terms := termsConfirmation(st, cfg, internalCaller(ctx))
	bases := s.addressBases(ctx)
	tag := withConfirmer(withAddresses(ctx, repositoryETag(st, view, check, bound, icon), bases.addresses(key, st.Document)), terms)
	if NotModified(w, r, tag) {
		return
	}
	w.Header().Set("ETag", tag)
	if !cfg {
		writeJSON(w, r, http.StatusOK, consumerViewRep{
			ConsumerView: consumerRep(bases, s.listedBastions(st)),
			AvatarURL:    repositoryAvatarURL(key, icon), BoundHost: bound,
		})
		return
	}
	rep := toRep(bases, s.listedBastions(st), icon, true, false)
	rep.CredentialCheck, rep.TermsConfirmation = check, terms
	if rep.ManagedBy, err = s.markerOf(ctx, managed.Repository(st.Repository.ID)); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rep.BoundHost = bound
	writeJSON(w, r, http.StatusOK, rep)
}

// ReplaceRepository implements PUT /api/v1/projects/{projectKey}/repositories/{repoKey} (R-REPO-011).
func (s *Server) ReplaceRepository(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, params gen.ReplaceRepositoryParams) {
	name := qname.Repo{Project: projectKey, Key: repoKey}
	s.writeRepository(w, r, name, func(svc *repository.Service, pre repository.Precondition, doc []byte) (repository.Stored, error) {
		caller, err := s.writeCaller(r)
		if err != nil {
			return repository.Stored{}, err
		}
		caller.ConfirmShadowing, caller.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
		return svc.Replace(r.Context(), caller, name, pre, doc)
	}, func() ([]byte, *string, error) {
		_, doc, project, err := s.documentBody(w, r)
		return doc, project, err
	})
}

// UpdateRepository implements PATCH /api/v1/projects/{projectKey}/repositories/{repoKey} (R-REPO-011).
func (s *Server) UpdateRepository(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, params gen.UpdateRepositoryParams) {
	name := qname.Repo{Project: projectKey, Key: repoKey}
	s.writeRepository(w, r, name, func(svc *repository.Service, pre repository.Precondition, patch []byte) (repository.Stored, error) {
		caller, err := s.writeCaller(r)
		if err != nil {
			return repository.Stored{}, err
		}
		caller.ConfirmShadowing, caller.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
		return svc.Patch(r.Context(), caller, name, pre, MergePatcher(patch))
	}, func() ([]byte, *string, error) { return s.patchBody(w, r) })
}

// confirmed reads the query parameter confirmShadowing, the confirmation of a refusal (R-REPO-048, Q-REPO-502).
func confirmed(p *gen.ConfirmShadowing) string {
	if p == nil {
		return ""
	}
	return *p
}

// accepted reads the query parameter termsAccepted, the version of the terms of the refusal it confirms (R-REPO-062, Q-REPO-652).
func accepted(p *gen.TermsAccepted) string {
	if p == nil {
		return ""
	}
	return *p
}

// writeRepository is the shape of PUT and PATCH: 428 without If-Match before the body is read, the
// body, the write, the new tag.
func (s *Server) writeRepository(w http.ResponseWriter, r *http.Request, name qname.Repo,
	write func(*repository.Service, repository.Precondition, []byte) (repository.Stored, error), body func() ([]byte, *string, error),
) {
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var doc []byte
	var project *string
	if err == nil {
		doc, project, err = body()
	}
	if err == nil {
		err = sameProject(project, name.Project)
	}
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(r.Context(), name.Project)
	}
	var st repository.Stored
	if err == nil {
		st, err = write(svc, repositoryPrecondition(pre), doc)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rep := toRep(s.addressBases(r.Context()), s.listedBastions(st), s.iconsAfterWrite(r.Context(), st)[st.Repository.ID], cfg, true)
	rep.ManagedBy = s.markerAfterWrite(r, managed.Repository(st.Repository.ID))
	rep.TermsConfirmation = termsConfirmation(st, cfg, internalCaller(r.Context()))
	SetETag(w, st.Repository.Version, "")
	writeJSON(w, r, http.StatusOK, rep)
}

// DeleteRepository implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey} (R-REPO-013).
func (s *Server) DeleteRepository(w http.ResponseWriter, r *http.Request, projectKey, repoKey string, params gen.DeleteRepositoryParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.deleteCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var cond *repository.Precondition
	if pre.Present {
		c := repositoryPrecondition(pre)
		cond = &c
	}
	detach := params.Detach != nil && *params.Detach
	caller.ConfirmShadowing = confirmed(params.ConfirmShadowing)
	// A delete whose shadowing check asks the remote members runs again once they answered (R-REPO-048, Q-REPO-530): the run that
	// asked rolled back, the Idempotency-Key included.
	err = svc.WithShadowing(r.Context(), caller, func(caller repository.Caller) error {
		return s.idem.Do(w, r, nil, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			res, err := svc.DeleteTx(ctx, tx, caller, key, detach, cond)
			if err != nil {
				return Outcome{}, err
			}
			if res.Done {
				return Outcome{Status: http.StatusNoContent}, nil
			}
			return Outcome{
				Status: http.StatusAccepted,
				Header: map[string]string{"Location": jobLocation(r, res.JobID)},
				Body:   gen.JobReferenceEnvelope{Job: jobReference(res.JobID, repository.DeleteJobKind, res.JobState)},
			}, nil
		}})
	})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// MoveRepository implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/move (R-REPO-060, Q-REPO-217):
// the address of the repository changes, its content does not. The declaration admits the holder of
// repositories:write-config and an Owner of the source project; the second must own the target as well
// (checkMoveTarget) and is restricted: a key selector of a global policy keeps it from moving the repository
// (Q-REPO-232). The answer is the document at the new address.
func (s *Server) MoveRepository(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	svc, err := s.projects()
	var rs *repository.Service
	if err == nil {
		rs, err = s.repositoryService()
	}
	var in gen.MoveRepositoryRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && !qname.ValidProjectKey(in.Project) {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The target project is not a project key.",
			errs.WithFields(errs.InvalidValue("/project", errs.ReasonKey, "must be a project key")))
	}
	if err == nil {
		// A provisioning token whose choice is narrowed to projects moves only into one of them (Q-AUTHZ-445).
		err = provisioningCovers(r, in.Project)
	}
	var restricted bool
	if err == nil {
		restricted, err = s.checkMoveTarget(r, in.Project)
	}
	// The refusal is of the repository that stays: what the caller is told of the target is the answer's alone (Q-AUTHZ-15550).
	err = lacks(err, capabilityWriteConfig, audit.OfRepository(qname.Repo{Project: projectKey, Key: repoKey}))
	var to qname.Repo
	var epoch int64
	if err == nil {
		to, epoch, err = svc.MoveRepository(r.Context(), caller(r), qname.Repo{Project: projectKey, Key: repoKey}, in.Project, restricted)
	}
	var st repository.Stored
	if err == nil {
		st, err = rs.Get(r.Context(), to)
	}
	if err != nil {
		s.recordRefused(r.Context(), err)
		httpserver.Problem(w, r, err)
		return
	}
	setEpoch(w, epoch)
	w.Header().Set("Location", repositoryURL(r, to))
	icon := s.iconsAfterWrite(r.Context(), st)[st.Repository.ID]
	w.Header().Set("ETag", repositoryETag(st, "", nil, "", icon))
	writeJSON(w, r, http.StatusOK, toRep(s.addressBases(r.Context()), s.listedBastions(st), icon, true, false))
}

// checkMoveTarget is the second half of the move's permission: the holder of repositories:write-config moves to
// any project; an Owner of the source project must own the target as well, and is restricted (Q-REPO-232). A
// target project the caller is no member of answers like a missing one (404), a member whose role is below Owner
// 403 (R-REPO-060).
func (s *Server) checkMoveTarget(r *http.Request, target string) (restricted bool, err error) {
	ctx := r.Context()
	held, err := s.holds(ctx, "repositories:write-config")
	if err != nil || held {
		return false, err
	}
	refused := errs.E(errs.Forbidden, errs.CodeForbidden, "The operation is not permitted.")
	pa, ok := s.o.Access.(ProjectAccess)
	if !ok {
		return true, refused
	}
	owns, err := pa.Owns(ctx, target)
	if err != nil || owns {
		return true, err
	}
	members, err := pa.Memberships(ctx)
	if err != nil {
		return true, err
	}
	for _, m := range members {
		if m.Key == target {
			return true, refused
		}
	}
	return true, errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The project %q does not exist.", target))
}
