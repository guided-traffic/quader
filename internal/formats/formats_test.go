package formats

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// fake is a format whose parts a test sets. It embeds Base for the hooks and
// adapters it does not exercise.
// keepsWithoutClosure is a format that names what a move keeps and names no closure.
type keepsWithoutClosure struct{ fake }

func (keepsWithoutClosure) KeptByMove(context.Context, Tx, DataPorts, RepoRef, []string) ([]string, error) {
	return nil, nil
}

type fake struct {
	Base
	d      Descriptor
	routes []Route
	remote RemoteAdapter
	virt   VirtualAdapter
	expo   ExposureAdapter
	view   ViewAdapter
	// classify replaces the default Classify (everything is Content).
	classify func(Path) PathInfo
	// sigs replaces the default signature adapter (none, with a reason); noSigs leaves it nil.
	sigs   SignatureAdapter
	noSigs bool
}

// Signatures declares none unless the case says otherwise (R-SIG-022).
func (f fake) Signatures() SignatureAdapter {
	switch {
	case f.noSigs:
		return nil
	case f.sigs != nil:
		return f.sigs
	}
	return NoSignatures("a format of the contract's tests", "a format of the contract's tests attests nothing")
}

func (f fake) Descriptor() Descriptor { return f.d }
func (f fake) Routes() []Route        { return f.routes }
func (f fake) Match(m, p string) (*Route, Params, error) {
	return MatchRoutes(f.routes, m, p)
}

func (f fake) Classify(p Path) PathInfo {
	if f.classify != nil {
		return f.classify(p)
	}
	return PathInfo{Kind: Content}
}
func (fake) PackageDocumentPath(string) (Path, bool) { return Path{}, false }
func (f fake) Remote() RemoteAdapter                 { return f.remote }
func (f fake) Virtual() VirtualAdapter               { return f.virt }
func (f fake) Exposure() ExposureAdapter             { return f.expo }
func (f fake) View() ViewAdapter                     { return f.view }

func valid(id string) Descriptor {
	return Descriptor{
		Facts:           catalog.Facts{ID: ID(id), Classes: []Class{Local}, Layout: id, PatternSubject: SubjectPath},
		ContractVersion: ContractVersion,
		NoProbe:         "a format of the contract's tests",
		NoCopy:          "a format of the contract's tests",
		// Read of a format with the class remote alone.
		MaxDocumentBytes: 1 << 20,
	}
}

type identity struct{}

func (identity) Normalize(name string) (string, bool) { return name, name != "" }

func noop(context.Context, *Request, http.ResponseWriter) error { return nil }

func route(name, method, tmpl string, examples ...string) Route {
	return Route{Name: name, Method: method, Template: tmpl, Examples: examples, Action: ActionRead, Kind: Download, Handler: noop}
}

// registerForTest is [Register] for the length of the test: the format is in the process's registries until t ends, so that the package's
// tests run in one process as often as asked (-cpu 1,2, -count 2).
func registerForTest(t testing.TB, f Format) {
	t.Helper()
	Register(f)
	id := f.Descriptor().ID
	t.Cleanup(func() {
		formatRegistry.mu.Lock()
		defer formatRegistry.mu.Unlock()
		delete(formatRegistry.by, id)
		delete(formatRegistry.caps, id)
		// The catalog takes no format out, and its surface is frozen (ADR-141): the process's one becomes a new one without the format.
		left := catalog.NewRegistry()
		for _, e := range catalog.Default().List() {
			if e.ID != id {
				left.Register(e)
			}
		}
		reflect.ValueOf(catalog.Default()).Elem().Set(reflect.ValueOf(left).Elem())
	})
}

func mustPanic(t *testing.T, f Format, want string) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("no panic")
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic = %v, want it to mention %q", r, want)
		}
	}()
	Register(f)
}

func TestRegister(t *testing.T) {
	bad := map[string]struct {
		f    fake
		want string
	}{
		"upper case":       {fake{d: valid("Generic")}, "invalid or reserved"},
		"one character":    {fake{d: valid("x")}, "invalid or reserved"},
		"api version":      {fake{d: valid("v1")}, "invalid or reserved"},
		"no class":         {fake{d: Descriptor{Facts: catalog.Facts{ID: "nocls", Layout: "x", PatternSubject: SubjectPath}, ContractVersion: ContractVersion}}, "no class"},
		"no layout":        {fake{d: Descriptor{Facts: catalog.Facts{ID: "nolay", Classes: []Class{Local}, PatternSubject: SubjectPath}, ContractVersion: ContractVersion}}, "no layout"},
		"no subject":       {fake{d: Descriptor{Facts: catalog.Facts{ID: "nosub", Classes: []Class{Local}, Layout: "x"}, ContractVersion: ContractVersion}}, "pattern subject"},
		"class twice":      {fake{d: Descriptor{Facts: catalog.Facts{ID: "twice", Classes: []Class{Local, Local}, Layout: "x", PatternSubject: SubjectPath}, ContractVersion: ContractVersion}}, "invalidly"},
		"class out of set": {fake{d: Descriptor{Facts: catalog.Facts{ID: "oos", Classes: []Class{"mirror"}, Layout: "x", PatternSubject: SubjectPath}, ContractVersion: ContractVersion}}, "invalidly"},
		// A format's settings are the document member named after it: the name must be free of
		// the other members, and a schema needs the member to be stored in.
		"named like a member": {fake{d: valid("storage")}, "named like a member of the repository document"},
		"schema without a member": {fake{d: Descriptor{Facts: catalog.Facts{
			ID: "setfmt", Classes: []Class{Local}, Layout: "x", PatternSubject: SubjectPath,
			SettingsSchema: []byte(`{"type":"object","additionalProperties":false}`),
		}, ContractVersion: ContractVersion}}, "no \"setfmt\" member"},
		// A rename is the closure's to name (Q-STOR-771).
		"renames without a closure": {fake{d: func() Descriptor { d := valid("renfmt"); d.CopyRenames = true; return d }()}, "no VersionCopier"},
		// A format with package names and the class local takes a copy through its copier or says why it does not (R-STOR-019, ADR-480).
		"package names without a copier or a reason": {fake{d: func() Descriptor { d := valid("cpyfmt"); d.PackageNames, d.NoCopy = true, ""; return d }()}, "neither an ItemsCopier nor why"},
		// A flag of a version's data is stored with its row and read by the lists, which a format without a view has not (Q-ARCH-1507).
		"a pre-release flag without a package view": {fake{d: func() Descriptor { d := valid("flagfmt"); d.PrereleaseFlag = "a flag"; return d }()}, "no package view that lists"},
	}
	for name, c := range bad {
		t.Run("R-ARCH-010 Register panics on "+name, func(t *testing.T) {
			mustPanic(t, c.f, c.want)
		})
	}
	// What a move keeps is part of a closure, which only a VersionCopier names (Q-STOR-778).
	t.Run("R-ARCH-010 Register panics on a MoveKeeper without a closure", func(t *testing.T) {
		mustPanic(t, keepsWithoutClosure{fake{d: valid("keepfmt")}}, "no VersionCopier whose closure")
	})
	t.Run("R-ARCH-010 a duplicate ID panics, a lookup finds the format", func(t *testing.T) {
		registerForTest(t, fake{d: valid("probe-fmt")})
		if f, ok := Lookup("probe-fmt"); !ok || f.Descriptor().ID != "probe-fmt" {
			t.Fatal("not found")
		}
		mustPanic(t, fake{d: valid("probe-fmt")}, "twice")
	})
	t.Run("R-REPO-003 Descriptors lists the registered formats sorted by ID", func(t *testing.T) {
		registerForTest(t, fake{d: valid("probe-aaa")})
		ds := Descriptors()
		for i := 1; i < len(ds); i++ {
			if ds[i-1].ID >= ds[i].ID {
				t.Fatalf("not sorted: %v", ds)
			}
		}
	})
}

// TestR_ARCH_010_RegisterChecksTheContractVersion: a format written against
// another contract version does not start (R-ARCH-010, R-ARCH-025).
func TestR_ARCH_010_RegisterChecksTheContractVersion(t *testing.T) {
	for _, v := range []int{0, ContractVersion + 1} {
		d := valid("probe-ver")
		d.ContractVersion = v
		mustPanic(t, fake{d: d}, "contract version")
	}
	if _, ok := Lookup("probe-ver"); ok {
		t.Fatal("a refused format was registered")
	}
	if _, ok := catalog.Default().Lookup("probe-ver"); ok {
		t.Fatal("a refused format reached the catalog")
	}
}

// declared is a signature adapter with a fixed declaration, for the checks of Register.
type declared SignatureDeclaration

func (d declared) Declaration() SignatureDeclaration { return SignatureDeclaration(d) }
func (declared) Detect(context.Context, SignatureEvent) ([]SignatureCandidate, error) {
	return nil, nil
}

