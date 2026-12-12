package ollama

import (
	"strings"
	"testing"
	"text/template"

	"github.com/guided-traffic/quader/internal/formats"
)

// snippets runs the setup templates over the data as the API runs them, the quoting functions as identities (the API's own, tested
// there), and returns each non-empty snippet by its template ID.
func snippets(t *testing.T, d formats.SetupData) map[string]string {
	t.Helper()
	out := map[string]string{}
	id := func(v string) string { return v }
	for _, st := range New().SetupTemplates() {
		tp, err := template.New(st.ID).Option("missingkey=error").Funcs(template.FuncMap{"shell": id}).Funcs(formats.SetupFuncs()).Parse(st.Template)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if err := tp.Execute(&b, d); err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(b.String()) != "" {
			out[st.ID] = b.String()
		}
	}
	return out
}

// TestR_OLL_019_TheSetupOfABoundHost: with a bound host the setup pulls and pushes by the host's name and says where the server's key is;
// a host at a private address adds the proxy; an anonymous reader gets no key; a repository bound to no host shows no command and names
// the value that binds one.
func TestR_OLL_019_TheSetupOfABoundHost(t *testing.T) {
	const host = "ollama.quader.example.com"
	base := formats.SetupData{Repository: "team/ollama", BoundHost: host, RequiresAuth: true}

	got := snippets(t, base)
	if pull := got["ollama.install"]; pull != "ollama pull "+host+"/"+formats.SetupPackageRef+"\n" {
		t.Errorf("install = %q", pull)
	}
	if push := got["ollama.publish"]; !strings.Contains(push, "ollama cp llama3.2:3b "+host+"/team/llama3.2:3b\n") ||
		!strings.Contains(push, "ollama push "+host+"/team/llama3.2:3b\n") {
		t.Errorf("publish = %q", push)
	}
	if key := got["ollama.key.configure"]; !strings.Contains(key, "/usr/share/ollama/.ollama/id_ed25519.pub") || !strings.Contains(key, "Ollama keys") {
		t.Errorf("key = %q, want the server's key and where it is registered", key)
	}
	if _, ok := got["ollama.proxy.configure"]; ok {
		t.Error("a public host shows the proxy")
	}

	private := base
	private.BoundHostPrivate = true
	if proxy := snippets(t, private)["ollama.proxy.configure"]; !strings.Contains(proxy, "HTTPS_PROXY") || !strings.Contains(proxy, "NO_PROXY") {
		t.Errorf("proxy = %q, want HTTPS_PROXY and NO_PROXY", proxy)
	}

	anonymous := base
	anonymous.Anonymous, anonymous.RequiresAuth = true, false
	if _, ok := snippets(t, anonymous)["ollama.key.configure"]; ok {
		t.Error("an anonymous reader is told to register a key")
	}

	unbound := snippets(t, formats.SetupData{Repository: "team/ollama", RequiresAuth: true})
	if len(unbound) != 1 || strings.Contains(unbound["ollama.install"], "ollama pull") ||
		!strings.Contains(unbound["ollama.install"], "#   ollama.example.com: team/ollama") {
		t.Errorf("unbound = %q, want the note that names the value alone", unbound)
	}
}
