wkg has no login command. It reads the user name and the token from `WKG_OCI_USERNAME` and `WKG_OCI_PASSWORD`, and without them the credential `docker login` stored for the host. The snippet exports both variables in your shell, so the token is on no command line and in no file; a new shell needs them again, or put the lines in your shell's profile.

The user name is recorded and ignored: Quader checks the token only.{{if not .Anonymous}} The snippet reads the token from the environment variable `{{.TokenEnvVar}}`; the variable has to be set before you run it.{{end}}
{{if .Anonymous}}
You are not signed in, so the snippet carries no credential and reads the token from your terminal without showing it. Pulling from a repository that is open to anonymous readers needs no credential at all; pushing always does.
{{end}}
wkg speaks HTTPS. `--insecure <host>` (or `WKG_OCI_INSECURE`) allows plain HTTP for a host; a Quader served with TLS never needs it.