func (declared) Gate(_ context.Context, _ Host, _ RepoRef, items []GateItem) ([]GateSubject, error) {
	return GateNoneFor(items), nil
}

func (declared) AttestationSubjects(_ context.Context, _ Host, _ RepoRef, items []AttestationItem) ([]AttestationSubject, error) {
	return AttestNoneFor(items), nil
}

// TestR_SIG_022_RegisterRefusesAFormatThatDoesNotDeclareItsSignatures: a format whose Signatures() is nil does not start (Q-SIG-43), nor
// one whose declaration says neither its kinds nor why it has none, says both, or leaves a field of a kind empty or outside R-SIG-001.
// A format without signatures declares the reason (NoSignatures). Exactly one of what Quader attests and why it attests nothing is declared
// (R-SIG-044). Unit, milliseconds.
func TestR_SIG_022_RegisterRefusesAFormatThatDoesNotDeclareItsSignatures(t *testing.T) {
	kind := SignatureKind{Name: "k", Schemes: []string{SignatureSchemeOpenPGP}, Role: SignatureRolePublisher, Location: "l", Covers: "c", Client: "x"}
	bad := func(k SignatureKind) declared { return declared{Kinds: []SignatureKind{k}, Attests: "every file"} }
	noRole, noClient, badScheme := kind, kind, kind
	noRole.Role, noClient.Client, badScheme.Schemes = "owner", "", []string{"gpg"}
	for name, c := range map[string]struct {
		f    fake
		want string
	}{
		"nil":               {fake{d: valid("sig-nil"), noSigs: true}, "declares no signatures"},
		"neither":           {fake{d: valid("sig-neither"), sigs: declared{}}, "neither the kinds"},
		"both":              {fake{d: valid("sig-both"), sigs: declared{None: "x", Kinds: []SignatureKind{kind}}}, "and a reason"},
		"no attestation":    {fake{d: valid("sig-noatt"), sigs: declared{Kinds: []SignatureKind{kind}}}, "neither or both of what Quader attests"},
		"two attestations":  {fake{d: valid("sig-twoatt"), sigs: declared{Kinds: []SignatureKind{kind}, Attests: "a", AttestsNone: "b"}}, "neither or both"},
		"a role":            {fake{d: valid("sig-role"), sigs: bad(noRole)}, "with the role"},
		"a missing client":  {fake{d: valid("sig-client"), sigs: bad(noClient)}, "without its name"},
		"an unknown scheme": {fake{d: valid("sig-scheme"), sigs: bad(badScheme)}, "with the scheme"},
		"a kind twice":      {fake{d: valid("sig-twice"), sigs: declared{Kinds: []SignatureKind{kind, kind}, Attests: "x"}}, "twice"},
	} {
		t.Run(name, func(t *testing.T) { mustPanic(t, c.f, c.want) })
	}
	if err := Validate(fake{d: valid("sig-none")}); err != nil {
		t.Fatalf("a format that declares none with a reason: %v", err)
	}
	if err := Validate(fake{d: valid("sig-kind"), sigs: bad(kind)}); err != nil {
		t.Fatalf("a format with a complete kind: %v", err)
	}
}

// TestR_ARCH_028_RegisterRefusesARemoteFormatWithoutADocumentBound: a format with the class remote names the most of an upstream's
// document it reads into memory; one without the class needs none. Microseconds.
func TestR_ARCH_028_RegisterRefusesARemoteFormatWithoutADocumentBound(t *testing.T) {
	d := valid("doc-bound")
	d.MaxDocumentBytes = 0
	if err := Validate(fake{d: d}); err != nil {
		t.Fatalf("a format without the class remote: %v", err)
	}
	d.Classes, d.Catalogue, d.VersionCanon, d.DownloadUnit = []Class{Local, Remote}, testCatalogue, anyCanon{}, DownloadUnitFile
	d.PackageNames, d.Names = true, identity{}
	if err := Validate(fake{d: d, remote: stubRemote{}}); err == nil || !strings.Contains(err.Error(), "no MaxDocumentBytes") {
		t.Fatalf("a remote format without the bound: %v", err)
	}
	d.MaxDocumentBytes = 1 << 20
	if err := Validate(fake{d: d, remote: stubRemote{}}); err != nil {
		t.Fatalf("a remote format with the bound: %v", err)
	}
}

// TestR_OPS_053_RegisterRefusesARemoteFormatThatDoesNotSayWhatADownloadIs: a format with the class remote declares its download unit
// (operations-and-observability.md R-OPS-049, R-OPS-053), a format without the class declares none, and a value outside the enumeration
// is refused.
func TestR_OPS_053_RegisterRefusesARemoteFormatThatDoesNotSayWhatADownloadIs(t *testing.T) {
	d := valid("unit-remote")
	d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d.PackageNames, d.Names = true, identity{}
	t.Run("R-OPS-053 a remote format without the declaration", func(t *testing.T) {
		mustPanic(t, fake{d: d, remote: stubRemote{}}, "declares no DownloadUnit")
	})
	t.Run("R-OPS-053 an unknown value", func(t *testing.T) {
		d := d
		d.DownloadUnit = DownloadUnitImage + 1
		mustPanic(t, fake{d: d, remote: stubRemote{}}, "unknown DownloadUnit")
	})
	t.Run("R-OPS-053 a local format with one", func(t *testing.T) {
		l := valid("unit-local")
		l.DownloadUnit = DownloadUnitFile
		mustPanic(t, fake{d: l}, "has no class remote")
	})
	t.Run("R-OPS-053 a remote format with one registers", func(t *testing.T) {
		d := d
		d.DownloadUnit = DownloadUnitImage
		registerForTest(t, fake{d: d, remote: stubRemote{}})
	})
}

// TestR_ARCH_010_RegisterChecksTheProbeChallengeFact: ProbeChallengeReachable needs the class remote, a probe path and a remote adapter with
// the token handshake (Q-REPO-280).
func TestR_ARCH_010_RegisterChecksTheProbeChallengeFact(t *testing.T) {
	d := valid("probe-chal")
	d.ProbeChallengeReachable = true
	t.Run("without the class", func(t *testing.T) { mustPanic(t, fake{d: d}, "ProbeChallengeReachable") })
	d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d.PackageNames, d.Names = true, identity{}
	d.DownloadUnit = DownloadUnitFile
	t.Run("without a probe path", func(t *testing.T) {
		mustPanic(t, fake{d: d, remote: stubRemote{}}, "ProbeChallengeReachable")
	})
	d.ProbePath = "v2/"
	t.Run("without the handshake", func(t *testing.T) {
		mustPanic(t, fake{d: d, remote: stubRemote{}}, "ProbeChallengeReachable")
	})
	t.Run("with all three registers", func(t *testing.T) {
		registerForTest(t, fake{d: d, remote: handshakeRemote{}})
		if e, ok := catalog.Default().Lookup("probe-chal"); !ok || !e.ProbeChallengeReachable {
			t.Fatalf("entry = %+v", e)
		}
	})
}

// TestR_REPO_062_RegisterRefusesAPresetURLThatIsNotNormalized: a preset's URL is compared with a repository's stored URL, so it is
// written as R-REPO-024 stores it; formats.Register refuses any other spelling, and a format with two default presets.
func TestR_REPO_062_RegisterRefusesAPresetURLThatIsNotNormalized(t *testing.T) {
	withPresets := func(id string, presets ...catalog.UpstreamPreset) fake {
		d := valid(id)
		d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
		d.PackageNames, d.Names = true, identity{}
		d.DownloadUnit = DownloadUnitFile
		d.UpstreamPresets = presets
		return fake{d: d, remote: stubRemote{}}
	}
	for name, url := range map[string]string{
		"an upper-case host": "https://Registry.example.com/",
		"the default port":   "https://registry.example.com:443/",
		"no path":            "https://registry.example.com",
	} {
		t.Run("R-REPO-062 Register panics on "+name, func(t *testing.T) {
			mustPanic(t, withPresets("probe-presetnorm", catalog.UpstreamPreset{ID: "public", DisplayName: "Public", URL: url, Default: true}),
				"is not in the form")
		})
	}
	t.Run("R-REPO-062 Register panics on two default presets", func(t *testing.T) {
		mustPanic(t, withPresets("probe-presettwo",
			catalog.UpstreamPreset{ID: "one", DisplayName: "One", URL: "https://one.example.com/", Default: true},
			catalog.UpstreamPreset{ID: "two", DisplayName: "Two", URL: "https://two.example.com/", Default: true}), "default upstream presets")
	})
	t.Run("R-REPO-062 a normalized preset registers", func(t *testing.T) {
		registerForTest(t, withPresets("probe-presetok", catalog.UpstreamPreset{ID: "public", DisplayName: "Public", URL: "https://registry.example.com/", Default: true}))
		if e, ok := catalog.Default().Lookup("probe-presetok"); !ok || len(e.UpstreamPresets) != 1 {
			t.Fatalf("entry = %+v", e)
		}
	})
}

