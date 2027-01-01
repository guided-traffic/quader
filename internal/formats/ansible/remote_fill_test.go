package ansible

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// spooled is an archive in memory, as the fill hook receives it.
type spooled struct{ b []byte }

func (s spooled) Digests() formats.Digests       { return formats.Digests{} }
func (s spooled) Size() int64                    { return int64(len(s.b)) }
func (s spooled) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s.b)), nil }
func (s spooled) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s.b), nil }

func TestR_ANS_018_TheFillHookHoldsAnArchiveToTheIdentityOfItsPath(t *testing.T) {
	a := remoteAdapter{f: New()}
	path := formats.Path{Path: "collections/acme/tools/acme-tools-1.0.0.tar.gz"}
	good := collectiontest.Build(collectiontest.Spec{Namespace: "acme", Name: "tools", Version: "1.0.0"})

	ins, err := a.InspectFill(context.Background(), formats.RemoteContext{}, path, spooled{good})
	if err != nil || ins == nil || ins.Package != "acme.tools" || ins.Version != "1.0.0" || ins.Properties["ansible.namespace"] != "acme" {
		t.Fatalf("%+v %v", ins, err)
	}
	for name, b := range map[string][]byte{
		"another collection": collectiontest.Build(collectiontest.Spec{Namespace: "acme", Name: "other", Version: "1.0.0"}),
		"another namespace":  collectiontest.Build(collectiontest.Spec{Namespace: "evil", Name: "tools", Version: "1.0.0"}),
		"another version":    collectiontest.Build(collectiontest.Spec{Namespace: "acme", Name: "tools", Version: "1.0.1"}),
		"not an archive":     []byte("not a gzip stream"),
		"an empty body":      nil,
	} {
		_, err := a.InspectFill(context.Background(), formats.RemoteContext{}, path, spooled{b})
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.UpstreamFailed {
			t.Errorf("%s: %v, want a 502", name, err)
			continue
		}
		if strings.HasPrefix(name, "another") && !strings.Contains(e.Detail, "identity_mismatch") {
			t.Errorf("%s: detail %q does not name the reason", name, e.Detail)
		}
	}
}

func TestR_ANS_020_ARoleArchiveMustBeAGzipTarArchive(t *testing.T) {
	a := remoteAdapter{f: New()}
	path := formats.Path{Path: "roles/16/1.0.0.tar.gz"}
	tarball := collectiontest.Pack([]collectiontest.Entry{{Name: "role-1.0.0/", Dir: true}, {Name: "role-1.0.0/tasks/main.yml", Body: []byte("---\n")}})

	// A role archive is the version of the role's package (R-ANS-056); nothing of the archive is claimed.
	if ins, err := a.InspectFill(context.Background(), formats.RemoteContext{}, path, spooled{tarball}); err != nil || ins == nil ||
		ins.Package != "role/16" || ins.Version != "1.0.0" {
		t.Errorf("a role archive: %+v %v", ins, err)
	}
	for name, b := range map[string][]byte{"text": []byte("<html>not found</html>"), "empty": nil, "truncated": tarball[:len(tarball)/2]} {
		if _, err := a.InspectFill(context.Background(), formats.RemoteContext{}, path, spooled{b}); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %v, want a 502", name, err)
		}
	}
}

// R-ANS-031, R-UI-299: an upstream's archive that crosses a bound of Quader's is refused in Quader's name and not as an error of the
// upstream, and so is one its reader refuses for what it is; a file that compresses far beyond the archive refuses neither kind.
// Milliseconds, archives up to 90 KB.
func TestR_ANS_031_ABoundAnUpstreamsArchiveCrossesIsQuaders(t *testing.T) {
	noise := make([]byte, 64<<10)
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise)
	zeros := make([]byte, 1<<20)
	spec := func(files map[string]string) collectiontest.Spec {
		return collectiontest.Spec{Namespace: "acme", Name: "tools", Version: "1.0.0", Files: files}
	}
	unlisted := append(collectiontest.Entries(spec(nil)), collectiontest.Entry{Name: "extra.txt", Body: []byte("x")})
	many, err := io.ReadAll(crafted.TarGzEntries(untrusted.DefaultLimits().Entries + 1).Open())
	if err != nil {
		t.Fatal(err)
	}
	role := func(es ...collectiontest.Entry) []byte { return collectiontest.Pack(es) }
	const collectionPath, rolePath = "collections/acme/tools/acme-tools-1.0.0.tar.gz", "roles/16/1.0.0.tar.gz"
	for _, c := range []struct {
		name, path string
		body       []byte
		code       string // "" for an archive that is accepted
		class      remotecuration.FailureClass
		begins     string
	}{
		{
			"a collection of too many entries", collectionPath, many,
			errs.CodeUpstreamItemTooLarge, remotecuration.ClassBound, "Quader refused the upstream's archive of acme.tools 1.0.0: the archive holds more than 10000 entries",
		},
		{
			"a role of too many entries", rolePath, many,
			errs.CodeUpstreamItemTooLarge, remotecuration.ClassBound, "Quader refused the upstream's archive of role/16 1.0.0: the archive holds more than 10000 entries",
		},
		{
			"a collection with a file FILES.json does not list", collectionPath, collectiontest.Pack(unlisted),
			errs.CodeUpstreamFailed, remotecuration.ClassContentRefused, "The upstream served an archive",
		},
		{
			"a role that is no archive", rolePath, []byte("<html>"),
			errs.CodeUpstreamFailed, remotecuration.ClassContentRefused, "The upstream served a role archive",
		},
		{
			"a collection with one file past the ratio", collectionPath,
			collectiontest.Build(spec(map[string]string{"noise.bin": string(noise), "zeros.bin": string(zeros)})), "", "", "",
		},
		{
			"a role with one file past the ratio", rolePath,
			role(collectiontest.Entry{Name: "role/noise.bin", Body: noise}, collectiontest.Entry{Name: "role/zeros.bin", Body: zeros}), "", "", "",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := remoteAdapter{f: New()}.InspectFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: c.path}, spooled{c.body})
			if c.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.UpstreamFailed || e.Code != c.code || !strings.HasPrefix(e.Detail, c.begins) {
				t.Fatalf("%v, want %s with %q", err, c.code, c.begins)
			}
			if f := proxy.Describe(context.Background(), err); f.Class != c.class || f.Side != remotecuration.SideQuader {
				t.Errorf("class %s of side %s, want %s", f.Class, f.Side, c.class)
			}
		})
	}
}
