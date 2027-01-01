package v1

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/catalogue"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// The download queue's operations (remote-curation.md R-CUR-010, R-CUR-012; work package R4 of docs/developer/remote-curation.md):
// the preview and the start of a download ahead of a client, the list of a repository's queue, one row, its retry and cancel, the
// retry of every failed row that matches, and a bulk with its cancel. Every operation that R-CUR-005 gives to "manage, or admin" is
// declared authenticated and decided here, as the mirror's run is (Q-API-199).

// RemoteDownloadsServices are the services of the download queue's operations; a nil Queue answers them with 503.
type RemoteDownloadsServices struct {
	// Queue is the queue's service.
	Queue *queue.Service
	// Decider decides whether the rules deliver a version (R-CUR-001); nil delivers everything (remotecuration.DeliverAll).
	Decider remotecuration.Decider
	// Limits charges a person's download of one version (R-CUR-010); nil charges nobody.
	Limits *limits.Engine
	// Settings are the bounds of a bulk (proxy.downloads).
	Settings config.ProxyDownloads
	// Principals names the person who started a row; nil names nobody.
	Principals LimitsPrincipals
	// Catalogue is the upstream catalogue, which counts a preview and lists a sub-section (R-CUR-010); nil counts nothing and refuses a
	// sub-section with 400 catalogue_not_offered.
	Catalogue *catalogue.Engine
	// Stored reads which versions a repository holds, for the preview's stored count; nil counts none.
	Stored StoredVersions
	// Names names the versions of the lists' rows that are commits (R-UI-283); nil names none.
	Names VersionNames
	// Describer records a preview's exchanges with the upstream and says its failure in a row's words (proxy.Attempts, R-CUR-036); nil
	// answers a preview's refusal without the extension failure.
	Describer queue.Describer
}

// downloadTarget is the remote repository an operation addresses.
type downloadTarget struct {
	ID  int64
	Key qname.Repo
	// Format is the repository's format.
	Format string
	// Upstream is the remote's upstream URL: the name a limit's sentence says (Q-CUR-175).
	Upstream string
	// RaisesLimit is the limit's accountRaisesLimit: the preset of Upstream says an account allows more, and the remote sends no
	// credential, stored or declared on this replica (Q-UI-1160).
	RaisesLimit bool
	// Syncs is the remote's remote.syncs: the interval and the pause a sync's screens say (R-CUR-027).
	Syncs repository.SyncSettings
	// PassesThrough: the remote's cache.storeArtifacts is false, so it stores nothing a download ahead or a sync would keep (R-REPO-044).
	PassesThrough bool
	// Reads decides which names of the repository the caller is told (queue_names.go).
	Reads nameReads
	// Rules are the repository's delivery rules, looked up once for the request (rulesOf, Q-CUR-110).
	Rules remotecuration.Rules
}

// downloadAccess resolves the request's decisions on the repository; 503 without a decision point.
func (s *Server) downloadAccess(ctx context.Context, key qname.Repo) (context.Context, *edge.Access, error) {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err != nil {
		return ctx, nil, err
	}
	if acc == nil {
		return ctx, nil, errNoDecisionPoint()
	}
	return ctx, acc, nil
}

// downloadReader is R-CUR-005's "see the queue": read on the repository; a repository hidden from the caller answers 404. listing asks
// it for an operation that lists names, which an unlisted repository refuses who reads it only by its level (formats/generic.md
// R-GENERIC-018).
func downloadReader(ctx context.Context, acc *edge.Access, key qname.Repo, listing bool) error {
	return acc.Decide(ctx, authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}, Listing: listing}).Err()
}

// manages reports whether the caller holds manage on the repository (the roles Maintainer and Owner) or the system role admin
// (R-CUR-005): the question of a read that chooses what it shows, and of an act that another right admits too. It records nothing
// (edge.Access.Manages, R-AUTHZ-029).
func manages(ctx context.Context, acc *edge.Access, key qname.Repo) bool {
	return acc.Manages(ctx, authz.CheckItem{Repository: key})
}

// mustManage decides manage on the repository for an act, last among the rights that admit it: nil where the caller holds it, else
// refusal, which the decision has recorded once (R-AUTHZ-029).
func mustManage(ctx context.Context, acc *edge.Access, key qname.Repo, refusal error) error {
	if acc.Decide(ctx, manageCoordinate(key)).Err() != nil {
		return refusal
	}
	return nil
}

// refuseHidden records the refusal of an act on a row or a bulk the caller is not shown, whose answer is the 404 of one that does not
// exist: byManage says that the holders of manage alone are shown it, so manage is the right the act needed.
func refuseHidden(ctx context.Context, acc *edge.Access, key qname.Repo, byManage bool) {
	if byManage {
		_ = acc.Decide(ctx, manageCoordinate(key))
	}
}

// hiddenOrigin is the origin of the queue's rows and bulks a caller is not shown: a request's examination, to whoever may not decide
// the repository's requests (R-CUR-012, Q-CUR-283), asker included, since what the run met (stored, upstream_not_found, its size)
// would say whether the upstream has the name; "" for a decider.
func hiddenOrigin(manager bool) string {
	if manager {
		return ""
	}
	return string(remotecuration.OriginRequest)
}

// downloadPopulate is the person's populate right on one version (R-CUR-010, Q-CUR-27): read and the action of cacheFillAction, with
// the endpoint's cache_fill, asked without the session cookie's refusal: the POST needs the session's CSRF token, so it is an act the
// person meant, not a navigation or an image.
func downloadPopulate(ctx context.Context, acc *edge.Access, key qname.Repo, name, version string) bool {
	return acc.MayPopulateAct(ctx, versionRead(key, name, version)).Allowed()
}

// versionRead is the read of the artifact of a version of a remote repository; an empty version is the package's.
func versionRead(key qname.Repo, name, version string) authz.Coordinate {
	return authz.Coordinate{
		Repository: key, Class: repository.Remote, Kind: authz.KindArtifact, Package: name, Version: version,
		Actions: []authz.Action{authz.Read},
	}
}

// levelIndex is the level of a start that reads the upstream's index of a level of the catalogue (Read the index, formats/debian.md
// R-DEB-036, Q-CUR-270): one row whose name is the level and whose version is empty.
const levelIndex = "index"

// indexPopulate is the person's populate right on the repository's documents (R-DEB-036): read and the action of cacheFillAction, asked
// as downloadPopulate asks it, for metadata of no package.
func indexPopulate(ctx context.Context, acc *edge.Access, key qname.Repo) bool {
	c := authz.Coordinate{Repository: key, Class: repository.Remote, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}
	return acc.MayPopulateAct(ctx, c).Allowed()
}

// indexSubject is the subject of a read of the index of a level: the format's name of the level, or 422 where the format holds no
// index of its upstream (not_applicable, Q-ARCH-1530) or reads none of that level.
func indexSubject(format, section string) (string, error) {
	ir := formats.RemoteCapabilities(formats.ID(format)).Index
	if ir == nil {
		return "", errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"Quader holds no index of this upstream to read: its catalogue asks the upstream itself.")
	}
	l, err := parseLevelParam(section, "/section")
	if err != nil {
		return "", err
	}
	subject, ok := ir.IndexLevel(l.Path)
	if !ok {
		detail := "The level " + strconv.Quote(section) + " has no index Quader reads: name a Debian suite, its component or an architecture of it, " +
			"an RPM repository's root or an apk directory of an architecture."
		return "", errs.E(errs.Invalid, errs.CodeValidation, detail,
			errs.WithFields(errs.InvalidValue("/section", errs.ReasonNotForKind, detail)))
	}
	return subject, nil
}

// downloadRemote loads the repository: 422 not_applicable for a local or virtual one.
func (s *Server) downloadRemote(ctx context.Context, key qname.Repo) (downloadTarget, error) {
	svc, err := s.repositoryService()
	if err != nil {
		return downloadTarget{}, err
	}
	st, err := svc.Get(ctx, key)
	if err != nil {
		return downloadTarget{}, err
	}
	if st.Repository.Class != repository.Remote {
		return downloadTarget{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"Only a remote repository has a download queue; "+strconv.Quote(key.String())+" is a "+string(st.Repository.Class)+" repository.")
	}
	id, err := parseRepositoryID(st.Repository.ID)
	if err != nil {
		return downloadTarget{}, err
	}
	t := downloadTarget{ID: id, Key: key, Format: st.Repository.Format}
	if rs, ok := st.Repository.Remote(); ok {
		t.Upstream, t.Syncs, t.PassesThrough = rs.URL, rs.Syncs, !rs.Cache.StoreArtifacts
		_, declared := svc.ConfiguredAccountFor(key.Project, key.Key)
		t.RaisesLimit = svc.AccountRaisesLimit(t.Format, rs.URL, declared || rs.AuthMode != repository.AuthNone)
	}
	return t, nil
}

// downloadsQueue is the queue's service; 503 without it.
func (s *Server) downloadsQueue() (*queue.Service, error) {
	if s.o.RemoteDownloads.Queue == nil {
		return nil, unavailable("The download queue")
	}
	return s.o.RemoteDownloads.Queue, nil
}

// rulesOf looks the delivery rules of a request's repository up, once for the request; a failure is the request's error, never "delivered"
// (Q-CUR-110). Without a decider every version is delivered.
func rulesOf(ctx context.Context, d remotecuration.Decider, repoID int64) (remotecuration.Rules, error) {
	if d == nil {
		return remotecuration.DeliverAll{}, nil
	}
	return d.Rules(ctx, strconv.FormatInt(repoID, 10))
}

// downloadSetup is what every operation of the queue starts with: the queue, the decisions, read on the repository (R-CUR-005: who
// sees the queue; a hidden repository answers 404) and the remote repository. A write decides its own right after it.
func (s *Server) downloadSetup(ctx context.Context, key qname.Repo) (context.Context, *queue.Service, *edge.Access, downloadTarget, error) {
	return s.downloadSetupAs(ctx, key, false)
}

// downloadListing is downloadSetup of an operation that lists the queue.
func (s *Server) downloadListing(ctx context.Context, key qname.Repo) (context.Context, *queue.Service, *edge.Access, downloadTarget, error) {
	return s.downloadSetupAs(ctx, key, true)
}

