package deb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

const copyActor = "11111111-1111-1111-1111-111111111111"

// copyHosts are a source and a target repository on one twin of the data port, as two local Debian repositories of an installation.
func copyHosts() (src, dst *formattest.Host, tw *twinStore) {
	tw = newTwin()
	port := twinPort{twinStore: tw}
	src = formattest.NewHost(New(), formattest.HostOptions{Data: port, Resolver: noShadow{}, Class: formats.Local})
	dst = formattest.NewHost(New(), formattest.HostOptions{Data: port, Resolver: noShadow{}, Class: formats.Local, RepoKey: "deb-release", RepoID: 2, FirstID: 1 << 20})
	return src, dst, tw
}

// uploadArch stores the generated package hello of the version and architecture in the suites and components through the upload route.
func uploadArch(t *testing.T, h *formattest.Host, version, arch string, dists, comps []string) []byte {
	t.Helper()
	d, err := debgen.Build(debgen.Hello("hello", version, arch))
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{"distribution": dists, "component": comps}
	r, err := h.Serve(context.Background(), http.MethodPut, "upload/hello_"+version+"_"+arch+".deb", bytes.NewReader(d.Bytes), false,
		func(r *http.Request) { r.URL.RawQuery = q.Encode() })
	if err == nil && r.Code != http.StatusCreated && r.Code != http.StatusOK {
		err = fmt.Errorf("status %d: %s", r.Code, r.Body.String())
	}
	if err != nil {
		t.Fatalf("upload hello %s %s: %v", version, arch, err)
	}
	return d.Bytes
}

// copyDeb copies the version of hello from src into dst as the platform does: the closure linked into dst on the same bytes (a target
// path that holds those bytes already is unchanged), then OnItemsCopied in dst's transaction on the caller's request. edit changes the
// event before the copier sees it.
func copyDeb(t *testing.T, src, dst *formattest.Host, tw *twinStore, version string, edit func(*formats.CopyEvent)) error {
	t.Helper()
	ctx := t.Context()
	f := src.Format().(*Format)
	closure, err := f.VersionClosure(ctx, src, src.Ref(), formats.CopyVersion{Package: "hello", Version: version, TargetPackage: "hello", TargetVersion: version})
	if err != nil {
		t.Fatal(err)
	}
	sp, sv, ok := src.VersionRows("hello", version)
	if !ok {
		t.Fatalf("the source holds no version %s", version)
	}
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: "hello", Version: version, TargetPackage: "hello", TargetVersion: version,
		SourceVersion: sv, SourcePackage: sp, Actor: copyActor, Data: twinPort{twinStore: tw},
	}
	held := dst.LiveItems("")
	for _, c := range closure {
		it, _, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: c.Source})
		if err != nil {
			t.Fatal(err)
		}
		body := readItem(t, src, it)
		sum := sha256.Sum256(body)
		ci := formats.CopiedItem{Source: it.Ref, Version: sv.ID, SHA256: sum[:], Size: int64(len(body))}
		if have, ok := held[c.Target]; ok && have == sum {
			cur, _, _ := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: c.Target})
			ci.Target, ci.Unchanged = cur.Ref, true
		} else {
			ci.Target = dst.PutItem(c.Target, MediaType, body)
		}
		ev.Items = append(ev.Items, ci)
	}
	if edit != nil {
		edit(&ev)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPut, "upload/hello.deb", nil)
	if err != nil {
		t.Fatal(err)
	}
	return dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return f.OnItemsCopied(ctx, tx, ev)
	})
}

func readItem(t *testing.T, h *formattest.Host, it formats.Item) []byte {
	t.Helper()
	rc, err := h.Items().Open(t.Context(), it)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func coordsOf(t *testing.T, tw *twinStore, repo int64, path string) []string {
	t.Helper()
	b, ok, err := tw.Binary(context.Background(), repo, path)
	if err != nil || !ok {
		t.Fatalf("no row of %s in repository %d: %v", path, repo, err)
	}
	return coordTexts(b.Coordinates)
}

// coordTexts writes coordinates as "<suite>/<component>", sorted.
func coordTexts(cs []rows.Coordinate) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Suite+"/"+c.Component)
	}
	slices.Sort(out)
	return out
}

