package apk

import "github.com/guided-traffic/quader/internal/formats"

// The client IDs (R-APK-020, R-APK-021, Q-APK-6): Alpine's apk reads .netrc after a 401, OpenWrt's runs uclient-fetch, which sends only
// the user information of the URL. They are two clients because they take the credential in two ways.
const (
	ClientAlpine  = "apk"
	ClientOpenWrt = "apk-openwrt"
)

// clients are the tested clients of the format (R-APK-020): apk-tools 2.14 of Alpine 3.22, 3.0 of Alpine 3.23 to 3.25, and OpenWrt's 3.0.
func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientAlpine, DisplayName: "apk on Alpine Linux", Versions: []string{"2.14", "3.0"}},
		{ID: ClientOpenWrt, DisplayName: "apk on OpenWrt", Versions: []string{"3.0"}},
	}
}

// The parts the snippets of R-APK-021 are made of. A template sees [formats.SetupData] and never a token: the credential is a reference
// to the environment variable the shell expands, in a branch the API takes only where the repository needs one (RequiresAuth, cleared for
// a reader who asked for no credential).
const (
	tplUser = `{{if .Username}}{{shell .Username}}{{else}}quader{{end}}`
	// tplList names the list file of OpenWrt's snippet after the project and the repository, so two repositories never share one.
	tplList = `/etc/apk/repositories.d/quader-{{or $.Project "<project>"}}-{{or $.Key "<repository>"}}.list`

	// alpineNetrc writes the credential apk reads after a 401 into /root/.netrc, made readable by root alone before the token is in it:
	// /etc/apk/repositories is readable by every user (Q-APK-6). libfetch matches the host without its port.
	alpineNetrc = `{{if .RequiresAuth}}touch /root/.netrc && chmod 600 /root/.netrc
printf 'machine %s login %s password %s\n' {{shell (hostname .RegistryURL)}} ` + tplUser + ` "` + formats.SetupTokenRef + `" >> /root/.netrc
{{end}}`
	// alpineKeys fetches every key file -/keys/ lists into /etc/apk/keys (R-APK-011, R-APK-012). BusyBox wget reads no .netrc, so it sends
	// the credential as a header it builds from the token.
	alpineKeys = `{{if .RequiresAuth}}auth="Authorization: Basic $(printf '%s:%s' ` + tplUser + ` "` + formats.SetupTokenRef + `" | base64 -w0)"
for k in $(wget -qO- --header "$auth" {{shell (printf "%s-/keys/" .RegistryURL)}}); do
  wget -qO "/etc/apk/keys/$k" --header "$auth" {{shell (printf "%s-/keys/" .RegistryURL)}}"$k"
done
{{else}}for k in $(wget -qO- {{shell (printf "%s-/keys/" .RegistryURL)}}); do
  wget -qO "/etc/apk/keys/$k" {{shell (printf "%s-/keys/" .RegistryURL)}}"$k"
done
{{end}}`
	// alpineLine adds a line for each directory the repository's packages stand in (SetupFacts), once; while there is none, for `main` of
	// the host's release.
	alpineLine = `{{range lines (index .Facts "` + factAlpine + `")}}line={{if eq . "` + topDir + `"}}{{shell (trimslash $.RegistryURL)}}{{else}}{{shell $.RegistryURL}}"{{.}}"{{end}}
` + alpineAdd + `{{else}}line={{shell .RegistryURL}}"` + alpineRelease + `/main"
` + alpineAdd + `{{end}}{{with index .Facts "` + factAlpineMore + `"}}` + moreDirs + `{{end}}`
	alpineAdd = `grep -qxF "$line" /etc/apk/repositories || echo "$line" >> /etc/apk/repositories
`
	// moreDirs says how many directories the snippet does not name (maxSetupDirs).
	moreDirs = `# {{.}} more directories of the repository are not named here.
`
	// alpineRewrite points the lines of Alpine's two mirrors at the repository: a remote or a virtual repository over Alpine's tree.
	alpineRewrite = `sed -i 's#https://cdn.alpinelinux.org/#{{.RegistryURL}}#; s#https://dl-cdn.alpinelinux.org/alpine/#{{.RegistryURL}}#' /etc/apk/repositories
`

	// openwrtRepo is the address OpenWrt's apk reads, with the token as the password of its URL where the repository needs one (Q-APK-6).
	openwrtRepo = `{{if .RequiresAuth}}repo="https://quader:` + formats.SetupTokenRef + `@{{slice (schemeless .RegistryURL) 2}}"
{{else}}repo={{shell .RegistryURL}}
{{end}}`
	openwrtKeys = `for k in $(wget -qO- "${repo}-/keys/"); do wget -qO "/etc/apk/keys/$k" "${repo}-/keys/$k"; done
`
	// openwrtLine writes the repository's v3 lines into a list file only root reads (H-4020), one for each directory as alpineLine.
	openwrtLine = `touch ` + tplList + ` && chmod 600 ` + tplList + `
{{range $i, $dir := lines (index .Facts "` + factOpenWrt + `")}}echo "v3 {{if eq $dir "` + topDir + `"}}${repo%/}{{else}}${repo}{{$dir}}{{end}}" {{if $i}}>>{{else}}>{{end}} ` + tplList + `
{{else}}echo "v3 ${repo}` + openwrtRelease + `/main" > ` + tplList + `
{{end}}{{with index .Facts "` + factOpenWrtMore + `"}}` + moreDirs + `{{end}}`
	// openwrtRewrite points OpenWrt's feeds at the repository and makes the file, which then holds the token, root's alone (H-4020).
	openwrtRewrite = `chmod 600 /etc/apk/repositories.d/distfeeds.list
sed -i "s#https://downloads.openwrt.org/#${repo}#" /etc/apk/repositories.d/distfeeds.list
`
	update = "apk update\n"

	// publish uploads a package with curl, the token as configuration on standard input and never as an argument (Q-UI-1336), into the
	// architecture directory of its path (R-APK-013).
	publish = `printf 'user = "%s:%s"\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | curl -fsS --config - --upload-file ./hello-1.0-r0.apk \
  {{shell (printf "%s%s/x86_64/hello-1.0-r0.apk" .RegistryURL "v3.25/main")}}
`
	publishOpenWrt = `printf 'user = "%s:%s"\n' ` + tplUser + ` "` + formats.SetupTokenRef + `" | curl -fsS --config - --upload-file ./hello-1.0-r0.apk \
  {{shell (printf "%s%s/x86_64/hello-1.0-r0.apk" .RegistryURL "25.12/main")}}
`
)

