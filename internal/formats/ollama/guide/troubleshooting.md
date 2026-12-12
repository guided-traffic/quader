| What Ollama prints | Why | What to do |
|---|---|---|
| `file does not exist` | The host is bound to no Ollama repository, or the repository holds no such model or tag | Ask your operator which host is bound; check the name and the tag |
| `401` | The repository is not open to anonymous readers and Ollama's key is not registered | Register the public key of `~/.ollama/id_ed25519.pub` in your user settings |
| `400: … MANIFEST_BLOB_UNKNOWN` when pushing | The manifest names a layer the repository does not hold under the name | Push again: Ollama uploads the missing layers first |
