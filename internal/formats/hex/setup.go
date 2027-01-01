package hex

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format's setup (R-HEX-021, R-HEX-022), each with the major the e2e set runs (Q-HEX-30): Mix with the Hex client
// and rebar3. Gleam reads hex.pm's addresses from constants and is no client (Q-HEX-30); rebar3_hex's publish sends Mix's request and is
// not offered apart.
const (
	ClientMix    = "mix"
	ClientRebar3 = "rebar3"
)

func clients() []formats.Client {
	return []formats.Client{
		{ID: ClientMix, DisplayName: "Mix", Versions: []string{"1"}},
		{ID: ClientRebar3, DisplayName: "rebar3", Versions: []string{"3"}},
	}
}

// The names the templates spell although they read like a credential (kit check 8): the variables Hex reads the token from. Neither is
// a value.
func optionNames() []string { return []string{envReposKey, envAPIKey} }

// The variables of Hex's clients (Q-HEX-8, Q-HEX-31): HEX_REPOS_KEY is the key Mix and rebar3 send without a scheme with every read of
// a repository, HEX_API_KEY the one `mix hex.publish` sends, HEX_API_URL its API.
const (
	envReposKey = "HEX_REPOS_KEY" //nolint:gosec // the name of a variable, not a credential
	envAPIKey   = "HEX_API_KEY"   //nolint:gosec // the name of a variable, not a credential
)

// The examples of the snippets, the reader's to replace (R-API-030): a package of the organization's own and a public one a remote of
// hex.pm serves.
const (
	setupExample  = "acme_hello"
	examplePublic = "jason"
)

// keyExample is what the rebar3 snippet shows in the key's place where it knows no key: in the guide of a class, and for a repository
// without a primary key. The reader puts the content of the repository's public_key there.
const keyExample = "-----BEGIN PUBLIC KEY-----\n…\n-----END PUBLIC KEY-----\n"

// SetupTemplates are the client setup snippets of R-HEX-022 (Q-HEX-9, Q-HEX-31, Q-HEX-32, Q-HEX-33):
//
//	every client      the token in HEX_REPOS_KEY, a variable Hex reads and keeps nowhere: exported where the repository asks for a
//	                  credential, never written into a file
//	Mix               the repository's public key fetched once with curl, then `mix hex.repo set hexpm` with the address, the key
//	                  file and --no-oauth-exchange, without which Mix sends the token to hex.pm's API (H-4450); never --auth-key,
//	                  which stores the token in hex.config (H-4462)
//	rebar3            ~/.config/rebar3/rebar.config: the address as rebar_packages_cdn, hexpm's entry with the repository's
//	                  primary key in its text, no root keys and no OAuth exchange
//	install           the line of mix.exs and of rebar.config with the package and its version: Hex has no command that adds one
//	local, virtual    `mix hex.publish` with HEX_API_URL, the repository's API, and the token exported in HEX_API_KEY on a line of its
//	                  own, which a reader without a credential does not get while the command stays
//
// No snippet names HEX_MIRROR, HEX_UNSAFE_REGISTRY or HEX_NO_VERIFY_REPO_ORIGIN (Q-HEX-33). A template sees [formats.SetupData] and
// never a token: the credential is the reference the shell expands, in a line the API drops for a reader who asked for snippets without
// one. A repository open to anonymous readers, and a reader who asked for no credential, get no line that exports or sends it. The API
// shows the publish only to a caller who may deploy there, and a virtual repository's reaches its deploy target (R-HEX-020).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	const authed = "{{if and .RequiresAuth (not .Anonymous)}}"
	export := authed + "export " + envReposKey + `="` + formats.SetupTokenRef + `"` + "\n{{end}}"
	keyFile := `quader-{{or .Key "hex"}}.pem`
	mix := `curl -fsS` + authed + ` -H "Authorization: $` + envReposKey + `"{{end}} -o ` + keyFile + ` {{shell (print .RegistryURL "public_key")}}` + "\n" +
		`mix hex.repo set hexpm --url {{shell (trimslash .RegistryURL)}} \` + "\n" +
		`  --public-key ` + keyFile + ` --no-oauth-exchange` + "\n"
	rebar3 := `{rebar_packages_cdn, "{{trimslash .RegistryURL}}"}.` + "\n" +
		`{hex, [{repos, [#{name => <<"hexpm">>,` + "\n" +
		`                  repo_public_key => <<"{{with .PublicKey}}{{.}}{{else}}` + keyExample + `{{end}}">>,` + "\n" +
		`                  repo_root_keys => undefined,` + "\n" +
		`                  oauth_exchange => false}]}]}.` + "\n"
	publish := "export " + envAPIKey + `="` + formats.SetupTokenRef + `"` + "\n" + envAPIURL + `={{shell (print .RegistryURL "api")}} mix hex.publish` + "\n"
	writable, remote := []formats.Class{formats.Local, formats.Virtual}, []formats.Class{formats.Remote}
	install := func(id, client, file, tpl, example string, classes []formats.Class) formats.SetupTemplate {
		return formats.SetupTemplate{
			ID: id, Client: client, Section: "install", Lang: "text", File: file, FileIs: formats.FilePart, Template: tpl, PackageExample: example, Classes: classes,
		}
	}
	mixDep := `{:` + formats.SetupPackageRef + `, "~> ` + formats.SetupVersionRef + `"}` + "\n"
	rebarDep := `{deps, [{` + formats.SetupPackageRef + `, "` + formats.SetupVersionRef + `"}]}.` + "\n"
	return []formats.SetupTemplate{
		{ID: "mix.env.configure", Client: ClientMix, Section: "configure", Lang: "shell", Template: export},
		{ID: "mix.repo.configure", Client: ClientMix, Section: "configure", Lang: "shell", Template: mix},
		install("mix.install", ClientMix, "mix.exs", mixDep, setupExample, writable),
		install("mix.remote.install", ClientMix, "mix.exs", mixDep, examplePublic, remote),
		{ID: "mix.publish", Client: ClientMix, Section: "publish", Lang: "shell", Template: publish, Classes: writable},
		{ID: "rebar3.env.configure", Client: ClientRebar3, Section: "configure", Lang: "shell", Template: export},
		{
			ID: "rebar3.config.configure", Client: ClientRebar3, Section: "configure", Lang: "text", File: "~/.config/rebar3/rebar.config", FileIs: formats.FilePart,
			Template: rebar3, Examples: []string{keyExample},
		},
		install("rebar3.install", ClientRebar3, "rebar.config", rebarDep, setupExample, writable),
		install("rebar3.remote.install", ClientRebar3, "rebar.config", rebarDep, examplePublic, remote),
	}
}

// envAPIURL is the variable `mix hex.publish` reads its API's address from (Q-HEX-11).
const envAPIURL = "HEX_API_URL"