// TestR_REPO_062_RegisterRefusesAPresetWhoseSectionsNoRepositoryCanStore: the sections a preset delivers become rules of every remote
// created from it, so formats.Register refuses one the matcher of the delivery rules refuses, one that starts with a wildcard, one twice or
// not in the format's canonical form, more than a repository holds, and, where the rules decide a path, a connection test none of them
// delivers. The registered entry holds its own copy. Unit tier, no I/O.
func TestR_REPO_062_RegisterRefusesAPresetWhoseSectionsNoRepositoryCanStore(t *testing.T) {
	withSections := func(id string, packages bool, sections ...string) fake {
		d := valid(id)
		d.Classes, d.DownloadUnit = []Class{Local, Remote}, DownloadUnitFile
		var remote RemoteAdapter = bareRemote{}
		if packages {
			remote = stubRemote{}
			d.Catalogue, d.VersionCanon, d.PackageNames, d.Names = testCatalogue, anyCanon{}, true, lowered{}
		}
		d.UpstreamPresets = []catalog.UpstreamPreset{{
			ID: id, DisplayName: "SDK", URL: "https://files.example.com/", Default: true,
			ProbePath: "sdk/index.json", DeliverOnly: sections,
		}}
		return fake{d: d, remote: remote}
	}
	many := make([]string, rules.MaxSections+1)
	for i := range many {
		many[i] = "sdk/" + strconv.Itoa(i) + "/**"
	}
	for name, c := range map[string]struct {
		f    fake
		want string
	}{
		"a pattern the matcher refuses":           {withSections("sec-bad", false, "sdk/**", "a//b"), `delivers the section "a//b"`},
		"a wildcard in the first segment":         {withSections("sec-wild", false, "sdk/**", "*/sdk/**"), "first segment holds a wildcard"},
		"the wildcard alone":                      {withSections("sec-all", false, "**"), "first segment holds a wildcard"},
		"one twice":                               {withSections("sec-twice", false, "sdk/**", "sdk/**"), "twice"},
		"one not in the canonical form":           {withSections("sec-form", true, "Acme/**"), "canonical form"},
		"more than a repository holds":            {withSections("sec-many", false, many...), "more than the"},
		"a connection test none of them delivers": {withSections("sec-probe", false, "other/**"), "which none of its sections delivers"},
	} {
		if err := Validate(c.f); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if err := Validate(withSections("sec-names", true, "acme/**")); err != nil {
		t.Errorf("a format whose rules decide names: %v", err)
	}
	sections := []string{"sdk/**", "tools/**"}
	registerForTest(t, withSections("sec-ok", false, sections...))
	sections[0] = "changed"
	if e, ok := catalog.Default().Lookup("sec-ok"); !ok || len(e.UpstreamPresets) != 1 || !slices.Equal(e.UpstreamPresets[0].DeliverOnly, []string{"sdk/**", "tools/**"}) {
		t.Errorf("entry = %+v", e.UpstreamPresets)
	}
}

// lowered is a Names whose canonical form is lower case.
type lowered struct{}

func (lowered) Normalize(s string) (string, bool) { return strings.ToLower(s), true }

// handshakeRemote is a remote adapter that implements the token handshake.
type handshakeRemote struct{ stubRemote }

func (handshakeRemote) TokenRequest(context.Context, RemoteContext, *http.Request, Path, int, http.Header) (*http.Request, string, bool, error) {
	return nil, "", false, nil
}

func (handshakeRemote) ReadToken(context.Context, RemoteContext, int, []byte) (string, time.Duration, error) {
	return "", 0, nil
}

// TestR_ARCH_010_RegisterChecksTheClassMatrix: a class without its adapter, and
// an adapter without its class, stop the process (R-ARCH-010).
func TestR_ARCH_010_RegisterChecksTheClassMatrix(t *testing.T) {
	t.Run("Remote listed and Remote() nil", func(t *testing.T) {
		d := valid("probe-rem")
		d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
		d.PackageNames, d.Names = true, identity{}
		d.DownloadUnit = DownloadUnitFile
		mustPanic(t, fake{d: d}, "Remote() returns nil")
	})
	t.Run("Virtual listed and Virtual() nil", func(t *testing.T) {
		d := valid("probe-vir")
		d.Classes = []Class{Local, Virtual}
		mustPanic(t, fake{d: d}, "Virtual() returns nil")
	})
	t.Run("a remote adapter without the class", func(t *testing.T) {
		mustPanic(t, fake{d: valid("probe-rem2"), remote: stubRemote{}}, "does not list class remote")
	})
	t.Run("both present registers", func(t *testing.T) {
		d := valid("probe-both")
		d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote, Virtual}, testCatalogue, anyCanon{}
		d.PackageNames, d.Names = true, identity{}
		d.DownloadUnit = DownloadUnitFile
		registerForTest(t, fake{d: d, remote: stubRemote{}, virt: stubVirtual{}})
		e, ok := catalog.Default().Lookup("probe-both")
		if !ok || !e.Supports(Remote) || !e.Supports(Virtual) {
			t.Fatalf("catalog entry = %+v", e)
		}
	})
}

// TestR_REPO_048_RegisterRefusesAFormatWhoseRemoteCannotAnswerTheShadowingCheck: a format with package names, no document per package and
// the classes remote and virtual needs a remote adapter that implements NameServer, or no first publish into a local member of a virtual
// repository with a remote member would pass the shadowing check (Q-ARCH-1342); with one it registers, and so does a format with a
// package document or without the class virtual.
func TestR_REPO_048_RegisterRefusesAFormatWhoseRemoteCannotAnswerTheShadowingCheck(t *testing.T) {
	shaped := func(id string, classes []Class, nodoc string, remote RemoteAdapter) fake {
		d := valid(id)
		d.Classes, d.Catalogue, d.VersionCanon = classes, testCatalogue, anyCanon{}
		d.PackageNames, d.Names, d.NoPackageDocument = true, identity{}, nodoc
		d.DownloadUnit = DownloadUnitFile
		f := fake{d: d, remote: remote}
		if slices.Contains(classes, Virtual) {
			f.virt = stubVirtual{}
		}
		return f
	}
	all := []Class{Local, Remote, Virtual}
	const why = "a channel has no document per package"
	t.Run("without a NameServer", func(t *testing.T) {
		mustPanic(t, shaped("probe-names-none", all, why, stubRemote{}), "does not implement NameServer")
	})
	for name, f := range map[string]fake{
		"with a NameServer":         shaped("probe-names-served", all, why, namesRemote{}),
		"with a package document":   shaped("probe-names-doc", all, "", stubRemote{}),
		"without the class virtual": shaped("probe-names-novirt", []Class{Local, Remote}, why, stubRemote{}),
	} {
		t.Run(name+" registers", func(t *testing.T) { registerForTest(t, f) })
	}
}

// namesRemote is a remote adapter that answers the shadowing check from its indexes.
type namesRemote struct{ stubRemote }

func (namesRemote) ServesName(context.Context, Host, NameQuery) (NameAnswer, error) {
	return NameAnswer{Known: true}, nil
}

type (
	// stubRemote is a remote adapter with the floor of the upstream catalogue, which Register requires of every remote adapter
	// (R-CUR-007, Q-CUR-109); bareRemote is one without it.
	stubRemote struct {
		RemoteAdapter
		catalogueRemote
	}
	bareRemote  struct{ RemoteAdapter }
	stubVirtual struct{ VirtualAdapter }
)

// TestR_ARCH_005_AFilesFormatsRoutesAreItsRemoteAndVirtualReads: a format whose protocol is /files/ may declare routes, each a GET of
// its classes remote and virtual alone, the requests the raw handler hands over (Q-ARCH-1172, ADR-410); Register refuses a route of
// another method, one that serves the class local, and one that declares what the authentication stage reads only below /api/<id>/.
func TestR_ARCH_005_AFilesFormatsRoutesAreItsRemoteAndVirtualReads(t *testing.T) {
	files := func(id string, rt Route) fake {
		d := valid(id)
		d.Classes, d.ProtocolBasePath, d.DownloadUnit = []Class{Local, Remote, Virtual}, catalog.FilesBasePath, DownloadUnitFile
		return fake{d: d, routes: []Route{rt}, remote: bareRemote{}, virt: stubVirtual{}}
	}
	get := func() Route {
		r := route("f.get", http.MethodGet, "/{path...}", "a/b.bin")
		r.Classes = []Class{Remote, Virtual}
		return r
	}
	t.Run("a GET of the classes remote and virtual registers", func(t *testing.T) {
		registerForTest(t, files("probe-files", get()))
		if e, ok := catalog.Default().Lookup("probe-files"); !ok || !e.ServedAtFiles() {
			t.Fatalf("catalog entry = %+v, %v", e, ok)
		}
	})
	put := get()
	put.Method, put.Kind, put.Action = http.MethodPut, Upload, ActionDeploy
	local, every, keyed, granted := get(), get(), get(), get()
	local.Classes, every.Classes, keyed.APIKey, granted.DownloadGrant = []Class{Local, Remote}, nil, true, true
	for name, c := range map[string]struct {
		rt   Route
		want string
	}{
		"a PUT":                      {put, "method PUT"},
		"a route of the class local": {local, "class local"},
		"a route of every class":     {every, "class local"},
		"the API-key header":         {keyed, "below /api/<id>/"},
		"a download grant":           {granted, "below /api/<id>/"},
	} {
		t.Run("Register panics on "+name, func(t *testing.T) {
			mustPanic(t, files("probe-files-bad", c.rt), c.want)
		})
	}
}

