# Upstream registries

Switch on the public registries Quader offers every project, choose who reads each, and give one an address or an account of your own.

![Admin area, Upstream registries: Switch all on, Set visibility of all, and the registries by format, each with its switch and its level](../shots/upstream-registries.light.webp)

## The project Upstream

The built-in project Upstream (`upstream`) holds one remote repository per registry Quader knows. Quader maintains them; teams list them in their virtual repositories instead of configuring each registry
([Members of a virtual repository](repositories.md#members-of-a-virtual-repository)). Nobody creates, moves or deletes a repository
in it; it has no members, policies or service accounts.

| Format | Registries, each `upstream/<key>` |
|---|---|
| npm | `npmjs` |
| NuGet | `nuget-org`, `powershell-gallery`, `chocolatey` |
| OCI | `docker-hub`, `quay`, `ghcr` (ghcr.io), `gitlab` |
| Alpine | `alpine`, `openwrt` |
| Debian | `debian`, `debian-security`, `ubuntu`, `ubuntu-security`, `ubuntu-ports`, `debian-archive`, `ubuntu-old-releases` (old releases), with archive keys |
| Ansible Galaxy | `galaxy` |
| Go | `golang`, its modules checked against sum.golang.org |
| Maven | `maven-central`, `google`, `gradle-plugins` |
| PyPI | `pypi` |
| Helm | `prometheus-community` |
| Hugging Face | `huggingface` |
| Ollama | `ollama`, `huggingface-gguf` (Hugging Face's GGUF models) |
| Terraform | `terraform-registry`, `opentofu-registry` |
| Conda | `conda-forge`, `bioconda`, `anaconda-main`, `anaconda-r`, `anaconda-msys2` |
| Cargo | `crates-io` |
| Composer | `packagist`, `drupal` |
| RPM | `rocky`, `almalinux`, `centos-stream`, `fedora`, `epel`, `opensuse` |
| RubyGems | `rubygems` |
| pub | `pub-dev` |
| Conan | `conancenter` |
| Hex | `hex-pm` |
| VS Code extensions | `open-vsx` |
| CRAN | `cran`, `bioconductor`, `bioconductor-*` |
| Generic | `github` (GitHub releases), [`flutter-sdk`](../formats/files-remote-and-virtual.md#the-flutter-sdks-downloads) |

Each is addressed like any repository: `docker pull quader.example.com/upstream/docker-hub/library/nginx:1.27`. A release adds a new
registry switched off, moves a changed address unless you set your own, and keeps a registry it drops as **No longer offered**, its
cached content removed.

## Switch on and off

**Who:** holders of `repositories:write-config` (admin, repository-admin) change them; security-admin and auditor read the page
**Where:** **Admin area › Upstream registries**

Every registry starts **switched off** and **Internal**: nothing reaches it until you switch it on.

> [!WARNING]
> One switch opens a registry to everyone signed in who is not external, their pipelines and service accounts included, in every
> project. If fewer should read it, lower its level first.

- The row's switch saves at once. Switching off a registry that virtual repositories list says how many, in how many projects; they
  skip it while off.
- Switching on a registry that virtual repositories list beside local ones first lists every name it would answer for beside their
  packages; **Switch on** confirms, and the audit log records each name.
- `anaconda-*`, `chocolatey` and `ollama` carry provider terms, a red **!** shows them on hover; confirmed when switched on.
- **Switch all on** leaves those and the archives of old releases off: switch each on in its row. The others go on at
  **Internal**, a Private one too, never public; it asks once.
- A switched-off registry answers `404 repository_disabled` and is listed only here.

**Size** is the gross size of the registry's cache, also while off.

**Status** shows a symbol where something needs a look; hover or focus it for its sentence:

| Symbol | Means |
|---|---|
| Tower | One or more Bastions distribute the registry; the sentence names them |
| Broken link | It is off while virtual repositories list it, so they get nothing from it; the sentence names them |
| Box | It is off and its cache holds artifacts; the sentence says how much |

## Who reads a registry

| Level | Reads it, directly and through every virtual repository that lists it |
|---|---|
| **Private** | Administrators and whom a global policy names (`upstream/npmjs`, `upstream/*`) |
| **Internal** (default) | Everyone signed in, your own CI jobs included; external users only through a global policy |
| **Public** | Anyone, without signing in, on your bandwidth and the registry's allowance |

A team's own permissions do not reach a registry. Choosing **Public**, in a row or with **Set visibility of all**, asks first; raising a
level asks for a recent sign-in. Where the installation restricts **Internal**, a new registry starts **Private**.

## Address and account

**Details** (on a narrow screen the card's name) opens the registry's page:

- **Address**: the upstream URL, further hosts, [requests per minute](download-limits.md#an-upstreams-limit-per-minute) and a Debian archive's keys
  by user ID and date. Your own address is
  marked **Differs from Quader's**, with **Reset to Quader's address**; a release keeps it.
- **Account**: authentication, username and a password or token never shown again. Every project's pulls count against that account. **Test connection** tests saved or typed settings
  ([stages](remote-repositories.md#test-connection)).
- An account goes only to the hosts it was entered for. Saving an address on other hosts asks you to enter the account again or remove
  it; a release that moves the registry removes it, and the row says so.
- A new address of a registry that is on first lists the local packages beside it in virtual repositories, not compared with the new
  upstream. To compare them, switch it off, save, switch it on.
- It names the virtual repositories listing it.

The registry's settings page keeps only **Offline** and the administrator's notes editable; the rest reads "Managed in Admin area ›
Upstream registries." [Download limits](download-limits.md) apply as to every repository.

## An account from the Helm values

With Helm a registry can take its account from an existing Kubernetes Secret, so the value never enters the values or the database.
Only the registries of this page do.

```yaml
secrets:
  upstreamAccounts:
    docker-hub:            # example: the key the registry's page shows
      existingSecret: quader-upstream-docker-hub  # example
      authMode: basic      # default; bearer sends a token alone (npm)
      usernameKey: username  # default
      passwordKey: password  # default
```

For Docker Hub use a personal access token with **Public Repo Read-only**; ghcr.io a classic token with `read:packages`; GitLab
`read_registry`; Quay a robot account. The upgrade applies it and removes an account stored on the page. The page shows the source
**Helm configuration** read-only. A missing Secret starts every pod, and that registry answers `502 upstream_secret_unavailable` until it
exists; each replica logs it once and sets `quader_remote_secret_unresolved{repo} = 1`. To rotate, update the Secret and wait three minutes before you revoke the old token; the first replica that reads it
records `repository.upstream_account.credential_changed` in the audit trail. Without Helm:
[`repositories.upstream_accounts`](../reference/configuration.md#repositories).

## The image scanning's database

Under **System repositories**, `scanner-grype` holds Grype's database, fetched by Quader; `scanner-trivy` is the registry
through which Trivy's database, `aquasec/trivy-db`, is read, its address and account changeable like any registry's. The installation's
tool uses one. Both have no switch, are always Private, and answer no client
([Advisory sources](../security/vulnerability-sources.md#container-images)).

## ClamAV's definitions

`clamav` holds the signature databases of the malware scan (`main`, `daily`, `bytecode`), written only by Quader
([Malware scanning](../security/malware-scanning.md#signature-updates)). The repository's page lists each database's version
and age; a `daily` older than 7 days is **Outdated**.

**ClamAV definition updates**, off by default, lets it serve the company's ClamAV installations at
`https://<your installation>/api/clamav/upstream/clamav`: Public unless you choose lower, Internal with a warning where the installation
allows no Public level. Switched on, the section shows the
`PrivateMirror` line for `freshclam.conf`, with a token or a client certificate, and a `curl` script for an installation without
`freshclam` ([Client certificates](../operate/endpoints.md#client-certificates-for-clamav-installations)). **Updater** lists the pods
of `malware-updater-freshclam` with the definitions each holds.

## Where the system repositories show

While they answer no client (`scanner-grype` and `scanner-trivy` always, `clamav` while its updates are off), they answer `404` to everyone, administrators
included. Lists and the search show them with the badge **System** and without **Set up client**, an address, **Pull** or **Download**,
and no choice of a repository offers them.

## Registries of this installation

The form of a new remote repository offers each of your organization's own registries as a button.

- **Add registry** takes the format, the button's name, the upstream URL and the further hosts. Tick **Receives the credential** for the
  registry's token service: one host, or a domain's (`*.example.com`).
- A preset holds no credential: each project enters its own. At most 10 per format; a well-known registry's address is refused.
- A repository made from a preset keeps its address when the preset changes.
