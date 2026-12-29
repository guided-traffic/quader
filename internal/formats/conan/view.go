package conan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/conan/version"
)

// The package screens of the format (R-CONAN-026, R-CONAN-027): a version row is a reference without its name, 1.3.1 or 1.3.1@acme/stable
// (Q-CONAN-8), ordered by Conan's version order and then by user and channel (R-CONAN-003), and described by its newest recipe revision the
// repository holds: the facts its row keeps of its conanfile.py (Q-CONAN-63) and its binaries.
//
//	summary  the recipe's description and topics; its deprecation (deprecated = True, or the replacement's name)
//	details  + its licences; kind "conan-recipe"; recipe (the facts as written: name, version, user and channel, the links, the author, the
//	         package type, the Conan version it needs, settings and options with their defaults); revision (the newest recipe revision,
//	         a detail by R-UI-283, its time and how many the repository holds); dependencies (each requirement with its kind, its name and
//	         its range as written); unchecked (a live file of the version is an archive a remote stored past the bounds of its check,
//	         Q-CONAN-49, H-4391)
//	facts    + revisions: the recipe revisions the repository holds, the newest first, each with its time and its binaries, each binary
//	         named by its configuration (Q-CONAN-31) with its package ID and newest package revision as details, its time, its archive's
//	         size and its own mark unchecked, and binariesTotal; a remote's recipe revision and a binary's newest package revision with
//	         upstreamGone {at} while the upstream no longer lists it (R-REPO-079, Q-CONAN-79); pending: the uploads of the version that have
//	         not finished (R-CONAN-014); upstream: true for a remote's version, whose times are the upstream's

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var (
	_ formats.ViewAdapter       = viewAdapter{}
	_ formats.DeprecationFinder = (*Format)(nil)
)

// Compare orders versions as [refs.CompareVersionTexts] does.
func (viewAdapter) Compare(a, b string) int { return refs.CompareVersionTexts(a, b) }

// SortKey is the stored key of a version ([refs.VersionKey]).
func (viewAdapter) SortKey(v string) []byte { return refs.VersionKey(v) }

// Prerelease reports a version with a pre-release part, which a range passes over unless it asks for one (R-CONAN-004); the user and the
// channel are no part of it.
func (viewAdapter) Prerelease(v string) bool {
	r, err := refs.ParseVersionText("any", v)
	return err == nil && version.Parse(r.Version).IsPreRelease()
}

// Stored lists the versions a local or a remote repository holds a complete recipe revision of, the newest revision first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: an unfinished revision makes no version (R-CONAN-014).
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose newest recipe's description contains the text or whose topics hold the keyword (R-CONAN-026, R-API-062).
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if (f.Text == "") == (f.Keyword == "") || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, f.Keyword, limit+1)
	return versionIDs(ids), err
}

// DeprecatedVersions returns the versions whose newest recipe deprecates them (R-API-085): a recipe's own word, which Quader does not set.
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewDeprecated(ctx, repos, limit+1)
	return versionIDs(ids), err
}

func versionIDs(ids []int64) []formats.VersionID {
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out
}

// The bounds of what a version's page reads (R-CONAN-026): the binaries of ConanCenter's recipes are a few dozen, each conaninfo.txt about a
// kilobyte, and a version rarely has more than a few recipe revisions. The binaries' bounds hold for all the revisions together, the newest
// first; an older revision past them still lists one binary and their count. Past a bound the page says how many there are.
const (
	maxViewRevisions   = 20
	maxViewPending     = 10
	maxViewBinaries    = 500
	maxViewBinaryBytes = 4 << 20
	memberKind         = "kind"
	kindRecipe         = "conan-recipe"
	memberRecipe       = "recipe"
	memberRevision     = "revision"
	memberDependencies = "dependencies"
	memberRevisions    = "revisions"
	memberPending      = "pending"
	memberUpstream     = "upstream"
	memberUnchecked    = "unchecked"
)

