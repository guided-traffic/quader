package v1

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/readme"
	"github.com/guided-traffic/quader/internal/repository"
)

// The guide operations of R-API-053 and R-API-070: a format's guide sections
// (formats.Guide), executed over the data of the repository and the caller, and
// beside them the setup snippets of R-API-030. The snippets go through the renderer
// of the client setup, so a snippet of the guide is the one the client setup
// answers for the same repository, client and credential mode.

// GetRepositoryGuide implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/guide. The
// operation's declaration (read on the repository) has been enforced by the time
// the handler runs.
func (s *Server) GetRepositoryGuide(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetRepositoryGuideParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ps, err := s.packageServices()
	if err == nil && ps.Guides == nil {
		err = unavailable("The guide renderer")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := s.repositoryGuide(r.Context(), ps, repoKey, params.Client)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) repositoryGuide(ctx context.Context, ps PackageServices, repoKey qname.Repo, client string) (gen.Guide, error) {
	repo, err := ps.Reader.ByName(ctx, repoKey)
	if err != nil {
		return gen.Guide{}, err
	}
	f, err := guideFormat(repo.Format, client)
	if err != nil {
		return gen.Guide{}, err
	}
	registry, _, err := setupAddress(ctx, f, repoKey, "The guide")
	if err != nil {
		return gen.Guide{}, err
	}
	virtuals := projectVirtuals(ctx, ps.Reader, repo)
	ctx, acc, err := requestHolder(ctx, ps.Decider, append([]qname.Repo{repoKey}, virtuals...)...)
	if err != nil {
		return gen.Guide{}, err
	}
	target, mayPublish := s.publishTarget(acc, repo)
	requiresAuth := true
	if keys, err := acc.ReadableAnonymously(ctx, []qname.Repo{repoKey}); err == nil {
		requiresAuth = len(keys) == 0
	}
	in := guideInput{
		Format: f, Class: repo.Class, Client: client, Anonymous: acc.Subject.Anonymous, ExposureRules: exposureRules(ctx),
		TokenEnvVar: ps.TokenEnvVar, MayPublish: mayPublish,
		Data: formats.SetupData{
			RegistryURL: registry, ImagePrefix: imagePrefix(f, registry), Repository: repoKey.String(), Project: repoKey.Project, Key: repoKey.Key, Endpoint: acc.Subject.Endpoint,
			RequiresAuth: requiresAuth, AsksCredential: requiresAuth, BoundHost: httpserver.BoundHost(ctx, repoKey),
		},
	}
	// The folder and the keys the repository's snippets name, the format's choice (formats/rpm.md R-RPM-025).
	if facts, ok, err := s.setupFacts(ctx, acc, f, repo, nil); err == nil && ok {
		in.Data.Facts = facts.Facts
	}
	if readsPrivacy(nil, f.Guide()) {
		in.Data.BoundHostPrivate = boundHostPrivate(ctx, resolveBoundHost, in.Data.BoundHost)
	}
	in.Data.PublicKey = s.setupPublicKey(ctx, nil, f.Guide(), repo.NumericID())
	in.Data.UpstreamOn = setupUpstreamOn(ctx, ps.Reader, acc, repo.Format, false, requiresAuth, acc.Subject.Anonymous,
		formats.SetupTemplatesOf(f, repo.Class), f.Guide())
	if target != nil {
		in.PublishTarget = *target
	}
	in.CertificateURLs = s.certificateURLs(ctx, acc, f, repoKey)
	in.ProjectVirtual = readableVirtual(ctx, acc, virtuals)
	return renderGuide(ps.Guides, in)
}

// projectVirtuals are the virtual repositories a local repository's guide may name as the one address for everything else
// (GuideData.ProjectVirtual, api-and-ui.md Q-UI-2194): those of its project and format that are enabled and not being deleted, the ones
// whose members hold the local repository first, then by key. None for a repository of another class, and none when the project cannot
// be read: the guide then names the virtual class.
func projectVirtuals(ctx context.Context, reader repository.Reader, repo repository.Repository) []qname.Repo {
	if reader == nil || repo.Class != repository.Local {
		return nil
	}
	all, err := reader.ListProject(ctx, repo.Name.Project)
	if err != nil {
		return nil
	}
	var holding, others []qname.Repo
	for _, r := range all {
		if r.Class != repository.Virtual || r.Format != repo.Format || r.Disabled || r.Lifecycle == repository.Deleting {
			continue
		}
		if slices.ContainsFunc(r.Members(), func(m repository.Repository) bool { return m.Name == repo.Name }) {
			holding = append(holding, r.Name)
		} else {
			others = append(others, r.Name)
		}
	}
	return append(holding, others...)
}

// readableVirtual is the first of the virtual repositories the caller may read, as its qualified name; "" for none.
func readableVirtual(ctx context.Context, acc *edge.Access, virtuals []qname.Repo) string {
	if acc == nil || len(virtuals) == 0 {
		return ""
	}
	readable, err := acc.Readable(ctx, virtuals)
	if err != nil {
		return ""
	}
	for _, v := range virtuals {
		if slices.Contains(readable, v) {
			return v.String()
		}
	}
	return ""
}

// certificateURLs are the registry URLs of a repository, without their trailing slash, on every endpoint that admits client
// certificates and on which a certificate subject reads the repository now (formats/clamav.md R-CLAMAV-006, R-CLAMAV-010): the guide's
// way with a client certificate. Empty while no endpoint admits certificates or none reads the repository.
func (s *Server) certificateURLs(ctx context.Context, acc *edge.Access, f formats.Format, repoKey qname.Repo) []string {
	var out []string
	if acc == nil {
		return out
	}
	for _, e := range s.o.Endpoints.Endpoints {
		if !e.ClientCertificates {
			continue
		}
		if keys, err := acc.ReadableByCertificate(ctx, e.Name, []qname.Repo{repoKey}); err != nil || len(keys) == 0 {
			continue
		}
		out = append(out, strings.TrimSuffix(e.BaseURL, "/")+strings.TrimSuffix(qname.ProtocolBase(f.Descriptor().ProtocolBasePath, repoKey), "/"))
	}
	return out
}

// GetFormatGuide implements GET /api/v1/formats/{format}/guide: the guide of a class
// without a repository, open to every caller that may list the formats.
func (s *Server) GetFormatGuide(w http.ResponseWriter, r *http.Request, format string, params gen.GetFormatGuideParams) {
	ctx := r.Context()
	if err := s.anonymousGate(ctx); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ps := s.o.Packages
	if ps.Guides == nil {
		httpserver.Problem(w, r, unavailable("The guide renderer"))
		return
	}
	out, err := formatGuide(ctx, ps, format, formats.Class(params.Class), params.Client)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func formatGuide(ctx context.Context, ps PackageServices, format string, class formats.Class, client string) (gen.Guide, error) {
	if _, ok := formats.Lookup(format); !ok {
		return gen.Guide{}, errs.E(errs.NotFound, errs.CodeNotFound, "No format has this name; GET /api/v1/formats lists the formats.")
	}
	f, err := guideFormat(format, client)
	if err != nil {
		return gen.Guide{}, err
	}
	if !f.Descriptor().Supports(class) {
		return gen.Guide{}, refusedParam(errs.InvalidValue("class", errs.ReasonUnsupportedClass, "is not a class of the format "+format))
	}
	registry, _, err := placeholderAddress(ctx, f, "The guide")
	if err != nil {
		return gen.Guide{}, err
	}
	sub := SubjectFrom(ctx)
	// The guide of a class teaches publishing to a signed-in reader of a class that
	// takes it, with the placeholders of the address (R-API-070); it names no target.
	return renderGuide(ps.Guides, guideInput{
		Format: f, Class: class, Client: client, Anonymous: sub.Anonymous, ExposureRules: exposureRules(ctx), TokenEnvVar: ps.TokenEnvVar,
		MayPublish: !sub.Anonymous && class != formats.Remote,
		// A class's guide names a credential for a signed-in reader, as for a repository that asks for one (ADR-749).
		Data: formats.SetupData{
			RegistryURL: registry, ImagePrefix: imagePrefix(f, registry), Endpoint: sub.Endpoint, RequiresAuth: true, AsksCredential: !sub.Anonymous,
		},
	})
}

// guideFormat returns the format of a guide and checks the client against the
// format's clients.
func guideFormat(format, client string) (formats.Format, error) {
	f, ok := formats.Lookup(format)
	if !ok {
		return nil, refusedParam(errs.InvalidValue("client", errs.ReasonNotForKind, "is not offered for the format "+format))
	}
	if err := guideClient(f, client); err != nil {
		return nil, err
	}
	return f, nil
}

// guideClient checks the client against the clients of a format with a guide.
func guideClient(f formats.Format, client string) error {
	if len(f.Guide()) == 0 {
		return refusedParam(errs.InvalidValue("client", errs.ReasonNotForKind, "is not offered for the format "+string(f.Descriptor().ID)))
	}
	var ids []string
	for _, c := range f.Descriptor().Clients {
		ids = append(ids, c.ID)
	}
	if !slices.Contains(ids, client) {
		return refusedParam(errs.NotOneOf("client", ids...))
	}
	return nil
}

// exposureRules reports whether the endpoint the request arrived on serves under
// exposure rules.
func exposureRules(ctx context.Context) bool {
	ep := httpserver.EndpointFrom(ctx)
	return ep != nil && ep.ExposureMode() == config.ExposureRules
}

// guideInput is everything a guide is made of.
type guideInput struct {
	Format formats.Format
	Class  formats.Class
	Client string
	// Data is the data of the setup templates; RequiresAuth is cleared for an
	// anonymous caller, as the client setup clears it for credentials=none.
	Data formats.SetupData
	// PublishTarget names the target only when MayPublish.
	PublishTarget string
	// MayPublish renders the publish snippets; for a repository it also keeps the
	// sections of the topics publish and maintain (R-API-070).
	MayPublish    bool
	Anonymous     bool
	ExposureRules bool
	TokenEnvVar   string
	// CertificateURLs are the repository's registry URLs on the endpoints that admit client certificates and where a certificate
	// holder reads it now (GuideData.CertificateURLs).
	CertificateURLs []string
	// ProjectVirtual is the virtual repository of the project a local repository's guide names (GuideData.ProjectVirtual).
	ProjectVirtual string
}

// renderGuide renders the setup snippets of the client and runs the sections that
// apply to the class and the client in topic order, rewrites the credential
// reference by the caller's mode and renders the Markdown.
func renderGuide(rd *readme.Renderer, in guideInput) (gen.Guide, error) {
	creds := credEnv
	if in.Anonymous {
		creds = credNone
		in.Data.RequiresAuth = false
		in.Data.Anonymous = true
	}
	setup := setupInput{
		Templates: formats.SetupTemplatesOf(in.Format, in.Class), Client: in.Client, Credentials: creds, TokenEnvVar: in.TokenEnvVar,
		Data: in.Data, MayPublish: in.MayPublish,
	}
	snippets, err := renderSnippets(setup)
	if err != nil {
		return gen.Guide{}, errs.Wrap(err, "api.renderGuide")
	}
	data := formats.GuideData{
		SetupData: in.Data, Class: in.Class, Client: in.Client,
		ExposureRules: in.ExposureRules, TokenEnvVar: in.TokenEnvVar, CertificateURLs: in.CertificateURLs,
		ProjectVirtual: in.ProjectVirtual,
	}
	if in.MayPublish {
		data.PublishTarget = in.PublishTarget
	}
	out := gen.Guide{
		Format: string(in.Format.Descriptor().ID), Class: gen.GuideClass(in.Class), Client: in.Client,
		RegistryUrl: in.Data.RegistryURL, Credentials: gen.GuideCredentials(creds), ExposureRules: in.ExposureRules,
		Snippets: make([]gen.ClientSnippet, 0, len(snippets)), Sections: []gen.GuideSection{},
	}
	for _, sn := range snippets {
		if holdsTokenShape(sn.Content) {
			// Not reachable with a template over SetupData; a defect that would
			// otherwise hand a token to a caller.
			return gen.Guide{}, errs.E(errs.Internal, errs.CodeInternal, "A guide snippet holds a token.")
		}
		out.Snippets = append(out.Snippets, clientSnippet(sn))
	}
	if in.Data.Repository != "" {
		key := in.Data.Repository
		out.Repository = &key
	}
	if data.PublishTarget != "" {
		t := data.PublishTarget
		out.PublishTarget = &t
	}
	for _, sec := range orderedSections(in.Format.Guide()) {
		if !sec.AppliesTo(in.Class, in.Client) || !keepsSection(sec, in) {
			continue
		}
		gs, ok, err := guideSection(rd, sec, data, setup)
		if err != nil {
			return gen.Guide{}, err
		}
		if ok {
			out.Sections = append(out.Sections, gs)
		}
	}
	return out, nil
}

// keepsSection reports whether a section belongs in the guide of the reader: the
// guide of a repository leaves publishing and its upkeep out for a reader who may
// not publish there (R-API-070), so that the page of a reader holds what the reader
// can do. The guide of a class keeps them; its templates leave them out for an
// anonymous reader.
func keepsSection(sec formats.GuideSection, in guideInput) bool {
	if in.Data.Repository == "" || in.MayPublish {
		return true
	}
	return sec.Topic != formats.GuidePublish && sec.Topic != formats.GuideMaintain
}

// guideSection renders one section; ok is false for a section that says nothing.
func guideSection(rd *readme.Renderer, sec formats.GuideSection, data formats.GuideData, setup setupInput) (gen.GuideSection, bool, error) {
	md, err := formats.ExecuteGuide(sec, data)
	if err != nil {
		return gen.GuideSection{}, false, errs.Wrap(err, "api.guideSection "+sec.ID)
	}
	md = applyCredentials(md, setup)
	if strings.TrimSpace(md) == "" {
		return gen.GuideSection{}, false, nil
	}
	gs := gen.GuideSection{Id: sec.ID, Topic: gen.GuideSectionTopic(sec.Topic), Title: sec.Title, Html: rd.Render(md).HTML}
	if slices.ContainsFunc([]string{md, gs.Html}, holdsTokenShape) {
		// Not reachable with a section over GuideData; a defect that would otherwise
		// hand a token to a caller.
		return gen.GuideSection{}, false, errs.E(errs.Internal, errs.CodeInternal, "A guide section holds a token.")
	}
	return gs, true, nil
}

// orderedSections sorts the sections by topic, stable within a topic.
func orderedSections(secs []formats.GuideSection) []formats.GuideSection {
	topics := formats.GuideTopics()
	out := slices.Clone(secs)
	slices.SortStableFunc(out, func(a, b formats.GuideSection) int {
		return slices.Index(topics, a.Topic) - slices.Index(topics, b.Topic)
	})
	return out
}
