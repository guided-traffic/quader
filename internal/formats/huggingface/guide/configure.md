Set the variables of the snippet in the environment the client runs in: `HF_ENDPOINT` for `hf`, `huggingface_hub`, `datasets` and everything built on them, `MODEL_ENDPOINT` for llama.cpp. Write `HF_ENDPOINT` without a trailing slash, as the snippet does: `datasets` would keep it and ask for its files below a double slash.

In Python, set the variable before `huggingface_hub` or `datasets` is imported; each reads it once, when it is loaded:

```python
import os
os.environ["HF_ENDPOINT"] = "https://quader.example.com/api/huggingface/<project>/<repository>"  # the address of the snippet

from huggingface_hub import snapshot_download
snapshot_download("{{if eq .Class "remote"}}Qwen/Qwen2.5-0.5B-Instruct{{else}}acme/my-model{{end}}")
```

Where the certificate of Quader is issued by an internal certificate authority, the client must trust it: `REQUESTS_CA_BUNDLE` or `SSL_CERT_FILE` names the file of the authority for Python, `SSL_CERT_FILE` for llama.cpp.
