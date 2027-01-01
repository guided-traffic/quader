package generic

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

const registry = "https://quader.example.com/files/generic-local/"

func guideData(anonymous, rules bool, target string) formats.GuideData {
	return formats.GuideData{
		SetupData: formats.SetupData{
			RegistryURL: registry, Repository: "generic-local", Endpoint: "default",
			RequiresAuth: !anonymous, Anonymous: anonymous,
		},
		Class: formats.Local, Client: ClientCurl, PublishTarget: target, ExposureRules: rules,
		TokenEnvVar: "QUADER_TOKEN",
	}
}

// renderGuide runs every section of the guide over d.
func renderGuide(t *testing.T, d formats.GuideData) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, s := range (Format{}).Guide() {
		if !s.AppliesTo(d.Class, d.Client) {
			continue
		}
		text, err := formats.ExecuteGuide(s, d)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		out[s.ID] = text
	}
	return out
}

// classes are the classes of the format, each with the repository its guide names.
var classes = []struct {
	class formats.Class
	repo  string
}{{formats.Local, "generic-local"}, {formats.Remote, "generic-remote"}, {formats.Virtual, "generic-all"}}

// classData is guideData of a repository of the class.
func classData(class formats.Class, repo string, anonymous, rules bool, target string) formats.GuideData {
	d := guideData(anonymous, rules, target)
	d.Class, d.Repository = class, repo
	return d
}

// everyRendering is the guide for every class, reader, endpoint kind and publish target.
func everyRendering(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, c := range classes {
		for _, anonymous := range []bool{false, true} {
			for _, rules := range []bool{false, true} {
				for _, target := range []string{"", "generic-local"} {
					for id, text := range renderGuide(t, classData(c.class, c.repo, anonymous, rules, target)) {
						all[fmt.Sprintf("%s class=%s anonymous=%v rules=%v target=%q", id, c.class, anonymous, rules, target)] = text
					}
				}
			}
		}
	}
	return all
}

// template is curl's first template of a section.
func template(t *testing.T, section string) formats.SetupTemplate {
	t.Helper()
	for _, tp := range (Format{}).SetupTemplates() {
		if tp.Client == ClientCurl && tp.Section == section {
			return tp
		}
	}
	t.Fatalf("no %s template", section)
	return formats.SetupTemplate{}
}

// TestR_GENERIC_017_TheClientsAreCurlWgetAndPowerShell (Q-GENERIC-10): the descriptor lists curl, wget and PowerShell, and each has
// a configure, a download, a check and an upload template, curl's and wget's in a POSIX shell, PowerShell's in PowerShell.
func TestR_GENERIC_017_TheClientsAreCurlWgetAndPowerShell(t *testing.T) {
	want := []formats.Client{{ID: "curl", DisplayName: "curl"}, {ID: "wget", DisplayName: "wget"}, {ID: "powershell", DisplayName: "PowerShell (Invoke-WebRequest)"}}
	if c := (Format{}).Descriptor().Clients; !reflect.DeepEqual(c, want) {
		t.Fatalf("clients = %+v", c)
	}
	sections := map[string][]string{}
	for _, tp := range (Format{}).SetupTemplates() {
		lang := "shell"
		if tp.Client == ClientPowerShell {
			lang = "powershell"
		}
		if tp.Lang != lang || tp.File != "" {
			t.Errorf("%+v", tp)
		}
		sections[tp.Client] = append(sections[tp.Client], tp.Section)
	}
	for _, c := range want {
		if !slices.Equal(sections[c.ID], []string{"configure", "configure", "install", "install", "publish"}) {
			t.Errorf("%s: sections = %v", c.ID, sections[c.ID])
		}
	}
}