// TestR_ARCH_010_RegisterChecksTheRoutes: the ambiguity check of kit check 1 runs
// at registration, together with the rules that make a table servable.
func TestR_ARCH_010_RegisterChecksTheRoutes(t *testing.T) {
	withBase := func(id string, routes ...Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		return fake{d: d, routes: routes}
	}
	t.Run("an ambiguous pair is refused", func(t *testing.T) {
		// "/{package}" also matches the unscoped half of what "/{scope}/{name}" is for
		// only when the matchers overlap: two single-segment templates do.
		f := withBase("probe-amb",
			route("a.get", http.MethodGet, "/{package}", "left-pad"),
			route("b.get", http.MethodGet, "/{name}", "right-pad"))
		mustPanic(t, f, "ambiguous")
	})
	t.Run("a disambiguated pair is accepted", func(t *testing.T) {
		scoped := route("scoped.get", http.MethodGet, "/{scope}/{name}", "@a/b")
		scoped.Match = func(p string) (Params, bool) {
			if !strings.HasPrefix(p, "@") {
				return nil, false
			}
			return Template("/{scope}/{name}")(p)
		}
		plain := route("plain.get", http.MethodGet, "/{package}", "left-pad")
		registerForTest(t, withBase("probe-dis", plain, scoped))
	})
	t.Run("an example the route does not match", func(t *testing.T) {
		mustPanic(t, withBase("probe-ex", route("a.get", http.MethodGet, "/a/{b}", "x/y/z")), "own example")
	})
	t.Run("a route without an example", func(t *testing.T) {
		mustPanic(t, withBase("probe-noex", route("a.get", http.MethodGet, "/a")), "no example")
	})
	t.Run("a route name used twice", func(t *testing.T) {
		mustPanic(t, withBase("probe-dup",
			route("a.get", http.MethodGet, "/a", "a"),
			route("a.get", http.MethodGet, "/b", "b")), "used twice")
	})
	t.Run("routes under another base path", func(t *testing.T) {
		f := withBase("probe-base", route("a.get", http.MethodGet, "/a", "a"))
		f.d.ProtocolBasePath = "/api/other/{project}/{key}/"
		mustPanic(t, f, "protocol base path")
	})
	t.Run("an upload route onto a computed path is refused, an admin route is accepted (R-ARCH-012)", func(t *testing.T) {
		computed := func(Path) PathInfo { return PathInfo{Kind: PathComputed} }
		put := route("tag.put", http.MethodPut, "/-/tag/{name}", "-/tag/x")
		put.Kind = Upload
		f := withBase("probe-comp", put)
		f.classify = computed
		mustPanic(t, f, "marks computed")
		put.Kind = Admin
		g := withBase("probe-adm", put)
		g.classify = computed
		registerForTest(t, g)
	})
	t.Run("a route of a class the format lacks", func(t *testing.T) {
		r := route("a.get", http.MethodGet, "/a", "a")
		r.Classes = []Class{Remote}
		mustPanic(t, withBase("probe-cls", r), "does not support")
	})
	t.Run("an authorization scheme the stage does not read", func(t *testing.T) {
		r := route("a.get", http.MethodGet, "/a", "a")
		r.AuthScheme = "Bearer"
		mustPanic(t, withBase("probe-scheme", r), "unknown authorization scheme")
		r.AuthScheme = AuthSchemeBare
		registerForTest(t, withBase("probe-bare", r))
	})
}

// TestR_STOR_071_RegisterRefusesADeclarationItCannotHold: a route declares that its clients check a digest only as a GET of the kind
// Download, with what they compare against and the evidence; Register refuses any other declaration, and the zero value is no
// declaration at all (ADR-243).
func TestR_STOR_071_RegisterRefusesADeclarationItCannotHold(t *testing.T) {
	withBase := func(id string, r Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		return fake{d: d, routes: []Route{r}}
	}
	declared := ClientDigest{Checks: true, Against: "the digest in the path", Evidence: "the client's source"}
	for _, c := range []struct {
		name, want string
		edit       func(*Route)
	}{
		{"a declaring Metadata route is refused", "only a GET of the kind download", func(r *Route) { r.Kind = Metadata }},
		{"a declaring Volatile route is refused", "only a GET of the kind download", func(r *Route) { r.Kind = Volatile }},
		{"a declaring Download route of another method is refused", "only a GET of the kind download", func(r *Route) { r.Method = http.MethodPost }},
		{"a declaration without evidence is refused", "without saying what they compare against and the evidence", func(r *Route) { r.ClientDigest.Evidence = "" }},
		{"a declaration without what the clients compare against is refused", "without saying what they compare against", func(r *Route) { r.ClientDigest.Against = " " }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := route("blob.get", http.MethodGet, "/{name}", "a")
			r.ClientDigest = declared
			c.edit(&r)
			if err := Validate(withBase("probe-digest", r)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate = %v, want it to say %q", err, c.want)
			}
		})
	}
	t.Run("Register refuses with the message of Validate", func(t *testing.T) {
		r := route("doc.get", http.MethodGet, "/{name}", "a")
		r.Kind, r.ClientDigest = Metadata, declared
		mustPanic(t, withBase("probe-digest-meta", r), "only a GET of the kind download")
	})
	t.Run("a declaring GET of the kind Download is accepted, and so is a route that declares nothing", func(t *testing.T) {
		r := route("blob.get", http.MethodGet, "/{name}", "a")
		r.ClientDigest = declared
		if err := Validate(withBase("probe-digest-ok", r)); err != nil {
			t.Fatal(err)
		}
		r.Kind, r.ClientDigest = Metadata, ClientDigest{}
		if err := Validate(withBase("probe-digest-none", r)); err != nil {
			t.Fatal(err)
		}
	})
}

// TestR_ARCH_008_RegisterRefusesADocumentDeclarationItCannotHold: a route declares that it reads content as a document only as a GET of
// the kind Metadata, Computed or Volatile, with what it reads and the requirement or decision that allows it (Q-ARCH-140600). Unit
// tier, microseconds, no data.
func TestR_ARCH_008_RegisterRefusesADocumentDeclarationItCannotHold(t *testing.T) {
	validate := func(edit func(*Route)) error {
		d := valid("probe-document")
		d.ProtocolBasePath = "/api/probe-document/{project}/{key}/"
		r := route("doc.get", http.MethodGet, "/{name}", "a")
		r.Kind, r.ContentAsDocument = Metadata, ContentAsDocument{What: "the file as a document", Decided: "R-ARCH-008"}
		edit(&r)
		return Validate(fake{d: d, routes: []Route{r}})
	}
	for _, k := range []RouteKind{Metadata, Computed, Volatile} {
		if err := validate(func(r *Route) { r.Kind = k }); err != nil {
			t.Errorf("a declaring GET of the kind %s: %v", k, err)
		}
	}
	for name, c := range map[string]struct {
		want string
		edit func(*Route)
	}{
		"a Download route":             {"only a GET of the kind metadata", func(r *Route) { r.Kind = Download }},
		"an Upload route":              {"only a GET of the kind metadata", func(r *Route) { r.Method, r.Kind, r.Action = http.MethodPut, Upload, ActionDeploy }},
		"a POST":                       {"only a GET of the kind metadata", func(r *Route) { r.Method = http.MethodPost }},
		"no word of what is read":      {"without saying what it reads", func(r *Route) { r.ContentAsDocument.What = " " }},
		"no decision":                  {"without saying what it reads", func(r *Route) { r.ContentAsDocument.Decided = "" }},
		"a decision that is no number": {"without saying what it reads", func(r *Route) { r.ContentAsDocument.Decided = "as before" }},
	} {
		if err := validate(c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Validate = %v, want it to say %q", name, err, c.want)
		}
	}
}

