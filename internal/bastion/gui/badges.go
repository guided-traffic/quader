package gui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/statusbadge"
)

// A public package's status badges at a Bastion (api-and-ui.md R-API-087): the main installation's address below the data root,
// /ui/data/v1/projects/<project>/repositories/<key>/badges/<check>.<svg|json>, with the same parameters, the same pictures (the wall on
// both doors: one picture per state) and the same answer. It reads only what the replica's catalogue holds: the repository's index entry
// for the newest version, the version's documents for a pinned one, a file's description, and today's signatures from the catalogue's
// state; never the main installation. The badges are served while the web interface is on; off, not ready, and for anything the
// catalogue does not show, the answer is the "not found" picture the main installation answers every refusal with. A replica whose state
// is stale (R-BAS-111) shows no green it cannot vouch for (badgeVouched).

// badgeSegments is the shape of a badge's path below the data root: projects/<project>/repositories/<key>/badges/<file>.
const badgeSegments = 6

// The bounds of what a replica keeps of the badges: the states of the addresses asked for in the current state of the catalogue, and the
// pictures by state, rendered once each. A bound reached empties its map: the next requests read and render again. An address is at most
// as long as a name the catalogue can hold (badgeAddr.holdable), so the addresses have a bound in bytes too.
const (
	badgeAddresses = 4096
	badgePictures  = 1024
)

// badgePath reads a badge's address below the data root, segment by segment; ok is false for any other path.
func badgePath(rest string) (repo, file string, ok bool) {
	segs := strings.Split(rest, "/")
	if len(segs) != badgeSegments || segs[0] != "projects" || segs[2] != pathRepositories || segs[4] != "badges" {
		return "", "", false
	}
	project, perr := url.PathUnescape(segs[1])
	key, kerr := url.PathUnescape(segs[3])
	if perr != nil || kerr != nil || project == "" || key == "" || strings.Contains(project+key, "/") {
		return "", "", false
	}
	return project + "/" + key, segs[5], true
}

// badgeAddr is what a badge names besides its repository: a package and a version ("" for the newest) or a generic file's path.
type badgeAddr struct {
	repo, pkg, version, path string
}

// holdable reports whether the catalogue can hold what the address names. A version is one segment of a document's path, a repository
// two (its project and its key), and a file's path is part of one; a package is named in the index, by a name that comes from a path of
// its repository: a Maven name of several long group segments passes the bound of a segment.
func (a badgeAddr) holdable() bool {
	project, key, _ := strings.Cut(a.repo, "/")
	return len(project) <= iface.MaxCatalogueSegmentBytes && len(key) <= iface.MaxCatalogueSegmentBytes &&
		len(a.version) <= iface.MaxCatalogueSegmentBytes && len(a.pkg) <= iface.MaxCataloguePathBytes && len(a.path) <= iface.MaxCataloguePathBytes
}

// clone is the address in strings of its own: a value of the query is a part of the request's target, which an address kept as it was
// read would keep whole.
func (a badgeAddr) clone() badgeAddr {
	return badgeAddr{repo: strings.Clone(a.repo), pkg: strings.Clone(a.pkg), version: strings.Clone(a.version), path: strings.Clone(a.path)}
}

// badgeQuery reads the badge's file and query as the main installation does: the check and the form, exactly one of package and path,
// version only with package, nothing else; a problem 400 for anything else.
func badgeQuery(r *http.Request, repo, file string) (statusbadge.Check, string, badgeAddr, *errs.Error) {
	bad := func(detail string) *errs.Error { return errs.E(errs.Invalid, errs.CodeInvalid, detail) }
	name, form, _ := strings.Cut(file, ".")
	check := statusbadge.Check(name)
	if !check.Valid() || (form != "svg" && form != "json") {
		return "", "", badgeAddr{}, bad("The badge is vulnerabilities, malware or signature, as .svg or .json.")
	}
	q := r.URL.Query()
	for k, v := range q {
		if (k != "package" && k != "version" && k != "path") || len(v) != 1 {
			return "", "", badgeAddr{}, bad("The parameter " + strconv.Quote(k) + " is no parameter of a badge, or is given twice.")
		}
	}
	a := badgeAddr{repo: repo, pkg: q.Get("package"), version: q.Get("version"), path: q.Get("path")}
	switch {
	case (a.pkg == "") == (a.path == ""):
		return "", "", a, bad("Exactly one of package and path names what the badge shows.")
	case a.path != "" && q.Has("version"):
		return "", "", a, bad("A file has no version.")
	case q.Has("version") && a.version == "":
		return "", "", a, bad("The version must not be empty.")
	}
	return check, form, a, nil
}