// TestR_DEB_006_ACopyStoresAVersionsFilesWithTheSourcesCoordinates: a version of two architectures copied into an empty repository
// keeps each file's architecture and coordinates, a distribution and a component the target did not have included; the target's version
// leads with the copy of the source's lead, the suites of the target are raised (the index build), package.published names the source
// and the auto claim's outcome once. The same copy again changes nothing, and a file the target holds with the same bytes gains the
// source's coordinates. Milliseconds, the in-memory host, two generated packages of about a kilobyte.
func TestR_DEB_006_ACopyStoresAVersionsFilesWithTheSourcesCoordinates(t *testing.T) {
	src, dst, tw := copyHosts()
	uploadArch(t, src, "1.0-1", "amd64", []string{"stable", "testing"}, []string{"main"})
	uploadArch(t, src, "1.0-1", "amd64", []string{"bookworm"}, []string{"contrib"})
	uploadArch(t, src, "1.0-1", "arm64", []string{"stable"}, []string{"main"})
	amd, arm := "pool/h/hello/hello_1.0-1_amd64.deb", "pool/h/hello/hello_1.0-1_arm64.deb"

	if err := copyDeb(t, src, dst, tw, "1.0-1", nil); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if got, want := coordsOf(t, tw, 2, amd), []string{"bookworm/contrib", "stable/main", "testing/main"}; !slices.Equal(got, want) {
		t.Errorf("the target lists the amd64 file in %v, want the source's %v", got, want)
	}
	if got := coordsOf(t, tw, 2, arm); !slices.Equal(got, []string{"stable/main"}) {
		t.Errorf("the target lists the arm64 file in %v, want stable/main", got)
	}
	versions := dst.StoredVersions()
	if len(versions) != 1 || versions[0].Version != "1.0-1" || versions[0].LeadPath != amd {
		t.Errorf("the target's versions %+v, want 1.0-1 led by the amd64 file", versions)
	}
	tw.mu.Lock()
	seqs := map[string]int64{"bookworm": tw.seqs[key(2, "bookworm")], "stable": tw.seqs[key(2, "stable")], "testing": tw.seqs[key(2, "testing")]}
	published := slices.Clone(tw.Published)
	tw.mu.Unlock()
	for s, n := range seqs {
		if n == 0 {
			t.Errorf("the copy raised no change_seq of the target's suite %s: its index is not rebuilt", s)
		}
	}
	var copied []rows.Published
	for _, p := range published {
		if p.CopiedFrom != "" {
			copied = append(copied, p)
		}
	}
	if len(copied) != 2 || copied[0].Path != amd || copied[0].Claim == "" || copied[1].Claim != "" || copied[0].CopiedFrom != src.Ref().Name.String() {
		t.Errorf("package.published of the copy %+v, want two files from %s, the auto claim's outcome with the first", copied, src.Ref().Name)
	}
	if dst.RevSeq("hello") < 1 {
		t.Error("the copy raised no revision of the target's package")
	}

	// The same copy again: every file unchanged, nothing recorded.
	if err := copyDeb(t, src, dst, tw, "1.0-1", nil); err != nil {
		t.Fatalf("the copy again: %v", err)
	}
	tw.mu.Lock()
	again := len(tw.Published)
	tw.mu.Unlock()
	if again != len(published) {
		t.Errorf("the copy again recorded %d more package.published", again-len(published))
	}

	// A file the target holds with the same bytes in another suite gains the source's coordinates (Q-DEB-4).
	src2, dst2, tw2 := copyHosts()
	uploadArch(t, src2, "1.0-1", "amd64", []string{"stable"}, []string{"main"})
	uploadArch(t, dst2, "1.0-1", "amd64", []string{"release"}, []string{"main"})
	if err := copyDeb(t, src2, dst2, tw2, "1.0-1", nil); err != nil {
		t.Fatalf("copy onto the same bytes: %v", err)
	}
	if got := coordsOf(t, tw2, 2, amd); !slices.Equal(got, []string{"release/main", "stable/main"}) {
		t.Errorf("the target's file is listed in %v, want its own and the source's coordinates", got)
	}
	// The entry of the change names every coordinate the file has now: what a restore sets (R-DEB-032, Q-DEB-302).
	if len(tw2.Changed) != 1 || tw2.Changed[0].RepoID != 2 || tw2.Changed[0].Path != amd || !slices.Equal(coordTexts(tw2.Changed[0].Coordinates), []string{"release/main", "stable/main"}) {
		t.Errorf("the copy recorded the coordinates %+v, want the target's file with both", tw2.Changed)
	}
}