// TestR_GENERIC_017_EveryClientsGuideIsItsOwn: the guide of wget and of PowerShell calls the client's own configuration, never
// another client's function, names no credential, and says nothing of uploads to an anonymous reader.
func TestR_GENERIC_017_EveryClientsGuideIsItsOwn(t *testing.T) {
	for client, own := range map[string]string{ClientWget: WgetFunction, ClientPowerShell: PowerShellHeaders} {
		d := guideData(false, false, "generic-local")
		d.Client = client
		got := renderGuide(t, d)
		calls := 0
		for id, text := range got {
			if strings.Contains(text, formats.SetupTokenRef) || strings.Contains(text, CurlFunction) {
				t.Errorf("%s %s names the credential or curl's function", client, id)
			}
			calls += strings.Count(text, own)
		}
		if calls == 0 || got["generic."+client+".publish"] == "" || got["generic.troubleshooting"] == "" {
			t.Errorf("%s: %d calls, sections %v", client, calls, slices.Sorted(maps.Keys(got)))
		}
		d.Anonymous, d.PublishTarget = true, ""
		got = renderGuide(t, d)
		for _, id := range []string{"generic." + client + ".publish", "generic." + client + ".maintain"} {
			if strings.TrimSpace(got[id]) != "" {
				t.Errorf("%s says %q to an anonymous reader", id, got[id])
			}
		}
		if c := got["generic."+client+".configure"]; strings.Contains(c, "Authorization") {
			t.Errorf("%s: %q", client, c)
		}
	}
}

// TestR_GENERIC_016_TheTokenIsNoArgumentOfCurl (Q-GENERIC-9): the one line that
// holds the token is a line of curl's configuration on standard input, the body of
// the here-document of the function; dropping it, as credentials=none does, leaves a
// function that sends no credential and still runs.
func TestR_GENERIC_016_TheTokenIsNoArgumentOfCurl(t *testing.T) {
	conf := template(t, "configure").Template
	lines := strings.Split(conf, "\n")
	want := []string{
		CurlFunction + "() {",
		`  curl --silent --show-error --config - "$@" <<EOF`,
		`header = "Authorization: Bearer ` + formats.SetupTokenRef + `"`,
		"EOF",
		"}",
		"",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("the function is\n%s", conf)
	}
	var holding []string
	for _, l := range lines {
		if strings.Contains(l, formats.SetupTokenRef) {
			holding = append(holding, l)
		}
	}
	if len(holding) != 1 || !strings.HasPrefix(holding[0], "header = ") {
		t.Errorf("the token is referenced by %q", holding)
	}
	for _, section := range []string{"install", "publish"} {
		tp := template(t, section).Template
		if !strings.HasPrefix(tp, CurlFunction+" --fail ") || !strings.Contains(tp, `"{{.RegistryURL}}<path>"`) || strings.Contains(tp, formats.SetupTokenRef) {
			t.Errorf("%s: %q", section, tp)
		}
	}
}

var troubleshootingRow = regexp.MustCompile("(?m)^\\| (\\d{3}) \\| `([a-z_]+)` \\|")

// TestR_GENERIC_016_TheTroubleshootingCodesAreQuaders: every row of the
// troubleshooting table names a code of the problem catalog, under the status quader
// answers it with, and the table covers the statuses /files/ answers, for every class.
func TestR_GENERIC_016_TheTroubleshootingCodesAreQuaders(t *testing.T) {
	for _, c := range classes {
		text := renderGuide(t, classData(c.class, c.repo, false, false, "generic-local"))["generic.troubleshooting"]
		rows := troubleshootingRow.FindAllStringSubmatch(text, -1)
		if len(rows) < 25 {
			t.Fatalf("%s: the table has %d rows:\n%s", c.class, len(rows), text)
		}
		statuses := map[int]bool{}
		for _, row := range rows {
			status, _ := strconv.Atoi(row[1])
			statuses[status] = true
			info, ok := errs.Lookup(row[2])
			if !ok {
				t.Errorf("%s: %s: no such code in internal/errs", c.class, row[2])
				continue
			}
			if got := errs.E(info.Kind, info.Code, "").Status(); got != status {
				t.Errorf("%s: %s is listed under %d and answers %d", c.class, row[2], status, got)
			}
		}
		for _, s := range []int{400, 401, 403, 404, 405, 409, 412, 413, 416, 429, 503} {
			if !statuses[s] {
				t.Errorf("%s: the table has no row for %d", c.class, s)
			}
		}
	}
}

