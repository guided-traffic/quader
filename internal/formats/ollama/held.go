package ollama

// What a remote holds of a name (formats/ollama.md R-OLL-016, repositories-and-proxy.md Q-REPO-494). No Ollama registry lists a name's
// tags: registry.ollama.ai and the Hub answer tags/list with 404. The tags a remote knows are the tag documents it stored, each with the
// manifest's row its fill recorded, and they stay the remote's whether or not the upstream still has them. The catalogue answers them as
// a name's versions, and a manifest by digest under rules that narrow the tags is delivered while a held tag names it.
//
//	remote_cache_entries "<name>/_tags/<tag>" ──join── ollama_manifests (digest, content size) ─▶ rows.HeldTag

// maxHeld bounds the tags of one name a read of what a remote holds returns: a model has a few dozen quantisations and sizes, a remote
// that holds more than this many of one name answers its most recently fetched.
const maxHeld = 1000
