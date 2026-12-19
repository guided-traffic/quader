//go:build e2e

package e2e

// The NuGet v2 cases of the set nuget (formats/nuget.md R-NUGET-052, Q-NUGET-231): what only the clients of the v2 feed show, each
// client once. PowerShell 7 with PSResourceGet and PowerShellGet runs in the NuGet client pods (nuget_clients_test.go), the
// Chocolatey CLI in its own pod (deploy/dev/chocolatey-client.yaml). Every case runs the setup snippets of R-NUGET-048 as Set up client
// renders them (credentials=env), so a snippet a client does not take fails the set; what a snippet does not cover (a find, an update,
// the refusal without a credential) is the client's own command. The queries, merges, digests and challenges behind them are the
// integration cases' (test/integration/nuget/v2_*_test.go).

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/nugetstub"
)

// v2Snippets are a repository's snippets of a v2 client by ID, rendered with the token's reference, for a package, a version and a
// kind when they are given (R-NUGET-048).
func (fx *nugetFixture) v2Snippets(t testing.TB, key, client, pkg, version, kind string) map[string]string {
	t.Helper()
	q := url.Values{"client": {client}, "credentials": {"env"}}
	for name, v := range map[string]string{"package": pkg, "version": version, "kind": kind} {
		if v != "" {
			q.Set(name, v)
		}
	}
	var setup struct {
		Snippets []struct {
			ID      string `json:"id"`
			Content string `json:"content"`
		} `json:"snippets"`
	}
	fx.adm.get(repoAPI(key)+"/client-setup?"+q.Encode()).want(t, "client setup of "+key+" for "+client, 200).JSON(t, &setup)
	out := map[string]string{}
	for _, s := range setup.Snippets {
		out[s.ID] = s.Content
	}
	return out
}

// v2Snippet is one snippet of the map; a missing or empty one fails the test.
func v2Snippet(t testing.TB, all map[string]string, id string) string {
	t.Helper()
	if strings.TrimSpace(all[id]) == "" {
		t.Fatalf("the client setup has no snippet %s: %v", id, sortedKeys(all))
	}
	return all[id]
}

// withExample replaces the example a publish snippet names (the module folder, the package file) with the test's; a snippet without
// it fails the test.
func withExample(t testing.TB, snippet, example, actual string) string {
	t.Helper()
	if !strings.Contains(snippet, example) {
		t.Fatalf("the publish snippet names no %s:\n%s", example, snippet)
	}
	return strings.Replace(snippet, example, actual, 1)
}

// ── PowerShell ───────────────────────────────────────────────────────────────

// psPrelude starts every script: a failing cmdlet ends it with a non-zero exit, and the output is plain text without colours or
// progress bars.
const psPrelude = "$ErrorActionPreference = 'Stop'\n$ProgressPreference = 'SilentlyContinue'\n$PSStyle.OutputRendering = 'PlainText'\n"

// pwsh runs a script in the scenario's directory with PowerShell 7 of the clients image. HOME is the scenario's directory, so the
// repositories PSResourceGet and PowerShellGet register and the modules they install are the scenario's alone; QUADER_TOKEN is the
// variable the snippets read.
func (c *nugetClient) pwsh(name, script string) (string, error) {
	c.t.Helper()
	c.write(name+".ps1", []byte(psPrelude+script))
	c.mkdir()
	return nugetClientTry(c.t, c.pod, "env", "-C", c.dir(), "HOME="+c.dir(), "QUADER_TOKEN="+c.token, "NO_COLOR=1",
		"pwsh", "-NoProfile", "-NonInteractive", "-File", name+".ps1")
}

// mustPwsh is pwsh that has to succeed.
func (c *nugetClient) mustPwsh(name, script string) string {
	c.t.Helper()
	out, err := c.pwsh(name, script)
	if err != nil {
		c.t.Fatalf("pwsh %s: %v\n--- script\n%s\n--- output\n%s", name, err, script, out)
	}
	return out
}

