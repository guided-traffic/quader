{{if .Anonymous}}You are reading this guide without signing in. {{if .Repository}}`{{.Repository}}` is open to anonymous readers, so your client needs no credential to install from it.{{else}}A repository that is open to anonymous readers needs no credential to install from.{{end}} Publishing, changing dist-tags and unpublishing always need a token: sign in to Quader to see how to create one and how your client sends it.
{{else}}Your client signs in with a Quader token, never with your password.

- A **personal access token** is yours: create it under Profile, Personal tokens. Limit it to the repositories and actions it needs and give it an expiry: installing needs read, publishing and changing dist-tags also deploy, unpublishing delete.
- A **service-account token** belongs to a service account, for CI jobs and other automation. An administrator creates the account and its tokens.

The client sends the token as a bearer token (`_authToken` in `.npmrc`, `npmAuthToken` in `.yarnrc.yml`) or as the password of Basic authentication, with any user name.

### Keep the token in {{.TokenEnvVar}}

The snippets read the token from the environment variable `{{.TokenEnvVar}}`, which the client expands itself when it runs. The configuration file then holds no secret and can be committed. Never commit a file that holds the token itself: the client setup page writes a token into its snippets when you create or paste one there, and such a file belongs in your home directory or another place outside version control.

### In CI

Store a service-account token with only the permissions the job needs as a masked, protected CI/CD variable named `{{.TokenEnvVar}}`, and commit the configuration of the snippet; the job needs nothing else. In GitLab CI the job needs no stored token at all: it exchanges its job ID token at `/api/v1/auth/oidc/token` for a CI token that lives minutes, exports it as `{{.TokenEnvVar}}` and revokes it as its last step. An Owner of your Quader project or an administrator writes the identity mapping that decides what such a token may do; the manual's page GitLab CI pipelines shows the exchange.

### Logging in with the client

{{if eq .Client "npm"}}`npm login --registry=<address>` opens a page of Quader in your browser; approve the login there and npm stores a token of yours. `npm login --auth-type=legacy` asks for a user name and a password instead: type any name and an existing token as the password. `npm logout` revokes the token it stored.{{else if eq .Client "pnpm"}}pnpm 10 hands `pnpm login` to npm: it opens a page of Quader in your browser, and with `--auth-type=legacy` it takes an existing token as the password. pnpm 11 and 12 log in through the browser only. pnpm 12 checks Quader's certificate against the system's trust store or the bundle in `SSL_CERT_FILE`, never `NODE_EXTRA_CA_CERTS`: with a private CA, add the CA to the system's store or point `SSL_CERT_FILE` at a bundle that holds it.{{else if eq .Client "yarn"}}`yarn npm login` asks for a user name and a password: type any name and an existing token as the password. Yarn stores the token in `~/.yarnrc.yml`, in an entry of its own under `npmRegistries` whose `npmAlwaysAuth` is off unless set and outweighs the project's. Add `npmAlwaysAuth: true` to that entry, or Yarn reads anonymously and a repository that is not public answers `401`.{{else}}`yarn login` only stores a name on your machine and signs nothing in: put the token into the configuration as the snippet shows.{{end}}

### Checking the sign-in

{{if eq .Client "npm"}}`npm whoami` prints your Quader name (`sa:<name>` for a service account), and `npm ping` succeeds with a valid token.{{else if eq .Client "pnpm"}}`pnpm whoami` prints your Quader name (`sa:<name>` for a service account), and `pnpm ping` succeeds with a valid token.{{else if eq .Client "yarn"}}`yarn npm whoami` prints your Quader name (`sa:<name>` for a service account).{{else}}Yarn Classic has no command that prints who you are; an install from a repository that is not open to anonymous readers fails with `401` while the token is missing or wrong.{{end}} A missing, expired or revoked token answers `401`, and Quader never asks the client for a one-time password.
{{end}}