// TestR_EP_021_RegisterTakesTheDownloadGrantOnlyOnARead: a route declares the download grant only as a GET of the kind Download or
// Computed, and not in the format of the registry root, whose routes the stage's match does not reach (ADR-340).
func TestR_EP_021_RegisterTakesTheDownloadGrantOnlyOnARead(t *testing.T) {
	withBase := func(id string, r Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		return fake{d: d, routes: []Route{r}}
	}
	for name, edit := range map[string]func(*Route){
		"a Metadata route":       func(r *Route) { r.Kind = Metadata },
		"a Volatile route":       func(r *Route) { r.Kind = Volatile },
		"an Upload route by PUT": func(r *Route) { r.Method, r.Kind, r.Action = http.MethodPut, Upload, ActionDeploy },
		"a Download route by POST": func(r *Route) {
			r.Method = http.MethodPost
		},
	} {
		t.Run("R-EP-021 "+name+" is refused", func(t *testing.T) {
			r := route("archive.get", http.MethodGet, "/{name}", "a")
			r.DownloadGrant = true
			edit(&r)
			if err := Validate(withBase("probe-grant", r)); err == nil || !strings.Contains(err.Error(), "declares the download grant") {
				t.Fatalf("Validate = %v", err)
			}
		})
	}
	t.Run("R-EP-021 a format of the registry root is refused", func(t *testing.T) {
		r := route("blob.get", http.MethodGet, "/{name}", "a")
		r.DownloadGrant = true
		d := valid("probe-grant-root")
		d.RegistryRoot, d.ProtocolBasePath = true, "/v2/{project}/{key}/"
		if err := Validate(fake{d: d, routes: []Route{r}}); err == nil || !strings.Contains(err.Error(), "registry root") {
			t.Fatalf("Validate = %v", err)
		}
	})
	t.Run("R-EP-021 a GET of the kind Download or Computed is accepted", func(t *testing.T) {
		for _, k := range []RouteKind{Download, Computed} {
			r := route("archive.get", http.MethodGet, "/{name}", "a")
			r.Kind, r.DownloadGrant = k, true
			if err := Validate(withBase("probe-grant-ok", r)); err != nil {
				t.Fatalf("%s: %v", k, err)
			}
		}
	})
}

// TestR_HF_028_RegisterTakesTheUploadGrantOnlyOnAWrite: a route declares the upload grant only as a PUT or POST of the kind Upload, not
// beside the download grant and not in the format of the registry root (ADR-486). Unit tier, microseconds, no data.
func TestR_HF_028_RegisterTakesTheUploadGrantOnlyOnAWrite(t *testing.T) {
	withBase := func(id string, r Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		return fake{d: d, routes: []Route{r}}
	}
	object := func(edit func(*Route)) Route {
		r := route("object.put", http.MethodPut, "/{name}", "a")
		r.Kind, r.Action, r.UploadGrant = Upload, ActionDeploy, true
		edit(&r)
		return r
	}
	for name, c := range map[string]struct {
		edit func(*Route)
		want string
	}{
		"a GET":                    {func(r *Route) { r.Method, r.Kind, r.Action = http.MethodGet, Download, ActionRead }, "declares the upload grant"},
		"a DELETE":                 {func(r *Route) { r.Method, r.Kind, r.Action = http.MethodDelete, Delete, ActionDelete }, "declares the upload grant"},
		"a POST of the kind Admin": {func(r *Route) { r.Method, r.Kind = http.MethodPost, Admin }, "declares the upload grant"},
	} {
		t.Run("R-HF-028 "+name+" is refused", func(t *testing.T) {
			if err := Validate(withBase("probe-upload-grant", object(c.edit))); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate = %v", err)
			}
		})
	}
	t.Run("R-HF-028 a format of the registry root is refused", func(t *testing.T) {
		d := valid("probe-upload-root")
		d.RegistryRoot, d.ProtocolBasePath = true, "/v2/{project}/{key}/"
		if err := Validate(fake{d: d, routes: []Route{object(func(*Route) {})}}); err == nil || !strings.Contains(err.Error(), "registry root") {
			t.Fatalf("Validate = %v", err)
		}
	})
	t.Run("R-HF-028 a PUT and a POST of the kind Upload are accepted", func(t *testing.T) {
		for _, m := range []string{http.MethodPut, http.MethodPost} {
			if err := Validate(withBase("probe-upload-ok", object(func(r *Route) { r.Method = m }))); err != nil {
				t.Fatalf("%s: %v", m, err)
			}
		}
	})
}

// TestR_LIM_005_RegisterTakesTheMarkOfAnUploadStepOnAWriteAlone: a route is marked as a step of an upload only as a PUT, POST, PATCH or
// DELETE of the kind Upload with the action deploy, so that no publish, delete or change of rows leaves the class of publishes by its declaration.
// Unit tier, microseconds, no data.
func TestR_LIM_005_RegisterTakesTheMarkOfAnUploadStepOnAWriteAlone(t *testing.T) {
	for name, c := range map[string]struct {
		method string
		kind   RouteKind
		action Action
		ok     bool
	}{
		"a PUT that deploys":          {http.MethodPut, Upload, ActionDeploy, true},
		"a DELETE of an open session": {http.MethodDelete, Upload, ActionDeploy, true},
		"a POST that checks":          {http.MethodPost, Upload, ActionRead, false},
		"a GET":                       {http.MethodGet, Upload, ActionDeploy, false},
		"a HEAD":                      {http.MethodHead, Upload, ActionDeploy, false},
		"a DELETE of what is stored":  {http.MethodDelete, Delete, ActionDelete, false},
		"a POST of the kind Admin":    {http.MethodPost, Admin, ActionDeploy, false},
	} {
		t.Run("R-LIM-005 "+name, func(t *testing.T) {
			d := valid("probe-step")
			d.ProtocolBasePath = "/api/probe-step/{project}/{key}/"
			r := route("object.step", c.method, "/{name}", "a")
			r.Kind, r.Action, r.UploadStep = c.kind, c.action, true
			// The check itself as well: Validate refuses a HEAD route whatever it is marked with.
			err, valid := checkUploadStep(d, &r), Validate(fake{d: d, routes: []Route{r}})
			if c.ok != (err == nil) || c.ok != (valid == nil) || (!c.ok && !strings.Contains(err.Error(), "step of an upload")) {
				t.Fatalf("the check says %v, Validate %v", err, valid)
			}
		})
	}
}

// TestR_HF_029_RegisterTakesTheXetTokenOnAGetOrPostAlone: a route declares the Xet token only as a GET or POST - the CAS routes read and
// send - and not in the format of the registry root, whose routes below /v2/ refuse a Xet token (ADR-486). Unit tier, microseconds, no
// data.
func TestR_HF_029_RegisterTakesTheXetTokenOnAGetOrPostAlone(t *testing.T) {
	withBase := func(id string, r Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		return fake{d: d, routes: []Route{r}}
	}
	cas := func(method string) Route {
		r := route("cas.post", method, "/{name}", "a")
		r.Kind, r.Action, r.XetToken = Upload, ActionDeploy, true
		return r
	}
	if err := Validate(withBase("probe-xet-token", cas(http.MethodPut))); err == nil || !strings.Contains(err.Error(), "declares the Xet token") {
		t.Errorf("a PUT: Validate = %v", err)
	}
	d := valid("probe-xet-root")
	d.RegistryRoot, d.ProtocolBasePath = true, "/v2/{project}/{key}/"
	if err := Validate(fake{d: d, routes: []Route{cas(http.MethodPost)}}); err == nil || !strings.Contains(err.Error(), "registry root") {
		t.Errorf("a format of the registry root: Validate = %v", err)
	}
	for _, m := range []string{http.MethodGet, http.MethodPost} {
		if err := Validate(withBase("probe-xet-ok", cas(m))); err != nil {
			t.Errorf("%s: %v", m, err)
		}
	}
}

