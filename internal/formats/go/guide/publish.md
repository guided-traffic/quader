A version is the zip of the module's files at its tag, below `<module>@<version>/`. `git archive` writes it as the go command does:

```shell
git -c core.autocrlf=input -c core.eol=lf archive --format=zip --prefix=git.example.com/acme/lib@v1.4.0/ -o lib.zip v1.4.0
```

`curl -T lib.zip {{.RegistryURL}}git.example.com/acme/lib/@v/v1.4.0.zip` sends it, with the token from its configuration on standard input, never on the command line. A module path with capital letters is case-encoded in the URL: `github.com/Azure/sdk` is `github.com/!azure/sdk`.

A module in a folder of its repository, tagged `<folder>/<version>`, zips the folder: `git archive … lib/v1.4.0:lib`. When the folder has no `LICENSE` of its own, the go command adds the repository's root `LICENSE` to its zip; add it too (`--add-file`), or the zip's hash is not the one `go mod download` computes.

Quader reads the zip and its `go.mod`, refuses a zip the go command would refuse, and stores each version once: the same files again are answered `200`, other files `409`.{{if eq .Class "virtual"}} The virtual repository passes the upload to its deployment target.{{end}} A person can also upload a zip on the repository's page with **Upload module**.