// TestR_DEB_006_ACopyIsRefusedWhatAnUploadOfItsBytesIsRefused: other bytes of the same package, version and architecture, the target's
// file in the trash can, another version's file at the path, and a file the source lists in
// no distribution each refuse the copy with the upload's code; a remote's file without its row refuses it with not_described_yet and
// queues its description again, which no other refusal does. Milliseconds, the in-memory host, generated packages of about a kilobyte.
func TestR_DEB_006_ACopyIsRefusedWhatAnUploadOfItsBytesIsRefused(t *testing.T) {
	const amd = "pool/h/hello/hello_1.0-1_amd64.deb"
	cases := []struct {
		name   string
		setup  func(t *testing.T, src, dst *formattest.Host, tw *twinStore)
		edit   func(*formats.CopyEvent)
		code   string
		queued []string
	}{
		{
			name: "other bytes in the target",
			setup: func(t *testing.T, _, dst *formattest.Host, tw *twinStore) {
				uploadArch(t, dst, "1.0-1", "amd64", []string{"stable"}, []string{"main"})
				tw.mu.Lock()
				defer tw.mu.Unlock()
				for _, b := range tw.binaries {
					if b.RepoID == 2 {
						b.SHA256[0] ^= 0xff
					}
				}
			},
			code: errs.CodeDebVersionExists,
		},
		{
			name: "the target's file in the trash can",
			setup: func(t *testing.T, _, dst *formattest.Host, _ *twinStore) {
				uploadArch(t, dst, "1.0-1", "amd64", []string{"stable"}, []string{"main"})
				if err := dst.Remove(context.Background(), nil, "trash", amd); err != nil {
					t.Fatal(err)
				}
			},
			code: errs.CodeDebVersionExists,
		},
		{
			name: "another version's file at the path",
			edit: func(ev *formats.CopyEvent) { ev.Items[0].Replaced = bytes.Repeat([]byte{1}, 32) },
			code: errs.CodeDebFilenameConflict,
		},
		{
			name: "a file the source lists in no distribution",
			setup: func(_ *testing.T, _, _ *formattest.Host, tw *twinStore) {
				tw.mu.Lock()
				defer tw.mu.Unlock()
				for _, b := range tw.binaries {
					b.Coordinates = nil
				}
			},
			code: errs.CodeDebDistributionRequired,
		},
		{
			// A remote's file whose row the describe job has not written: the refusal queues the job again (Q-NPM-132) and says the copy
			// passes in a moment (Q-NPM-133).
			name:   "a remote's file without its row",
			edit:   func(ev *formats.CopyEvent) { ev.Source.ID, ev.Source.Class = 9, formats.Remote },
			code:   errs.CodeNotDescribedYet,
			queued: []string{"!9/hello"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src, dst, tw := copyHosts()
			uploadArch(t, src, "1.0-1", "amd64", []string{"stable"}, []string{"main"})
			if c.setup != nil {
				c.setup(t, src, dst, tw)
			}
			err := copyDeb(t, src, dst, tw, "1.0-1", c.edit)
			if e, ok := errs.As(err); !ok || e.Code != c.code {
				t.Fatalf("the copy answers %v, want %s", err, c.code)
			}
			if !slices.Equal(tw.Describes, c.queued) {
				t.Errorf("the copy queued the descriptions %q, want %q", tw.Describes, c.queued)
			}
		})
	}
}

// closurePorts serves a fixed list of a version's files as the data port's CopyFiles reads them.
type closurePorts struct {
	files  []rows.CopyFile
	queued *[]string
}

func (p closurePorts) FormatData(formats.ID) any { return closureStore{p: p} }

type closureStore struct {
	restStore
	p closurePorts
}

func (s closureStore) CopyFiles(context.Context, int64, string, string) ([]rows.CopyFile, error) {
	return s.p.files, nil
}

// QueueDescribeAgain records the package a refused closure queued the description of.
func (s closureStore) QueueDescribeAgain(_ context.Context, repoID int64, pkg string) error {
	*s.p.queued = append(*s.p.queued, fmt.Sprintf("%d/%s", repoID, pkg))
	return nil
}

// TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths: the closure of a remote's version puts each file the describe job read
// at the pool path an upload of its bytes gets, refuses one it has not read yet with not_described_yet and queues the job again outside a
// transaction, so that "in a moment" holds also after a job that ended after its attempts (Q-NPM-132, Q-NPM-133), keeps a local
// repository's paths and refuses its file without a row with conflict, without a promise, and refuses a rename and a version the
// repository does not hold. Milliseconds, no bytes.
func TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths(t *testing.T) {
	f := New()
	ctx := t.Context()
	v := formats.CopyVersion{Package: "libxml2-utils", Version: "2.9.14+dfsg-1.3", TargetPackage: "libxml2-utils", TargetVersion: "2.9.14+dfsg-1.3"}
	var queued []string
	ports := closurePorts{queued: &queued, files: []rows.CopyFile{
		{Path: "pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_amd64.deb", Described: true, Package: "libxml2-utils", Version: "2.9.14+dfsg-1.3", Architecture: "amd64", Source: "libxml2"},
		{Path: "pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_arm64.deb"},
	}}
	got, err := f.VersionClosure(ctx, ports, formats.RepoRef{ID: 3, Class: formats.Remote}, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Target != "pool/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_amd64.deb" || got[0].Refusal != nil {
		t.Errorf("the closure's first item %+v, want the canonical pool path", got)
	}
	const later = "pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_arm64.deb is not described in the source yet: the remote reads its " +
		"control data from the cached file in the background. Copy the version again in a moment."
	if e, ok := errs.As(got[1].Refusal); !ok || e.Kind != errs.Conflict || e.Code != errs.CodeNotDescribedYet || e.Detail != later {
		t.Errorf("a file the describe job has not read: refusal %v, want 409 not_described_yet %q", got[1].Refusal, later)
	}
	if !slices.Equal(queued, []string{"3/libxml2-utils"}) {
		t.Errorf("the refusal queued %q, want the package's description", queued)
	}
	queued = nil
	// Two cached files of one architecture have one place in the target: the same bytes are copied once, other bytes are refused.
	twice := closurePorts{queued: &queued, files: []rows.CopyFile{ports.files[0], ports.files[0], ports.files[0]}}
	twice.files[1].Path, twice.files[2].Path, twice.files[2].SHA256 = "pool/testing/a.deb", "pool/testing/b.deb", [32]byte{1}
	if got, err := f.VersionClosure(ctx, twice, formats.RepoRef{ID: 3, Class: formats.Remote}, v); err != nil || len(got) != 2 || got[0].Refusal != nil || got[1].Source != "pool/testing/b.deb" {
		t.Errorf("the closure of three files of one architecture: %+v (%v), want the first and the refusal of the other bytes", got, err)
	} else if e, ok := errs.As(got[1].Refusal); !ok || e.Code != errs.CodeDebVersionExists || len(queued) != 0 {
		t.Errorf("a second file with other bytes: refusal %v, %q queued, want deb_version_exists and none", got[1].Refusal, queued)
	}
	local, err := f.VersionClosure(ctx, ports, formats.RepoRef{ID: 3, Class: formats.Local}, v)
	if err != nil || local[0].Target != local[0].Source {
		t.Errorf("a local repository's closure %+v (%v), want its own paths", local, err)
	}
	const never = "pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_arm64.deb is not described in the source; it is not copied."
	if e, ok := errs.As(local[1].Refusal); !ok || e.Code != errs.CodeConflict || e.Detail != never || len(queued) != 0 {
		t.Errorf("a local file without its row: refusal %v and queued %q, want conflict %q and nothing", local[1].Refusal, queued, never)
	}
	renamed := v
	renamed.TargetVersion = "2.9.15"
	if _, err := f.VersionClosure(ctx, ports, formats.RepoRef{ID: 3}, renamed); codeOf(err) != errs.CodeRenameNotSupported {
		t.Errorf("a rename: %v, want rename_not_supported", err)
	}
	if _, err := f.VersionClosure(ctx, closurePorts{}, formats.RepoRef{ID: 3}, v); codeOf(err) != errs.CodeNotFound {
		t.Errorf("a version the repository does not hold: %v, want not_found", err)
	}
}

// TestR_DEB_013_AMoveTakesTheFileOutOfTheSourceAndIsRecorded: the source's removal of a moved package file deletes its row, takes its
// version with it, raises its suites and writes deb.package.deleted (Q-DEB-159). Milliseconds, the in-memory host, one generated package of about a kilobyte.
func TestR_DEB_013_AMoveTakesTheFileOutOfTheSourceAndIsRecorded(t *testing.T) {
	src, _, tw := copyHosts()
	uploadArch(t, src, "1.0-1", "amd64", []string{"stable"}, []string{"main"})
	const amd = "pool/h/hello/hello_1.0-1_amd64.deb"
	tw.mu.Lock()
	before := tw.seqs[key(1, "stable")]
	tw.mu.Unlock()
	if err := src.Remove(t.Context(), nil, "move", amd); err != nil {
		t.Fatal(err)
	}
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if !slices.Contains(tw.Events, "deb.package.deleted "+amd) {
		t.Errorf("the move recorded %v, want deb.package.deleted of the file", tw.Events)
	}
	for _, b := range tw.binaries {
		if b.Path == amd {
			t.Error("the moved file's row stays in the source")
		}
	}
	if tw.seqs[key(1, "stable")] <= before {
		t.Error("the move raised no change_seq of the source's suite")
	}
	if len(src.StoredVersions()) != 0 {
		t.Errorf("the source keeps the version %+v", src.StoredVersions())
	}
}
