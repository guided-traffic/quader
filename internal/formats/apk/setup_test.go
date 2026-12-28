package apk

import (
	"bytes"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// renderSetup runs a template with the identity quoting functions, the API's address functions and the format's.
func renderSetup(t *testing.T, tpl formats.SetupTemplate, d formats.SetupData) string {
	t.Helper()
	id := func(v string) string { return v }
	tm, err := template.New(tpl.ID).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": id, "powershell": id, "cmd": id, "xml": id, "registryhost": id,
		"schemeless": func(u string) string { return strings.TrimPrefix(strings.TrimPrefix(u, "https:"), "http:") },
		"hostname":   func(u string) string { p, _ := url.Parse(u); return p.Hostname() },
		"trimslash":  func(u string) string { return strings.TrimSuffix(u, "/") },
	}).Funcs(formats.SetupFuncs()).Parse(tpl.Template)
	if err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	var b bytes.Buffer
	if err := tm.Execute(&b, d); err != nil {
		t.Fatalf("%s: %v", tpl.ID, err)
	}
	return b.String()
}

const setupRepo = "https://quader.example.com:8443/api/apk/acme/alpine/"

// TestR_APK_021_TheSnippetsOfEveryClassAndClient renders the snippets of R-APK-021 for each class and client, for a repository that needs a
// credential and for one open to anonymous readers (Q-APK-6): on Alpine the token in /root/.netrc made root's before it is written and
// under the host without its port, the key files of -/keys/ fetched with the token in a header, the line of the host's own release added
// once while the repository names no directory (Q-APK-37450), the mirrors' lines rewritten for a remote and a virtual; on OpenWrt the token in the URL of a list file made root's before it is
// written, distfeeds.list rewritten and made root's; no key step for a remote, no credential without one, and never --allow-untrusted or
// the token in /etc/apk/repositories. Strings, milliseconds.
func TestR_APK_021_TheSnippetsOfEveryClassAndClient(t *testing.T) {
	data := func(auth bool) formats.SetupData {
		return formats.SetupData{RegistryURL: setupRepo, Repository: "acme/alpine", Project: "acme", Key: "alpine", Username: "alice", RequiresAuth: auth, Anonymous: !auth}
	}
	netrc := "touch /root/.netrc && chmod 600 /root/.netrc\nprintf 'machine %s login %s password %s\\n' quader.example.com alice \"" +
		formats.SetupTokenRef + "\" >> /root/.netrc\n"
	keysAuth := "auth=\"Authorization: Basic $(printf '%s:%s' alice \"" + formats.SetupTokenRef + "\" | base64 -w0)\"\n" +
		"for k in $(wget -qO- --header \"$auth\" " + setupRepo + "-/keys/); do\n"
	keysAnon := "for k in $(wget -qO- " + setupRepo + "-/keys/); do\n"
	line := "line=" + setupRepo + "\"v$(cut -d. -f1,2 /etc/alpine-release)/main\"\n"
	rewrite := "sed -i 's#https://cdn.alpinelinux.org/#" + setupRepo + "#; s#https://dl-cdn.alpinelinux.org/alpine/#" + setupRepo + "#' /etc/apk/repositories\n"
	list := "/etc/apk/repositories.d/quader-acme-alpine.list"
	owrtAuth := "repo=\"https://quader:" + formats.SetupTokenRef + "@quader.example.com:8443/api/apk/acme/alpine/\"\n"
	owrtAnon := "repo=" + setupRepo + "\n"
	owrtKeys := "for k in $(wget -qO- \"${repo}-/keys/\"); do"
	owrtHost := `$(. /etc/openwrt_release; echo "${DISTRIB_RELEASE%.*}")`
	owrtLine := "touch " + list + " && chmod 600 " + list + "\necho \"v3 ${repo}" + owrtHost + "/main\" > " + list + "\n"
	owrtRewrite := "chmod 600 /etc/apk/repositories.d/distfeeds.list\nsed -i \"s#https://downloads.openwrt.org/#${repo}#\" /etc/apk/repositories.d/distfeeds.list\n"

	type want struct{ has, lacks []string }
	for _, c := range []struct {
		class  formats.Class
		auth   bool
		client string
		want   want
	}{
		{formats.Local, true, ClientAlpine, want{has: []string{netrc, keysAuth, line, "apk update\n"}, lacks: []string{"sed -i"}}},
		{formats.Local, false, ClientAlpine, want{has: []string{keysAnon, line}, lacks: []string{".netrc", "QUADER_TOKEN", "auth="}}},
		{formats.Remote, true, ClientAlpine, want{has: []string{netrc, rewrite}, lacks: []string{"-/keys/", "line="}}},
		{formats.Remote, false, ClientAlpine, want{has: []string{rewrite}, lacks: []string{".netrc", "-/keys/"}}},
		{formats.Virtual, true, ClientAlpine, want{has: []string{netrc, keysAuth, rewrite, line}}},
		{formats.Local, true, ClientOpenWrt, want{has: []string{owrtAuth, owrtKeys, owrtLine, "apk update\n"}, lacks: []string{"distfeeds"}}},
		{formats.Local, false, ClientOpenWrt, want{has: []string{owrtAnon, owrtKeys, owrtLine}, lacks: []string{"QUADER_TOKEN"}}},
		{formats.Remote, true, ClientOpenWrt, want{has: []string{owrtAuth, owrtRewrite}, lacks: []string{"-/keys/", "quader-acme-alpine.list"}}},
		{formats.Virtual, false, ClientOpenWrt, want{has: []string{owrtAnon, owrtKeys, owrtRewrite, owrtLine}}},
	} {
		var configure string
		var install, publish bool
		for _, tpl := range formats.SetupTemplatesOf(New(), c.class) {
			if tpl.Client != c.client {
				continue
			}
			out := renderSetup(t, tpl, data(c.auth))
			switch tpl.Section {
			case "configure":
				configure += out
			case "install":
				install = out == "apk add "+formats.SetupPackageRef+"\n" && tpl.VersionSpec == "="+formats.SetupVersionRef
			case "publish":
				publish = strings.Contains(out, "--upload-file ./hello-1.0-r0.apk") && !strings.Contains(out, "-u ")
			}
			for _, bad := range []string{"--allow-untrusted", "/etc/apk/repositories\n" + formats.SetupTokenRef} {
				if strings.Contains(out, bad) {
					t.Errorf("%s %s (auth %v): %s writes %q", c.class, c.client, c.auth, tpl.ID, bad)
				}
			}
		}
		for _, s := range c.want.has {
			if !strings.Contains(configure, s) {
				t.Errorf("%s %s (auth %v): the configure snippet lacks %q:\n%s", c.class, c.client, c.auth, s, configure)
			}
		}
		for _, s := range c.want.lacks {
			if strings.Contains(configure, s) {
				t.Errorf("%s %s (auth %v): the configure snippet holds %q:\n%s", c.class, c.client, c.auth, s, configure)
			}
		}
		if !install {
			t.Errorf("%s %s: no install snippet apk add <package>=<version>", c.class, c.client)
		}
		if publish != (c.class != formats.Remote) {
			t.Errorf("%s %s: a publish snippet %v, want %v", c.class, c.client, publish, c.class != formats.Remote)
		}
	}
}

