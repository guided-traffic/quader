package apk

import (
	"bytes"
	"net/url"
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
// under the host without its port, the key files of -/keys/ fetched with the token in a header, the line of the host's own branch added
// once, the mirrors' lines rewritten for a remote and a virtual; on OpenWrt the token in the URL of a list file made root's before it is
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
	owrtLine := "touch " + list + " && chmod 600 " + list + "\necho \"v3 ${repo}25.12/main\" > " + list + "\n"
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
