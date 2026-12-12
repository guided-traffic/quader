Ollama sends no token: it signs its requests with the key of the Ollama server, and Quader treats a signed request as the request of the user who registered that key. Register the server's public key once under **User settings › Ollama keys**; a private repository and every push need it, and a repository open to anonymous readers needs none to pull.

The key is the server process's, not the key of the person who types `ollama`:

| Ollama runs as | The public key |
|---|---|
| the Linux service | `/usr/share/ollama/.ollama/id_ed25519.pub` |
| the macOS app | `~/.ollama/id_ed25519.pub` |
| Windows | `C:\Users\<username>\.ollama\id_ed25519.pub` |
| the container image | `/root/.ollama/id_ed25519.pub` |
