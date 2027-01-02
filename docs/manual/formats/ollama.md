# Ollama

Push and pull models with Ollama, cache the Ollama library and Hugging Face's GGUF models, and see a model's facts, template and licence.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the models you push, each tag a model or a model list | by a host your operator binds to the repository: `ollama pull <host>/<namespace>/<model>:<tag>` |
| Remote | the models of `registry.ollama.ai` or of Hugging Face's Ollama view, fetched when a client first asks | the same, by the remote's bound host |
| Virtual | its members' models under one host: a tag from the first member that has it, a push into its deployment target | the same, by the virtual repository's bound host |

A model is a package, each tag of it a version.

## Configure the client

Ollama reads a registry only at the root of a host, the one a model's name starts with. A repository therefore answers Ollama on a host the installation binds to it (`endpoints.<name>.hostRoots` of the installation's values). **Set up client** names that host, or says that none is bound yet and shows no command. A remote, or a virtual repository with a remote member, fetches a model it does not hold yet only when that endpoint has `cacheFill: true`. A further endpoint has `false` by default; its host then serves only what is already stored.

A model for Ollama's MLX runner has a file for each tensor, often more than a thousand, up to 10,000. The default limits hold about 2,000 files at any speed for a signed-in user, about 500 without a registered key. If a larger model's pull or push ends with `429`, run it again after 20 seconds. If that does not help, ask your operator for more requests: a larger profile ([Download limits](../administer/download-limits.md)) and, on a further endpoint, a larger class (`server.endpoint_rate_limits`, `rateLimitClass`).

A model named without a host (`llama3.2:3b`) comes from the Ollama library past Quader; through a virtual repository with a remote of the library it is `<host>/library/llama3.2:3b`, as that repository's guide says.

![Set up client of an Ollama repository bound to a host: the server's key, the pull and the push](../shots/setup-ollama.light.webp)

Ollama sends no token: it signs each request with the key of the Ollama server. Register that server's public key once under **User settings › Ollama keys**; a private repository and every push need it, a public repository needs none to pull. The key is the server process's, not the key of the person who types `ollama`:

| Ollama runs as | The public key |
|---|---|
| the Linux service | `/usr/share/ollama/.ollama/id_ed25519.pub` |
| the macOS app | `~/.ollama/id_ed25519.pub` |
| Windows | `C:\Users\<username>\.ollama\id_ed25519.pub` |
| the container image | `/root/.ollama/id_ed25519.pub` |

**Add Ollama key** takes the line of that file; its comment becomes the description unless you write your own. Only `ssh-ed25519` keys are taken. A key acts with your rights, expires as a personal access token does and is revoked on the same page.

```sh
# example: the host ollama.nordwind-logistik.de
ollama pull ollama.nordwind-logistik.de/team/llama3.2:3b
ollama cp llama3.2:3b ollama.nordwind-logistik.de/team/llama3.2:3b
ollama push ollama.nordwind-logistik.de/team/llama3.2:3b
```

When the bound host resolves to a private address, Ollama reads a model's files from it only through a proxy: **Set up client** then shows how the server gets `HTTPS_PROXY`.

## A remote's own key

A remote signs its requests to the upstream with a key of its own, as Ollama does. Its **Details** tab shows the public key with a copy button and says where to add it: at `https://ollama.com/settings/keys` for the library, under **User settings › Ollama keys** at another Quader. Hugging Face takes no such key.

## Finding a model of the library

The registry lists no model's tags, so on a remote of the library **Look up by name** on the tab **Upstream** reads the model's tags
page on ollama.com instead: `glm-5.4` or `llama3.2` lists every tag that page shows. Where that page cannot be read, the lookup shows
what the last lookup listed, else the tag `latest`; Hugging Face's GGUF repositories are found by their name the same way, with their
default quantisation.

Quader reads that page only when someone looks a model up, or opens the preview of a download. A bulk download, a sync's run and a push
read no page: they take the tags the last lookup listed, the tags the repository holds and `latest`
([Keep in sync](../administer/remote-downloads.md#keep-in-sync)).

Section 4 of [Ollama's terms of service](https://ollama.com/terms) does not allow automated access without permission; whether your use
needs one is yours to check. A remote of `registry.ollama.ai` shows a red **!** with this note and asks you to confirm the terms when you
create or switch it on; its settings say under **Upstream details** who did and when.

| In a tag's row | What it says |
|---|---|
| **Size** | exact, or "about 18 GiB" where only ollama.com's rounded size is known |
| **GGUF** | the common format, which Ollama runs on every computer |
| **MLX** | a build for Ollama's MLX runner, made for Apple silicon |
| both | `ollama pull` takes the one that fits the computer, the size of the first line; a download into the cache stores both, the size after "together" |
| no badge | Ollama's page does not say the format; it shows once the repository stores the tag |
| a cloud model, such as `glm-5.4:cloud` | **Cloud model**: it runs at ollama.com, so nothing is downloaded, no size stands for it and the row has no download button; its page says where it runs |

## A model's page

A tag's page opens on the tab **Model** (**Models** for a model list): the parameters, the quantisation, the format and the architecture, then the template, the system prompt, the parameters as a table and the licence. A text longer than 256 KiB is cut and links its download. The page shows up to eight texts and 1 MiB of them together; for more it says how many are left, and the tab **Files** lists the layers. A model list shows its children by runner and format.

| Tab | What it shows |
|---|---|
| **Model** | the facts and the texts of the model's layers |
| **Details** | the capabilities, the context length, the families, the minimum Ollama version; the manifest's digest with a copy button; each layer's media type and size, its digest behind a button |
| **Files** | the manifest and each layer by its role, with its size |

Both read only what the repository stored, never the upstream.

## Copy a model

A tag is copied with every file it needs, also under another name. From a remote it can be copied once all of them were pulled through it.
A model list whose models name more than 100,000 files together is not copied, as it could not be pushed.

## Delete a model

Delete a tag on its page; the model goes with its last tag, to the [trash can](../use/trash-can.md).

| A layer the model shares | What happens to it |
|---|---|
| with a model that stays | it stays |
| with a model that lies in the trash can too | it stays until neither can be restored any more, then it is removed within the hour (a layer younger than a day waits until it is a day old). Until then it counts in the repository's size. To remove it at once, delete it below the model's folder `_blobs` in the repository's **More actions** › **Files** |

A model whose layer you deleted that way comes back only after the layer: restore the layer first.