// badgeKeeper is what a replica keeps of the badges: the states of each address read in the catalogue's current state (by its
// confirmation, so a round's new documents are read again once), and every state's picture.
type badgeKeeper struct {
	mu       sync.Mutex
	at       time.Time
	states   map[badgeAddr][]statusbadge.State
	today    *statusbadge.Today
	read     bool
	pictures map[statusbadge.State]statusbadge.Picture
}

// badge answers a status badge (R-API-087): the picture or the document of the address's state, or "not found" for everything the
// catalogue does not show, with the headers that let another site load it and a cache keep it.
func (h *Handler) badge(w http.ResponseWriter, r *http.Request, repo, file string) {
	check, form, a, perr := badgeQuery(r, repo, file)
	if perr != nil {
		h.problem(w, r, perr)
		return
	}
	st := h.o.Catalogue.State()
	states, err := h.badgeStates(r.Context(), st, a)
	if err != nil && !errors.Is(err, catalogue.ErrOff) && !errors.Is(err, catalogue.ErrNotReady) {
		h.readerError(w, r, err)
		return
	}
	s := statusbadge.NotFound(check)
	for _, x := range states {
		if x.Check == check {
			s = badgeVouched(x, st.Stale)
		}
	}
	writeBadge(w, r, h.picture(s), form, s.Found())
}

// badgeVouched is the state a replica shows: while its state is stale (R-BAS-111) it withholds the green that holds only while the main
// installation keeps checking. A clean malware check of a current, older or due class reads Checked without its class, as a check whose
// class is not known does; a grade S, A or B reads N/A · Not checked, as a grade the replica cannot vouch for. Every other state stays:
// a grade C to E or an overdue check warns whatever its age, and a verified signature is a fact of the bytes the Bastion serves, which
// no newer set or advisory changes.
func badgeVouched(s statusbadge.State, stale bool) statusbadge.State {
	if !stale {
		return s
	}
	switch {
	case s.Check == statusbadge.CheckMalware && s.Tone == statusbadge.ToneOK:
		return statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1})
	case s.Check == statusbadge.CheckVulnerabilities && (s.Grade == "S" || s.Grade == "A" || s.Grade == "B"):
		return statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "N/A", State: "not_checked"})
	}
	return s
}

// writeBadge answers a picture or its document as the main installation does (R-API-087): loadable by every site, cacheable, the same
// headers for every state but the age of a "not found". It replaces the web interface's resource policy for this answer alone.
func writeBadge(w http.ResponseWriter, r *http.Request, p statusbadge.Picture, form string, found bool) {
	body, tag, ctype := p.SVG, p.SVGETag, "image/svg+xml"
	if form == "json" {
		body, tag, ctype = p.JSON, p.JSONETag, "application/json"
	}
	hd := w.Header()
	hd.Set("ETag", tag)
	hd.Set("Cache-Control", statusbadge.CacheControl(found))
	hd.Set("Cross-Origin-Resource-Policy", "cross-origin")
	hd.Set("Access-Control-Allow-Origin", "*")
	hd.Set("X-Robots-Tag", "noindex")
	if matches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hd.Set("Content-Type", ctype)
	hd.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body) //nolint:gosec // G705: the renderer's own bytes, no request value reaches them (statusbadge)
	}
}

// picture is a state's picture, rendered once per state and replica.
func (h *Handler) picture(s statusbadge.State) statusbadge.Picture {
	k := &h.badges
	k.mu.Lock()
	p, ok := k.pictures[s]
	k.mu.Unlock()
	if ok {
		return p
	}
	p = statusbadge.Render(s)
	k.mu.Lock()
	if k.pictures == nil || len(k.pictures) >= badgePictures {
		k.pictures = map[statusbadge.State]statusbadge.Picture{}
	}
	k.pictures[s] = p
	k.mu.Unlock()
	return p
}

