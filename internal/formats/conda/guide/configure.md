{{$cf := and (not .Bastion) (index .UpstreamOn "conda-forge")}}{{$bc := and (not .Bastion) (index .UpstreamOn "bioconda")}}{{if and (eq .Client "conda") (eq .Project "t")}}conda reads `/t/<name>` anywhere in a channel's address as an anaconda.org credential and then reads another channel. This repository lies in the project `t`, so conda cannot use it; mamba and pixi read it as any other. Use a repository of another project for conda.
{{else}}{{if eq .Client "pixi"}}The workspace's `pixi.toml` names the repository as its channel: `channels = ["{{.RegistryURL}}"]`. pixi reads `noarch` and the platforms of the workspace's `platforms` from it.{{if or $cf $bc}}

`~/.pixi/config.toml` maps the public address of {{if and $cf $bc}}conda-forge and bioconda{{else if $cf}}conda-forge{{else}}bioconda{{end}} to the preset repository of that name in the project upstream (`[mirrors]`), so a manifest that names it reads it through Quader too.{{end}}{{else}}`~/.condarc` makes the repository the one channel:

- `channels` lists this repository.{{if or $cf $bc}}
- `custom_channels` sends {{if and $cf $bc}}`conda-forge` and `bioconda`{{else if $cf}}`conda-forge`{{else}}`bioconda`{{end}} to the preset repository of that name in the project upstream, so `-c {{if $cf}}conda-forge{{else}}bioconda{{end}}` and an environment file's `channels:` reach Quader without edits. Any other channel name stays where the client reads it without Quader.{{end}}
- `default_channels: []` drops Anaconda's channels, which `defaults` would otherwise name.{{if and (eq .Client "mamba") $cf}}
- `mirrored_channels` replaces the public mirrors of conda-forge that Miniforge's own `.condarc` names for mamba.{{end}}

`conda config --show-sources` shows every file conda read and the value each set: a Miniforge installation also lists `conda-forge` in its own `.condarc`, {{if $cf}}which `custom_channels` sends to Quader{{else}}which the client reads from conda.anaconda.org{{end}}.{{end}}{{if and (not .Bastion) (not $cf) (not $bc) .Repository}}

This installation offers no preset repository of conda-forge or bioconda, so the configuration leaves those channels where the client reads them without Quader. Once an administrator switches one on, this setup names it.{{end}}

Left out on purpose:

- **A credential in the channel's address**, as `https://user:secret@…` or conda's `/t/…/`: it would stand in shell histories, logs and lock files. The credential goes into `~/.netrc`.
- **`--override-channels` in every command**: the configuration already names the one channel.
{{end}}