// Describe reads what the screens show of versions (the table at the top of this file) in one statement, and the binaries of a version's
// newest recipe revision for the version's own page; a local's and a remote's versions alike. A version without a held recipe revision (a
// virtual's) describes nothing.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	keys := make([]rows.ViewKey, 0, len(vs))
	asked := make([]formats.ViewVersion, 0, len(vs))
	for _, v := range vs {
		if v.Repo.Class != formats.Virtual {
			keys, asked = append(keys, rows.ViewKey{RepoID: v.Repo.ID, Name: v.Package, Version: v.Version}), append(asked, v)
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	rs, err := st.ViewVersions(ctx, keys)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if r.At < 0 || r.At >= len(asked) {
			continue
		}
		v := asked[r.At]
		d := describe(v, r, want)
		if want.Has(formats.ViewDetails | formats.ViewFacts) {
			if err := describeRevisions(ctx, st, keys[r.At], r, d.Metadata); err != nil {
				return nil, err
			}
			if v.Repo.Class == formats.Remote && d.Metadata != nil {
				d.Metadata[memberUpstream] = true
			}
		}
		out[v.ID] = d
	}
	return out, nil
}

// recipeView is the member recipe: the facts of the recipe as it writes them, with the reference's user and channel.
type recipeView struct {
	Name                 string           `json:"name"`
	Version              string           `json:"version"`
	User                 string           `json:"user,omitempty"`
	Channel              string           `json:"channel,omitempty"`
	Homepage             string           `json:"homepage,omitempty"`
	URL                  string           `json:"url,omitempty"`
	Author               string           `json:"author,omitempty"`
	PackageType          string           `json:"packageType,omitempty"`
	RequiredConanVersion string           `json:"requiredConanVersion,omitempty"`
	Settings             []string         `json:"settings,omitempty"`
	Options              []recipe.Option  `json:"options,omitempty"`
	DefaultOptions       []recipe.Default `json:"defaultOptions,omitempty"`
	Replacement          string           `json:"replacement,omitempty"`
}

// revisionView is the member revision: the newest recipe revision, a detail (R-UI-283), its time and how many the repository holds.
type revisionView struct {
	Revision string    `json:"revision"`
	Time     time.Time `json:"time"`
	Count    int       `json:"count"`
}

// dependencyView is one requirement of the recipe as it declares it: its kind, the package's name and its version or range with the user
// and the channel; ref is the requirement as written.
type dependencyView struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Range string `json:"range"`
	Ref   string `json:"ref"`
}

// revisionBlock is one recipe revision the repository holds, as the version's tab Revisions shows it: its revision (a detail, R-UI-283), its
// time, which names it, and its binaries with how many it has.
type revisionBlock struct {
	Revision      string        `json:"revision"`
	Time          time.Time     `json:"time"`
	Binaries      []binaryView  `json:"binaries"`
	BinariesTotal int           `json:"binariesTotal"`
	UpstreamGone  *upstreamGone `json:"upstreamGone,omitempty"`
}

// upstreamGone is a remote's revision its upstream no longer lists (R-REPO-079, Q-CONAN-79): when Quader learned it, in the form of the
// version's upstreamGone.
type upstreamGone struct {
	At time.Time `json:"at"`
}

// goneOf is the member upstreamGone of a revision's mark, nil for none.
func goneOf(at time.Time) *upstreamGone {
	if at.IsZero() {
		return nil
	}
	return &upstreamGone{At: at}
}

// pendingView is an upload of the version that has not finished (R-CONAN-014): its recipe revision, a binary's package ID, when its last
// file arrived and how many files it holds.
type pendingView struct {
	Revision  string    `json:"revision"`
	PackageID string    `json:"packageId,omitempty"`
	Time      time.Time `json:"time"`
	Files     int       `json:"files"`
}