// badgeStates are the three states of an address as the catalogue's current state holds them, read once per state of the catalogue;
// none for an address it does not show or cannot hold (which is not kept either), and while the web interface is off or holds no state.
func (h *Handler) badgeStates(ctx context.Context, st catalogue.State, a badgeAddr) ([]statusbadge.State, error) {
	if !st.Decided || !st.Enabled || !st.Ready || !a.holdable() {
		return nil, nil
	}
	k := &h.badges
	k.mu.Lock()
	if !k.at.Equal(st.ConfirmedAt) || k.states == nil {
		k.at, k.states, k.today, k.read = st.ConfirmedAt, map[badgeAddr][]statusbadge.State{}, nil, false
	}
	states, kept := k.states[a]
	k.mu.Unlock()
	if kept {
		return states, nil
	}
	today, err := h.badgeToday(ctx, st.ConfirmedAt)
	if err != nil {
		return nil, err
	}
	states, err = h.readBadge(ctx, a, today)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	if k.at.Equal(st.ConfirmedAt) {
		if len(k.states) >= badgeAddresses {
			k.states = map[badgeAddr][]statusbadge.State{}
		}
		k.states[a.clone()] = states
	}
	k.mu.Unlock()
	return states, nil
}

// badgeToday is today's signature set of the catalogue's state document (R-MAL-042), read once per state of the catalogue: what a
// clean check's class is computed from (statusbadge.AgeBySignatures); nil while the catalogue carries none.
func (h *Handler) badgeToday(ctx context.Context, at time.Time) (*statusbadge.Today, error) {
	k := &h.badges
	k.mu.Lock()
	if k.read && k.at.Equal(at) {
		t := k.today
		k.mu.Unlock()
		return t, nil
	}
	k.mu.Unlock()
	d, ok, err := h.o.Catalogue.Document(ctx, iface.CataloguePath{Kind: iface.CatalogueState}.String())
	if err != nil {
		return nil, err
	}
	var today *statusbadge.Today
	var doc iface.CatalogueStateDocument
	if ok && json.Unmarshal(d.Raw, &doc) == nil && doc.Malware != nil && doc.Malware.Version != nil && doc.Malware.BuiltAt != nil {
		if built, err := time.Parse(time.RFC3339, *doc.Malware.BuiltAt); err == nil {
			m := doc.Malware
			today = &statusbadge.Today{Version: *m.Version, BuiltAt: built, CycleDays: m.CycleDays, OverdueAfterDays: m.OverdueAfterDays}
		}
	}
	k.mu.Lock()
	if k.at.Equal(at) {
		k.today, k.read = today, true
	}
	k.mu.Unlock()
	return today, nil
}

// readBadge reads an address's states from the catalogue: a file's from its description, a package's from its repository's index entry
// and its version's documents.
func (h *Handler) readBadge(ctx context.Context, a badgeAddr, today *statusbadge.Today) ([]statusbadge.State, error) {
	pub, err := h.o.Catalogue.PublicSet()
	if err != nil {
		return nil, err
	}
	var repo *iface.CatalogueRepository
	for i := range pub.Repositories {
		if pub.Repositories[i].Name == a.repo {
			repo = &pub.Repositories[i]
		}
	}
	if repo == nil {
		return nil, nil
	}
	if a.path != "" {
		return h.fileBadge(ctx, a, today)
	}
	e, ok, err := h.badgeEntry(repo.Format, a.repo, a.pkg)
	if err != nil || !ok {
		return nil, err
	}
	return h.versionBadge(ctx, e, *repo, a.version, today)
}

// badgeEntry is the package's entry in the narrowest index of the repository (the repository's own, else its project's, as the
// repository's list reads it, R-BAS-130): its summary's grade and malware member are the repository's. The name is found as the
// lookup finds it (the name, then the key), and without regard to case where the lookup finds none (a NuGet ID in any casing).
func (h *Handler) badgeEntry(format, repo, name string) (catalogue.Entry, bool, error) {
	e, found, err := h.o.Catalogue.Lookup(format, name)
	if err != nil {
		return catalogue.Entry{}, false, err
	}
	q := name
	if found {
		q = e.Name
	}
	page, err := h.o.Catalogue.Search(catalogue.Query{Q: strings.ToLower(q), Formats: []string{format}, Repositories: []string{repo}, Sort: "relevance", Limit: 1})
	if err != nil || len(page.Items) == 0 {
		return catalogue.Entry{}, false, err
	}
	s := page.Items[0]
	if (found && s.ID == e.ID) || (!found && strings.EqualFold(s.Name, name)) {
		return s, true, nil
	}
	return catalogue.Entry{}, false, nil
}