// TestR_GENERIC_031_ARemotesGuideSaysWhetherAStoredFileFollowsItsUpstream: the guide of a remote says what its generic.followChanges makes
// of a stored file the upstream changes, on where the document does not say, and the format's guide, which knows no repository, says that
// a setting switches it off (Q-GENERIC-3800). Strings, milliseconds.
func TestR_GENERIC_031_ARemotesGuideSaysWhetherAStoredFileFollowsItsUpstream(t *testing.T) {
	const follows, unless = "A stored file follows its upstream", "unless the repository's settings switch that off"
	const kept = "A stored file never changes. When the upstream changes a file at the same path, delete the stored file and the next download fetches it again."
	what := func(facts map[string]string) string {
		d := classData(formats.Remote, "generic-remote", false, false, "")
		d.Facts = facts
		return renderGuide(t, d)["generic.remote.what"]
	}
	const compared = "fetches the file again where the answer names another one by its digest, length, time of last change or entity tag."
	for _, c := range []struct{ name, config, want, not string }{
		{"what is compared", `{"generic":{"followChanges":true}}`, compared, kept},
		{"no document", "", follows + ": after the repository's metadata period", unless},
		{"a document that does not say", `{"generic":{}}`, follows + ": after", unless},
		{"on", `{"generic":{"followChanges":true}}`, follows + ": after", unless},
		{"off", `{"generic":{"followChanges":false}}`, kept, follows},
	} {
		facts := Format{}.SetupFacts(formats.SetupRepo{Class: formats.Remote, Config: json.RawMessage(c.config)})
		if text := what(facts.Facts); !strings.Contains(text, c.want) || strings.Contains(text, c.not) || strings.Contains(text, "without asking the upstream again") {
			t.Errorf("%s: the guide says\n%s", c.name, text)
		}
	}
	if text := what(nil); !strings.Contains(text, follows+", "+unless+": after") {
		t.Errorf("the format's guide says\n%s", text)
	}
}

// TestR_GENERIC_031_TheGuidePerClass: a remote's troubleshooting names the codes of its upstream and no upload section, a virtual
// repository's names the refusal of an upload without a deploy target and the target it uploads to, and a local repository's names
// neither.
func TestR_GENERIC_031_TheGuidePerClass(t *testing.T) {
	codes := func(g map[string]string) string {
		var out []string
		for _, row := range troubleshootingRow.FindAllStringSubmatch(g["generic.troubleshooting"], -1) {
			out = append(out, row[1]+" "+row[2])
		}
		return strings.Join(out, ",")
	}
	local := renderGuide(t, classData(formats.Local, "generic-local", false, false, "generic-local"))
	remote := renderGuide(t, classData(formats.Remote, "generic-remote", false, false, ""))
	virtual := renderGuide(t, classData(formats.Virtual, "generic-all", false, false, "generic-local"))
	readOnly := renderGuide(t, classData(formats.Virtual, "generic-all", false, false, ""))
	upstream := []string{"403 not_allowed_in_repository", "502 upstream_content_type_blocked", "502 upstream_item_too_large", "503 upstream_assumed_offline", "503 upstream_pause"}
	for _, want := range upstream {
		if !strings.Contains(codes(remote), want) || strings.Contains(codes(local), want) || strings.Contains(codes(virtual), want) {
			t.Errorf("%s: remote %v, local %v, virtual %v", want, strings.Contains(codes(remote), want), strings.Contains(codes(local), want), strings.Contains(codes(virtual), want))
		}
	}
	if !strings.Contains(codes(virtual), "405 no_deploy_target") || strings.Contains(codes(local), "no_deploy_target") || strings.Contains(codes(remote), "no_deploy_target") {
		t.Errorf("405 no_deploy_target: virtual %q, local %q, remote %q", codes(virtual), codes(local), codes(remote))
	}
	for _, id := range []string{"generic.publish", "generic.wget.publish", "generic.powershell.publish", "generic.virtual.publish", "generic.maintain"} {
		if _, ok := remote[id]; ok {
			t.Errorf("a remote's guide has %s", id)
		}
	}
	if got := virtual["generic.virtual.publish"]; !strings.Contains(got, "deployment target, `generic-local`") || !strings.Contains(virtual["generic.publish"], "--upload-file") {
		t.Errorf("a virtual repository with a target: %q", got)
	}
	if got := readOnly["generic.virtual.publish"]; !strings.Contains(got, "You cannot upload through `generic-all`") || strings.TrimSpace(readOnly["generic.publish"]) != "" {
		t.Errorf("a virtual repository without a target: %q, %q", got, readOnly["generic.publish"])
	}
	if _, ok := local["generic.virtual.publish"]; ok {
		t.Error("a local repository's guide has the virtual repository's upload")
	}
	for _, want := range []string{"first time someone asks for it", "serves the stored file from then on"} {
		if !strings.Contains(remote["generic.remote.what"], want) {
			t.Errorf("the remote's section misses %q", want)
		}
	}
	for _, want := range []string{"`Quader-Resolved-From`", "gives its stored files only"} {
		if !strings.Contains(virtual["generic.virtual.what"], want) {
			t.Errorf("the virtual repository's section misses %q", want)
		}
	}
}