func (s *Server) downloadSetupAs(ctx context.Context, key qname.Repo, listing bool) (context.Context, *queue.Service, *edge.Access, downloadTarget, error) {
	svc, err := s.downloadsQueue()
	if err != nil {
		return ctx, nil, nil, downloadTarget{}, err
	}
	ctx, acc, err := s.downloadAccess(ctx, key)
	if err != nil {
		return ctx, nil, nil, downloadTarget{}, err
	}
	if err := downloadReader(ctx, acc, key, listing); err != nil {
		return ctx, nil, nil, downloadTarget{}, err
	}
	t, err := s.remoteOf(ctx, key)
	if err == nil {
		t.Reads, err = readsOf(ctx, acc, key, t.Format)
	}
	if err == nil {
		t.Rules, err = rulesOf(ctx, s.o.RemoteDownloads.Decider, t.ID)
	}
	return ctx, svc, acc, t, err
}

// packageSetup is downloadSetup of an operation that starts what names a package (a download ahead and its preview, which a bulk is,
// and a sync): 422 not_applicable on a remote of a format without package names, whose queue holds the rows of probes and of clients'
// fetches alone (remote-curation.md R-CUR-001, repositories-and-proxy.md Q-REPO-545), and on a remote that passes artifacts through,
// which stores nothing such a row would fetch (R-REPO-044, Q-REPO-596). The lists and the acts on what exists answer as
// for any remote: such a remote has no bulk or sync to list.
func (s *Server) packageSetup(ctx context.Context, key qname.Repo, what string) (context.Context, *queue.Service, *edge.Access, downloadTarget, error) {
	ctx, svc, acc, t, err := s.downloadSetup(ctx, key)
	if err == nil {
		err = namesNoPackage(t.Format, what)
	}
	if err == nil && t.PassesThrough {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable, what+" stores what it fetches, and "+strconv.Quote(key.String())+
			" passes artifacts through and stores none (cache.storeArtifacts is false).")
	}
	return ctx, svc, acc, t, err
}

// noPackageNames reports whether the catalog knows the format and it has no package names (catalog.Facts.PackageNames, Q-REPO-545).
func noPackageNames(format string) bool {
	e, ok := catalog.Default().Lookup(format)
	return ok && !e.PackageNames
}

// namesNoPackage is the 422 not_applicable of what names a package on a remote of a format without package names (R-CUR-001,
// Q-REPO-545): what is the subject of the sentence. nil for a format with package names and for one the catalog does not know.
func namesNoPackage(format, what string) error {
	if !noPackageNames(format) {
		return nil
	}
	return errs.E(errs.Unprocessable, errs.CodeNotApplicable, what+" names a package, and the format "+strconv.Quote(format)+
		" has no package names: its remote repository is narrowed by path sections of its delivery rules.")
}

// downloadRequest is the body of a preview and a start (R-CUR-010).
type downloadRequest struct {
	Level              string  `json:"level"`
	Name               string  `json:"name,omitempty"`
	Version            string  `json:"version,omitempty"`
	Section            string  `json:"section,omitempty"`
	MaxVersions        *int    `json:"maxVersions,omitempty"`
	MaxBytes           *int64  `json:"maxBytes,omitempty"`
	IncludePrereleases *bool   `json:"includePrereleases,omitempty"`
	FromVersion        *string `json:"fromVersion,omitempty"`
	ToVersion          *string `json:"toVersion,omitempty"`
	ToInclusive        *bool   `json:"toInclusive,omitempty"`
	Again              bool    `json:"again,omitempty"`
	// Sync names the sync whose bounds the caller is about to change, in a preview alone (Q-CUR-303).
	Sync string `json:"sync,omitempty"`
}

// downloadBounds are a bulk's bounds: the configuration's, lowered by the request, pre-releases only where the request asks for them
// (Q-CUR-304), and a package's range of versions (R-CUR-010, Q-CUR-190): fromVersion and toVersion null for no bound on that side, in the format's canonical form once checked.
type downloadBounds struct {
	MaxVersions        int     `json:"maxVersions"`
	MaxBytes           int64   `json:"maxBytes"`
	IncludePrereleases bool    `json:"includePrereleases"`
	FromVersion        *string `json:"fromVersion"`
	ToVersion          *string `json:"toVersion"`
	ToInclusive        bool    `json:"toInclusive"`
}

// versionRange is the bounds' range of versions.
func (b downloadBounds) versionRange() remotecuration.Range {
	var r remotecuration.Range
	if b.FromVersion != nil {
		r.From = *b.FromVersion
	}
	if b.ToVersion != nil {
		r.To = *b.ToVersion
	}
	r.ToInclusive = b.ToInclusive
	return r
}