// binaryView is one binary of a recipe revision: its configuration's parts (Q-CONAN-31), every setting and option of its
// conaninfo.txt, its package ID and newest package revision (details, R-UI-283), its time, its package revisions, its archive's size and its
// mark unchecked.
type binaryView struct {
	Configuration []string      `json:"configuration"`
	Settings      []settingKV   `json:"settings"`
	Options       []settingKV   `json:"options"`
	PackageID     string        `json:"packageId"`
	Revision      string        `json:"revision"`
	Time          time.Time     `json:"time"`
	Revisions     int           `json:"revisions"`
	Size          int64         `json:"size"`
	Unchecked     bool          `json:"unchecked,omitempty"`
	Requires      []string      `json:"requires,omitempty"`
	UpstreamGone  *upstreamGone `json:"upstreamGone,omitempty"`
}

// settingKV is a setting or an option of a binary's conaninfo.txt.
type settingKV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// describe is what the screens show of one version from its newest recipe revision.
func describe(v formats.ViewVersion, r rows.ViewVersion, want formats.ViewFields) formats.ViewData {
	facts := readFacts(r.Recipe)
	d := formats.ViewData{Description: facts.Description, Keywords: facts.Topics}
	if facts.Deprecated {
		d.Deprecation = &formats.Deprecation{}
		if facts.Replacement != "" {
			d.Deprecation.Alternate = &formats.DeprecationAlternate{Package: facts.Replacement}
		}
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	d.Licenses = facts.License
	// Every version is a recipe, which the client loads and runs, also where it takes a built binary (R-UI-221).
	d.Runs = []formats.Run{{Kind: formats.RunRecipe}}
	ref, _ := refs.ParseVersionText(v.Package, v.Version)
	md := map[string]any{
		memberKind: kindRecipe,
		memberRecipe: recipeView{
			Name: v.Package, Version: ref.Version, User: ref.User, Channel: ref.Channel, Homepage: facts.Homepage, URL: facts.URL,
			Author: facts.Author, PackageType: facts.PackageType, RequiredConanVersion: facts.RequiredConanVersion, Settings: facts.Settings,
			Options: facts.Options, DefaultOptions: facts.DefaultOptions, Replacement: facts.Replacement,
		},
		memberRevision:     revisionView{Revision: r.RRev, Time: r.RevisedAt, Count: r.Revisions},
		memberDependencies: dependenciesOf(facts),
	}
	if r.Unchecked {
		md[memberUnchecked] = true
	}
	d.Metadata = md
	return d
}

// readFacts is the facts a revision's row keeps; none for a recipe the reader could not read (Q-CONAN-41).
func readFacts(raw []byte) recipe.Facts {
	var f recipe.Facts
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &f) // the row holds what recipeFacts wrote
	}
	return f
}

// dependenciesOf is the member dependencies: each requirement the reader took, in the recipe's order, its name and range as Conan cuts
// them; one whose name is no Conan name keeps its text alone.
func dependenciesOf(f recipe.Facts) []dependencyView {
	out := make([]dependencyView, 0, len(f.Requirements))
	for _, r := range f.Requirements {
		name, rng, _ := refs.SplitRequirement(r.Ref)
		out = append(out, dependencyView{Kind: string(r.Kind), Name: name, Range: rng, Ref: r.Ref})
	}
	return out
}

