{{if .Anonymous}}This repository is open to anonymous readers: conda, mamba and pixi read it without a credential. A publish always needs a token.
{{else}}conda, mamba and pixi read credentials from `~/.netrc` and send them as HTTP Basic with every request, before any challenge. Quader takes a Quader token as the password whatever the user name is; the snippets use `quader`. The line names the host alone, without a port: each client looks it up that way.

The snippet writes the line with `printf`, a builtin of the shell, so the token stands in no command line the process list shows. `~/.netrc` keeps it in plain text: the snippet makes the file yours alone. On Windows conda reads `%USERPROFILE%\_netrc`.

In CI, run the same lines in the job before the client runs, with the token in the secret variable `{{.TokenEnvVar}}`.

A token that is present and wrong is refused with `401`; it never falls back to anonymous access.{{end}}