// psModule writes a module of one function into the folder <name> of the scenario's directory: the manifest with its version and a
// tag, and the script whose function returns "<name> <version>". About 1 KiB.
func (c *nugetClient) psModule(name, version, tag string) {
	c.t.Helper()
	fn := nugetstub.ModuleFunction(name)
	c.write(name+"/"+name+".psd1", []byte(fmt.Sprintf(`@{
    RootModule = '%[1]s.psm1'
    ModuleVersion = '%[2]s'
    GUID = '%[4]s'
    Author = 'quader end-to-end'
    Description = 'A module of the NuGet v2 cases of the quader end-to-end set'
    FunctionsToExport = @('%[3]s')
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @()
    PrivateData = @{ PSData = @{ Tags = @('%[5]s') } }
}
`, name, version, fn, moduleGUID(name), tag)))
	c.write(name+"/"+name+".psm1", []byte("function "+fn+" { '"+name+" "+version+"' }\n"))
}

// moduleGUID is a GUID of the name's hex digits, the same for every version of a module.
func moduleGUID(name string) string {
	h := fmt.Sprintf("%x", name)
	for len(h) < 32 {
		h += h
	}
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// psImported is a script line that imports an installed module and prints what its function returns.
func psImported(name string) string {
	return "Import-Module " + name + "\n" + nugetstub.ModuleFunction(name) + "\n"
}

func TestNuGetV2PSResourceGet(t *testing.T) {
	fx := nugetFx(t)
	s := nugetStub(t)
	apiHost, _ := nugetStubHosts(t)
	// The virtual repository over nuget-e2e (its deploy target) and a remote of the stub's v2 face, which redirects a package to its
	// content host as the galleries do (R-NUGET-045).
	repos := fx.upstreamRepos(t, "v2ps", map[string]any{"url": "https://" + apiHost + "/api/v2/"})
	id, remoteID := fx.pkgID("PSResource"), "Northwind.Nuget"+fx.run+".PSTools"
	tag := "quader" + fx.run
	s.publishVersion(t, remoteID, "1.0.0", map[string]any{"name": remoteID, "version": "1.0.0", "module": true}, nugetPublished(remoteID, "1.0.0"))
	setup := fx.v2Snippets(t, repos.all, "powershell", "", "", "")
	// Every script after the first registers the repository again with the configure snippet, which also defines $cred.
	configure := v2Snippet(t, setup, "powershell.configure.psresource")
	again := "Unregister-PSResourceRepository -Name quader -ErrorAction SilentlyContinue\n" + configure
	publish := v2Snippet(t, setup, "powershell.publish.psresource")
	c := fx.client(t, 0, "v2-psresource")

	t.Run("R-NUGET-048 R-NUGET-040 the configure snippet registers the address as a v2 feed", func(t *testing.T) {
		if !strings.Contains(configure, "$cred") {
			t.Fatalf("the configure snippet of a private repository holds no credential:\n%s", configure)
		}
		out := c.mustPwsh("configure", configure+"'API ' + (Get-PSResourceRepository -Name quader).ApiVersion\n")
		if !strings.Contains(out, "API V2") {
			t.Fatalf("PSResourceGet did not take the address for v2:\n%s", out)
		}
	})

	t.Run("R-NUGET-048 R-NUGET-043 Publish-PSResource through the virtual repository lands in its deploy target", func(t *testing.T) {
		c.psModule(id, "1.0.0", tag)
		c.mustPwsh("publish-1", again+withExample(t, publish, "./Acme.Tools", "./"+id))
		if got := fx.flatVersions(t, nugetAuthKey, id); len(got) != 1 || got[0] != "1.0.0" {
			t.Fatalf("the deploy target lists %v, want [1.0.0]", got)
		}
	})

	t.Run("R-NUGET-042 Find-PSResource by name and by tag", func(t *testing.T) {
		out := c.mustPwsh("find", again+
			"'NAME ' + (Find-PSResource -Name "+id+" -Repository quader -Credential $cred).Version\n"+
			"'TAG ' + ((Find-PSResource -Tag "+tag+" -Repository quader -Credential $cred).Name -join ',')\n")
		for _, want := range []string{"NAME 1.0.0", "TAG " + id} {
			if !strings.Contains(out, want) {
				t.Fatalf("want %q in the output:\n%s", want, out)
			}
		}
	})

	t.Run("R-NUGET-048 R-NUGET-044 the install snippet of a module's page installs it", func(t *testing.T) {
		install := v2Snippet(t, fx.v2Snippets(t, repos.all, "powershell", id, "1.0.0", "powershell-module"), "powershell.install.module-psresource")
		out := c.mustPwsh("install", again+install+psImported(id))
		if !strings.Contains(out, id+" 1.0.0") {
			t.Fatalf("the installed module did not answer:\n%s", out)
		}
	})

	t.Run("R-NUGET-042 Update-PSResource takes a second publish", func(t *testing.T) {
		c.psModule(id, "1.1.0", tag)
		c.mustPwsh("publish-2", again+withExample(t, publish, "./Acme.Tools", "./"+id))
		out := c.mustPwsh("update", again+"Update-PSResource -Name "+id+" -Repository quader -Credential $cred\n"+
			"'INSTALLED ' + ((Get-InstalledPSResource -Name "+id+").Version -join ',')\n")
		if !regexp.MustCompile(`INSTALLED .*1\.1\.0`).MatchString(out) {
			t.Fatalf("the update did not install 1.1.0:\n%s", out)
		}
	})

	t.Run("R-NUGET-045 R-NUGET-047 a module of the remote's v2 upstream installs through the virtual repository", func(t *testing.T) {
		install := v2Snippet(t, fx.v2Snippets(t, repos.all, "powershell", remoteID, "1.0.0", "powershell-module"), "powershell.install.module-psresource")
		out := c.mustPwsh("install-remote", again+install+psImported(remoteID))
		if !strings.Contains(out, remoteID+" 1.0.0") {
			t.Fatalf("the module of the upstream did not answer:\n%s", out)
		}
		if n := s.nugetCounts(t).V2Packages(remoteID); n != 1 {
			t.Errorf("the upstream was asked %d times for the module's package, want 1", n)
		}
	})

	t.Run("R-NUGET-050 without -Credential PSResourceGet reports the 401", func(t *testing.T) {
		out, err := c.pwsh("unauthorized", again+"Find-PSResource -Name "+id+" -Repository quader\n")
		if err == nil || !strings.Contains(out, "401 (Unauthorized)") || !strings.Contains(out, "-Credential") {
			t.Fatalf("want a failure that names the 401 and -Credential (%v):\n%s", err, out)
		}
	})
}

func TestNuGetV2PowerShellGet(t *testing.T) {
	fx := nugetFx(t)
	fx.withAnonymousRead(t)
	id := fx.pkgID("PowerShellGet")
	setup := fx.v2Snippets(t, nugetOpenKey, "powershell", id, "1.0.0", "powershell-module")
	configure := "Unregister-PSRepository -Name quader -ErrorAction SilentlyContinue\n" + v2Snippet(t, setup, "powershell.configure.powershellget")
	c := fx.client(t, 1, "v2-powershellget")

	t.Run("R-NUGET-048 R-NUGET-043 Register-PSRepository and Publish-Module on a repository readable without a credential", func(t *testing.T) {
		c.psModule(id, "1.0.0", "quader"+fx.run)
		c.mustPwsh("publish", configure+withExample(t, v2Snippet(t, setup, "powershell.publish.powershellget"), "./Acme.Tools", "./"+id))
		if got := fx.flatVersions(t, nugetOpenKey, id); len(got) != 1 || got[0] != "1.0.0" {
			t.Fatalf("%s lists %v, want [1.0.0]", nugetOpenKey, got)
		}
	})

	t.Run("R-NUGET-048 R-NUGET-042 Find-Module, and the install snippet of a module's page", func(t *testing.T) {
		out := c.mustPwsh("install", configure+"'FOUND ' + (Find-Module -Name "+id+" -Repository quader).Version\n"+
			v2Snippet(t, setup, "powershell.install.module-powershellget")+psImported(id))
		for _, want := range []string{"FOUND 1.0.0", id + " 1.0.0"} {
			if !strings.Contains(out, want) {
				t.Fatalf("want %q in the output:\n%s", want, out)
			}
		}
	})
}

// ── Chocolatey ───────────────────────────────────────────────────────────────

// chocoPod is the pod of the Chocolatey CLI (deploy/dev/e2e.sh, marker NV2-8 chocolatey-client).
func chocoPod(t testing.TB) string {
	t.Helper()
	pod := os.Getenv("QUADER_E2E_CHOCOLATEY_POD")
	if pod == "" {
		t.Fatal("QUADER_E2E_CHOCOLATEY_POD is not set; run `deploy/dev/e2e.sh nuget`")
	}
	return pod
}

// chocoCase is one case in the Chocolatey pod: its directory below /work holds its packages and its own copy of the CLI's
// installation (ChocolateyInstall), so it starts without sources or installed packages.
type chocoCase struct {
	t     testing.TB
	pod   string
	dir   string
	token string
}

func (fx *nugetFixture) chocoCase(t testing.TB, name string) *chocoCase {
	t.Helper()
	c := &chocoCase{t: t, pod: chocoPod(t), dir: "/work/" + name + "-" + fx.run, token: fx.token}
	c.sh("rm -rf \"$1\" && mkdir -p \"$1\" && cp -r /opt/chocolatey \"$1/chocolatey\"", c.dir)
	return c
}

// chocoExec runs kubectl in the namespace and returns both streams and the error of a non-zero exit; the error names no argument,
// since a snippet's arguments hold the token.
func chocoExec(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "kubectl", append([]string{"--context", cfg.kubeContext, "-n", cfg.namespace}, args...)...).CombinedOutput()
	return string(out), err
}

