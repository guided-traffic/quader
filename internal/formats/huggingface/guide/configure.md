Set the variables of the snippet in the environment the client runs in: `HF_ENDPOINT` for `hf`, `huggingface_hub` and everything built on it, `MODEL_ENDPOINT` for llama.cpp. Write `HF_ENDPOINT` without a trailing slash, as the snippet does, and `MODEL_ENDPOINT` with one: llama.cpp adds no slash before the path it asks for.

In Python, set the variable before `huggingface_hub` is imported; it reads it once, when it is loaded:

```python
import os
os.environ["HF_ENDPOINT"] = "https://quader.example.com/api/huggingface/<project>/<repository>"  # the address of the snippet

from huggingface_hub import snapshot_download
snapshot_download("Qwen/Qwen2.5-0.5B-Instruct")
```

Where the certificate of Quader is issued by an internal certificate authority, the client must trust it: `REQUESTS_CA_BUNDLE` or `SSL_CERT_FILE` names the file of the authority for Python, `CURL_CA_BUNDLE` for llama.cpp.
