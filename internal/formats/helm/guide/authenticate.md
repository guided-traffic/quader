Helm and the push plugin send HTTP Basic credentials. Quader takes a Quader token as the password whatever the user name is; the snippets use `quader`.

`helm repo add --username quader --password-stdin` reads the token from standard input, so it stands in no command line your shell's history or the process list keeps. Helm writes it into its `repositories.yaml` (`helm env HELM_REPOSITORY_CONFIG` names the file), in plain text: keep the file yours. Helm sends it only to the repository's own host, and Quader's index names every archive on that host. {{if eq .Client "helm-push"}}`helm cm-push` reads the same entry of `repositories.yaml`.{{else}}`helm dependency update` finds the credentials of a dependency's `repository` URL among the repositories `helm repo add` stored.{{end}}
{{if .Anonymous}}
A repository that is open to anonymous readers needs no credential to install from. Publishing always needs a token.{{else}}
A token that is present and wrong is refused with `401`; it never falls back to anonymous access. When a token expires, run `helm repo add` again with `--force-update` and the new one.{{end}}
