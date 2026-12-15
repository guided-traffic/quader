`go env -w` keeps a setting for every project of your user:

- `go env -w GOPROXY={{.RegistryURL}}` sends every module request to this repository, and nowhere else.
- `go env -w GOSUMDB='sum.golang.org {{.RegistryURL}}sumdb/sum.golang.org'` makes the go command check modules against sum.golang.org through this repository, never by a connection of its own. Where the repository does not pass the database through, the check fails instead of leaving Quader. For a remote of another checksum database, the value is `'<its verifier key> {{.RegistryURL}}sumdb/<its name>'`.{{if ne .Class "remote"}}
- `go env -w GONOSUMDB=<prefixes>` names the prefixes of your organization's modules, comma-separated. Your modules are in no public checksum database, so without this line the go command fails on them.{{end}}

Left out on purpose:

- **Credentials in the `GOPROXY` URL**: they would stand in `go env`, in shell histories and in CI logs. The token goes into `~/.netrc`.
- **`GOPRIVATE`**: it also sets `GONOPROXY`, which makes the go command fetch those modules from their version control, past Quader.
- **`,direct`**: a module no member holds would come from its version control, past Quader's rules and scans.
- **`GOSUMDB=off`**: it turns the check off for every module, the public ones too.
- **`GOFLAGS=-mod=mod`**: it decides whether the go command may change `go.mod`, not where modules come from.

In CI, set them as variables of the job (`GOPROXY: {{.RegistryURL}}`) in place of `go env -w`.
