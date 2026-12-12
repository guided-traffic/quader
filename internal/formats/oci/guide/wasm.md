A repository holds WebAssembly as it holds images. Quader knows a component or a module by its config, in the two layouts in use:

| Layout | Written by | Config | Layer |
|---|---|---|---|
| CNCF | `wkg oci push`, cargo-component | `application/vnd.wasm.config.v0+json` | `application/wasm` |
| wasm-to-oci | `wasm-to-oci push`, no longer maintained | `application/vnd.wasm.config.v1+json` | `application/vnd.wasm.content.layer.v1+wasm` |

The page of a component shows the world it targets, its exports and its imports, read from the CNCF config, and offers `wkg` and `oras`. An artifact of the older layout is named WebAssembly and shows no such facts: its config says nothing. wkg writes a config for a plain module too; the page names it a module when it declares no world and no interface.

A component is not an image: `docker pull` does not fetch it as one, and the vulnerability scanning gives it no grade. Runtimes that read the CNCF layout (containerd's Wasm shims, Spin, wasmCloud) pull it by its reference.
