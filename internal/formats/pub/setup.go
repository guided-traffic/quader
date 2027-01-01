package pub

import "github.com/guided-traffic/quader/internal/formats"

// The clients of the format (R-PUB-024): dart pub, and flutter pub, which runs the Flutter SDK's own dart pub under its own commands and
// shares its configuration and tokens. The versions are what the e2e set ran (R-PUB-027): Dart 3; no Flutter SDK was run.
const (
	ClientDart    = "dart"
	ClientFlutter = "flutter"
)

func clients() []formats.Client {
	return []formats.Client{{ID: ClientDart, DisplayName: "Dart (dart pub)", Versions: []string{"3"}}, {ID: ClientFlutter, DisplayName: "Flutter (flutter pub)"}}
}

// tokenCommand is the client's command that stores a token or its variable's name: it reads like a credential to kit check 8 and is none.
const tokenCommand = "pub token add" //nolint:gosec // a command, not a credential

func optionNames() []string { return []string{tokenCommand} }

// The examples the reader replaces, and the file every snippet of a pubspec is for.
const (
	examplePackage    = "acme_core"
	exampleConstraint = "^1.2.0"
	pubspecFile       = "pubspec.yaml"
)

// SetupTemplates are the client setup snippets of R-PUB-025 (Q-PUB-30, Q-PUB-54), the same for dart and flutter but for the command. A
// template sees [formats.SetupData] and never a token.
//
//	remote, virtual  PUB_HOSTED_URL: the default host of every package of the project; hosted: of one dependency as the second way
//	local            hosted: of one dependency, the others from the default host: the repository holds the team's packages alone
//	every class      pub token add: with the name of the variable the token stands in (--env-var), which is all the client keeps; without
//	                 one the client asks for the token on standard input. The token stands in no snippet in either mode
//	                 pub add: through a remote or a virtual repository the plain form, from a local one with hosted:
//	local, virtual   publish_to of the pubspec and pub publish; a virtual's publish reaches its deploy target (R-PUB-019)
//
// The descriptor of pub add follows a ":", which every SDK with tokens reads; SDK 3.14 writes "@" in its help and reads both.
func (f *Format) SetupTemplates() []formats.SetupTemplate {
	var out []formats.SetupTemplate
	for _, client := range []string{ClientDart, ClientFlutter} {
		out = append(out, clientTemplates(client)...)
	}
	return out
}

// clientTemplates are the snippets of one client, whose ID is its command.
func clientTemplates(client string) []formats.SetupTemplate {
	local := []formats.Class{formats.Local}
	writable := []formats.Class{formats.Local, formats.Virtual}
	throughQuader := []formats.Class{formats.Remote, formats.Virtual}
	tokenAdd := client + " " + tokenCommand + " {{shell .RegistryURL}}{{with .TokenVariable}} --env-var {{.}}{{end}}\n"
	hosted := "dependencies:\n  " + examplePackage + ":\n    hosted: {{.RegistryURL}}\n    version: " + exampleConstraint + "\n"
	hostedExamples := []string{examplePackage, exampleConstraint}
	return []formats.SetupTemplate{
		{ID: client + ".env.configure", Client: client, Section: "configure", Lang: "shell", Classes: throughQuader, Template: "export PUB_HOSTED_URL={{shell .RegistryURL}}\n"},
		{ID: client + ".env-powershell.configure", Client: client, Section: "configure", Lang: "powershell", Classes: throughQuader, Template: "$env:PUB_HOSTED_URL = \"{{.RegistryURL}}\"\n"},
		{ID: client + ".hosted-local.configure", Client: client, Section: "configure", Lang: "yaml", File: pubspecFile, FileIs: formats.FilePart, Classes: local, Template: hosted, Examples: hostedExamples},
		{ID: client + ".token.configure", Client: client, Section: "configure", Lang: "shell", Template: "{{if .RequiresAuth}}" + tokenAdd + "{{end}}"},
		{ID: client + ".hosted.configure", Client: client, Section: "configure", Lang: "yaml", File: pubspecFile, FileIs: formats.FilePart, Classes: throughQuader, Template: hosted, Examples: hostedExamples},
		{
			ID: client + ".install", Client: client, Section: "install", Lang: "shell", Classes: throughQuader,
			Template: client + " pub add " + formats.SetupPackageRef + "\n", VersionSpec: ":" + formats.SetupVersionRef,
		},
		{
			// The descriptor is one argument in double quotes, which hold the package and the version (InString).
			ID: client + ".local.install", Client: client, Section: "install", Lang: "shell", InString: true, Classes: local, PackageExample: examplePackage,
			Template: client + ` pub add "` + formats.SetupPackageRef + ":{hosted: {{.RegistryURL}}, version: " + formats.SetupVersionRef + "}\"\n",
		},
		{ID: client + ".pubspec.publish", Client: client, Section: "publish", Lang: "yaml", File: pubspecFile, FileIs: formats.FilePart, Classes: writable, Template: "publish_to: {{.RegistryURL}}\n"},
		{
			// A repository open to anonymous readers got no token among the configure snippets; a publish always needs one.
			ID: client + ".publish", Client: client, Section: "publish", Lang: "shell", Classes: writable,
			Template: "{{if and (not .RequiresAuth) (not .Anonymous)}}" + tokenAdd + "{{end}}" + client + " pub publish\n",
		},
	}
}