// describeRevisions adds the version's recipe revisions with their binaries, the newest first, and its unfinished uploads to its metadata.
func describeRevisions(ctx context.Context, st Store, k rows.ViewKey, r rows.ViewVersion, md map[string]any) error {
	if md == nil {
		return nil
	}
	recipeKey := rows.Key{RepoID: k.RepoID, Name: k.Name, Version: k.Version}
	revs, err := st.Revisions(ctx, nil, recipeKey, maxViewRevisions)
	if err != nil {
		return err
	}
	defaults := readFacts(r.Recipe).DefaultOptions
	rowsLeft, bytesLeft := maxViewBinaries, int64(maxViewBinaryBytes)
	blocks := make([]revisionBlock, 0, len(revs))
	for _, rev := range revs {
		key := recipeKey
		key.RRev = rev.Revision
		bs, total, err := st.ViewBinaries(ctx, key, max(rowsLeft, 1), max(bytesLeft, 0))
		if err != nil {
			return err
		}
		b := revisionBlock{
			Revision: rev.Revision, Time: rev.RevisedAt, Binaries: make([]binaryView, 0, len(bs)), BinariesTotal: total, UpstreamGone: goneOf(rev.GoneAt),
		}
		for _, bin := range bs {
			b.Binaries = append(b.Binaries, binaryOf(bin, defaults))
			rowsLeft, bytesLeft = rowsLeft-1, bytesLeft-int64(len(bin.Conaninfo))
		}
		blocks = append(blocks, b)
	}
	pending, err := st.ViewPending(ctx, k, maxViewPending)
	if err != nil {
		return err
	}
	pv := make([]pendingView, 0, len(pending))
	for _, p := range pending {
		pv = append(pv, pendingView{Revision: p.RRev, PackageID: p.PackageID, Time: p.LastFileAt, Files: p.Files})
	}
	md[memberRevisions], md[memberPending] = blocks, pv
	return nil
}

// binaryOf reads a binary's conaninfo.txt for its row.
func binaryOf(b rows.ViewBinary, defaults []recipe.Default) binaryView {
	out := binaryView{
		PackageID: b.PackageID, Revision: b.PRev, Time: b.RevisedAt, Revisions: b.Revisions, Size: b.Size, Unchecked: b.Unchecked,
		Settings: []settingKV{}, Options: []settingKV{}, Configuration: []string{}, UpstreamGone: goneOf(b.GoneAt),
	}
	info, err := conaninfo.Parse(b.Conaninfo)
	if err != nil {
		return out
	}
	out.Settings, out.Options, out.Requires = settingKVs(info.Settings()), settingKVs(info.Options()), info.Requires()
	if c := Configuration(info, defaults); c != nil {
		out.Configuration = c
	}
	return out
}

func settingKVs(kvs []conaninfo.KV) []settingKV {
	out := make([]settingKV, len(kvs))
	for i, kv := range kvs {
		out[i] = settingKV{Name: kv.Key, Value: kv.Value}
	}
	return out
}

// Configuration names a binary by what a person picks it by (Q-CONAN-31): the operating system, the architecture, the compiler with its
// version, the build type, then each option whose value is not the recipe's default, an option that is True by its name alone, another
// as name=value. A default the recipe does not write as a literal is not known, so its option is named. Settings a person rarely picks a
// binary by (the C++ standard, the runtime) are no part of it: two binaries that differ only there read alike, and their details tell them
// apart. An empty list is a binary of no settings and no options, which a header-only recipe builds.
func Configuration(info conaninfo.Info, defaults []recipe.Default) []string {
	var out []string
	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}
	add(info.Value("settings", "os"))
	add(info.Value("settings", "arch"))
	add(strings.TrimSpace(info.Value("settings", "compiler") + " " + info.Value("settings", "compiler.version")))
	add(info.Value("settings", "build_type"))
	known := make(map[string]string, len(defaults))
	for _, d := range defaults {
		known[d.Name] = d.Value
	}
	for _, o := range info.Options() {
		if def, ok := known[o.Key]; ok && def == o.Value {
			continue
		}
		if o.Value == "True" {
			add(o.Key)
		} else {
			add(o.Key + "=" + o.Value)
		}
	}
	return out
}

// recipeFacts reads the facts of a conanfile.py for its revision's row (R-CONAN-027, Q-CONAN-63): nil for a recipe the reader cannot read,
// which is no refusal (Q-CONAN-41). Only a failure to read the stored bytes is an error.
func recipeFacts(open func() (io.ReadCloser, error)) ([]byte, error) {
	data, err := readAtMost(open, recipe.MaxBytes)
	if err != nil {
		return nil, err
	}
	facts, err := recipe.Read(data)
	switch {
	case errors.Is(err, recipe.ErrTooLarge), errors.Is(err, recipe.ErrSyntax):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return json.Marshal(facts)
}