// boundsOf are the bounds of a stored bulk.
func boundsOf(b queue.Bulk) downloadBounds {
	return downloadBounds{
		MaxVersions: b.MaxVersions, MaxBytes: b.MaxBytes, IncludePrereleases: b.IncludePrereleases,
		FromVersion: optionalString(b.FromVersion), ToVersion: optionalString(b.ToVersion), ToInclusive: b.ToInclusive || b.ToVersion == "",
	}
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// parseDownloadRequest reads and checks the body: the level's members present, the bounds no higher than the configuration's.
func (s *Server) parseDownloadRequest(w http.ResponseWriter, r *http.Request) (downloadRequest, downloadBounds, []byte, error) {
	var in downloadRequest
	body, err := readOptionalBody(w, r, s.bodyLimit())
	if err == nil && body == nil {
		err = errs.E(errs.Invalid, errs.CodeInvalid, "The request needs a body with the level of the download.")
	}
	if err == nil {
		err = requireJSON(r, MediaJSON)
	}
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err != nil {
		return in, downloadBounds{}, nil, err
	}
	b := s.bulkLimits()
	field := func(f errs.FieldError) error { return errs.RefusedField(f) }
	switch in.Level {
	case string(queue.LevelVersion):
		if in.Name == "" || in.Version == "" {
			return in, b, nil, field(errs.Required("/version", "A download of one version names the package and the version."))
		}
	case string(queue.LevelPackage):
		if in.Name == "" {
			return in, b, nil, field(errs.Required("/name", "A download of every version names the package."))
		}
	case string(queue.LevelSection):
		if in.Section == "" {
			return in, b, nil, field(errs.Required("/section", "A download of a sub-section names the section."))
		}
	case levelIndex:
		if in.Section == "" {
			return in, b, nil, field(errs.Required("/section", "A read of the index names the level whose index it reads."))
		}
		if in.Name != "" || in.Version != "" || in.MaxVersions != nil || in.MaxBytes != nil || in.IncludePrereleases != nil ||
			in.FromVersion != nil || in.ToVersion != nil || in.ToInclusive != nil {
			return in, b, nil, field(errs.InvalidValue("/level", errs.ReasonNotForKind, "A read of the index takes the level as its section and nothing else."))
		}
	default:
		return in, b, nil, field(errs.NotOneOf("/level", "version", "package", "section", "index"))
	}
	if in.Again && in.Level != levelIndex {
		return in, b, nil, field(errs.InvalidValue("/again", errs.ReasonNotForKind, "again belongs to a read of the index: it starts one though the level's read failed within the hour."))
	}
	if in.Sync != "" && in.Level != string(queue.LevelPackage) && in.Level != string(queue.LevelSection) {
		return in, b, nil, field(errs.InvalidValue("/sync", errs.ReasonNotForKind, "sync belongs to the preview of a package or a sub-section that is kept in sync."))
	}
	if err := lowerBounds(in, &b); err != nil {
		return in, b, nil, err
	}
	return in, b, body, nil
}

// bulkLimits are the installation's limits of a bulk (proxy.downloads.*), the bounds of a request that names none.
func (s *Server) bulkLimits() downloadBounds {
	cfg := s.o.RemoteDownloads.Settings
	return downloadBounds{MaxVersions: max(cfg.MaxVersionsPerBulk, 1), MaxBytes: max(int64(cfg.MaxBytesPerBulk), 1), ToInclusive: true}
}

// lowerBounds writes the request's bounds into b, the installation's limits, each no higher than it, and the range's syntax.
func lowerBounds(in downloadRequest, b *downloadBounds) error {
	if in.MaxVersions != nil {
		if *in.MaxVersions < 1 || *in.MaxVersions > b.MaxVersions {
			return errs.RefusedField(errs.Between("/maxVersions", 1, int64(b.MaxVersions), errs.UnitNumber).Saying(
				"maxVersions is 1 to " + strconv.Itoa(b.MaxVersions) + " (proxy.downloads.max_versions_per_bulk)."))
		}
		b.MaxVersions = *in.MaxVersions
	}
	if in.MaxBytes != nil {
		if *in.MaxBytes < 1 || *in.MaxBytes > b.MaxBytes {
			return errs.RefusedField(errs.Between("/maxBytes", 1, b.MaxBytes, errs.UnitBytes).Saying(
				"maxBytes is 1 to " + strconv.FormatInt(b.MaxBytes, 10) + " (proxy.downloads.max_bytes_per_bulk)."))
		}
		b.MaxBytes = *in.MaxBytes
	}
	if in.IncludePrereleases != nil {
		b.IncludePrereleases = *in.IncludePrereleases
	}
	return rangeSyntax(in, b)
}

// startRefusesSync refuses a start that names a sync: only a preview does (Q-CUR-303).
func startRefusesSync(in downloadRequest) error {
	if in.Sync == "" {
		return nil
	}
	return errs.RefusedField(errs.InvalidValue("/sync", errs.ReasonNotForKind, "Only a preview names a sync: a sync's bounds change with PUT download-syncs/{syncId}."))
}

// maxVersionBound is the longest bound of a range, the longest version a row of the queue holds (R-CUR-011).
const maxVersionBound = 256

// rangeSyntax reads a package's range of versions (R-CUR-010, Q-CUR-190): a bound names a version of at most 256 bytes, and only a
// package's bulk has one. Whether the format ranks the bounds is checked against the repository's format (downloadRange).
func rangeSyntax(in downloadRequest, b *downloadBounds) error {
	for _, f := range []struct {
		ptr string
		v   *string
	}{{"/fromVersion", in.FromVersion}, {"/toVersion", in.ToVersion}} {
		if f.v == nil {
			continue
		}
		if in.Level != string(queue.LevelPackage) {
			return errs.RefusedField(errs.InvalidValue(f.ptr, errs.ReasonNotForKind,
				"A range of versions bounds a download of every version of one package; a version or a sub-section has none."))
		}
		if v := strings.TrimSpace(*f.v); v == "" || len(v) > maxVersionBound {
			return errs.RefusedField(errs.Between(f.ptr, 1, maxVersionBound, errs.UnitBytes))
		}
	}
	if in.FromVersion != nil {
		v := strings.TrimSpace(*in.FromVersion)
		b.FromVersion = &v
	}
	if in.ToVersion != nil {
		v := strings.TrimSpace(*in.ToVersion)
		b.ToVersion = &v
	}
	if in.ToInclusive != nil {
		b.ToInclusive = *in.ToInclusive
	}
	return nil
}

// versionOrder is the order a range of the format's versions is read by (Q-CUR-190): the registered format's view adapter, whose
// Compare and sort key order every list of the format, and its canon (R-CUR-006). ok is false for a format without a view adapter.
// The format host's planner builds the same order (formathost.rangeOrder).
func versionOrder(format string) (remotecuration.Order, bool) {
	f, ok := formats.Lookup(format)
	if !ok || f.View() == nil {
		return remotecuration.Order{}, false
	}
	o := remotecuration.Order{View: f.View(), Prerelease: f.View().Prerelease}
	if c := f.Descriptor().VersionCanon; c != nil {
		o.Canon = c
	}
	return o, true
}

// downloadRange checks a package's range of versions in the repository's format and writes its bounds in the format's canonical form
// (R-CUR-010, R-CUR-006, Q-CUR-192): a bound the format does not rank (a string that is no version, an OCI tag such as latest) answers
// 422 invalid_version at its pointer; a range that holds no version answers 422 validation_failed at /toVersion with the field code
// out_of_range and a sentence. The order is the format's view adapter's,
// the order of every list of the format; a bound need not be a version the upstream has.
func downloadRange(format string, b *downloadBounds) error {
	if b.FromVersion == nil && b.ToVersion == nil {
		return nil
	}
	o, ok := versionOrder(format)
	if !ok {
		return errs.RefusedField(errs.InvalidValue("/fromVersion", errs.ReasonNotForKind,
			"The format "+format+" has no order of versions to bound a download by."))
	}
	for _, f := range []struct {
		ptr, name string
		v         **string
	}{{"/fromVersion", "fromVersion", &b.FromVersion}, {"/toVersion", "toVersion", &b.ToVersion}} {
		if *f.v == nil {
			continue
		}
		c, ok := o.Rank(**f.v)
		if !ok {
			e := errs.InvalidValue(f.ptr, errs.ReasonVersion, f.name+" "+strconv.Quote(**f.v)+" is no version the format "+format+
				" orders: a range is bounded by versions, not by a tag such as latest or by a range expression.")
			return errs.E(errs.Unprocessable, errs.CodeInvalidVersion, e.Detail, errs.WithFields(e))
		}
		*f.v = &c
	}
	if r := b.versionRange(); r.Empty(o) {
		why := "lies below fromVersion " + r.From
		if o.View.Compare(r.From, r.To) == 0 {
			why = "equals fromVersion " + r.From + " and is excluded (toInclusive false)"
		}
		return errs.RefusedField(errs.InvalidValue("/toVersion", errs.ReasonNoVersionInRange,
			"toVersion "+r.To+" "+why+": the range holds no version."))
	}
	return nil
}

// checkDownloadNames checks what a preview, a start or a sync names, before anybody's right is asked (R-CUR-010): the name by the
// format's rule and without the characters of a pattern, as a request for an allow is checked (422 invalid_name); the version by its
// length and characters alone, since a tag or a branch is one (422 invalid_version); the section likewise (422 validation_failed). A
// format without a name rule takes any name, a file's path with brackets too. The name is stored as given.
func checkDownloadNames(format string, in downloadRequest) error {
	if in.Name != "" {
		n, ok := catalog.Default().NormalizeName(format, in.Name)
		if e, known := catalog.Default().Lookup(format); known && e.Names != nil {
			ok = ok && !strings.ContainsAny(n, "*?[]{}")
		}
		if !ok || len(in.Name) > rules.MaxNameLength || strings.ContainsFunc(in.Name, unicode.IsControl) {
			return errs.E(errs.Unprocessable, errs.CodeInvalidName, "The name is no package name of the format.",
				errs.WithFields(errs.InvalidValue("/name", errs.ReasonPackageName, "the name is no package name of the format")))
		}
	}
	if len(in.Version) > rules.MaxVersionLength || strings.ContainsFunc(in.Version, unicode.IsControl) {
		return errs.E(errs.Unprocessable, errs.CodeInvalidVersion, "A version has at most 256 bytes and no control character.",
			errs.WithFields(errs.InvalidValue("/version", errs.ReasonVersion, "a version has at most 256 bytes and no control character")))
	}
	switch {
	case len(in.Section) > maxSectionLength:
		return errs.RefusedField(errs.AtMost("/section", maxSectionLength, errs.UnitBytes))
	case strings.ContainsFunc(in.Section, unicode.IsControl):
		return errs.RefusedField(errs.InvalidValue("/section", errs.ReasonPath, "a section holds no control character"))
	}
	return nil
}

// maxSectionLength is the longest section a bulk or a sync holds, in bytes.
const maxSectionLength = 1024

// mayStart decides who starts a download (R-CUR-005, R-CUR-010): one version the rules deliver, whoever may populate the repository;
// one version they do not deliver, a package and a section, the holders of manage and the administrator. charged reports a version a
// person starts by the populate right, which is charged to the person.
func (s *Server) mayStart(ctx context.Context, acc *edge.Access, t downloadTarget, in downloadRequest) (charged bool, err error) {
	if in.Level == levelIndex {
		// Read the index (R-DEB-036): whoever may populate the repository, charged as a client's apt update would be; the documents it
		// stores are no version the rules decide (R-CUR-003).
		if indexPopulate(ctx, acc, t.Key) {
			return true, nil
		}
		return true, mustManage(ctx, acc, t.Key, errs.E(errs.Forbidden, errs.CodePopulateNotPermitted,
			"You may not fill the cache of "+strconv.Quote(t.Key.String())+": reading the upstream's index needs the right to populate it."))
	}
	if in.Level == string(queue.LevelVersion) && t.Rules.Decide(in.Name, in.Version).Delivered {
		if downloadPopulate(ctx, acc, t.Key, in.Name, in.Version) {
			return true, nil
		}
		return true, mustManage(ctx, acc, t.Key, errs.E(errs.Forbidden, errs.CodePopulateNotPermitted,
			"You may not fill the cache of "+strconv.Quote(t.Key.String())+": downloading ahead needs the right to populate it."))
	}
	return in.Level == string(queue.LevelVersion), mustManage(ctx, acc, t.Key, errs.E(errs.Forbidden, errs.CodeForbidden,
		"Downloading every version, a sub-section, or a version this repository does not deliver needs manage on "+strconv.Quote(t.Key.String())+"."))
}

// PreviewRemoteDownload implements POST …/downloads/preview (R-CUR-010).
func (s *Server) PreviewRemoteDownload(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, _, acc, t, err := s.packageSetup(r.Context(), key, "A download ahead")
	var in downloadRequest
	var b downloadBounds
	if err == nil {
		in, b, _, err = s.parseDownloadRequest(w, r)
	}
	if err == nil {
		err = checkDownloadNames(t.Format, in)
	}
	if err == nil {
		_, err = s.mayStart(ctx, acc, t, in)
	}
	if err == nil {
		err = downloadRange(t.Format, &b)
	}
	if err == nil && in.Level == levelIndex {
		err = errs.E(errs.Invalid, errs.CodeValidation, "A read of the index has nothing to preview: it reads the level's index and stores no version.",
			errs.WithFields(errs.NotOneOf("/level", "version", "package", "section")))
	}
	var out map[string]any
	if err == nil {
		if d := s.o.RemoteDownloads.Describer; d != nil {
			ctx = d.Attempt(ctx) // the engine records the preview's exchanges, for its failure (R-CUR-036)
		}
		if out, err = s.preview(ctx, acc, t, in, b); err != nil {
			err = s.previewFailure(ctx, acc, t, err)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.previewRemoteDownload"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// previewFailure gives a preview's refusal because the upstream could not be read (an error of the upstream's kinds: its versions,
// its level's page, its catalogue's answers) the extension failure in a row's failure's form, without stages and earlier attempts
// (R-CUR-036). A preview has no starter, so it draws the line of the queue's limit: what the upstream wrote goes to a holder of
// manage or the system role admin (Q-CUR-322). Any other error, and every error without a describer, is answered as it is.
func (s *Server) previewFailure(ctx context.Context, acc *edge.Access, t downloadTarget, err error) error {
	d := s.o.RemoteDownloads.Describer
	ee, ok := errs.As(err)
	if d == nil || !ok || (ee.Kind != errs.UpstreamFailed && ee.Kind != errs.UpstreamTimeout) {
		return err
	}
	f := d.Describe(ctx, err)
	f.At = time.Now()
	f.Fit()
	c := *ee
	c.Extensions = maps.Clone(ee.Extensions)
	if c.Extensions == nil {
		c.Extensions = map[string]any{}
	}
	v := failureView(&f, s.failureReader(ctx, t, manages(ctx, acc, t.Key)), true)
	delete(v, "earlier") // a preview is one attempt
	c.Extensions["failure"] = v
	return &c
}

// sectionNotOffered answers a sub-section of an upstream whose catalogue lists no levels.
func sectionNotOffered(reason string) error {
	if reason == "" {
		reason = "The upstream of this repository lists no sub-sections; download a package or a version."
	}
	return errs.E(errs.Invalid, errs.CodeCatalogueNotOffered, reason)
}

// StartRemoteDownload implements POST …/downloads (R-CUR-010).
func (s *Server) StartRemoteDownload(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, _ gen.StartRemoteDownloadParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.packageSetup(r.Context(), key, "A download ahead")
	if err == nil && s.idem == nil {
		err = unavailable("The download queue")
	}
	var in downloadRequest
	var b downloadBounds
	var body []byte
	if err == nil {
		in, b, body, err = s.parseDownloadRequest(w, r)
	}
	if err == nil {
		err = startRefusesSync(in)
	}
	if err == nil {
		err = checkDownloadNames(t.Format, in)
	}
	var charged bool
	if err == nil {
		charged, err = s.mayStart(ctx, acc, t, in)
	}
	if err == nil {
		err = downloadRange(t.Format, &b)
	}
	if err == nil && in.Level == string(queue.LevelSection) {
		err = s.sectionOffered(ctx, t, in.Section)
	}
	if err == nil && in.Level == levelIndex {
		in.Section, err = indexSubject(t.Format, in.Section)
	}
	var ticket []byte
	if err == nil && charged {
		ticket, err = s.downloadCharge(r, ctx, acc, t)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.startRemoteDownload"))
		return
	}
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		return s.startDownload(ctx, r, tx, svc, acc, t, in, b, ticket)
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// downloadCharge takes step 9a for the caller's budget key at the remote (R-CUR-010, R-LIM-037): a refusal answers 429 and queues
// nothing; the ticket travels with the row to the worker.
func (s *Server) downloadCharge(r *http.Request, ctx context.Context, acc *edge.Access, t downloadTarget) ([]byte, error) { //nolint:revive // the request carries the caller
	eng := s.o.RemoteDownloads.Limits
	if eng == nil {
		return nil, nil
	}
	who := httplimit.CallerOf(r, httpcaller.PrincipalFrom(ctx), administratorOf(acc, acc.Subject))
	tk, ok, err := eng.StartDownload(ctx, who, t.Key, t.ID)
	if err != nil || !ok || !tk.Charged() {
		return nil, err
	}
	return json.Marshal(tk)
}

func (s *Server) startDownload(ctx context.Context, r *http.Request, tx meta.Tx, svc *queue.Service, acc *edge.Access, t downloadTarget,
	in downloadRequest, b downloadBounds, ticket []byte,
) (Outcome, error) {
	details := map[string]any{"level": in.Level, "subject": in.Name, "bounds": b}
	var out Outcome
	if in.Level == string(queue.LevelVersion) || in.Level == levelIndex {
		nr := queue.NewRow{
			RepoID: t.ID, Name: in.Name, Version: in.Version, Origin: remotecuration.OriginPerson, StartedBy: callerID(ctx), Ticket: ticket,
		}
		if in.Level == levelIndex {
			nr.Name, nr.Probe, nr.Again = in.Section, &queue.Probe{Index: true}, in.Again
			details["subject"] = in.Section
		} else {
			details["version"] = in.Version
		}
		row, err := svc.Add(ctx, tx, nr)
		if err != nil {
			return Outcome{}, s.downloadError(ctx, acc, t, err)
		}
		details["row"], details["count"] = row.ID, 1
		out = Outcome{
			Status: http.StatusAccepted, Body: map[string]any{"download": s.downloadView(ctx, acc, t, row)},
			Header: map[string]string{"Location": downloadsBase(t.Key) + "/downloads/" + row.ID},
		}
	} else {
		subject := in.Name
		if in.Level == string(queue.LevelSection) {
			subject = in.Section
		}
		details["subject"] = subject
		bulk, err := svc.StartBulk(ctx, tx, queue.BulkSpec{
			RepoID: t.ID, Level: queue.Level(in.Level), Subject: subject, MaxVersions: b.MaxVersions, MaxBytes: b.MaxBytes,
			IncludePrereleases: b.IncludePrereleases, Range: b.versionRange(), StartedBy: callerID(ctx),
		})
		if err != nil {
			return Outcome{}, err
		}
		details["bulk"], details["count"] = bulk.ID, 0
		out = Outcome{
			Status: http.StatusAccepted, Body: map[string]any{"bulk": s.bulkView(ctx, acc, t, bulk, nil)},
			Header: map[string]string{"Location": downloadsBase(t.Key) + "/download-bulks/" + bulk.ID},
		}
	}
	if err := s.downloadEvent(ctx, r, tx, t, audit.EventRemoteDownloadStarted, details); err != nil {
		return Outcome{}, err
	}
	return out, nil
}

func downloadsBase(key qname.Repo) string {
	return "/api/v1/projects/" + key.Project + "/repositories/" + key.Key
}

// downloadEvent records one of the queue's events in the operation's transaction (R-CUR-019).
func (s *Server) downloadEvent(ctx context.Context, r *http.Request, tx meta.Tx, t downloadTarget, typ string, details map[string]any) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	return s.recorder().RecordTx(ctx, tx, audit.Event{
		Type: typ, Actor: ActorFrom(httpcaller.PrincipalFrom(ctx)), Outcome: audit.Success, Source: auditSource(r),
		Subject: audit.Subject{Kind: "repository", ID: strconv.FormatInt(t.ID, 10), Name: t.Key.String()}, Repository: t.Key.String(), Details: raw,
	})
}

// downloadError maps the queue's refusals to the API's codes. The 409 of a version queued already carries its row to who is shown it
// alone; to another caller it names neither the row nor its state (R-CUR-012).
func (s *Server) downloadError(ctx context.Context, acc *edge.Access, t downloadTarget, err error) error {
	var qe *queue.QueuedError
	var fe *queue.FullError
	var ie *queue.IndexFailedError
	switch {
	case errors.As(err, &ie):
		return errs.E(errs.Conflict, errs.CodeIndexReadFailed,
			"The read of the index of "+ie.Row.Name+" failed at "+ie.Row.FinishedAt.UTC().Format(time.RFC3339)+": row "+ie.Row.ID+
				". A read of it starts again after "+ie.Until.UTC().Format(time.RFC3339)+", or at once with again.",
			errs.WithRetryAfter(max(time.Until(ie.Until).Round(time.Second), time.Second)),
			errs.WithExtension("download", s.downloadView(ctx, acc, t, ie.Row)), errs.WithExtension("retryAt", ie.Until.UTC()))
	case errors.As(err, &qe) && s.rowHidden(ctx, acc, t, qe.Row):
		return errs.E(errs.Conflict, errs.CodeAlreadyQueued,
			"A download of "+qe.Row.Name+" "+qe.Row.Version+" waits or runs in this repository's queue already.")
	case errors.As(err, &qe):
		return errs.E(errs.Conflict, errs.CodeAlreadyQueued,
			"A download of "+qe.Row.Name+" "+qe.Row.Version+" is "+string(qe.Row.State)+" in this repository's queue: row "+qe.Row.ID+".",
			errs.WithExtension("download", s.downloadView(ctx, acc, t, qe.Row)))
	case errors.As(err, &fe):
		return errs.E(errs.RateLimited, errs.CodeDownloadQueueFull,
			"The download queue of "+strconv.Quote(t.Key.String())+" holds "+strconv.Itoa(fe.Waiting)+" waiting downloads, as many as it may.",
			errs.WithRetryAfter(time.Minute), errs.WithExtension("waiting", fe.Waiting))
	case errors.Is(err, queue.ErrAlreadySynced), errors.Is(err, queue.ErrTooManySyncs), errors.Is(err, queue.ErrSyncRunning):
		return s.syncError(ctx, acc, t, err)
	case errors.Is(err, queue.ErrNotRetryable):
		return errs.E(errs.Conflict, errs.CodeNotRetryable, "Only a failed or cancelled download can be retried.")
	case errors.Is(err, queue.ErrNotFound):
		return errs.E(errs.NotFound, errs.CodeNotFound, "The download does not exist in this repository.")
	}
	return err
}

// downloadView is a row as the API answers it (R-CUR-012): startedBy names a person, and the failure says what the upstream wrote,
// only to those who may set rules and to that person; delivery says whether the rules deliver the version, mayAct whether the caller may
// retry or cancel the row.
func (s *Server) downloadView(ctx context.Context, acc *edge.Access, t downloadTarget, r queue.Row) map[string]any {
	out := map[string]any{
		"id": r.ID, "name": r.Name, "version": r.Version, "origin": r.Origin, "state": r.State, "outcome": nullString(string(r.Outcome)),
		"attempts": r.Attempts, "maxAttempts": r.MaxAttempts, "nextAttemptAt": nullTime(r.NotBefore),
		"startedBy": s.starter(ctx, acc, t, r.StartedBy), "bulk": nullString(r.BulkID), "request": nullString(r.RequestID),
		"files": r.Files, "stored": r.Stored, "present": r.Present, "refused": r.Refused, "bytes": r.Bytes, "occurrences": r.Occurrences,
		"failure":   s.failureFor(ctx, acc, t, r.Failure, r.StartedBy, false),
		"createdAt": r.CreatedAt.UTC(), "startedAt": nullTime(r.StartedAt), "finishedAt": nullTime(r.FinishedAt),
		"progress": nil, "mayAct": offersAct(ctx, acc, t, r),
	}
	out["index"] = indexRead(r)
	if indexRead(r) {
		// The documents a read of the index stores are no version the rules decide (R-CUR-003): they are served.
		out["delivery"] = "delivered"
		return out
	}
	d := t.Rules.Decide(r.Name, r.Version)
	switch {
	case d.Delivered:
		out["delivery"] = "delivered"
	case d.Reason == remotecuration.ReasonBlocked:
		out["delivery"] = "blocked"
	case d.Reason == remotecuration.ReasonOutsideRange:
		out["delivery"] = "outsideRange"
	default:
		out["delivery"] = "notAllowed"
	}
	return out
}

// starter names the person who started a row or a bulk to the holders of manage and to that person; to other readers both members
// are null (R-CUR-012). A row no person started has none.
func (s *Server) starter(ctx context.Context, acc *edge.Access, t downloadTarget, id string) any {
	if id == "" {
		return nil
	}
	if id != callerID(ctx) && !manages(ctx, acc, t.Key) {
		return map[string]any{"id": nil, "name": nil}
	}
	var name any
	if p := s.o.RemoteDownloads.Principals; p != nil {
		if pr, err := p.ByID(ctx, id); err == nil {
			name = pr.Name
		}
	}
	return map[string]any{"id": id, "name": name}
}

// upstreamReader reports whether the caller reads what an upstream wrote into a failure (R-CUR-012, Q-CUR-268): a holder of manage on
// the repository or of the system role admin, and the person who started the row or the bulk. startedBy is empty where no person did
// (a client's fetch, a probe, a sync).
func upstreamReader(ctx context.Context, acc *edge.Access, t downloadTarget, startedBy string) bool {
	return (startedBy != "" && startedBy == callerID(ctx)) || manages(ctx, acc, t.Key)
}

// failureReader is what a caller reads of a failure (R-CUR-036): what the upstream wrote (Q-CUR-268), and the addresses Quader asked,
// which follow the configuration's consumer view (Q-CUR-325). name is the name of the upstream's preset ("Docker Hub"), said in place
// of withheld addresses, "" for an upstream that is no preset; remote is the remote's upstream address, whose host the sentence of a
// caller who does not read the addresses must not name either.
type failureReader struct {
	upstream, addresses bool
	name, remote        string
}

// failureReader is the caller's reader of the remote's failures: upstream says whether it reads what the upstream wrote (a holder of
// manage, the system role admin, the row's starter), and such a caller reads the addresses too; any other caller reads them where it
// reads the repository's configuration (repositories:read-config or the Owner of its project, the full document of R-REPO-010). A
// decision that fails withholds them.
func (s *Server) failureReader(ctx context.Context, t downloadTarget, upstream bool) failureReader {
	return failureReader{upstream: upstream, addresses: upstream || s.readsAddresses(ctx, t.Key.Project), name: presetName(t.Format, t.Upstream), remote: t.Upstream}
}

// failureFor is the failure of a row or a bulk that startedBy started, for the caller, in the form whole or the list's; nil for none.
func (s *Server) failureFor(ctx context.Context, acc *edge.Access, t downloadTarget, f *remotecuration.Failure, startedBy string, whole bool) map[string]any {
	if f == nil {
		return nil
	}
	return failureView(f, s.failureReader(ctx, t, upstreamReader(ctx, acc, t, startedBy)), whole)
}

// failureView is a failure as the API answers it (R-CUR-011, R-CUR-012, R-CUR-036). What the upstream wrote (the excerpt, the limit's
// headers, the address it named, the host a redirect ended at and the archive's entry the sentence names) goes to an upstream reader
// only; to another reader these members are null, the sentence names no entry and upstreamWithheld says that one of them was there (Q-CUR-268, Q-CUR-314). The addresses asked (the failure's and its
// exchanges') go to who reads them; to another reader they are null, addressWithheld says that one was there, upstreamName names the
// preset in their place, and Quader's sentence names neither (Q-CUR-325). What Quader measured or decided goes to every reader: whose
// the failure is, the retry decision, the bound, the bytes, the trace and the job. whole adds the attempt's exchanges and the earlier
// attempts (a row's GET, a bulk, the limit, a preview); the list's form leaves them out, so a page of rows stays small. nil for no
// failure.
func failureView(f *remotecuration.Failure, rd failureReader, whole bool) map[string]any {
	if f == nil {
		return nil
	}
	excerpt, headers, target, detail, withheld := f.Excerpt, f.Headers, f.Target, f.Detail, false
	if !rd.upstream {
		detail = f.WithoutEntry()
		withheld = excerpt != "" || len(headers) > 0 || target != "" || detail != f.Detail
		excerpt, headers, target = "", nil, ""
	}
	address, addressWithheld, name := f.Address, false, ""
	if !rd.addresses {
		addressWithheld, address, detail, name = address != "", "", withheldDetail(f, detail, rd), rd.name
	}
	side := f.Side
	if side == "" {
		side = f.Class.Side() // a failure kept before whose it is was written
	}
	out := map[string]any{
		"class": f.Class, "side": side, "step": f.Step, "code": f.Code, "retry": retryView(f.Retry), "bound": boundView(f.Bound),
		"received": nullInt64(f.Received), "expected": nullInt64(f.Expected),
		"file": nullString(f.File), "address": nullString(address), "target": nullString(target),
		"status": nullInt(f.Status), "excerpt": nullString(excerpt), "retryAfter": nullInt(f.RetryAfter), "headers": nullHeaders(headers),
		"upstreamWithheld": withheld, "addressWithheld": addressWithheld, "upstreamName": nullString(name),
		"continuedFrom": nullInt64(f.ContinuedFrom), "restarted": nullString(f.Restarted),
		"detail": detail, "attempt": f.Attempt, "at": f.At.UTC(), "trace": nullString(f.Trace), "job": nullString(f.Job),
	}
	if !whole {
		return out
	}
	exchanges := make([]map[string]any, 0, len(f.Exchanges))
	for _, x := range f.Exchanges {
		v, held, unaddressed := exchangeView(x, rd)
		exchanges = append(exchanges, v)
		withheld, addressWithheld = withheld || held, addressWithheld || unaddressed
	}
	earlier := make([]map[string]any, 0, len(f.Earlier))
	for _, e := range f.Earlier {
		side := e.Side
		if side == "" {
			side = e.Class.Side()
		}
		earlier = append(earlier, map[string]any{
			"attempt": e.Attempt, "at": e.At.UTC(), "class": e.Class, "step": e.Step, "code": e.Code, "status": nullInt(e.Status), "side": side,
			"continuedFrom": nullInt64(e.ContinuedFrom), "restarted": nullString(e.Restarted),
		})
	}
	out["exchanges"], out["earlier"], out["upstreamWithheld"], out["addressWithheld"] = exchanges, earlier, withheld, addressWithheld
	return out
}

// withheldDetail is Quader's sentence for a caller who does not read the addresses (Q-CUR-325): detail, the sentence as kept, where it names
// none of the failure's addresses, its exchanges' and the remote's, nor their hosts; else the sentence composed again with the preset's
// name or "the upstream" in the host's place and without the engine's words, which can name a host as well; a refetch's cause, which
// names no address, still begins it (Q-REPO-702).
func withheldDetail(f *remotecuration.Failure, detail string, rd failureReader) string {
	for _, a := range f.Addresses(rd.remote) {
		if strings.Contains(detail, a) {
			return strings.TrimSpace(f.RefetchCause() + " " + f.Sentence(rd.name, ""))
		}
	}
	return detail
}

// exchangeView is an exchange of an attempt as the API answers it (R-CUR-035, R-CUR-036): the host a redirect ended at only to an
// upstream reader, the address asked only to who reads the addresses (Q-CUR-325); held and unaddressed report that the host or the
// address was there and is not answered.
func exchangeView(x remotecuration.FailureExchange, rd failureReader) (view map[string]any, held, unaddressed bool) {
	answered, address := x.AnsweredHost, x.Address
	if !rd.upstream {
		held, answered = answered != "", ""
	}
	if !rd.addresses {
		unaddressed, address = address != "", ""
	}
	return map[string]any{
		"role": x.Role, "method": x.Method, "address": nullString(address), "status": x.Status, "contentType": nullString(x.ContentType),
		"received": x.Received, "expected": nullInt64(x.Expected), "ms": x.Ms, "answeredHost": nullString(answered),
	}, held, unaddressed
}

// retryView is a failure's retry decision (R-CUR-034); nil for a failure kept before the decision was written.
func retryView(r *remotecuration.Retry) any {
	if r == nil {
		return nil
	}
	return map[string]any{"decision": r.Decision, "reason": r.Reason, "at": nullTime(r.At)}
}

// boundView is the bound of Quader's a failure names, with who raises it (R-CUR-034); nil for none.
func boundView(b *remotecuration.FailureBound) any {
	if b == nil {
		return nil
	}
	return map[string]any{"key": b.Key, "limit": b.Limit, "value": b.Value, "raisedBy": string(b.RaisedBy), "setting": nullString(b.Setting)}
}

// rowFailure is a row's failure as GET downloads/{id} answers it (R-CUR-036): whole, with the stages composed from the row (R-CUR-035).
func (s *Server) rowFailure(ctx context.Context, acc *edge.Access, t downloadTarget, r queue.Row) map[string]any {
	if r.Failure == nil {
		return nil
	}
	rd := s.failureReader(ctx, t, upstreamReader(ctx, acc, t, r.StartedBy))
	out := failureView(r.Failure, rd, true)
	out["stages"] = downloadStages(r, rd)
	return out
}

func nullHeaders(h map[string]string) any {
	if len(h) == 0 {
		return nil
	}
	return h
}

// limitView is the upstream's rate limit that holds the repository's queue, or held it last, as the list answers it (R-CUR-012,
// Q-CUR-175): since when the upstream limits, until when no row starts, whether that time is the upstream's own, the waits in a row,
// the upstream's name ("Docker Hub", else its host) and its last answer in a failure's form, as rd reads it: a limit has no starter, so
// only a holder of manage reads what the upstream wrote (Q-CUR-268), and a caller who does not read the addresses gets the preset's
// name or null in place of the host (Q-CUR-325); nil for none.
func limitView(t downloadTarget, l queue.Limit, found bool, rd failureReader, now time.Time) any {
	if !found {
		return nil
	}
	name := nullString(rd.name)
	if rd.addresses {
		name = upstreamName(t.Format, t.Upstream)
	}
	return map[string]any{
		"since": l.Since.UTC(), "until": l.Until.UTC(), "holds": l.Holds(now), "hinted": l.Hinted, "waits": l.Waits,
		"upstream": name, "failure": failureView(&l.Failure, rd, true), "accountRaisesLimit": t.RaisesLimit,
	}
}

func (s *Server) bulkView(ctx context.Context, acc *edge.Access, t downloadTarget, b queue.Bulk, rows map[string]int64) map[string]any {
	if rows == nil {
		rows = map[string]int64{}
	}
	origin := "person"
	if o := b.RowOrigin(); o != remotecuration.OriginBulk {
		origin = string(o)
	}
	return map[string]any{
		"id": b.ID, "level": b.Level, "subject": b.Subject, "origin": origin, "sync": nullString(b.SyncID), "state": b.State,
		"bounds":        boundsOf(b),
		"versionsFound": b.VersionsFound, "versionsQueued": b.VersionsQueued, "versionsRefused": b.VersionsRefused,
		"failure":   s.failureFor(ctx, acc, t, b.Failure, b.StartedBy, true),
		"startedBy": s.starter(ctx, acc, t, b.StartedBy), "createdAt": b.CreatedAt.UTC(), "finishedAt": nullTime(b.FinishedAt), "rows": rows,
	}
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC()
}

// ListRemoteDownloads implements GET …/downloads (R-CUR-012).
func (s *Server) ListRemoteDownloads(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, _ gen.ListRemoteDownloadsParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadListing(r.Context(), key)
	var lq ListQuery
	var p map[string]string
	if err == nil {
		filters := []string{"state", "class", "origin", "bulk", "name"}
		lq, err = ParseList(r, ListSpec{Filters: filters}, s.o.API.Paging)
		if err == nil {
			p, err = onceEach(r.URL.Query(), filters...)
		}
	}
	f := queue.Filter{RepoID: t.ID, Limit: lq.Limit + 1}
	manager := false
	if err == nil {
		manager = manages(ctx, acc, t.Key)
		f.State, f.Class, f.Origin, f.BulkID, f.Name = p["state"], p["class"], p["origin"], p["bulk"], p["name"]
		f.HideOrigin = hiddenOrigin(manager)
		if lq.After != nil {
			f.After, err = downloadCursor(lq.After)
		}
	}
	incomplete := false
	if err == nil {
		f.Shown, incomplete, err = shownOf(ctx, svc.Reader(), t.ID, t.Reads, manager)
	}
	var rows []queue.Row
	if err == nil {
		rows, err = svc.Reader().List(ctx, f)
	}
	var counts queue.Counts
	if err == nil {
		counts, err = svc.Reader().StateCounts(ctx, f)
	}
	var limit queue.Limit
	var limited bool
	if err == nil {
		limit, limited, err = svc.Limit(ctx, t.ID)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listRemoteDownloads"))
		return
	}
	var next *string
	if len(rows) > lq.Limit {
		rows = rows[:lq.Limit]
		last := rows[len(rows)-1]
		c := lq.EncodeCursor([]string{string(last.State), last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID})
		next = &c
		w.Header().Set("Link", "<"+nextURL(r, c)+`>; rel="next"`)
	}
	states, err := s.downloadsMalware(ctx, t, rows)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listRemoteDownloads"))
		return
	}
	progress := s.runningProgress(ctx, rows)
	name := s.rowNamer(ctx, t, rows)
	items := make([]map[string]any, 0, len(rows))
	for i, row := range rows {
		item := s.downloadView(ctx, acc, t, row)
		if states[i] != nil {
			item["malware"] = states[i]
		}
		if p, ok := progress[row.ID]; ok {
			item["progress"] = p
		}
		name(row, item)
		items = append(items, item)
	}
	writeJSON(w, r, http.StatusOK, markIncomplete(map[string]any{
		"items": items, "nextCursor": next,
		"counts": map[string]int64{"waiting": counts.Waiting, "running": counts.Running, "failed": counts.Failed, "done": counts.Done},
		"limit":  limitView(t, limit, limited, s.failureReader(ctx, t, limited && manager), time.Now()),
	}, incomplete))
}

// storedNamesPerRead is the most names one read of the stored versions takes (catalogue.Stored's bound); a page of the default size
// reads them once.
const storedNamesPerRead = 500

// downloadsMalware reads the malware state of the versions the page's rows name once the repository holds them (R-MAL-039), in the
// page's order: the stored versions of the page's names in one statement, their parts in one more; nil for a row of no version or of a
// version not stored.
func (s *Server) downloadsMalware(ctx context.Context, t downloadTarget, rows []queue.Row) ([]*gen.MalwareSummary, error) {
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Version != "" && !slices.Contains(names, r.Name) {
			names = append(names, r.Name)
		}
	}
	if len(names) == 0 || s.o.RemoteDownloads.Stored == nil || s.o.Malware.Store == nil || !s.o.Malware.Config.Enabled {
		return make([]*gen.MalwareSummary, len(rows)), nil
	}
	stored := map[string]map[string]int64{}
	for chunk := range slices.Chunk(names, storedNamesPerRead) {
		got, err := s.o.RemoteDownloads.Stored.Versions(ctx, t.ID, chunk)
		if err != nil {
			return nil, err
		}
		maps.Copy(stored, got)
	}
	return s.malwareSummaries(ctx, queuedUnits(t, rows, stored))
}

// queuedUnits are the stored versions the rows name, in the rows' order; the zero id for a row of none. A row may name its version as a
// request was typed, so it is looked up by its text and then by its canonical form.
func queuedUnits(t downloadTarget, rows []queue.Row, stored map[string]map[string]int64) []malwareUnit {
	held := make(map[string]map[string]int64, len(stored))
	for name, versions := range stored {
		held[name] = heldVersions(t.Format, versions)
	}
	units := make([]malwareUnit, len(rows))
	for i, r := range rows {
		id, ok := held[r.Name][r.Version]
		if cv, isVersion := catalog.Default().CanonicalVersion(t.Format, r.Version); !ok && isVersion {
			id = held[r.Name][cv]
		}
		units[i] = malwareUnit{id: id, repo: t.Key}
	}
	return units
}

// downloadCursor reads the keyset position of the list: the last row's state, creation time and ID.
func downloadCursor(key []string) (*queue.Row, error) {
	if len(key) != 3 {
		return nil, invalidCursor()
	}
	at, err := time.Parse(time.RFC3339Nano, key[1])
	if err != nil {
		return nil, invalidCursor()
	}
	return &queue.Row{State: remotecuration.State(key[0]), CreatedAt: at, ID: key[2]}, nil
}

// GetRemoteDownload implements GET …/downloads/{downloadId} (R-CUR-012).
func (s *Server) GetRemoteDownload(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey, downloadID string) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadSetup(r.Context(), key)
	var row queue.Row
	if err == nil {
		var found bool
		row, found, err = svc.Reader().GetRow(ctx, downloadID, t.ID)
		if err == nil && (!found || s.rowHidden(ctx, acc, t, row)) {
			err = queue.ErrNotFound
		}
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(s.downloadError(ctx, acc, t, err), "api.getRemoteDownload"))
		return
	}
	writeJSON(w, r, http.StatusOK, s.downloadDetail(ctx, acc, t, row))
}