// badgeSummary is what a badge reads of a package's summary (PackageSummary): the newest version, its grade, its malware member with its
// check's facts (a list's row keeps them, Q-MAL-133).
type badgeSummary struct {
	LatestVersion string        `json:"latestVersion"`
	Grade         *badgeGrade   `json:"vulnerabilityGrade"`
	Malware       *badgeMalware `json:"malware"`
	// Signature is the newest version's signature where it is verified, the only state a summary names.
	Signature string `json:"signature"`
}

// badgeGrade is a VulnerabilityGrade as the anonymous caller reads it.
type badgeGrade struct {
	Grade      string `json:"grade"`
	Repository string `json:"repository"`
	EndOfLife  *struct {
		Kind string `json:"kind"`
	} `json:"endOfLife"`
	State string `json:"state"`
	Open  struct {
		Critical, High, Medium, Low, None, Unknown int
	} `json:"open"`
}

// badgeMalware is a MalwareSummary or a MalwareStatus as a Bastion holds it: no class, the check's facts where a list or a file keeps
// them, else from the version's state.
type badgeMalware struct {
	State           string `json:"state"`
	Files           *int   `json:"files"`
	Released        bool   `json:"released"`
	Reason          string `json:"reason"`
	Database        string `json:"database"`
	DatabaseBuiltAt string `json:"databaseBuiltAt"`
}

// badgeSigState is a SignatureStatus: its state and why it is untrusted.
type badgeSigState struct {
	State           string `json:"state"`
	UntrustedReason string `json:"untrustedReason"`
}

// versionBadge reads the states of a package's version in a repository: the newest's grade and malware member with its check's facts
// from the repository's index entry, a pinned one's from the version's open findings in that repository and from its document with the
// check's set from the version's state; the signature from the version's document (the newest's verified one from the entry where the
// catalogue left the document out for its size).
func (h *Handler) versionBadge(ctx context.Context, e catalogue.Entry, repo iface.CatalogueRepository, version string, today *statusbadge.Today) ([]statusbadge.State, error) {
	var sum badgeSummary
	if err := json.Unmarshal(e.Summary, &sum); err != nil {
		return nil, err
	}
	if version == "" {
		version = sum.LatestVersion
	}
	at := func(k iface.CatalogueKind) string {
		return iface.CataloguePath{Kind: k, Package: e.ID, Version: version}.String()
	}
	var doc struct {
		Malware    *badgeMalware  `json:"malware"`
		Signatures *badgeSigState `json:"signatures"`
	}
	found, err := h.badgeDocument(ctx, at(iface.CatalogueVersion), &doc)
	switch {
	case err != nil:
		return nil, err
	case !found && version != sum.LatestVersion:
		return nil, nil
	case !found && sum.Signature != "":
		doc.Signatures = &badgeSigState{State: sum.Signature}
	}
	grade, malware := sum.Grade, sum.Malware
	if version != sum.LatestVersion {
		if grade, err = h.versionGrade(ctx, at(iface.CatalogueVulnerabilities), repo); err != nil {
			return nil, err
		}
		if malware, err = h.versionMalware(ctx, at(iface.CatalogueVersionState), doc.Malware); err != nil {
			return nil, err
		}
	}
	return []statusbadge.State{statusbadge.Vulnerabilities(gradeOf(grade)), statusbadge.MalwareScan(malwareOf(malware, today)), signatureOf(doc.Signatures)}, nil
}

// versionGrade is a pinned version's grade in a repository, from the version's open findings (VulnerabilityVersionReport): the
// repository's own; for a virtual repository, whose members the catalogue does not name, the worst of the holders it lists.
func (h *Handler) versionGrade(ctx context.Context, path string, repo iface.CatalogueRepository) (*badgeGrade, error) {
	var report struct {
		Repositories []struct {
			Repository string     `json:"repository"`
			Grade      badgeGrade `json:"grade"`
		} `json:"repositories"`
	}
	if _, err := h.badgeDocument(ctx, path, &report); err != nil {
		return nil, err
	}
	var worst *badgeGrade
	for i := range report.Repositories {
		x := report.Repositories[i]
		if x.Repository != repo.Name && repo.Class != "virtual" {
			continue
		}
		if worst == nil || gradeRank(x.Grade.Grade) > gradeRank(worst.Grade) {
			g := x.Grade
			worst = &g
		}
	}
	return worst, nil
}

