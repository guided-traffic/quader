{{if .Anonymous}}You are reading this guide without signing in. {{if .Repository}}`{{.Repository}}` is open to anonymous readers, so your client needs no credential to restore from it.{{else}}A repository that is open to anonymous readers needs no credential to restore from.{{end}} Pushing, unlisting, relisting and deleting always need a token: sign in to Quader to see how to create one and how your client sends it.
{{else}}Your client signs in with a Quader token, never with your password.

- A **personal access token** is yours: create it under Profile, Personal tokens. Limit it to the repositories and actions it needs and give it an expiry: restoring needs read, pushing and relisting also deploy, unlisting and deleting delete.
- A **service-account token** belongs to a service account, for CI jobs and other automation. An administrator creates the account and its tokens.

The token goes to Quader in two places.

{{if eq .Client "powershell" "chocolatey"}}- **As the password of Basic authentication** for every read, with any user name. {{if eq .Client "powershell"}}PSResourceGet sends `-Credential`{{else}}The Chocolatey CLI sends the password of the source{{end}} only after Quader has answered a request with `401`, so each read of a repository that asks for a credential costs two requests. A repository that is open to anonymous readers is read without it.
- **As the API key** for a push ({{if eq .Client "powershell"}}`-ApiKey` of `Publish-PSResource`, `-NuGetApiKey` of `Publish-Module`{{else}}`--api-key` of `choco push`{{end}}). Quader accepts the token as the whole key or after the last colon (`ci:<token>`). The session cookie of the browser is never accepted for a push.
{{else}}- **As the password of Basic authentication** for everything a restore does, with any user name. NuGet sends the credential of the `nuget.config` only after Quader has answered a request with `401`; since NuGet 6.7 it sends it with the first request of every resource of the source. A repository that is open to anonymous readers is read without it, unless an administrator turned on forced authentication for it.
- **As the API key** for push, unlist, relist and delete. The API key is the credential of those four operations (`--api-key` of `dotnet nuget push` and `dotnet nuget delete`, `-ApiKey` of nuget.exe). Quader accepts the token as the whole key or after the last colon (`ci:<token>`), so a key written as `<user name>:<token>` works too. A key that is no token, such as the placeholder `az` that some CI templates pass, is ignored and the credential of the `nuget.config` applies. The session cookie of the browser is never accepted for these operations.
{{end}}

### Keep the token in {{.TokenEnvVar}}

The snippets read the token from the environment variable `{{.TokenEnvVar}}`, which the shell or NuGet expands itself when the command runs.{{if not (eq .Client "powershell" "chocolatey")}} The `nuget.config` then holds no secret and can be committed.{{end}} Never commit a file that holds the token itself: the client setup page writes a token into its snippets when you create or paste one there, and such a file belongs in your home directory or another place outside version control. An API key is a full Quader token, so give the key of a CI job only the deploy permission on the one repository it pushes to, and let it expire.

### In CI

Store a service-account token with only the permissions the job needs as a masked, protected CI/CD variable named `{{.TokenEnvVar}}`, and {{if eq .Client "powershell" "chocolatey"}}run the configure snippet in the job{{else}}commit the `nuget.config` of the snippet; the job needs nothing else{{end}}. In GitLab CI the job needs no stored token at all: it exchanges its job ID token at `/api/v1/auth/oidc/token` for a CI token that lives minutes, exports it as `{{.TokenEnvVar}}` and revokes it as its last step. An Owner of your Quader project or an administrator writes the identity mapping that decides what such a token may do; the manual's page GitLab CI pipelines shows the exchange.

### Checking the sign-in

`printf 'user = "any:%s"\n' "${{.TokenEnvVar}}" | curl --config - <address>` on the address of {{if eq .Client "powershell" "chocolatey"}}the v2 feed{{else}}the service index{{end}} answers `200` with a valid token; curl reads the credential from standard input, so it is no argument of curl. A missing, expired or revoked token answers `401` with the challenge `Basic realm="quader"`; a token that lacks the permission answers `403`.{{if eq .Client "dotnet"}} `dotnet restore -v n` prints the sources it asked and the status of every request.{{else if eq .Client "nuget"}} `nuget list Acme -Source quader` lists the packages the token may see.{{else if eq .Client "powershell"}} `Find-PSResource -Name * -Repository quader -Credential $cred` lists the packages the token may see.{{else if eq .Client "chocolatey"}} `choco search --source quader` lists the packages the token may see.{{else}} Visual Studio reports a source it cannot read in the Package Manager Output window, with NuGet's `NU1301` and the status of the request.{{end}}
{{end}}