// downloadDetail is a row as GET downloads/{id} answers it (R-CUR-036): the list's row with its failure whole, its stages included.
func (s *Server) downloadDetail(ctx context.Context, acc *edge.Access, t downloadTarget, row queue.Row) map[string]any {
	out := s.downloadView(ctx, acc, t, row)
	out["failure"] = s.rowFailure(ctx, acc, t, row)
	if p, ok := s.runningProgress(ctx, []queue.Row{row})[row.ID]; ok {
		out["progress"] = p
	}
	s.rowNamer(ctx, t, []queue.Row{row})(row, out)
	return out
}

// rowNamer names the versions of an answer's rows that are commits (R-CUR-012), read once for all of them after the rows the caller is
// shown were chosen: the function sets the members refs and committedAt of a row's view, and leaves out what nothing names.
func (s *Server) rowNamer(ctx context.Context, t downloadTarget, rows []queue.Row) func(queue.Row, map[string]any) {
	of := make([]formats.NameVersion, 0, len(rows))
	for _, r := range rows {
		if r.Version != "" {
			of = append(of, formats.NameVersion{Name: r.Name, Version: r.Version})
		}
	}
	names := s.versionNames(ctx, formats.RepoRef{ID: t.ID, Name: t.Key, Class: formats.Remote, Format: formats.ID(t.Format)}, of)
	return func(r queue.Row, view map[string]any) {
		n := names[formats.NameVersion{Name: r.Name, Version: r.Version}]
		if refs := versionRefs(n); refs != nil {
			view["refs"] = refs
		}
		if !n.CommittedAt.IsZero() {
			view["committedAt"] = n.CommittedAt.UTC()
		}
	}
}