// TestR_APK_021_TheLinesNameTheDirectoriesOfTheRepository: the configure snippets of a local and a virtual repository add a line for each
// directory above its architecture directories: one of a release by the release of the host, whatever releases there are, and for its own
// distribution alone; any other as it is, edge only where no release has the same directory, the repository's address for a top
// architecture directory; 16 lines at most, the host's release first, and how many more there are (Q-APK-37450). A remote's snippet
// names none, and a request names no folder. Strings, milliseconds.
func TestR_APK_021_TheLinesNameTheDirectoriesOfTheRepository(t *testing.T) {
	f := New()
	sf := formats.CapabilitiesOf(f).SetupFacter
	if sf == nil {
		t.Fatal("the format reads nothing of a repository for its setup")
	}
	if !sf.SetupRoot("") || sf.SetupRoot("v3.25/main") {
		t.Error("a request names a folder of an apk repository")
	}
	const alpine, openwrt = `v$(cut -d. -f1,2 /etc/alpine-release)`, `$(. /etc/openwrt_release; echo "${DISTRIB_RELEASE%.*}")`
	top := strings.TrimSuffix(setupRepo, "/")
	named := func(dir string) string { return setupRepo + `"` + dir + `"` }
	var many []string
	for i := range 18 {
		many = append(many, fmt.Sprintf("team%02d/x86_64", i))
	}
	for _, c := range []struct {
		name              string
		units             []string
		alpine, openwrt   []string
		more, moreOpenWrt string
	}{
		{"none yet", nil, []string{named(alpine + "/main")}, []string{"${repo}" + openwrt + "/main"}, "", ""},
		{
			"releases, a layout of its own and edge",
			[]string{"25.12/main/x86_64", "edge/main/x86_64", "edge/testing/x86_64", "platform/tools/aarch64", "platform/tools/x86_64", "v3.24/main/x86_64", "v3.25/community/x86_64", "v3.25/main/x86_64"},
			[]string{named(alpine + "/main"), named(alpine + "/community"), named("edge/testing"), named("platform/tools")},
			[]string{"${repo}" + openwrt + "/main", "${repo}platform/tools"},
			"", "",
		},
		{"the top", []string{"x86_64"}, []string{top}, []string{"${repo%/}"}, "", ""},
		{"a release alone", []string{"v3.25/x86_64"}, []string{named(alpine)}, []string{"${repo}" + openwrt + "/main"}, "", ""},
		{"no directory of the layout", []string{"a b/x86_64", "$(id)/x86_64", ""}, []string{named(alpine + "/main")}, []string{"${repo}" + openwrt + "/main"}, "", ""},
		{"more than a snippet names", append(slices.Clone(many), "v3.25/main/x86_64"), nil, nil, "# 3 more directories", "# 2 more directories"},
	} {
		for _, class := range []formats.Class{formats.Local, formats.Virtual} {
			facts := sf.SetupFacts(formats.SetupRepo{Class: class, Units: c.units})
			if facts.Roots != nil || facts.Root != "" {
				t.Errorf("%s: the answer offers folders: %+v", c.name, facts)
			}
			var lines, routers []string
			for _, tpl := range formats.SetupTemplatesOf(f, class) {
				if tpl.Section != "configure" {
					continue
				}
				out := renderSetup(t, tpl, formats.SetupData{RegistryURL: setupRepo, Project: "acme", Key: "alpine", Facts: facts.Facts})
				more := c.more
				if tpl.Client == ClientOpenWrt {
					more = c.moreOpenWrt
				}
				if (more != "") != strings.Contains(out, " more directories") || !strings.Contains(out, more) {
					t.Errorf("%s, %s %s: want %q in\n%s", c.name, class, tpl.Client, more, out)
				}
				for l := range strings.Lines(out) {
					if at, ok := strings.CutPrefix(strings.TrimSuffix(l, "\n"), "line="); ok {
						lines = append(lines, at)
					}
					if rest, ok := strings.CutPrefix(l, `echo "v3 `); ok {
						to := map[bool]string{true: `" > `, false: `" >> `}[len(routers) == 0]
						at, file, _ := strings.Cut(rest, to)
						if file != "/etc/apk/repositories.d/quader-acme-alpine.list\n" {
							t.Errorf("%s: %s writes %q", c.name, tpl.ID, l)
						}
						routers = append(routers, at)
					}
				}
			}
			if c.more != "" {
				if len(lines) != 16 || len(routers) != 16 || lines[0] != named(alpine+"/main") {
					t.Errorf("%s: %d and %d lines, the first %q", c.name, len(lines), len(routers), lines[0])
				}
				continue
			}
			if !slices.Equal(lines, c.alpine) || !slices.Equal(routers, c.openwrt) {
				t.Errorf("%s, %s:\n%q\nwant\n%q\nand on OpenWrt\n%q\nwant\n%q", c.name, class, lines, c.alpine, routers, c.openwrt)
			}
		}
	}
	if facts := sf.SetupFacts(formats.SetupRepo{Class: formats.Remote, Units: []string{"v3.25/main/x86_64"}}); len(facts.Facts) != 0 {
		t.Errorf("a remote's facts: %v", facts.Facts)
	}
}