var codeSpan = regexp.MustCompile("`([a-z]+(?:_[a-z]+)+)`")

// TestR_GENERIC_016_EveryCodeTheGuideNamesExists: a snake_case word in code anywhere
// in the guide is an error code of the catalog or the function of the snippets.
func TestR_GENERIC_016_EveryCodeTheGuideNamesExists(t *testing.T) {
	for where, text := range everyRendering(t) {
		for _, m := range codeSpan.FindAllStringSubmatch(text, -1) {
			if _, ok := errs.Lookup(m[1]); !ok && m[1] != CurlFunction {
				t.Errorf("%s: %q is no code of internal/errs", where, m[1])
			}
		}
	}
}

// TestR_GENERIC_016_TheGuideStatesTheLimits: the limits the guide names are the ones
// of the path rule and the defaults of the configuration.
func TestR_GENERIC_016_TheGuideStatesTheLimits(t *testing.T) {
	g := renderGuide(t, guideData(false, false, "generic-local"))
	what := fmt.Sprintf("at most %d bytes and a segment at most %d bytes", repository.MaxPathBytes, repository.MaxSegmentBytes)
	refused := fmt.Sprintf("longer than %d bytes or has a segment longer than %d bytes", repository.MaxPathBytes, repository.MaxSegmentBytes)
	if !strings.Contains(g["generic.local.what"], what) || !strings.Contains(g["generic.troubleshooting"], refused) {
		t.Errorf("path limits %d and %d", repository.MaxPathBytes, repository.MaxSegmentBytes)
	}
	upload, _ := reflect.TypeFor[config.StorageUpload]().FieldByName("MaxSize")
	if upload.Tag.Get("default") != "10GiB" || !strings.Contains(g["generic.publish"], "at most 10 GiB") || !strings.Contains(g["generic.troubleshooting"], "10 GiB by default") {
		t.Errorf("storage.upload.max_size defaults to %s", upload.Tag.Get("default"))
	}
	del, _ := reflect.TypeFor[config.StorageDelete]().FieldByName("MaxSyncItems")
	if del.Tag.Get("default") != "10000" || !strings.Contains(g["generic.maintain"], "more than 10,000 items (the default limit)") {
		t.Errorf("storage.delete.max_sync_items defaults to %s", del.Tag.Get("default"))
	}
}