// runningProgress is the progress of the running rows among rows (R-CUR-012, Q-CUR-337), by the row's ID: the running download of the
// row's run as its replica published it last (R-OPS-050), merged as the top bar's list merges it. Rows of which none runs read nothing. A
// run not published yet (its first interval) has none; a failed read is logged and leaves every row without one, since the queue
// stands without its progress.
func (s *Server) runningProgress(ctx context.Context, rows []queue.Row) map[string]gen.RemoteDownloadProgress {
	running := func(r queue.Row) bool { return r.State == remotecuration.StateRunning }
	if s.o.UpstreamDownloads == nil || !slices.ContainsFunc(rows, running) {
		return nil
	}
	v, err := s.o.UpstreamDownloads.ReadRunningDownloads(ctx)
	if err != nil {
		httpserver.Logger(ctx).Warn("the progress of the running downloads could not be read", "error", err)
		return nil
	}
	out := map[string]gen.RemoteDownloadProgress{}
	begun := map[string]time.Time{}
	for _, u := range fills.Merge(v, s.o.UpstreamDownloadInterval).Running {
		if u.QueueRow == "" {
			continue
		}
		// Two runs of one row overlap only while a released one ends: the newest is the row's.
		if at, ok := begun[u.QueueRow]; ok && !u.StartedAt.After(at) {
			continue
		}
		begun[u.QueueRow] = u.StartedAt
		out[u.QueueRow] = gen.RemoteDownloadProgress{
			Bytes: u.Bytes + u.Resumed, ResumedBytes: u.Resumed, Restarted: restartOf(u.Restarted), WaitsForTurnUntil: u.WaitsUntil,
			Total: u.Total, BytesPerSecond: u.Speed, ElapsedSeconds: u.Elapsed.Seconds(),
		}
	}
	return out
}