// try runs a command in the case's directory with its ChocolateyInstall and returns both streams and the error of a non-zero exit.
func (c *chocoCase) try(argv ...string) (string, error) {
	c.t.Helper()
	return chocoExec(append([]string{"exec", c.pod, "-c", "choco", "--", "env", "-C", c.dir, "ChocolateyInstall=" + c.dir + "/chocolatey"}, argv...)...)
}

// choco runs the CLI and has it succeed.
func (c *chocoCase) choco(args ...string) string {
	c.t.Helper()
	out, err := c.try(append([]string{"choco"}, args...)...)
	if err != nil {
		c.t.Fatalf("choco %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// sh runs a shell command with arguments in the case's pod.
func (c *chocoCase) sh(script string, args ...string) string {
	c.t.Helper()
	out, err := chocoExec(append([]string{"exec", c.pod, "-c", "choco", "--", "bash", "-c", script, "bash"}, args...)...)
	if err != nil {
		c.t.Fatalf("%s: %v\n%s", script, err, out)
	}
	return out
}

// snippet runs a snippet of the setup as PowerShell would run it: each line, joined with the next where it ends in a backtick, is
// one native command whose arguments psNativeArgs reads. The Chocolatey CLI's snippets are PowerShell (R-NUGET-048), and its Linux
// image has none, so this reading is the one step between the screen and the CLI: it accepts nothing but plain words, quoted
// strings and $env:QUADER_TOKEN, so a snippet that needs more of PowerShell fails here.
func (c *chocoCase) snippet(what, snippet string) string {
	c.t.Helper()
	cmds, err := psNativeCommands(snippet, map[string]string{"QUADER_TOKEN": c.token})
	if err != nil {
		c.t.Fatalf("%s: %v:\n%s", what, err, snippet)
	}
	var out strings.Builder
	for _, argv := range cmds {
		if argv[0] != "choco" {
			c.t.Fatalf("%s runs %s, not choco:\n%s", what, argv[0], snippet)
		}
		o, err := c.try(argv...)
		out.WriteString(o)
		if err != nil {
			c.t.Fatalf("%s: %v\n%s", what, err, strings.ReplaceAll(out.String(), c.token, "<token>"))
		}
	}
	return out.String()
}

// psNativeCommands reads a PowerShell snippet of native commands: a line that ends in a backtick continues on the next, words are
// separated by blanks, a word may be or hold a single-quoted literal (a doubled quote in it is one) or a double-quoted string in which $env:NAME is
// expanded from env, and an unquoted $env:NAME is expanded too. Everything else PowerShell would treat as its own syntax is refused.
func psNativeCommands(snippet string, env map[string]string) ([][]string, error) {
	var cmds [][]string
	var line string
	for _, raw := range strings.Split(snippet, "\n") {
		raw = strings.TrimRight(raw, " \t\r")
		if cont, ok := strings.CutSuffix(raw, "`"); ok {
			line += cont + " "
			continue
		}
		line += raw
		if strings.TrimSpace(line) != "" {
			argv, err := psNativeArgs(line, env)
			if err != nil {
				return nil, err
			}
			cmds = append(cmds, argv)
		}
		line = ""
	}
	if strings.TrimSpace(line) != "" {
		return nil, fmt.Errorf("the snippet ends in a continuation")
	}
	return cmds, nil
}

var psEnvRef = regexp.MustCompile(`^\$env:([A-Za-z_][A-Za-z0-9_]*)`)

func psNativeArgs(line string, env map[string]string) ([]string, error) {
	var argv []string
	var word strings.Builder
	inWord := false
	expand := func(rest string) (string, int, error) {
		m := psEnvRef.FindStringSubmatch(rest)
		if m == nil {
			return "", 0, fmt.Errorf("a $ that is no $env:NAME in %q", line)
		}
		v, ok := env[m[1]]
		if !ok {
			return "", 0, fmt.Errorf("the variable %s is not set", m[1])
		}
		return v, len(m[0]), nil
	}
	for i := 0; i < len(line); {
		ch := line[i]
		switch {
		case ch == ' ' || ch == '\t':
			if inWord {
				argv, inWord = append(argv, word.String()), false
				word.Reset()
			}
			i++
		case ch == '\'':
			inWord = true
			for i++; ; i++ {
				if i >= len(line) {
					return nil, fmt.Errorf("an unterminated literal in %q", line)
				}
				if line[i] == '\'' {
					if i+1 < len(line) && line[i+1] == '\'' {
						word.WriteByte('\'')
						i++
						continue
					}
					i++
					break
				}
				word.WriteByte(line[i])
			}
		case ch == '"':
			inWord = true
			for i++; ; {
				if i >= len(line) {
					return nil, fmt.Errorf("an unterminated string in %q", line)
				}
				switch line[i] {
				case '"':
					i++
				case '$':
					v, n, err := expand(line[i:])
					if err != nil {
						return nil, err
					}
					word.WriteString(v)
					i += n
					continue
				case '`':
					return nil, fmt.Errorf("an escape in a string in %q", line)
				default:
					word.WriteByte(line[i])
					i++
					continue
				}
				break
			}
		case ch == '$':
			v, n, err := expand(line[i:])
			if err != nil {
				return nil, err
			}
			inWord = true
			word.WriteString(v)
			i += n
		case strings.IndexByte("`;|&(){}@#,<>", ch) >= 0:
			return nil, fmt.Errorf("%q is PowerShell's syntax in %q", ch, line)
		default:
			inWord = true
			word.WriteByte(ch)
			i++
		}
	}
	if inWord {
		argv = append(argv, word.String())
	}
	return argv, nil
}

// chocoPackage writes a Chocolatey package's sources into the folder <id> of the case's directory: its .nuspec, with a dependency
// when dep is not empty, and the one-line install script that makes it a Chocolatey package (R-NUGET-048). About 1 KiB.
func (c *chocoCase) chocoPackage(id, version, dep string) {
	c.t.Helper()
	deps := ""
	if dep != "" {
		deps = "\n    <dependencies>\n      <dependency id=\"" + dep + "\" version=\"1.0.0\" />\n    </dependencies>"
	}
	nuspec := `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2015/06/nuspec.xsd">
  <metadata>
    <id>` + id + `</id>
    <version>` + version + `</version>
    <title>` + id + `</title>
    <authors>quader end-to-end</authors>
    <description>A package of the NuGet v2 cases of the quader end-to-end set.</description>
    <tags>quader e2e</tags>` + deps + `
  </metadata>
</package>
`
	c.sh(`set -e; d="$1/$2"; rm -rf "$d"; mkdir -p "$d/tools"; printf '%s' "$3" >"$d/$2.nuspec"; printf '%s\n' "$4" >"$d/tools/chocolateyInstall.ps1"`,
		c.dir, id, nuspec, "Write-Host '"+id+" "+version+" installed'")
	c.choco("pack", id+"/"+id+".nuspec", "--output-directory", ".")
}

func TestNuGetV2Chocolatey(t *testing.T) {
	fx := nugetFx(t)
	apiHost, _ := nugetStubHosts(t)
	repos := fx.upstreamRepos(t, "v2choco", map[string]any{"url": "https://" + apiHost + "/api/v2/"})
	tool, lib := strings.ToLower("e2e-nuget"+fx.run+"-tool"), strings.ToLower("e2e-nuget"+fx.run+"-lib")
	setup := fx.v2Snippets(t, repos.all, "chocolatey", "", "", "")
	publish := v2Snippet(t, setup, "chocolatey.publish")
	c := fx.chocoCase(t, "v2-chocolatey")
	push := func(id, version string) {
		t.Helper()
		c.snippet("push of "+id+" "+version, withExample(t, publish, "acme-tool.1.2.3.nupkg", id+"."+version+".nupkg"))
	}

	t.Run("R-NUGET-052 the Chocolatey CLI is the pinned release", func(t *testing.T) {
		m := regexp.MustCompile(`:v([0-9.]+)-linux@sha256:`).FindStringSubmatch(nugetPinned(t, "E2E_NUGETCLIENTS_CHOCOLATEY_IMAGE"))
		if m == nil {
			t.Fatal("E2E_NUGETCLIENTS_CHOCOLATEY_IMAGE has no tag v<version>-linux")
		}
		if got := strings.TrimSpace(c.choco("--version")); !strings.HasSuffix(got, m[1]) {
			t.Fatalf("choco --version printed %q, the pin is %s", got, m[1])
		}
	})

	// Before the source is added: the CLI also sends a source's stored credential to a --source that names its address.
	t.Run("R-NUGET-050 without credentials the CLI reports the 401", func(t *testing.T) {
		out, _ := c.try("choco", "search", tool, "--source", strings.TrimSuffix(fx.v2Address(t, repos.all), "/"), "--limit-output")
		if !strings.Contains(out, "401 (Unauthorized)") {
			t.Fatalf("want the 401 in the output:\n%s", out)
		}
	})

	t.Run("R-NUGET-048 R-NUGET-043 choco source add and choco push of a package and its dependency", func(t *testing.T) {
		c.chocoPackage(lib, "1.0.0", "")
		c.chocoPackage(tool, "1.0.0", lib)
		c.snippet("configure", v2Snippet(t, setup, "chocolatey.configure"))
		push(lib, "1.0.0")
		push(tool, "1.0.0")
		for _, id := range []string{lib, tool} {
			if got := fx.flatVersions(t, nugetAuthKey, id); len(got) != 1 || got[0] != "1.0.0" {
				t.Fatalf("the deploy target lists %v of %s, want [1.0.0]", got, id)
			}
		}
	})

	t.Run("R-NUGET-042 choco search", func(t *testing.T) {
		if out := c.choco("search", tool, "--source", "quader", "--limit-output"); !strings.Contains(out, tool+"|1.0.0") {
			t.Fatalf("the search did not list %s 1.0.0:\n%s", tool, out)
		}
	})

	t.Run("R-NUGET-048 R-NUGET-044 the install snippet of a package's page installs it with its dependency", func(t *testing.T) {
		install := v2Snippet(t, fx.v2Snippets(t, repos.all, "chocolatey", tool, "1.0.0", "chocolatey"), "chocolatey.install.package")
		c.snippet("install", install)
		// On Linux the CLI deploys the files and skips the scripts.
		for _, id := range []string{tool, lib} {
			c.sh(`test -f "$1/chocolatey/lib/$2/$2.nuspec" && test -f "$1/chocolatey/lib/$2/tools/chocolateyInstall.ps1"`, c.dir, id)
		}
	})

	t.Run("R-NUGET-042 choco outdated and choco upgrade after a second push", func(t *testing.T) {
		c.chocoPackage(tool, "1.1.0", lib)
		push(tool, "1.1.0")
		if out := c.choco("outdated", "--source", "quader", "--limit-output"); !strings.Contains(out, tool+"|1.0.0|1.1.0|") {
			t.Fatalf("choco outdated did not name %s 1.0.0 to 1.1.0:\n%s", tool, out)
		}
		c.choco("upgrade", tool, "--source", "quader", "-y")
		c.sh(`grep -q '<version>1.1.0</version>' "$1/chocolatey/lib/$2/$2.nuspec"`, c.dir, tool)
	})
}

// v2Address is <v2feed> of a repository as the setup renders it: the address its configure snippet names.
func (fx *nugetFixture) v2Address(t testing.TB, key string) string {
	t.Helper()
	m := regexp.MustCompile(`--source (\S+)`).FindStringSubmatch(v2Snippet(t, fx.v2Snippets(t, key, "chocolatey", "", "", ""), "chocolatey.configure"))
	if m == nil {
		t.Fatalf("the configure snippet of %s names no source", key)
	}
	return strings.Trim(m[1], "'")
}
