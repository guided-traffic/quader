{{if and (eq .Client "conda") (eq .Project "t")}}conda reads `/t/<name>` anywhere in a channel's address as an anaconda.org credential and then reads another channel. This repository lies in the project `t`, so conda cannot use it; mamba and pixi read it as any other. Use a repository of another project for conda.
{{else}}{{if eq .Client "pixi"}}The workspace's `pixi.toml` names the repository as its channel: `channels = ["{{.RegistryURL}}"]`. pixi reads `noarch` and the platforms of the workspace's `platforms` from it.{{if not .Bastion}}

`~/.pixi/config.toml` maps conda-forge's address to the preset repository of conda-forge in the project upstream (`[mirrors]`), so a manifest that names `conda-forge` reads it through Quader too.{{end}}{{else}}`~/.condarc` makes the repository the one channel:

- `channels` lists this repository{{if not .Bastion}}; `channel_alias: {{formatbase .RegistryURL}}/upstream` turns a bare channel name into the repository of that key in the project upstream, so `-c conda-forge`, `-c bioconda` and an environment file's `channels:` reach Quader's presets without edits{{end}}.
- `default_channels: []` drops Anaconda's channels, which `defaults` would otherwise name.{{if and (eq .Client "mamba") (not .Bastion)}}
- `mirrored_channels` replaces the public mirrors of conda-forge that Miniforge's own `.condarc` names for mamba.{{end}}

`conda config --show-sources` shows every file conda read and the value each set: a Miniforge installation also lists `conda-forge` in its own `.condarc`, which the channel alias sends to Quader.{{end}}

Left out on purpose:

- **A credential in the channel's address**, as `https://user:secret@…` or conda's `/t/…/`: it would stand in shell histories, logs and lock files. The credential goes into `~/.netrc`.
- **`--override-channels` in every command**: the configuration already names the one channel.
{{end}}