// TestR_EP_023_RegisterHoldsARoutesOwnGrantToItsRules: a registry token's grant and a route's own life need the download grant, a life
// lies between 0 and 24 hours, and a registry token's grant stands only where a registry token arrives, a route below v2/ of a format
// that declares BoundRegistry; the registry root's format declares neither.
func TestR_EP_023_RegisterHoldsARoutesOwnGrantToItsRules(t *testing.T) {
	blob := func(edit func(*Route)) Route {
		r := route("blob.get", http.MethodGet, "/v2/{name}/blobs/{digest}", "v2/a/blobs/d")
		r.DownloadGrant, r.RegistryTokenGrant, r.DownloadGrantTTL = true, true, MaxDownloadGrantTTL
		edit(&r)
		return r
	}
	bound := func(id string, r ...Route) fake {
		d := valid(id)
		d.ProtocolBasePath, d.BoundRegistry = "/api/"+id+"/{project}/{key}/", true
		return fake{d: d, routes: r}
	}
	if err := Validate(bound("probe-reg-grant", blob(func(*Route) {}))); err != nil {
		t.Fatalf("a bound registry's blob with both: %v", err)
	}
	root := valid("probe-reg-grant-root")
	root.RegistryRoot, root.ProtocolBasePath = true, "/v2/{project}/{key}/"
	unbound := bound("probe-reg-grant-unbound", blob(func(*Route) {}))
	unbound.d.BoundRegistry = false
	for name, c := range map[string]struct {
		f    fake
		want string
	}{
		"a registry token's grant without the download grant": {bound("probe-reg-grant-a", blob(func(r *Route) { r.DownloadGrant, r.DownloadGrantTTL = false, 0 })), "without declaring the download grant"},
		"a life without the download grant":                   {bound("probe-reg-grant-b", blob(func(r *Route) { r.DownloadGrant, r.RegistryTokenGrant = false, false })), "without declaring the download grant"},
		"a life above 24 hours":                               {bound("probe-reg-grant-c", blob(func(r *Route) { r.DownloadGrantTTL = MaxDownloadGrantTTL + time.Second })), "not between 0 and 24h0m0s"},
		"a negative life":                                     {bound("probe-reg-grant-d", blob(func(r *Route) { r.DownloadGrantTTL = -time.Second })), "not between 0"},
		"a route outside v2/":                                 {bound("probe-reg-grant-e", route("manifest.get", http.MethodGet, "/v2/{name}/manifests/{reference}", "v2/a/manifests/r"), blob(func(r *Route) { r.Template, r.Examples = "/{name}/blobs/{digest}", []string{"a/blobs/d"} })), "no registry token reaches it"},
		"a format that serves no /v2/":                        {unbound, "no registry token reaches it"},
		"the registry root's format":                          {fake{d: root, routes: []Route{blob(func(r *Route) { r.Template, r.Examples = "/{name}/blobs/{digest}", []string{"a/blobs/d"} })}}, "registry root"},
	} {
		if err := Validate(c.f); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Validate = %v, want it to say %q", name, err, c.want)
		}
	}
}

// TestR_ARCH_010_RegisterChecksTheDataPort: a data port is an interface type.
func TestR_ARCH_010_RegisterChecksTheDataPort(t *testing.T) {
	d := valid("probe-port")
	d.DataPort = reflect.TypeFor[int]()
	mustPanic(t, fake{d: d}, "no interface")
}

// TestR_REPO_003_RegisterFillsTheCatalog: the facts a format declares are the
// facts the repository model and the decision point read, with nothing copied by
// hand in between (Q-ARCH-188).
func TestR_REPO_003_RegisterFillsTheCatalog(t *testing.T) {
	d := valid("probe-cat")
	d.PackageNames, d.PatternSubject, d.Names, d.VersionFetch = true, SubjectName, identity{}, FetchLeadFile
	registerForTest(t, fake{d: d, expo: stubExposure{dim: ExposureDimensions{Packages: true, Versions: true}}, view: preView{}})
	e, ok := catalog.Default().Lookup("probe-cat")
	if !ok {
		t.Fatal("Register did not fill catalog.Default")
	}
	if e.ID != "probe-cat" || !e.Supports(Local) || e.Supports(Remote) || e.PatternSubject != catalog.SubjectName ||
		e.Names == nil || !e.Exposure.Exposable || !e.Exposure.Packages || !e.Exposure.Versions || e.Exposure.Tags || e.Exposure.Versioning == nil {
		t.Fatalf("catalog entry = %+v", e)
	}
}

// TestR_API_029_TheRulesAskTheViewAdapterWhichVersionIsAPrerelease: the catalog's versioning takes the range syntax from the exposure
// adapter and the pre-release from the view adapter, the one place a format says it (Q-API-433): a string the view adapter does not rank
// is no version, and a format whose rules narrow versions without a view adapter does not register.
func TestR_API_029_TheRulesAskTheViewAdapterWhichVersionIsAPrerelease(t *testing.T) {
	d := valid("probe-pre")
	d.PackageNames, d.PatternSubject, d.Names, d.VersionFetch = true, SubjectName, identity{}, FetchLeadFile
	v := CatalogEntry(fake{d: d, expo: stubExposure{dim: ExposureDimensions{Packages: true, Versions: true}}, view: preView{}}).Exposure.Versioning
	for version, want := range map[string][2]bool{"1.0-rc": {true, true}, "1.0": {false, true}, "junk": {false, false}} {
		if pre, ok := v.Prerelease(version); pre != want[0] || ok != want[1] {
			t.Errorf("Prerelease(%q) = %v, %v, want %v", version, pre, ok, want)
		}
	}
	if err := v.ValidateRange("x"); err == nil {
		t.Error("ValidateRange is not the exposure adapter's")
	}
	err := Validate(fake{d: d, expo: stubExposure{dim: ExposureDimensions{Packages: true, Versions: true}}})
	if err == nil || !strings.Contains(err.Error(), "no view adapter") {
		t.Fatalf("a format whose rules narrow versions without a view adapter: %v", err)
	}
}

// preView ranks every string but "junk" and calls a version ending in "-rc" a pre-release.
type preView struct{ ViewAdapter }

func (preView) SortKey(v string) []byte  { return versionkey.Of(nil, v != "junk", v) }
func (preView) Prerelease(v string) bool { return strings.HasSuffix(v, "-rc") }

// TestR_EP_018_TheAdapterIsTheSourceOfTheExposureFacts: a format without an
// adapter is not exposable, and an adapter narrowing by package needs package
// names (fail closed).
func TestR_EP_018_TheAdapterIsTheSourceOfTheExposureFacts(t *testing.T) {
	if e := CatalogEntry(fake{d: valid("probe-none")}); e.Exposure.Exposable {
		t.Fatal("a format without an adapter is exposable")
	}
	paths := CatalogEntry(fake{d: valid("probe-paths"), expo: stubExposure{}})
	if !paths.Exposure.Exposable || paths.Exposure.Packages || paths.Exposure.Versioning != nil {
		t.Fatalf("paths-only exposure = %+v", paths.Exposure)
	}
	mustPanic(t, fake{d: valid("probe-nonames"), expo: stubExposure{dim: ExposureDimensions{Packages: true}}}, "no package names")
}

// TestR_EP_012_AClassExposedWholeIsOneTheFormatSupportsWithAReason: the classes a format's endpoints expose whole reach the catalog as
// the format declares them, and Register (checkWhole) refuses a class the format does not support and one without a reason (Q-EP-115).
func TestR_EP_012_AClassExposedWholeIsOneTheFormatSupportsWithAReason(t *testing.T) {
	d := valid("probe-whole")
	d.Classes = []Class{Local, Remote}
	whole := map[Class]string{Remote: "its metadata are signed by its upstream's key"}
	if e := CatalogEntry(fake{d: d, expo: stubExposure{dim: ExposureDimensions{Whole: whole}}}); e.Exposure.Whole[Remote] != whole[Remote] || len(e.Exposure.Whole) != 1 {
		t.Fatalf("the catalog's classes exposed whole = %v", e.Exposure.Whole)
	}
	for name, c := range map[string]struct {
		whole map[Class]string
		want  string
	}{
		"a class the format does not support": {map[Class]string{Virtual: "why"}, `exposes the class "virtual" whole and does not support it`},
		"no reason":                           {map[Class]string{Remote: " "}, `exposes the class "remote" whole and gives no reason`},
	} {
		if err := checkWhole(d.ID, d, c.whole); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: checkWhole = %v, want it to say %q", name, err, c.want)
		}
	}
}

type stubExposure struct {
	dim ExposureDimensions
}

func (stubExposure) ValidateRange(string) error       { return errors.New("no") }
func (stubExposure) InRange(string, string) bool      { return false }
func (s stubExposure) Dimensions() ExposureDimensions { return s.dim }

func catalogClass(catalog.Class) catalog.Class                     { return Local }
func catalogKind(catalog.RequestKind) catalog.RequestKind          { return KindWrite }
func catalogSubject(catalog.PatternSubject) catalog.PatternSubject { return SubjectName }

// TestR_REPO_003_TheAliasesAreTheCatalogTypes: a value of the contract's name is
// a value of the catalog's type, with the catalog's spelling.
func TestR_REPO_003_TheAliasesAreTheCatalogTypes(t *testing.T) {
	if c, k, s := catalogClass(Local), catalogKind(KindWrite), catalogSubject(SubjectName); string(c) != "local" || string(k) != "write" || string(s) != "name" {
		t.Fatal("the spelling of a class, a kind or a subject changed")
	}
}

