{{if and (eq .Client "conda") (eq .Project "t")}}conda cannot read a repository of the project `t`; mamba and pixi install from it as any other.
{{else}}{{if eq .Client "pixi"}}`pixi add <package>` adds the package to the workspace and writes `pixi.lock` with each file's address and `sha256`. `pixi add "<package>==<version>"` pins a version.{{else}}`{{.Client}} install <package>` resolves through the configured channel and installs into the active environment; `{{.Client}} install "<package>==<version>"` pins a version. `{{.Client}} search <package>` lists what the channel holds of a name.{{end}}
{{if eq .Class "remote"}}
The first install of a package fetches its file from the upstream; later installs are answered from Quader.{{end}}
`conda search -c {{.RegistryURL}} <package>` checks the setup: it lists the versions and builds the repository serves, or says why it cannot read it.
{{end}}
