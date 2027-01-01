package manifest

import "testing"

// TestR_SIG_084_TheRepositoryIsNormalizedAsNpmWritesIt: the spellings package.json allows for a GitHub repository all name
// https://github.com/acme/tools, the Source Repository URI its provenance's certificate carries; GitLab's and an scp-like address keep their
// host; a member that names no repository so read gives "", which no certificate names. Unit, milliseconds, strings.
func TestR_SIG_084_TheRepositoryIsNormalizedAsNpmWritesIt(t *testing.T) {
	const want = "https://github.com/acme/tools"
	for _, raw := range []string{
		`"git+https://github.com/acme/tools.git"`,
		`"git://github.com/acme/tools.git"`,
		`"github:acme/tools"`,
		`"acme/tools"`,
		`{"type":"git","url":"git+https://github.com/acme/tools.git"}`,
		`{"url":"https://github.com/acme/tools","URL":"https://github.com/acme/other","directory":"a","directory":"b"}`,
		`"https://github.com/acme/tools.git"`,
		`"git+ssh://git@github.com/acme/tools.git"`,
		`"git@github.com:acme/tools.git"`,
		`"https://GitHub.com/acme/tools/"`,
		`"https://github.com/acme/tools#main"`,
		` "  https://github.com/acme/tools  " `,
	} {
		if got := RepositoryURL([]byte(raw)); got != want {
			t.Errorf("RepositoryURL(%s) = %q, want %q", raw, got, want)
		}
	}
	for raw, want := range map[string]string{
		`"gitlab:acme/group/tools"`:                 "https://gitlab.com/acme/group/tools",
		`"git+https://gitlab.example:8443/a/b.git"`: "https://gitlab.example:8443/a/b",
		`"git@gitlab.com:acme/tools.git"`:           "https://gitlab.com/acme/tools",
		`"https://github.com/Acme/Tools"`:           "https://github.com/Acme/Tools",
	} {
		if got := RepositoryURL([]byte(raw)); got != want {
			t.Errorf("RepositoryURL(%s) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{
		``, `null`, `42`, `{}`, `{"url":7}`, `["acme/tools"]`, `""`,
		`{"URL":"acme/tools"}`, `{"url":"acme/other","url":"acme/tools"}`, `{"url":["acme/tools"]}`,
		`"file:../tools"`, `"bitbucket:acme/tools"`, `"gist:11081aaa281"`, `"ftp://github.com/acme/tools"`,
		`"https://user:secret@github.com/acme/tools"`, `"https://github.com/"`, `"https://github.com/acme/tools?x=1"`,
		`"ssh://root@github.com/acme/tools"`, `"tools"`,
	} {
		if got := RepositoryURL([]byte(raw)); got != "" {
			t.Errorf("RepositoryURL(%s) = %q, want none", raw, got)
		}
	}
}
