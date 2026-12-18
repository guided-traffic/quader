{{if eq .Client "powershell"}}PowerShell reads the repository's NuGet v2 feed, whose address ends in `/v2`: that end is how PSResourceGet tells a v2 repository. `Register-PSResourceRepository` registers it for your user under the name `quader`, and `-Trusted` installs from it without a prompt.{{if not .Anonymous}} The snippet keeps the token in `$cred` for the session; every command that reads names it with `-Credential $cred`, and a push sends the token as its API key instead.{{end}}

PowerShellGet, the client of `Install-Module`, is offered only for a repository readable without signing in: against one that asks for a credential it finds nothing, with or without `-Credential`. Use PSResourceGet there.
{{else}}The Chocolatey CLI reads the repository's NuGet v2 feed, whose address ends in `/v2`. `choco source add` adds it as the source `quader`{{if not .Anonymous}}, with the token as the source's password, which the CLI sends when Quader asks for a credential. The CLI takes the password only as an argument: other users of the machine see it in the process list while the command runs{{end}}.
{{end}}{{if .Anonymous}}
You are not signed in, so the snippets carry no credential. They work for repositories that are open to anonymous readers.
{{end}}
### One source, and no other

{{if eq .Client "powershell"}}PSResourceGet keeps the PowerShell Gallery registered as `PSGallery`, and a command without `-Repository` searches every registered repository, so the snippets name `-Repository quader`.{{else}}The Chocolatey CLI keeps the community repository as the source `chocolatey` and reads every enabled source unless a command names `--source`. `choco source disable --name chocolatey` leaves Quader the only one.{{end}} {{if eq .Class "virtual"}}With a virtual repository as the only source, public packages come through Quader as well, and a package of the same ID elsewhere cannot slip in.{{else}}Public packages come through Quader from a virtual repository with a remote of {{if eq .Client "powershell"}}the PowerShell Gallery{{else}}the community repository{{end}} among its members; make it the only source.{{end}}

The address of {{if .Repository}}`{{.Repository}}`{{else}}a repository{{end}} is `{{.RegistryURL}}v2`.