// actsWithoutManage is R-CUR-005's retry and cancel of one row by who does not manage the repository: the person who started the row; a
// row a probe or a client caused, who may download that version. A retry fetches again, so the starter retries only while it holds the
// right a start of that row asks, decided now: who may download the version, for one the rules deliver; manage otherwise (a bulk's
// versions the rules do not deliver). A cancel only stops work and keeps the starter's path. A question: nothing is audited or counted.
func actsWithoutManage(ctx context.Context, acc *edge.Access, t downloadTarget, row queue.Row, retry bool) bool {
	starter := row.StartedBy != "" && row.StartedBy == callerID(ctx)
	if starter && !retry {
		return true
	}
	return (starter || row.Origin == remotecuration.OriginProbe || row.Origin == remotecuration.OriginClient) &&
		t.Rules.Decide(row.Name, row.Version).Delivered && downloadPopulate(ctx, acc, t.Key, row.Name, row.Version)
}

// mayActOnRow decides a retry or a cancel of one row: actsWithoutManage, else the holders of manage and the administrator.
func (s *Server) mayActOnRow(ctx context.Context, acc *edge.Access, t downloadTarget, row queue.Row, retry bool) error {
	if actsWithoutManage(ctx, acc, t, row, retry) {
		return nil
	}
	return mustManage(ctx, acc, t.Key, errs.E(errs.Forbidden, errs.CodeForbidden, "Only the person who started the download, while they "+
		"may still start it, or who manages "+strconv.Quote(t.Key.String())+", may change it."))
}

// offersAct is a row's mayAct (R-CUR-012, Q-CUR-79730): whether the caller may do the act the row's state has, a cancel of a waiting or
// running row and a retry of a failed or cancelled one, as mayActOnRow would answer it, asked without a record. A done row has none.
func offersAct(ctx context.Context, acc *edge.Access, t downloadTarget, row queue.Row) bool {
	if row.State == remotecuration.StateDone {
		return false
	}
	return actsWithoutManage(ctx, acc, t, row, !row.State.Active()) || manages(ctx, acc, t.Key)
}