// SetupTemplates are the client setup snippets of R-APK-021: per class and client how to trust the repository's keys and add it as a
// source, the install and the upload. A local or virtual repository signs its indexes with its own keys, which the snippet fetches from
// -/keys/; a remote passes the distribution's signed indexes through, so its client keeps trusting the keys its image holds and the
// snippet points the distribution's lines at the remote instead. No snippet uses --allow-untrusted or puts the token into a file every user
// reads.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	local, remote, virtual := []formats.Class{formats.Local}, []formats.Class{formats.Remote}, []formats.Class{formats.Virtual}
	writable := []formats.Class{formats.Local, formats.Virtual}
	install := "apk add " + formats.SetupPackageRef + "\n"
	return []formats.SetupTemplate{
		{ID: "apk.local.configure", Client: ClientAlpine, Section: "configure", Lang: "shell", Classes: local, Template: alpineNetrc + alpineKeys + alpineLine + update},
		{ID: "apk.remote.configure", Client: ClientAlpine, Section: "configure", Lang: "shell", Classes: remote, Template: alpineNetrc + alpineRewrite + update},
		{ID: "apk.virtual.configure", Client: ClientAlpine, Section: "configure", Lang: "shell", Classes: virtual, Template: alpineNetrc + alpineKeys + alpineRewrite + alpineLine + update},
		{ID: "apk.install", Client: ClientAlpine, Section: "install", Lang: "shell", Template: install, VersionSpec: "=" + formats.SetupVersionRef},
		{ID: "apk.curl.publish", Client: ClientAlpine, Section: "publish", Lang: "shell", Classes: writable, Template: publish, Examples: []string{"hello-1.0-r0.apk", "v3.25/main"}},
		{ID: "apk-openwrt.local.configure", Client: ClientOpenWrt, Section: "configure", Lang: "shell", Classes: local, Template: openwrtRepo + openwrtKeys + openwrtLine + update},
		{ID: "apk-openwrt.remote.configure", Client: ClientOpenWrt, Section: "configure", Lang: "shell", Classes: remote, Template: openwrtRepo + openwrtRewrite + update},
		{ID: "apk-openwrt.virtual.configure", Client: ClientOpenWrt, Section: "configure", Lang: "shell", Classes: virtual, Template: openwrtRepo + openwrtKeys + openwrtRewrite + openwrtLine + update},
		{ID: "apk-openwrt.install", Client: ClientOpenWrt, Section: "install", Lang: "shell", Template: install, VersionSpec: "=" + formats.SetupVersionRef},
		{ID: "apk-openwrt.curl.publish", Client: ClientOpenWrt, Section: "publish", Lang: "shell", Classes: writable, Template: publishOpenWrt, Examples: []string{"hello-1.0-r0.apk", "25.12/main"}},
	}
}

// optionNames are the words a template spells although they read like a credential (kit check 8): the field of a .netrc line, never a
// value.
func optionNames() []string { return []string{"password"} }