// gradeRank orders grades as R-VULN-038 does, N/A lowest.
func gradeRank(g string) int {
	return strings.Index("SABCDE", g) + 1
}

// versionMalware is a pinned version's malware member with its check's set put back from the version's state (R-BAS-103), from which
// its class follows.
func (h *Handler) versionMalware(ctx context.Context, path string, m *badgeMalware) (*badgeMalware, error) {
	if m == nil {
		return nil, nil
	}
	var state struct {
		Times map[string]map[string]any `json:"times"`
	}
	if _, err := h.badgeDocument(ctx, path, &state); err != nil {
		return nil, err
	}
	out := *m
	if v, ok := state.Times["version"]["/malware/database"].(string); ok {
		out.Database = v
	}
	if v, ok := state.Times["version"]["/malware/databaseBuiltAt"].(string); ok {
		out.DatabaseBuiltAt = v
	}
	return &out, nil
}

// fileBadge reads the states of a generic file from its description, which keeps its check's facts: not scanned for vulnerabilities,
// its malware member and its signature.
func (h *Handler) fileBadge(ctx context.Context, a badgeAddr, today *statusbadge.Today) ([]statusbadge.State, error) {
	project, key, _ := strings.Cut(a.repo, "/")
	p := iface.CataloguePath{Kind: iface.CatalogueFile, Project: project, Repository: key, File: strings.TrimPrefix(a.path, "/")}
	if _, err := iface.ParseCataloguePath(p.String()); err != nil {
		return nil, nil //nolint:nilerr // a path the grammar does not admit names no file of the catalogue
	}
	var item struct {
		Kind       string         `json:"kind"`
		Malware    *badgeMalware  `json:"malware"`
		Signatures *badgeSigState `json:"signatures"`
	}
	found, err := h.badgeDocument(ctx, p.String(), &item)
	if err != nil || !found || (item.Kind != "" && item.Kind != "file") {
		return nil, err
	}
	m := item.Malware
	if m != nil && m.Files == nil {
		one := 1
		c := *m
		c.Files = &one
		m = &c
	}
	return []statusbadge.State{
		statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "N/A", State: "format_not_scanned"}), statusbadge.MalwareScan(malwareOf(m, today)),
		signatureOf(item.Signatures),
	}, nil
}

// badgeDocument reads a document of the catalogue into v; false where the catalogue does not hold it.
func (h *Handler) badgeDocument(ctx context.Context, path string, v any) (bool, error) {
	d, ok, err := h.o.Catalogue.Document(ctx, path)
	if err != nil || !ok {
		return false, err
	}
	return true, json.Unmarshal(d.Raw, v)
}

// gradeOf is a grade as the renderer takes it; N/A Not checked where the catalogue holds none, as the main installation's badge says.
func gradeOf(g *badgeGrade) statusbadge.Grade {
	if g == nil || g.Grade == "" {
		return statusbadge.Grade{Letter: "N/A", State: "not_checked"}
	}
	o := g.Open
	var endOfLife string
	if g.EndOfLife != nil {
		endOfLife = g.EndOfLife.Kind
	}
	return statusbadge.Grade{
		Letter: g.Grade, EndOfLife: endOfLife, State: g.State,
		Open: statusbadge.Counts{Critical: o.Critical, High: o.High, Medium: o.Medium, Low: o.Low, None: o.None, Unknown: o.Unknown},
	}
}

// malwareOf is a malware member as the renderer takes it, its class by the signatures' dates (statusbadge.AgeBySignatures, the rule of
// the Bastion's pages); a unit without a member is Unchecked, as at the main installation.
func malwareOf(m *badgeMalware, today *statusbadge.Today) statusbadge.Malware {
	if m == nil {
		return statusbadge.Malware{State: "pending"}
	}
	files := 1
	if m.Files != nil {
		files = *m.Files
	}
	built, _ := time.Parse(time.RFC3339, m.DatabaseBuiltAt)
	age := statusbadge.AgeBySignatures(statusbadge.CheckedWith{State: m.State, Reason: m.Reason, Database: m.Database, DatabaseBuiltAt: built}, today)
	return statusbadge.Malware{State: m.State, Files: files, Released: m.Released, Age: age}
}

// signatureOf is a signature member's state as the renderer takes it; No signature without one.
func signatureOf(s *badgeSigState) statusbadge.State {
	if s == nil {
		return statusbadge.Signature("", "")
	}
	return statusbadge.Signature(s.State, s.UntrustedReason)
}
