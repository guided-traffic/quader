# NuGet

Restore, push and maintain NuGet packages with the .NET CLI, nuget.exe, Visual Studio, PowerShell and Chocolatey, and set up the repositories they use.

![Set up client of a NuGet repository: the client, the token and the step Configure with its nuget.config](../shots/setup-nuget.light.webp)

## Configure the client

The .NET CLI, nuget.exe and Visual Studio take the repository's **service index**, `<base URL>/api/nuget/<project>/<repository>/v3/index.json`, as a package source. PowerShell and the Chocolatey CLI read the repository's **v2 feed**, `<base URL>/api/nuget/<project>/<repository>/v2` ([below](#powershell-and-chocolatey)).

| Client | How | Credential |
|---|---|---|
| .NET CLI | `dotnet nuget add source <service index> --name quader …`, or a `nuget.config` beside the solution | `--username quader --password "${QUADER_TOKEN}" --store-password-in-clear-text`, or `%QUADER_TOKEN%` in the file |
| nuget.exe | `nuget sources add -Name quader -Source <service index> …`, or the `nuget.config` | `-Username quader -Password %QUADER_TOKEN%`; on Linux and macOS add `-StorePasswordInClearText` |
| Visual Studio 2022 | The `nuget.config` beside the solution | `%QUADER_TOKEN%` from the environment Visual Studio started in, or the credential prompt with the token as the password |

```xml
<!-- nuget.config, example: the virtual repository nuget of the project web -->
<configuration>
  <packageSources>
    <clear />
    <add key="quader" value="https://quader.example.com/api/nuget/web/nuget/v3/index.json" protocolVersion="3" />
  </packageSources>
  <packageSourceCredentials>   <!-- only when the repository is not public -->
    <quader>
      <add key="Username" value="quader" />
      <add key="ClearTextPassword" value="%QUADER_TOKEN%" />
    </quader>
  </packageSourceCredentials>
</configuration>
```

The user name is not checked. NuGet cannot encrypt a stored password on Linux and macOS, so the command form writes the expanded token into the user-level file; the `nuget.config` form keeps the reference `%QUADER_TOKEN%` and can be committed. `<clear />` drops every other source, nuget.org too, so no public package of the same ID slips in: put a remote of nuget.org into the virtual repository instead. Where several sources stay, package source mapping says which may serve which ID prefix; the guide shows it.

## PowerShell and Chocolatey

Set up client has a tab for each; both name the v2 feed and take the token from `$env:QUADER_TOKEN`.

| Client | Configure | Install | Publish |
|---|---|---|---|
| PowerShell (PSResourceGet) | `Register-PSResourceRepository -Name quader -Uri <v2 feed> -Trusted`, and for a repository that is not public `$cred` from the token | `Install-PSResource -Name <id> -Repository quader -Credential $cred` | `Publish-PSResource -Path <folder> -Repository quader -ApiKey "$env:QUADER_TOKEN"` |
| PowerShellGet, only for a public repository | `Register-PSRepository -Name quader -SourceLocation <v2 feed> …` | `Install-Module`, `Install-Script` | `Publish-Module` |
| Chocolatey CLI | `choco source add --name quader --source <v2 feed>`, and for a repository that is not public `--user quader --password "$env:QUADER_TOKEN"` | `choco install <id> --source quader -y` | `choco push <file>.nupkg --source <v2 feed> --api-key "$env:QUADER_TOKEN"` |

PowerShellGet finds nothing in a repository that asks for a credential, with or without `-Credential`; use PSResourceGet there. `choco source add` keeps the password, and `choco push` takes the token as an argument, visible in the process list while it runs. The page of a PowerShell module or script offers PowerShell alone, that of a Chocolatey package Chocolatey alone; a library's page offers neither.

A Chocolatey package's page links its package source, software source, documentation, issue tracker and mailing list, and names the scripts Chocolatey runs when it installs, upgrades or uninstalls it. Its Markdown description shows as the README, here and in the tab **Upstream**. A script may download the software straight from its vendor's site, which the machine needs to reach.

## Restore, push and maintain

```shell
dotnet add package <id> --version <version>     # nuget install <id> -Version <version> -Source quader
dotnet restore                                  # nuget restore; add --no-http-cache after a push
dotnet restore --locked-mode                    # nuget restore -LockedMode
dotnet nuget push <file>.nupkg --source <service index> --api-key az   # the token comes from nuget.config
dotnet nuget delete <id> <version> --source <service index> --api-key az --non-interactive   # unlist or delete
nuget push <file>.nupkg -Source <service index> -ApiKey %QUADER_TOKEN%     # nuget.exe; delete alike
```

With the token as the source's password in `nuget.config`, `dotnet` pushes and deletes with the placeholder key `az`: Quader answers `401` and the client repeats it with the source's credentials, so no command line holds the token. Without credentials in `nuget.config` the token itself is the API key (`--api-key "${QUADER_TOKEN}"`), visible in the process list while it runs; nuget.exe is tested that way only. Visual Studio installs through **Manage NuGet Packages** and does not push. Without a client, **Upload package** on a local or virtual repository's page takes a `.nupkg`, optionally its `.snupkg`, and runs every push check.

Restoring needs read, pushing and relisting deploy, unlisting and deleting delete (the listing of a version copied out of a remote: also manage); through a virtual repository also read on the members you restore from.

| Class | What a client meets |
|---|---|
| Local | An ID and version is pushed once: other bytes answer `409 nuget_version_exists`, the same file again succeeds unchanged. A number deleted for good stays blocked (`409 nuget_version_deleted`). A `.snupkg` is stored with its version |
| Remote | No writes (`405`); version lists and registrations are asked again after the metadata period |
| Virtual | Push, unlist, relist and delete go to the deployment target; without one `405 no_deploy_target` |

A dependency group whose target framework holds `|`, `:` or a control character is refused at the push (`400`).

**Unlisting**, what `dotnet nuget delete` does by default, hides a version from search; a project that names it still restores it, and its page shows **Unlisted.** NuGet has no relist command; the guide shows the request. The first push of an ID claims it for the local repository, as for npm ([Protection against dependency confusion](../administer/repositories.md#protection-against-dependency-confusion)).

`packages.lock.json` (switched on with `RestorePackagesWithLockFile`) records each package's content hash and no source, so it moves to another repository that serves the same bytes. A failed push prints the status only; `curl` shows the code in the body, and the guide's troubleshooting table explains each.

Visual Studio and the package page show the icon, licence and, to readers of the [wiki](../administer/repositories.md#visibility), README a package embeds; a remote has them for cached versions. Visual Studio's package manager autocompletes IDs and lists their versions; it finds words anywhere in an ID, exact and leading matches first. Search and autocomplete forgive a typo in one word of four letters or more (`newtonsfot` finds `Newtonsoft.Json`) and list it last. A virtual repository's result count may be too high.

## Search the upstream

A remote's tab **Upstream** searches nuget.org with its field syntax (`id:`, `tags:`), the PowerShell Gallery and Chocolatey by ID or description. **Look up by exact name** takes what a gallery offers to copy; a version named filters the list:

| Gallery | Example |
|---|---|
| nuget.org | `dotnet add package Newtonsoft.Json --version 13.0.3` |
| PowerShell Gallery | `Install-Module -Name Az -RequiredVersion 13.0.0` |
| Chocolatey | `choco install git --version=2.47.1`, the package page's address |

A module with hundreds of commands is listed without its per-command tags; one version shows all.

## Debug with symbols

Push the `.snupkg` beside the package, as `dotnet pack -p:IncludeSymbols=true -p:SymbolPackageFormat=snupkg` builds it. Within seconds the repository's symbol server serves its PDBs at `<base URL>/api/nuget/<project>/<repository>/v3/symbols/`: `dotnet-symbol --authenticated-server-path <token> <address>` for a private repository, `--server-path <address>` for one anyone may read. Visual Studio (**Tools › Options › Debugging › Symbols**) and WinDbg take the address too; neither was tried with Quader, nor how they send a token. The version's page names the address, or says why its symbols are not served. Once the cause is gone (a newer Quader, a larger worker spool), **Read all packages again** tries again (below; `POST …/reindex` in the [API](../reference/api.md#repositories)).

**Wrong symbols pushed?** Delete the `.snupkg` in **Files** and push the right one.

| Class | Symbols from |
|---|---|
| Local | The symbol packages pushed to it |
| Remote | Its **Symbol server URL**: a remote of nuget.org asks nuget.org's symbol server and keeps what it fetched |
| Virtual | Its local members first, then its remotes; a name a local member claims is never asked for upstream |

What an endpoint with exposure rules serves: [Endpoints](../operate/endpoints.md#nuget-through-a-customer-endpoint).

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`

A remote starts at **nuget.org** (`https://api.nuget.org/v3/index.json`, further hosts `*.nuget.org` and `*.blob.core.windows.net`), with a metadata period of 300 seconds and a remembered "not found" of 1,800 seconds. The format's own are in **NuGet settings**. Chocolatey's starts with 15 [requests per minute](../administer/download-limits.md#an-upstreams-limit-per-minute).

| Class | Setting | Default | What it does |
|---|---|---|---|
| Local | **Delete mode** | **Unlist** | What a client's delete does: **Unlist**, or **Delete for good**, which keeps the number blocked. A delete in the UI or the API always removes |
| Remote | **Forward search** | on | Passes searches to the upstream, so clients find packages nobody fetched yet; off answers from the cache and no search term leaves your network |
| Remote | **Symbol server URL** | nuget.org's for a remote of nuget.org, else empty | Where debuggers' symbol requests go when the cache lacks the file; empty serves only the cache |
| Every class | **Vulnerability information** | **Automatic** | **From Quader's advisory data** lists it in the service index, so `dotnet restore` reports known vulnerabilities (NU1901 to NU1904), and Visual Studio's package manager shows them per version; **From the upstream** (remote and virtual) passes the upstream's through, a virtual repository its remotes' without names its local repositories claim; **Off** lists nothing |

**Automatic** takes Quader's advisory data while vulnerability scanning is on and its OSV source is not off, and otherwise the upstream's on a remote or virtual repository and none on a local one. The installation's limits of a package and of search are the keys of [`nuget`](../reference/configuration.md#nuget).

**Package metadata** of a local repository is for whoever may manage it (`manage` on the repository). **Read all packages again** reads every stored package again as a push does. It rewrites what Quader keeps of it (description, dependencies, package types, search words, SemVer 2.0.0 class) where it now reads differently. Use it after an upgrade whose release notes name a fix of the NuGet package reader. Clients stay served, the stored files never change, a deprecation stays, and the symbol packages are tried again too. While a reindex waits or runs, the section shows it with its progress, also one started elsewhere; closed, its heading says **Reading the packages again**. When it ends, it counts the packages read, rewritten and left as stored because the reader refuses them now. `GET …/reindex` in the [API](../reference/api.md#repositories) answers the same.