// TestR_ARCH_008_RouteKindsMapToRequestKinds: the kind of a route fixes the
// request kind of its coarse check (R-REPO-003).
func TestR_ARCH_008_RouteKindsMapToRequestKinds(t *testing.T) {
	want := map[RouteKind]RequestKind{
		Download: KindArtifact, Metadata: KindMetadata, Computed: KindMetadata,
		Upload: KindWrite, Delete: KindWrite, Admin: KindWrite, Volatile: KindSearch,
	}
	for k, w := range want {
		if got := k.RequestKind(); got != w {
			t.Errorf("%s -> %s, want %s", k, got, w)
		}
	}
	for _, k := range []RouteKind{Download, Metadata, Computed} {
		if !k.ServesContent() {
			t.Errorf("%s serves content", k)
		}
	}
	for _, k := range []RouteKind{Upload, Delete, Admin, Volatile} {
		if k.ServesContent() {
			t.Errorf("%s serves no content", k)
		}
	}
	// Volatile is wrapped too (Q-ARCH-258): a search returns package-derived bytes.
	for k, want := range map[RouteKind]bool{
		Download: true, Metadata: true, Computed: true, Volatile: true, Upload: false, Delete: false, Admin: false,
	} {
		if got := k.WrapsContent(); got != want {
			t.Errorf("%s.WrapsContent() = %v, want %v", k, got, want)
		}
	}
}

func TestR_ARCH_005_MatchRoutes(t *testing.T) {
	routes := []Route{
		route("pkg.get", http.MethodGet, "/{package}", "left-pad"),
		route("pkg.put", http.MethodPut, "/{package}", "left-pad"),
		route("tarball.get", http.MethodGet, "/{package}/-/{file}", "left-pad/-/left-pad-1.0.0.tgz"),
		route("rest.get", http.MethodGet, "/x/{rest...}", "x/a/b"),
	}
	t.Run("a route and its params", func(t *testing.T) {
		r, p, err := MatchRoutes(routes, http.MethodGet, "left-pad/-/left-pad-1.0.0.tgz")
		if err != nil || r.Name != "tarball.get" || p.Get("package") != "left-pad" || p.Get("file") != "left-pad-1.0.0.tgz" {
			t.Fatalf("got %v %v %v", r, p, err)
		}
	})
	t.Run("an encoded slash stays inside its value", func(t *testing.T) {
		r, p, err := MatchRoutes(routes, http.MethodGet, "@scope%2fname")
		if err != nil || r.Name != "pkg.get" || p.Get("package") != "@scope/name" {
			t.Fatalf("got %v %v %v", r, p, err)
		}
	})
	t.Run("the tail takes the rest", func(t *testing.T) {
		_, p, err := MatchRoutes(routes, http.MethodGet, "x/a/b%2Fc")
		if err != nil || p.Get("rest") != "a/b/c" {
			t.Fatalf("got %v %v", p, err)
		}
	})
	t.Run("HEAD takes the GET route", func(t *testing.T) {
		if r, _, err := MatchRoutes(routes, http.MethodHead, "left-pad"); err != nil || r.Name != "pkg.get" {
			t.Fatalf("got %v %v", r, err)
		}
	})
	t.Run("a wrong method is 405 with Allow", func(t *testing.T) {
		_, _, err := MatchRoutes(routes, http.MethodDelete, "left-pad")
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.MethodNotAllowed || strings.Join(e.Allow, ",") != "GET,HEAD,PUT" {
			t.Fatalf("err = %v, allow = %v", err, e)
		}
	})
	t.Run("an unknown path is 404", func(t *testing.T) {
		if _, _, err := MatchRoutes(routes, http.MethodGet, "a/b/c/d"); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-ARCH-010 traversal never reaches a matcher", func(t *testing.T) {
		for _, p := range []string{"..", "%2e%2e", "a/../b", "%2E%2e%2f", "a%00b", "a%01", "a//b", "a%5cb", strings.Repeat("a/", repository.MaxPathBytes/2) + "b"} {
			if r, _, err := MatchRoutes(routes, http.MethodGet, p); err == nil || r != nil {
				t.Errorf("%q matched route %v", p, r)
			}
		}
	})
}

func TestBaseWriteErrorIsProblemJSON(t *testing.T) {
	// Base.WriteError is the default shape; the dispatcher test covers a format's own.
	var b Base
	if !reflect.DeepEqual(b.IngestOptions(nil), IngestOptions{}) || b.Remote() != nil || b.Virtual() != nil || b.Exposure() != nil || b.SetupTemplates() != nil {
		t.Fatal("Base is not neutral")
	}
}

type noView struct{ ViewAdapter }