// rowAct runs a retry or a cancel of one row in an idempotent operation.
func (s *Server) rowAct(w http.ResponseWriter, r *http.Request, key qname.Repo, id, op string, retry bool,
	act func(ctx context.Context, tx meta.Tx, svc *queue.Service, acc *edge.Access, t downloadTarget, row queue.Row) (queue.Row, string, error),
) {
	ctx, svc, acc, t, err := s.downloadSetup(r.Context(), key)
	if err == nil && s.idem == nil {
		err = unavailable("The download queue")
	}
	var row queue.Row
	if err == nil {
		var found bool
		row, found, err = svc.Reader().GetRow(ctx, id, t.ID)
		if err == nil && (!found || s.rowHidden(ctx, acc, t, row)) {
			if err = queue.ErrNotFound; found {
				refuseHidden(ctx, acc, t.Key, row.Origin == remotecuration.OriginRequest)
			}
		}
	}
	if err == nil {
		err = s.mayActOnRow(ctx, acc, t, row, retry)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(s.downloadError(ctx, acc, t, err), op))
		return
	}
	err = s.idem.Do(w, r, nil, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		got, event, err := act(ctx, tx, svc, acc, t, row)
		if err != nil {
			return Outcome{}, s.downloadError(ctx, acc, t, err)
		}
		if event != "" {
			if err := s.downloadEvent(ctx, r, tx, t, event, map[string]any{"subject": got.Name, "version": got.Version, "row": got.ID, "count": 1}); err != nil {
				return Outcome{}, err
			}
		}
		return Outcome{Status: http.StatusOK, Body: s.downloadView(ctx, acc, t, got)}, nil
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// RetryRemoteDownload implements POST …/downloads/{downloadId}/retry (R-CUR-012).
func (s *Server) RetryRemoteDownload(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey, downloadID string, _ gen.RetryRemoteDownloadParams) {
	s.rowAct(w, r, qname.Repo{Project: projectKey, Key: repoKey}, downloadID, "api.retryRemoteDownload", true,
		func(ctx context.Context, tx meta.Tx, svc *queue.Service, acc *edge.Access, t downloadTarget, row queue.Row) (queue.Row, string, error) {
			var ticket []byte
			if row.Origin == remotecuration.OriginClient {
				var err error
				if ticket, err = s.downloadCharge(r, ctx, acc, t); err != nil {
					return queue.Row{}, "", err
				}
			}
			got, err := svc.Retry(ctx, tx, t.ID, row.ID, callerID(ctx), ticket)
			return got, audit.EventRemoteDownloadRetried, err
		})
}

// CancelRemoteDownload implements POST …/downloads/{downloadId}/cancel (R-CUR-012).
func (s *Server) CancelRemoteDownload(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey, downloadID string, _ gen.CancelRemoteDownloadParams) {
	s.rowAct(w, r, qname.Repo{Project: projectKey, Key: repoKey}, downloadID, "api.cancelRemoteDownload", false,
		func(ctx context.Context, tx meta.Tx, svc *queue.Service, _ *edge.Access, t downloadTarget, row queue.Row) (queue.Row, string, error) {
			if !row.State.Active() {
				return row, "", nil
			}
			got, err := svc.Cancel(ctx, tx, t.ID, row.ID)
			return got, audit.EventRemoteDownloadCancelled, err
		})
}

// downloadRetryRequest is the body of POST …/downloads/retry.
type downloadRetryRequest struct {
	Class string `json:"class,omitempty"`
	Bulk  string `json:"bulk,omitempty"`
}

// RetryRemoteDownloads implements POST …/downloads/retry (R-CUR-012).
func (s *Server) RetryRemoteDownloads(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, _ gen.RetryRemoteDownloadsParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadSetup(r.Context(), key)
	if err == nil && s.idem == nil {
		err = unavailable("The download queue")
	}
	if err == nil {
		err = mustManage(ctx, acc, key, errs.E(errs.Forbidden, errs.CodeForbidden, "Retrying the failed downloads of "+strconv.Quote(key.String())+" needs manage on it."))
	}
	var in downloadRetryRequest
	var body []byte
	if err == nil {
		body, err = readOptionalBody(w, r, s.bodyLimit())
	}
	if err == nil && body != nil {
		if err = requireJSON(r, MediaJSON); err == nil {
			err = StrictUnmarshal(body, &in)
		}
	}
	var shown *queue.Shown // a retry of what matches takes the rows the caller's list shows
	if err == nil {
		shown, _, err = shownOf(ctx, svc.Reader(), t.ID, t.Reads, true)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.retryRemoteDownloads"))
		return
	}
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		n, err := svc.RetryMatching(ctx, tx, queue.Filter{RepoID: t.ID, Class: in.Class, BulkID: in.Bulk, Shown: shown})
		if err != nil {
			return Outcome{}, s.downloadError(ctx, acc, t, err)
		}
		details := map[string]any{"count": n}
		if in.Bulk != "" {
			details["bulk"] = in.Bulk
		}
		if err := s.downloadEvent(ctx, r, tx, t, audit.EventRemoteDownloadRetried, details); err != nil {
			return Outcome{}, err
		}
		return Outcome{Status: http.StatusOK, Body: map[string]any{"retried": n}}, nil
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// GetRemoteDownloadBulk implements GET …/download-bulks/{bulkId} (R-CUR-012).
func (s *Server) GetRemoteDownloadBulk(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey, bulkID string) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadSetup(r.Context(), key)
	var b queue.Bulk
	var rows map[string]int64
	if err == nil {
		var found bool
		b, rows, found, err = svc.Reader().GetBulk(ctx, bulkID, t.ID)
		if err == nil && (!found || bulkHidden(ctx, acc, t, b)) {
			err = noBulk()
		}
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getRemoteDownloadBulk"))
		return
	}
	writeJSON(w, r, http.StatusOK, s.bulkView(ctx, acc, t, b, rows))
}

// ListRemoteDownloadBulks implements GET …/download-bulks (R-CUR-012, Q-CUR-168): the repository's bulks newest first, so that a bulk
// whose expansion failed before it queued a row is seen.
func (s *Server) ListRemoteDownloadBulks(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey string, _ gen.ListRemoteDownloadBulksParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadListing(r.Context(), key)
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{}, s.o.API.Paging)
	}
	f := queue.BulkFilter{RepoID: t.ID, Limit: lq.Limit + 1}
	if err == nil && lq.After != nil {
		f.After, err = bulkCursor(lq.After)
	}
	incomplete := false
	if err == nil {
		manager := manages(ctx, acc, key)
		f.HideOrigin = hiddenOrigin(manager)
		f.Shown, incomplete, err = shownOf(ctx, svc.Reader(), t.ID, t.Reads, manager)
	}
	var bulks []queue.Bulk
	var rows map[string]map[string]int64
	if err == nil {
		bulks, rows, err = svc.Reader().ListBulks(ctx, f)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listRemoteDownloadBulks"))
		return
	}
	var next *string
	if len(bulks) > lq.Limit {
		bulks = bulks[:lq.Limit]
		last := bulks[len(bulks)-1]
		c := lq.EncodeCursor([]string{last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID})
		next = &c
		w.Header().Set("Link", "<"+nextURL(r, c)+`>; rel="next"`)
	}
	items := make([]map[string]any, 0, len(bulks))
	for _, b := range bulks {
		items = append(items, s.bulkView(ctx, acc, t, b, rows[b.ID]))
	}
	writeJSON(w, r, http.StatusOK, markIncomplete(map[string]any{"items": items, "nextCursor": next}, incomplete))
}

func noBulk() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "The bulk download does not exist in this repository.")
}

// bulkCursor reads the keyset position of the bulks' list: the last bulk's creation time and ID.
func bulkCursor(key []string) (*queue.Bulk, error) {
	if len(key) != 2 {
		return nil, invalidCursor()
	}
	at, err := time.Parse(time.RFC3339Nano, key[0])
	if err != nil {
		return nil, invalidCursor()
	}
	return &queue.Bulk{CreatedAt: at, ID: key[1]}, nil
}

