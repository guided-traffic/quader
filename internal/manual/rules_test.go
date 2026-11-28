package manual

import (
	"strings"
	"testing"
	"testing/fstest"

	docs "github.com/guided-traffic/quader/docs/manual"
)

// notRewritten are the pages the content packages have not yet rewritten to the page rules (Q-UI-1678): each takes its pages off
// this list, and the last one removes it. A page on it that keeps every rule fails the test until it leaves.
var notRewritten = []string{
	"get-started/getting-started", "get-started/search",
	"use/repositories", "use/packages", "use/access-tokens", "use/usage-and-limits", "use/gitlab-ci-pipelines",
	"formats/client-setup", "formats/container-images", "formats/container-repositories", "formats/apt-packages",
	"formats/apt-repositories", "formats/ansible-collections", "formats/ansible-repositories", "formats/files",
	"security/vulnerabilities", "security/security-dashboard", "security/signatures", "security/signature-settings",
	"security/vulnerability-sources",
	"administer/projects", "administer/permissions", "administer/sign-in-and-identity", "administer/tokens", "administer/gitlab-ci",
	"administer/repositories", "administer/remote-downloads", "administer/upstream-registries", "administer/import",
	"administer/download-limits", "administer/download-links", "administer/dashboard",
	"bastion/bastion", "bastion/browsing-a-bastion",
	"operate/overview", "operate/installation", "operate/configuration", "operate/tls-and-certificates", "operate/endpoints",
	"operate/storage", "operate/upgrades", "operate/operations", "operate/backup-and-restore", "operate/runbook",
	"operate/troubleshooting", "operate/limitations",
}

// TestR_UI_276_TheManualKeepsThePageRules: every page of the embedded documentation but those not yet rewritten keeps the page rules
// of its kind, and none of those not yet rewritten keeps them all.
func TestR_UI_276_TheManualKeepsThePageRules(t *testing.T) {
	m, err := Load(docs.Files, "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range CheckRules(m, notRewritten) {
		t.Error(p)
	}
}

// TestR_UI_276_PageRules: a page per broken rule, each named; a page that keeps them passes; a listed page that keeps them, and a
// listed page that does not exist, fail.
func TestR_UI_276_PageRules(t *testing.T) {
	long := strings.Repeat("word ", 41) + "end."
	table := "| A | B |\n|---|---|\n| x | y |\n"
	shotPara := "![The tab](../shots/tab-package.light.png)\n\n"
	diagram := "```mermaid\n" + flow + "```\n\n"
	cases := map[string]struct {
		kind, summary, body, want string
	}{
		"a task that keeps the rules": {"task", "Do the thing.", "## Do it\n\n" + shotPara + table, ""},
		"a summary of two sentences":  {"task", "Do the thing. Then more.", "## Do it\n\n" + shotPara, "the summary is 2 sentences"},
		"a long summary":              {"task", strings.Repeat("Word ", 26) + "end.", "## Do it\n\n" + shotPara, "the summary has 27 words"},
		"a summary about the page":    {"task", "This page explains the thing.", "## Do it\n\n" + shotPara, `starts "This page"`},
		"a long sentence":             {"task", "Do the thing.", "## Do it\n\n" + shotPara + long + "\n", "a sentence of more than 40 words"},
		"a sentence in a table":       {"task", "Do the thing.", "## Do it\n\n" + shotPara + "| A |\n|---|\n| " + long + " |\n", ""},
		"a long task": {
			"task", "Do the thing.", "## Do it\n\n" + shotPara + strings.Repeat("Some words here.\n\n", 410),
			"words, more than the 1200 of a task page",
		},
		"code does not count":         {"task", "Do the thing.", "## Do it\n\n" + shotPara + "```text\n" + strings.Repeat("w ", 2000) + "\n```\n", ""},
		"nothing illustrated":         {"runbook", "Fix the thing.", "## Fix it\n\nText.\n", "no table, diagram or screenshot"},
		"a task without a shot":       {"task", "Do the thing.", "## Do it\n\n" + table, "a task page without a screenshot"},
		"a concept without a diagram": {"concept", "Know the thing.", "## Know it\n\n" + table, "a concept page without a diagram"},
		"a concept with a diagram":    {"concept", "Know the thing.", "## Know it\n\n" + diagram, ""},
		"a format without code":       {"format", "Set the client up.", "## Set it up\n\n" + shotPara, "a format page without the client's configuration"},
		"a runbook without a table":   {"runbook", "Fix the thing.", "## Fix it\n\n" + diagram, "a runbook without a table"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := illustrated()
			f["nav.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(smallNav, "{ id: tokens, kind: task }", "{ id: tokens, kind: "+c.kind+" }", 1))}
			// The diagram and the shot of the illustrated manual move to the page under test, which leaves start plain.
			f["use/start.md"] = page("Start", "## Next steps\n\nText.\n")
			f["use/tokens.md"] = &fstest.MapFile{Data: []byte("# Tokens\n\n" + c.summary + "\n\n" + c.body)}
			addMissingIllustrations(f, c.body)
			m, err := Load(f, "/docs/")
			if err != nil {
				t.Fatal(err)
			}
			var broken []string
			for _, e := range CheckRules(m, []string{"use/start", "operate/setup"}) {
				broken = append(broken, e.Error())
			}
			got := strings.Join(broken, "\n")
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
	m, err := Load(small(), "/docs/")
	if err != nil {
		t.Fatal(err)
	}
	got := CheckRules(m, []string{"use/start", "use/tokens", "operate/setup", "use/gone"})
	if len(got) != 1 || !strings.Contains(got[0].Error(), "use/gone: listed as not rewritten") {
		t.Errorf("got %v", got)
	}
}

// addMissingIllustrations keeps the illustrated manual loadable when the page under test leaves out its diagram or its shot: a
// drawing or a shot no page shows is refused by Load, so the one the body does not show goes.
func addMissingIllustrations(f fstest.MapFS, body string) {
	if !strings.Contains(body, "mermaid") {
		for k := range f {
			if strings.HasPrefix(k, DiagramDir+"/") {
				delete(f, k)
			}
		}
	}
	if !strings.Contains(body, "../shots/") {
		for k := range f {
			if strings.HasPrefix(k, ShotDir+"/") {
				delete(f, k)
			}
		}
	}
}
