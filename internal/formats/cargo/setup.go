package cargo

import "github.com/guided-traffic/quader/internal/formats"

// ClientCargo is the one client of the format (R-CARGO-021): Cargo reads, publishes and yanks through the same registry.
const ClientCargo = "cargo"

// clients are the clients of the format: Cargo 1, the release of the e2e set's client image (R-CARGO-021, R-CARGO-027).
func clients() []formats.Client {
	return []formats.Client{{ID: ClientCargo, DisplayName: "Cargo", Versions: []string{"1"}}}
}

// The names the templates spell although they read like a credential (kit check 8): Cargo's credential provider and the end of its
// variable CARGO_REGISTRIES_<NAME>_TOKEN. Neither is a value.
const (
	providerToken = "cargo:token" //nolint:gosec // the name of Cargo's credential provider, not a credential
	tokenVarEnd   = "_TOKEN"      //nolint:gosec // the end of the name of an environment variable, not a credential
)

func optionNames() []string { return []string{providerToken, tokenVarEnd} }

// registryName is the template expression of the registry's name (registryname of formats.SetupFuncs, Q-CARGO-62): the repository
// key as Cargo takes it, "quader" in a guide that names no repository.
const registryName = "{{registryname .Key}}"

// login is the line that gives Cargo the token: printf is a builtin of the shell, so the token stands in no command line the process list
// shows, and `cargo login` reads it from standard input and keeps it by the registry's credential provider (Q-CARGO-21).
const login = `printf '%s\n' "` + formats.SetupTokenRef + `" | cargo login --registry ` + registryName + "\n"

// SetupTemplates are the client setup snippets of R-CARGO-022 (Q-CARGO-21): `~/.cargo/config.toml` names the registry by its sparse index
// and the credential provider `cargo:token`; a remote and a virtual repository also replace crates-io, so every crate comes through Quader;
// `cargo login` takes the token on standard input; `cargo add` with `--registry` for the organization's crates, without it for crates.io's
// through a remote; `publish = [...]` in Cargo.toml and `cargo publish --registry`. A template sees [formats.SetupData] and never a token:
// the credential is the reference the shell expands, in a line the API drops for a reader who asked for snippets without one.
//
// A repository open to anonymous readers (`auth-required` false, Q-CARGO-67) gets no login among the configure snippets: Cargo reads it
// without a token. Its publish still needs one, so the publish snippet logs in first. The API shows a publish only to a caller who may
// deploy there, so a remote never shows it, and a virtual repository's goes to its deploy target (R-CARGO-020).
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	registry := "[registries." + registryName + "]\nindex = \"sparse+{{.RegistryURL}}\"\ncredential-provider = \"" + providerToken + "\"\n"
	replace := registry + "\n[source.crates-io]\nreplace-with = \"" + registryName + "\"\n"
	configLogin := "{{if .RequiresAuth}}" + login + "{{end}}"
	// The publish needs the token the configure snippets give only to a repository that is not open to anonymous readers.
	publish := "{{if and (not .RequiresAuth) (not .Anonymous)}}" + login + "{{end}}cargo publish --registry " + registryName + "\n"
	local := []formats.Class{formats.Local}
	writable := []formats.Class{formats.Local, formats.Virtual}
	throughQuader := []formats.Class{formats.Remote, formats.Virtual}
	const config = "~/.cargo/config.toml"
	return []formats.SetupTemplate{
		{ID: "cargo.config.configure", Client: ClientCargo, Section: "configure", Lang: "ini", File: config, FileIs: formats.FilePart, Template: registry, Classes: local},
		{ID: "cargo.config-replace.configure", Client: ClientCargo, Section: "configure", Lang: "ini", File: config, FileIs: formats.FilePart, Template: replace, Classes: throughQuader},
		{ID: "cargo.login.configure", Client: ClientCargo, Section: "configure", Lang: "shell", Template: configLogin},
		// The organization's crates name the registry, so Cargo.lock and the line Quader stores name it too (H-4060); crates.io's crates
		// through a remote need no flag, as the replacement serves them.
		{ID: "cargo.install", Client: ClientCargo, Section: "install", Lang: "shell", Template: "cargo add " + formats.SetupPackageRef + " --registry " + registryName + "\n", Classes: writable},
		{ID: "cargo.remote.install", Client: ClientCargo, Section: "install", Lang: "shell", Template: "cargo add " + formats.SetupPackageRef + "\n", Classes: []formats.Class{formats.Remote}},
		{ID: "cargo.cargotoml.publish", Client: ClientCargo, Section: "publish", Lang: "ini", File: "Cargo.toml", FileIs: formats.FilePart, Template: "[package]\npublish = [\"" + registryName + "\"]\n", Classes: writable},
		{ID: "cargo.publish", Client: ClientCargo, Section: "publish", Lang: "shell", Template: publish, Classes: writable},
	}
}