// CancelRemoteDownloadBulk implements POST …/download-bulks/{bulkId}/cancel (R-CUR-012).
func (s *Server) CancelRemoteDownloadBulk(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey, bulkID string, _ gen.CancelRemoteDownloadBulkParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	ctx, svc, acc, t, err := s.downloadSetup(r.Context(), key)
	if err == nil && s.idem == nil {
		err = unavailable("The download queue")
	}
	var b queue.Bulk
	if err == nil {
		var found bool
		b, _, found, err = svc.Reader().GetBulk(ctx, bulkID, t.ID)
		if err == nil && (!found || bulkHidden(ctx, acc, t, b)) {
			if err = noBulk(); found {
				refuseHidden(ctx, acc, key, b.Origin == remotecuration.OriginRequest || b.Level == queue.LevelSection)
			}
		}
	}
	if err == nil && (b.StartedBy == "" || b.StartedBy != callerID(ctx)) {
		err = mustManage(ctx, acc, key, errs.E(errs.Forbidden, errs.CodeForbidden, "Only the person who started the bulk, or who manages "+strconv.Quote(key.String())+", may cancel it."))
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.cancelRemoteDownloadBulk"))
		return
	}
	err = s.idem.Do(w, r, nil, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		got, err := svc.CancelBulk(ctx, tx, t.ID, b.ID)
		if err != nil {
			return Outcome{}, s.downloadError(ctx, acc, t, err)
		}
		if err := s.downloadEvent(ctx, r, tx, t, audit.EventRemoteDownloadCancelled, map[string]any{"subject": got.Subject, "bulk": got.ID}); err != nil {
			return Outcome{}, err
		}
		return Outcome{Status: http.StatusOK, Body: s.bulkView(ctx, acc, t, got, nil)}, nil
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// downloadCatalogueTarget is the catalogue's target of a download's repository: the person is the caller, whose budget a preview spends,
// and the act is a download ahead, which the search guard does not hold back (R-CUR-010, R-CUR-014).
func (s *Server) downloadCatalogueTarget(ctx context.Context, t downloadTarget) (catalogue.Target, error) {
	svc, err := s.repositoryService()
	if err != nil {
		return catalogue.Target{}, err
	}
	st, err := svc.Get(ctx, t.Key)
	if err != nil {
		return catalogue.Target{}, err
	}
	rs, _ := st.Repository.Remote()
	return catalogue.Target{
		RepoID: t.ID, Repo: t.Key.String(), Format: t.Format, Upstream: rs.URL, Evidence: st.Repository.UpstreamEvidence(), Person: callerID(ctx),
		Explicit: true,
	}, nil
}

// sectionOffered refuses a sub-section of an upstream whose catalogue lists no levels, and a level that is not spelled as one (R-CUR-010).
func (s *Server) sectionOffered(ctx context.Context, t downloadTarget, section string) error {
	eng := s.o.RemoteDownloads.Catalogue
	if eng == nil {
		return sectionNotOffered("")
	}
	if _, err := parseLevelParam(section, "/section"); err != nil {
		return err
	}
	ct, err := s.downloadCatalogueTarget(ctx, t)
	if err != nil {
		return err
	}
	caps, err := eng.Caps(ctx, ct)
	if err != nil {
		return err
	}
	if len(caps.Levels) == 0 && caps.LevelsReason != "" {
		return sectionNotOffered(caps.LevelsReason)
	}
	return nil
}

// The codes of a preview's note (R-CUR-010, R-UI-214): what the counts leave open, which the screen says in its own words.
const (
	previewNoteSectionUncounted = "section_uncounted" // the upstream does not tell a sub-section's versions and sizes
	previewNoteSizesUnannounced = "sizes_unannounced" // the upstream announces no size; a size counts once the file is stored
	previewNoteMoreVersions     = "more_versions"     // the upstream lists more versions than one answer holds
	previewNoteSizeOnceStored   = "size_once_stored"  // without the catalogue: the version's size is known once it is stored
	previewNoteCountedOnExpand  = "counted_on_expand" // without the catalogue: the versions are counted when the bulk is expanded
)

// sectionPreview completes the preview of a sub-section from the first page of its level (R-CUR-010): the level's count of packages
// where the upstream tells one, and neither versions nor bytes, which no upstream tells of a sub-section.
func sectionPreview(out map[string]any, page discover.LevelPage) map[string]any {
	out["versions"], out["bytes"], out["packages"] = nil, nil, nil
	if page.Total >= 0 {
		out["packages"] = page.Total
	}
	out["note"] = previewNoteSectionUncounted
	return out
}

// preview counts what a download ahead would queue (R-CUR-010): one version or a package by one catalogue call (Package) with a page of
// the bulk's maxVersions, a sub-section by its level's count where the upstream tells it. Without the catalogue a version is one version
// of unknown size and a package is not counted.
func (s *Server) preview(ctx context.Context, acc *edge.Access, t downloadTarget, in downloadRequest, b downloadBounds) (map[string]any, error) {
	out := map[string]any{"bounds": b, "stored": 0, "notDelivered": 0, "sizeUnknown": 0, "notVersions": 0, "prereleases": 0, "note": nil, "sync": nil}
	eng := s.o.RemoteDownloads.Catalogue
	sync, err := s.syncPreview(ctx, acc, t, in)
	if err != nil {
		return nil, err
	}
	out["sync"] = sync
	if in.Level == string(queue.LevelSection) {
		if err := s.sectionOffered(ctx, t, in.Section); err != nil {
			return nil, err
		}
		level, _ := parseLevelParam(in.Section, "/section")
		ct, err := s.downloadCatalogueTarget(ctx, t)
		if err != nil {
			return nil, err
		}
		page, err := eng.Children(ctx, ct, discover.LevelRequest{Level: level, Limit: 1})
		if err != nil {
			return nil, err
		}
		return sectionPreview(out, page.LevelPage), nil
	}
	if eng == nil {
		return previewWithoutCatalogue(t, in, out), nil
	}
	ct, err := s.downloadCatalogueTarget(ctx, t)
	if err != nil {
		return nil, err
	}
	var info discover.PackageInfo
	var picked []discover.VersionFacts
	var left leftOut
	if in.Level == string(queue.LevelVersion) {
		info, picked, err = previewVersion(ctx, eng, ct, t.Format, in, b.MaxVersions)
	} else {
		info, picked, left, err = previewPackage(ctx, eng, ct, t.Format, in.Name, b)
	}
	if err != nil {
		return nil, err
	}
	out["notVersions"], out["prereleases"] = left.notVersions, left.prereleases
	var stored map[string]map[string]int64
	if s.o.RemoteDownloads.Stored != nil {
		if stored, err = s.o.RemoteDownloads.Stored.Versions(ctx, t.ID, []string{info.Name}); err != nil {
			return nil, err
		}
	}
	sizes, held, refused := previewCounts(t, info.Name, picked, stored[info.Name])
	out["versions"], out["packages"], out["sizeUnknown"], out["stored"], out["notDelivered"] = len(picked), 1, sizes.unknown, held, refused
	if sync != nil {
		if sync["versions"], err = s.firstRun(ctx, t, info.Name, picked); err != nil {
			return nil, err
		}
	}
	switch {
	case sizes.unknown > 0 && sizes.unknown == len(picked): // no version at all is no byte, not an unknown size
		out["bytes"] = nil
		out["note"] = previewNoteSizesUnannounced
	case sizes.approx > 0 && sizes.exact == 0:
		out["bytes"] = nil
	default:
		out["bytes"] = sizes.exact
	}
	if sizes.approx > 0 {
		out["bytesApprox"] = sizes.approx
	}
	if !info.Done && in.Level == string(queue.LevelPackage) && len(picked) < b.MaxVersions {
		out["note"] = previewNoteMoreVersions
	}
	return out, nil
}

// previewCounts weighs the versions a preview picked of a package and counts those the repository holds, whatever spelling it stores them
// under, and those the delivery rules refuse.
func previewCounts(t downloadTarget, name string, picked []discover.VersionFacts, stored map[string]int64) (sizes previewSizes, held, refused int) {
	holds := heldVersions(t.Format, stored)
	for _, v := range picked {
		sizes.add(v)
		if _, ok := holds[v.Version]; ok {
			held++
		}
		if !t.Rules.Decide(name, v.Version).Delivered {
			refused++
		}
	}
	return sizes, held, refused
}

// previewSizes sums what a preview's versions weigh: the exact sizes, apart from them the rounded ones an upstream's page shows
// (formats/ollama.md Q-OLL-73), and how many versions have neither.
type previewSizes struct {
	exact, approx int64
	unknown       int
}

func (p *previewSizes) add(v discover.VersionFacts) {
	switch {
	case v.Size > 0:
		p.exact += v.Size
	case v.SizeApprox > 0:
		p.approx += v.StoredApprox()
	default:
		p.unknown++
	}
}

// previewVersion is the version a preview of one version names, by one catalogue call of a page of limit filtered by the version.
func previewVersion(ctx context.Context, eng *catalogue.Engine, ct catalogue.Target, format string, in downloadRequest, limit int) (
	discover.PackageInfo, []discover.VersionFacts, error,
) {
	// The filter is a substring: the exact version is picked below.
	info, err := eng.Versions(ctx, ct, in.Name, discover.VersionsRequest{Limit: limit, Filter: in.Version, Lookup: true})
	if err != nil {
		return info, nil, err
	}
	cv, ok := catalog.Default().CanonicalVersion(format, in.Version)
	var picked []discover.VersionFacts
	for _, v := range info.Versions {
		if v.Version == in.Version || (ok && v.Version == cv) {
			picked = append(picked, v)
		}
	}
	if len(picked) == 0 {
		return info, nil, errs.E(errs.NotFound, errs.CodeCatalogueNotFound, "The upstream does not list "+in.Name+" "+in.Version+".")
	}
	return info, picked, nil
}

// The pages a preview of a package reads that leaves versions out, by a range or as pre-releases (Q-CUR-191, Q-CUR-304): the versions it
// takes may lie past the newest maxVersions, so the preview pages on, at least previewRangePage versions a page and at most
// previewRangePages pages; a preview that leaves nothing out reads the one page of the bulk's maxVersions (Q-CUR-65).
const (
	previewRangePage  = 1000
	previewRangePages = 10
)

// leftOut counts what a package's bounds left out of a preview: the strings a range left out because the format does not rank them
// (Q-CUR-192), and the pre-releases left out because includePrereleases is false (Q-CUR-304).
type leftOut struct{ notVersions, prereleases int }

// previewPackage counts the versions a package's bulk takes, as its planner takes them (queue.Picker, Q-CUR-191): the range, then the
// pre-releases, then the newest maxVersions. info is the last page read; Done says whether the preview read to the list's end.
// left counts what the bounds left out without a word of the upstream's.
func previewPackage(ctx context.Context, eng *catalogue.Engine, ct catalogue.Target, format, name string, b downloadBounds) (
	info discover.PackageInfo, picked []discover.VersionFacts, left leftOut, err error,
) {
	pick := queue.Picker{Selection: queue.Selection{Range: b.versionRange(), IncludePrereleases: b.IncludePrereleases, Max: b.MaxVersions}}
	pick.Order, _ = versionOrder(format)                               // a range without an order was refused by downloadRange
	rq := discover.VersionsRequest{Limit: b.MaxVersions, Lookup: true} // a preview is a person's lookup (formats/ollama.md Q-OLL-75)
	pages := 1
	if pick.Range.Set() || !pick.IncludePrereleases {
		rq.Limit, pages = max(b.MaxVersions, previewRangePage), previewRangePages
	}
	for range pages {
		if info, err = eng.Versions(ctx, ct, name, rq); err != nil {
			return info, nil, left, err
		}
		for _, v := range info.Versions {
			take, full := pick.Take(v.Version, v.Flagged(discover.FlagPrerelease))
			if full {
				info.Done = true // the bound is reached: what follows is not the bulk's
				return info, picked, leftOut{pick.NotVersions, pick.Prereleases}, nil
			}
			if take {
				picked = append(picked, v)
			}
		}
		if info.Done || len(info.Cursor) == 0 {
			break
		}
		rq.Cursor = info.Cursor
	}
	return info, picked, leftOut{pick.NotVersions, pick.Prereleases}, nil
}

// previewWithoutCatalogue is the preview of a process without the catalogue: a version of unknown size, a package not counted.
func previewWithoutCatalogue(t downloadTarget, in downloadRequest, out map[string]any) map[string]any {
	if in.Level == string(queue.LevelVersion) {
		out["versions"], out["packages"], out["bytes"], out["sizeUnknown"] = 1, 1, nil, 1
		if !t.Rules.Decide(in.Name, in.Version).Delivered {
			out["notDelivered"] = 1
		}
		out["note"] = previewNoteSizeOnceStored
		return out
	}
	out["versions"], out["packages"], out["bytes"] = nil, 1, nil
	out["note"] = previewNoteCountedOnExpand
	return out
}
