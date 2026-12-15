package v1

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	gomod "github.com/guided-traffic/quader/internal/formats/go"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GO_018_TheSetupOfAGoRepository: the snippets of the go command as the API renders them (formats/go.md R-GO-018): with the
// variable's reference the ~/.netrc line expands ${QUADER_TOKEN} and only it and curl's configuration hold it; GONOSUMDB names the prefixes of the local
// members' modules, quoted where a shell needs it, and the example (marked as the reader's) only where there are none; without a
// credential no ~/.netrc snippet; a reader who may not deploy no publish. Unit: the templates through renderSnippets, no server;
// milliseconds.
func TestR_GO_018_TheSetupOfAGoRepository(t *testing.T) {
	const registry = "https://quader.example.com/api/go/acme/go-local/"
	render := func(class formats.Class, creds string, mayPublish bool, prefixes ...string) map[string]snippet {
		t.Helper()
		ss, err := renderSnippets(setupInput{
			Templates: formats.SetupTemplatesOf(gomod.New(), class), Client: gomod.ClientGo, Credentials: creds, TokenEnvVar: "QUADER_TOKEN",
			MayPublish: mayPublish,
			Data: formats.SetupData{
				RegistryURL: registry, Repository: "acme/go-local", Project: "acme", Key: "go-local", Endpoint: "default", RequiresAuth: true,
				LocalPrefixes: prefixes,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]snippet{}
		for _, s := range ss {
			out[s.ID] = s
		}
		return out
	}
	got := render(formats.Local, credEnv, true, "git.corp.example/payments", "example.com/team one")
	if want := "touch ~/.netrc && chmod 600 ~/.netrc\nprintf 'machine %s login quader password %s\\n' quader.example.com \"${QUADER_TOKEN}\" >>~/.netrc\n"; got["go.configure.netrc"].Content != want {
		t.Errorf("netrc =\n%s\nwant\n%s", got["go.configure.netrc"].Content, want)
	}
	if want := "go env -w GOPROXY=https://quader.example.com/api/go/acme/go-local\n"; got["go.configure.proxy"].Content != want {
		t.Errorf("proxy = %q, want %q", got["go.configure.proxy"].Content, want)
	}
	// GOSUMDB names the database at the repository, one shell word with its space (formats/go.md Q-GO-43).
	if want := "go env -w GOSUMDB='sum.golang.org https://quader.example.com/api/go/acme/go-local/sumdb/sum.golang.org'\n"; got["go.configure.sumdb"].Content != want {
		t.Errorf("sumdb = %q, want %q", got["go.configure.sumdb"].Content, want)
	}
	nosum := got["go.configure.nosumdb"]
	if want := "go env -w GONOSUMDB=git.corp.example/payments,'example.com/team one'\n"; nosum.Content != want || len(nosum.Marks) != 0 {
		t.Errorf("nosumdb = %q with the marks %v, want %q and none", nosum.Content, nosum.Marks, want)
	}
	if !strings.Contains(got["go.publish.zip"].Content, "user = \"quader:${QUADER_TOKEN}\"") {
		t.Errorf("publish = %q, want curl's user from standard input", got["go.publish.zip"].Content)
	}
	for id, s := range got {
		if id != "go.configure.netrc" && id != "go.publish.zip" && strings.Contains(s.Content, "QUADER_TOKEN") {
			t.Errorf("%s holds the token: %q", id, s.Content)
		}
	}

	example := render(formats.Local, credEnv, true)["go.configure.nosumdb"]
	if example.Content != "go env -w GONOSUMDB=git.example.com/acme\n" || !slices.ContainsFunc(example.Marks, func(m snippetMark) bool { return m.Text == "git.example.com/acme" }) {
		t.Errorf("without prefixes nosumdb = %q with the marks %v, want the example marked", example.Content, example.Marks)
	}

	none := render(formats.Local, credNone, false, "git.example.com/acme")
	if _, ok := none["go.configure.netrc"]; ok {
		t.Errorf("without a credential the setup shows ~/.netrc: %q", none["go.configure.netrc"].Content)
	}
	if _, ok := none["go.publish.zip"]; ok {
		t.Error("a reader who may not deploy is shown the publish")
	}
	remote := render(formats.Remote, credEnv, false)
	if _, ok := remote["go.configure.nosumdb"]; ok {
		t.Error("a remote shows GONOSUMDB")
	}
	if !strings.HasPrefix(remote["go.configure.sumdb"].Content, "go env -w GOSUMDB='sum.golang.org https://quader.example.com/") {
		t.Errorf("a remote's GOSUMDB = %q", remote["go.configure.sumdb"].Content)
	}
	if remote["go.install.remote"].Content != "go get golang.org/x/text\n" {
		t.Errorf("a remote's install = %q", remote["go.install.remote"].Content)
	}
}

// fakePrefixer cuts a name at its first slash.
type fakePrefixer struct{ max int }

func (fakePrefixer) PackagePrefix(name string) string { p, _, _ := strings.Cut(name, "/"); return p }
func (f fakePrefixer) MaxPackagePrefixes() int        { return f.max }

// TestR_GO_018_ThePrefixesOfTheLocalMembers: the prefixes are cut by the format, each once in the names' order, at most the format's
// maximum; only a template that names the field has them read; the locals are the repository itself, or a virtual's local members through
// a virtual member, each once, and none of a remote. Milliseconds.
func TestR_GO_018_ThePrefixesOfTheLocalMembers(t *testing.T) {
	names := []string{"a.example/x/lib", "a.example/y", "b.example/z", "c.example/q", "d.example/r"}
	if got := distinctPrefixes(fakePrefixer{max: 3}, names); !slices.Equal(got, []string{"a.example", "b.example", "c.example"}) {
		t.Errorf("distinctPrefixes = %v", got)
	}
	if got := distinctPrefixes(gomod.New(), []string{"git.example.com/acme/lib", "git.example.com/acme/tool/v2", "github.com/acme-labs/x"}); !slices.Equal(got, []string{"git.example.com/acme", "github.com/acme-labs"}) {
		t.Errorf("Go's prefixes = %v", got)
	}
	if readsLocalPrefixes(gomod.New().SetupTemplates()) != true {
		t.Error("Go's templates do not read the prefixes")
	}
	if readsLocalPrefixes([]formats.SetupTemplate{{Template: "go env -w GOPROXY={{.RegistryURL}}"}}) {
		t.Error("a template that names no prefixes has them read")
	}

	local := repository.Repository{Name: qname.Repo{Project: "acme", Key: "go-local"}, Class: repository.Local}
	if got := localMembers(local); !slices.Equal(got, []qname.Repo{local.Name}) {
		t.Errorf("a local's members = %v", got)
	}
	remote := repository.Repository{Name: qname.Repo{Project: "acme", Key: "go-remote"}, Class: repository.Remote}
	if got := localMembers(remote); len(got) != 0 {
		t.Errorf("a remote's members = %v", got)
	}
}