// TestR_GENERIC_016_TheDigestsTheGuideNamesAreQuaders: the ETag is the quoted
// hexadecimal SHA-256, and the Repr-Digest the publish section builds with openssl and
// base64 is one quader parses and checks.
func TestR_GENERIC_016_TheDigestsTheGuideNamesAreQuaders(t *testing.T) {
	body := []byte("installer bytes")
	sum := sha256.Sum256(body)
	if got := (items.Item{Digest: sum}).ETag(); got != `"`+hex.EncodeToString(sum[:])+`"` {
		t.Errorf("ETag %s", got)
	}
	g := renderGuide(t, guideData(false, false, "generic-local"))
	if !strings.Contains(g["generic.install"], "as the `ETag`, in hexadecimal and quoted, and as `Repr-Digest: sha-256=:<base64>:`") {
		t.Error("the install section does not name the digests")
	}
	if !strings.Contains(g["generic.publish"], `--header "Repr-Digest: sha-256=:$(openssl dgst -sha256 -binary <file> | base64):"`) {
		t.Fatal("the publish section does not build the digest")
	}
	h := http.Header{}
	h.Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	exp, err := edge.ParseReprDigest(h)
	if err != nil || !slices.Equal(exp.SHA256, sum[:]) {
		t.Errorf("%v %x", err, exp.SHA256)
	}
}

var plainCurl = regexp.MustCompile("(?:^|[^_a-z])curl (--[a-z-]+)")

// TestR_GENERIC_016_TheGuideCallsTheFunctionOfTheSnippet: the commands of the guide
// use the function the configure snippet defines and carry no credential of their
// own; the one plain curl option it names is the one it advises against.
func TestR_GENERIC_016_TheGuideCallsTheFunctionOfTheSnippet(t *testing.T) {
	calls := 0
	for where, text := range everyRendering(t) {
		if strings.Contains(text, formats.SetupTokenRef) {
			t.Errorf("%s names the credential", where)
		}
		for _, m := range plainCurl.FindAllStringSubmatch(text, -1) {
			if m[1] != "--user" {
				t.Errorf("%s calls curl %s without the function", where, m[1])
			}
		}
		calls += strings.Count(text, CurlFunction+" --fail")
	}
	if calls == 0 {
		t.Error("the guide calls the function nowhere")
	}
}

// TestR_UI_049_AnAnonymousReaderGetsNoCredentialSteps: for a reader who is not signed
// in the sections that need a credential say nothing.
func TestR_UI_049_AnAnonymousReaderGetsNoCredentialSteps(t *testing.T) {
	got := renderGuide(t, guideData(true, false, ""))
	for _, id := range []string{"generic.publish", "generic.maintain"} {
		if strings.TrimSpace(got[id]) != "" {
			t.Errorf("%s says %q", id, got[id])
		}
	}
	if a := got["generic.authenticate"]; !strings.Contains(a, "without signing in") || strings.Contains(a, "personal access token") {
		t.Errorf("%q", a)
	}
	if c := got["generic.configure"]; !strings.Contains(c, "sends no credential") || strings.Contains(c, "Authorization") {
		t.Errorf("%q", c)
	}
}

// TestR_UI_049_AReaderWhoMayNotUploadIsToldSo: the publish section names the missing
// permission instead of the commands when the reader may not deploy.
func TestR_UI_049_AReaderWhoMayNotUploadIsToldSo(t *testing.T) {
	if got := renderGuide(t, guideData(false, false, ""))["generic.publish"]; !strings.Contains(got, "You cannot upload to `generic-local`") || strings.Contains(got, "--upload-file") {
		t.Errorf("%q", got)
	}
	if got := renderGuide(t, guideData(false, false, "generic-local"))["generic.publish"]; !strings.Contains(got, "--upload-file") {
		t.Errorf("%q", got)
	}
}

// TestR_UI_049_TheEndpointSectionIsForEndpointsWithRules: the note on exposure rules
// appears only on such an endpoint.
func TestR_UI_049_TheEndpointSectionIsForEndpointsWithRules(t *testing.T) {
	if got := renderGuide(t, guideData(false, false, ""))["generic.endpoint"]; strings.TrimSpace(got) != "" {
		t.Errorf("without rules: %q", got)
	}
	got := renderGuide(t, guideData(false, true, ""))["generic.endpoint"]
	for _, s := range []string{"`endpoint_read_only`", "`404`", "files surface"} {
		if !strings.Contains(got, s) {
			t.Errorf("with rules, %q is missing:\n%s", s, got)
		}
	}
}
