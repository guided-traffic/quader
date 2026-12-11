Download a model with the client's own command, as from the Hub: `hf download` keeps it in the cache of `huggingface_hub` (`~/.cache/huggingface/hub`), where transformers, diffusers and vLLM find it; `from_pretrained` and `snapshot_download` download what they read themselves. llama.cpp's `-hf` loads the GGUF file of a model, by default the one of the quantization `Q4_K_M`; a suffix such as `:Q8_0` after the model's ID names another.

A branch or a tag is read as the commit it names on the Hub now, for at most ten minutes; a commit is read as it is. `hf download` with `--revision` and a commit downloads exactly the files of that commit, also when the Hub moved the branch since. llama.cpp always loads the commit of the default branch.

The first download of a model fetches every file it asks for from the Hub; a later one, by anyone, is served by Quader alone.