// TestR_API_029_ViewAdapterNeedsPackageNames: a format with a package view must have
// package names, the one fact the view's identity (format and name) rests on.
func TestR_API_029_ViewAdapterNeedsPackageNames(t *testing.T) {
	d := valid("viewer")
	if err := Validate(fake{d: d, view: noView{}}); err == nil || !strings.Contains(err.Error(), "package view and no package names") {
		t.Fatalf("%v", err)
	}
	d.PackageNames = true
	d.Names = identity{}
	d.VersionFetch = FetchLeadFile
	if err := Validate(fake{d: d, view: noView{}}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(fake{d: valid("plain")}); err != nil {
		t.Fatalf("a format without a view: %v", err)
	}
	if (Base{}).View() != nil {
		t.Fatal("Base has a view")
	}
}

// TestR_API_079_AFormatWithAPackageViewDeclaresWhatAFetchOfAVersionIs: the screens count a version's downloads by the rule its
// format declares, so a format with a package view and no rule, or a rule the contract does not know, does not register (ADR-205).
func TestR_API_079_AFormatWithAPackageViewDeclaresWhatAFetchOfAVersionIs(t *testing.T) {
	d := valid("fetcher")
	d.PackageNames, d.Names = true, identity{}
	for _, bad := range []VersionFetch{FetchUndeclared, FetchLeadName + 1} {
		d.VersionFetch = bad
		if err := Validate(fake{d: d, view: noView{}}); err == nil || !strings.Contains(err.Error(), "declares no VersionFetch") {
			t.Errorf("VersionFetch %d: %v", bad, err)
		}
	}
	for _, ok := range []VersionFetch{FetchLeadFile, FetchAnyFile, FetchDocument, FetchLeadName} {
		d.VersionFetch = ok
		if err := Validate(fake{d: d, view: noView{}}); err != nil {
			t.Errorf("VersionFetch %s: %v", ok, err)
		}
	}
	// A format without package screens has no versions to count and declares nothing (generic).
	if err := Validate(fake{d: valid("noscreens")}); err != nil {
		t.Fatalf("a format without a view: %v", err)
	}
}

// registerRoot registers a probe format that is the registry root, of which a process has one.
func registerRoot(t *testing.T) {
	t.Helper()
	d := valid("probe-rootok")
	d.RegistryRoot, d.ProtocolBasePath = true, "/v2/{project}/{key}/"
	registerForTest(t, fake{d: d, routes: []Route{route("a.get", http.MethodGet, "/a", "a")}})
}

// TestR_ARCH_010_RegisterChecksTheRegistryRootBasePath: the format that declares the registry root has its routes below
// /v2/{project}/{key}/ and no other, and a format that does not keeps /api/<id>/ (Q-OCI-4).
func TestR_ARCH_010_RegisterChecksTheRegistryRootBasePath(t *testing.T) {
	r := route("a.get", http.MethodGet, "/a", "a")
	root := func(id, base string) fake {
		d := valid(id)
		d.RegistryRoot, d.ProtocolBasePath = true, base
		return fake{d: d, routes: []Route{r}}
	}
	mustPanic(t, root("probe-rootbad", "/api/probe-rootbad/{project}/{key}/"), "not \"/v2/{project}/{key}/\"")
	registerRoot(t)
	if e, ok := catalog.Default().Lookup("probe-rootok"); !ok || !e.RegistryRoot {
		t.Fatalf("entry = %+v, %v", e, ok)
	}
	// A format with routes that does not declare the root cannot take the registry's base path.
	d := valid("probe-v2")
	d.ProtocolBasePath = "/v2/{project}/{key}/"
	mustPanic(t, fake{d: d, routes: []Route{r}}, "protocol base path")
	// Only one format is the root of a host.
	mustPanic(t, root("probe-rootok2", "/v2/{project}/{key}/"), "registry root")
}

// TestRefusalRegistryRendersTheBasePathOfTheFormat: a refusal links to the repository the client addressed with the
// format's own base path, an /api/<id>/ one or the registry root's.
func TestRefusalRegistryRendersTheBasePathOfTheFormat(t *testing.T) {
	registerRoot(t)
	d := valid("probe-refapi")
	d.ProtocolBasePath = "/api/probe-refapi/{project}/{key}/"
	registerForTest(t, fake{d: d})
	name := qr("docker-local")
	for _, tc := range []struct {
		r    Refusal
		want string
	}{
		{Refusal{Format: "probe-refapi", Name: name, BaseURL: "https://t.example"}, "https://t.example/api/probe-refapi/it/docker-local/"},
		{Refusal{Format: "probe-rootok", Name: name, BaseURL: "https://t.example"}, "https://t.example/v2/it/docker-local/"},
		{Refusal{Format: "probe-rootok", Name: qr("docker-hub"), CacheView: true, BaseURL: "https://t.example"}, "https://t.example/v2/it/docker-hub~cache/"},
	} {
		if got := tc.r.Registry(); got != tc.want {
			t.Errorf("Registry() = %q, want %q", got, tc.want)
		}
	}
}

// authRemote has the handshake and the revalidation of the optional interfaces added for container registries.
type authRemote struct{ stubRemote }

func (authRemote) TokenRequest(context.Context, RemoteContext, *http.Request, Path, int, http.Header) (*http.Request, string, bool, error) {
	return nil, "k", false, nil
}

func (authRemote) ReadToken(context.Context, RemoteContext, int, []byte) (string, time.Duration, error) {
	return "Bearer t", time.Minute, nil
}

func (authRemote) RevalidationRequest(context.Context, RemoteContext, Path, string, RemoteDocument, *http.Request) (*http.Request, bool, error) {
	return nil, false, nil
}

func (authRemote) Unchanged(Path, RemoteDocument, *http.Response) bool { return true }

// stoodRemote implements the reading of a stood 401 with or without a handshake.
type stoodRemote struct{ stubRemote }

func (stoodRemote) StoodMissing(Path, http.Header) bool { return true }

type stoodAuthRemote struct{ authRemote }

func (stoodAuthRemote) StoodMissing(Path, http.Header) bool { return true }

// TestR_ARCH_008_RegisterReadsTheStoodChallengeAndRefusesItWithoutAHandshake: StoodChallengeReader is an optional interface found once at
// Register (Q-OCI-127), and an adapter that has it without an Authenticator is refused.
func TestR_ARCH_008_RegisterReadsTheStoodChallengeAndRefusesItWithoutAHandshake(t *testing.T) {
	d := valid("probe-stood")
	d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d.PackageNames, d.Names = true, identity{}
	d.DownloadUnit = DownloadUnitFile
	mustPanic(t, fake{d: d, remote: stoodRemote{}}, "without an Authenticator")
	d2 := valid("probe-stood2")
	d2.Classes, d2.Catalogue, d2.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d2.PackageNames, d2.Names = true, identity{}
	d2.DownloadUnit = DownloadUnitFile
	registerForTest(t, fake{d: d2, remote: stoodAuthRemote{}})
	got := RemoteCapabilities("probe-stood2")
	if got.Stood == nil || got.Auth == nil || !got.Stood.StoodMissing(Path{}, nil) {
		t.Fatalf("capabilities = %+v, want both", got)
	}
	d3 := valid("probe-nostood")
	d3.Classes, d3.Catalogue, d3.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d3.PackageNames, d3.Names = true, identity{}
	d3.DownloadUnit = DownloadUnitFile
	registerForTest(t, fake{d: d3, remote: authRemote{}})
	if c := RemoteCapabilities("probe-nostood"); c.Stood != nil {
		t.Errorf("capabilities = %+v, want no stood reader", c)
	}
}

// TestR_ARCH_008_RegisterReadsTheHandshakeAndTheRevalidation: Authenticator and Revalidator are optional interfaces of the remote
// adapter, found once at Register (ADR-161); an adapter without them has none.
func TestR_ARCH_008_RegisterReadsTheHandshakeAndTheRevalidation(t *testing.T) {
	d := valid("probe-auth")
	d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d.PackageNames, d.Names = true, identity{}
	d.DownloadUnit = DownloadUnitFile
	registerForTest(t, fake{d: d, remote: authRemote{}})
	d2 := valid("probe-noauth")
	d2.Classes, d2.Catalogue, d2.VersionCanon = []Class{Local, Remote}, testCatalogue, anyCanon{}
	d2.PackageNames, d2.Names = true, identity{}
	d2.DownloadUnit = DownloadUnitFile
	registerForTest(t, fake{d: d2, remote: stubRemote{}})
	got := RemoteCapabilities("probe-auth")
	if got.Auth == nil || got.Revalidate == nil {
		t.Fatalf("capabilities = %+v, want both", got)
	}
	if a, ttl, err := got.Auth.ReadToken(context.Background(), RemoteContext{}, 200, nil); err != nil || a != "Bearer t" || ttl != time.Minute {
		t.Errorf("ReadToken = %q, %v, %v", a, ttl, err)
	}
	if !got.Revalidate.Unchanged(Path{}, RemoteDocument{}, nil) {
		t.Error("Unchanged")
	}
	if c := RemoteCapabilities("probe-noauth"); c.Auth != nil || c.Revalidate != nil {
		t.Errorf("capabilities = %+v, want none", c)
	}
}

// TestR_EP_006_ADeclaredBoundPathIsTheTemplateOfAGetRoute: the dispatcher serves a bound path through the format's GET route
// whose template is the path (Q-EP-102), so Validate refuses a declared path without one, and one only a route with wildcards
// would take.
func TestR_EP_006_ADeclaredBoundPathIsTheTemplateOfAGetRoute(t *testing.T) {
	withRoutes := func(id string, routes ...Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		d.BoundPaths = []string{"/.well-known/x.json"}
		return fake{d: d, routes: routes}
	}
	for name, f := range map[string]fake{
		"no route":                  withRoutes("bound-none", route("doc.get", http.MethodGet, "/{name}/doc", "a/doc")),
		"a route with wildcards":    withRoutes("bound-wild", route("any.get", http.MethodGet, "/{a}/{b}", "a/b")),
		"a route of another method": withRoutes("bound-put", Route{Name: "x.put", Method: http.MethodPut, Template: "/.well-known/x.json", Examples: []string{".well-known/x.json"}, Action: ActionDeploy, Kind: Upload, Handler: noop}),
	} {
		if err := Validate(f); err == nil || !strings.Contains(err.Error(), "no GET route whose template is that path") {
			t.Errorf("%s: Validate = %v", name, err)
		}
	}
	if err := Validate(withRoutes("bound-ok", route("x.get", http.MethodGet, "/.well-known/x.json", ".well-known/x.json"))); err != nil {
		t.Fatalf("a GET route whose template is the path: %v", err)
	}
}

// TestR_EP_022_RegisterHoldsBoundRegistryToItsRules: a format that declares BoundRegistry needs a GET route below v2/ of its protocol
// base path, which the dispatcher serves below /v2/ on a host bound to one of its repositories (Q-EP-108); the rule on the registry
// root's format is the catalog's (the test of the same name in internal/formats/catalog).
func TestR_EP_022_RegisterHoldsBoundRegistryToItsRules(t *testing.T) {
	withRoutes := func(id string, routes ...Route) fake {
		d := valid(id)
		d.ProtocolBasePath = "/api/" + id + "/{project}/{key}/"
		d.BoundRegistry = true
		return fake{d: d, routes: routes}
	}
	for name, f := range map[string]fake{
		"a GET route outside v2/": withRoutes("reg-none", route("doc.get", http.MethodGet, "/{name}/doc", "a/doc")),
		"a route below v2/ of another method": withRoutes("reg-put", Route{
			Name: "x.put", Method: http.MethodPut, Template: "/v2/{name}/x", Examples: []string{"v2/a/x"}, Action: ActionDeploy, Kind: Upload, Handler: noop,
		}),
	} {
		if err := Validate(f); err == nil || !strings.Contains(err.Error(), "no GET route below v2/") {
			t.Errorf("%s: Validate = %v", name, err)
		}
	}
	if err := Validate(withRoutes("reg-ok", route("x.get", http.MethodGet, "/v2/{name}/x", "v2/a/x"))); err != nil {
		t.Fatalf("a GET route below v2/: %v", err)
	}
}

// TestR_STOR_020_AFormatsFileKeysLieBelowItsNamespace: the keys a format declares as describing one file of a version and not the
// version (FileProperties, Q-UI-2065) are keys below its property namespace; one outside it, the namespace itself or a declaration without
// a namespace is refused, and the catalog entry carries what the descriptor declares. Microseconds, no data.
func TestR_STOR_020_AFormatsFileKeysLieBelowItsNamespace(t *testing.T) {
	for name, c := range map[string]struct{ prefix, key string }{
		"outside":      {"probe.", "other.os"},
		"no namespace": {"", "probe.os"},
		"the prefix":   {"probe.", "probe."},
	} {
		d := valid("file-keys")
		d.PropertyPrefix, d.FileProperties = c.prefix, []string{c.key}
		if err := Validate(fake{d: d}); err == nil || !strings.Contains(err.Error(), "is no key below") {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := valid("file-keys-ok")
	d.PropertyPrefix, d.FileProperties = "probe.", []string{"probe.os", "probe.arch"}
	if err := Validate(fake{d: d}); err != nil {
		t.Fatal(err)
	}
	if got := CatalogEntry(fake{d: d}).FileProperties; !slices.Equal(got, []string{"probe.os", "probe.arch"}) {
		t.Fatalf("catalog entry: %v", got)
	}
}
