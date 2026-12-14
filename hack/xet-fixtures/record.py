#!/usr/bin/env python3
"""Record the Xet fixtures of internal/formats/huggingface/xet/testdata once (R-HF-032).

hf_xet uploads two small files to a CAS stub on 127.0.0.1 that answers as Quader's write routes do (R-HF-030):
the chunk lookup and the xorb grant 404, a xorb `{"was_inserted": true}`, v2 shards 501, v1 shards `{"result": 1}`.
The stub writes every xorb and shard it receives, byte for byte, into the output directory. Nothing reaches the Hub.

    python3 -m venv venv && venv/bin/pip install hf_xet==1.8.2
    venv/bin/python hack/xet-fixtures/record.py internal/formats/huggingface/xet/testdata
"""

import hashlib
import http.server
import json
import math
import os
import struct
import sys
import tempfile
import threading
import time


def text_file() -> bytes:
    """About 160 KiB of varied, compressible text: several content-defined chunks, stored with LZ4."""
    words = ["quader", "keeps", "and", "serves", "artifacts", "model", "weights", "tensor", "shard", "xorb", "chunk", "file"]
    lines = []
    for i in range(3200):
        w = [words[(i * 7 + k * 3 + (i // 5)) % len(words)] for k in range(6)]
        lines.append(f"{i:05d} {' '.join(w)} {i * 2654435761 % 1000003:07d}\n")
    return "".join(lines).encode()


def float_file() -> bytes:
    """16 KiB of float32 samples of a slow sine: the kind of data hf_xet groups by four bytes before LZ4."""
    return b"".join(struct.pack("<f", math.sin(i / 50.0) * 3.0) for i in range(4096))


class Stub(http.server.BaseHTTPRequestHandler):
    out = "."
    log = []

    def _answer(self, status, body=None):
        data = b"" if body is None else json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _body(self) -> bytes:
        return self.rfile.read(int(self.headers.get("Content-Length", "0")))

    def do_GET(self):
        Stub.log.append(f"GET {self.path} 404")
        self._answer(404)

    def do_POST(self):
        body = self._body()
        if self.path.startswith("/v1/xorbs/default/"):
            name = self.path.rsplit("/", 1)[1]
            with open(os.path.join(Stub.out, f"{name}.xorb"), "wb") as f:
                f.write(body)
            Stub.log.append(f"POST {self.path} {len(body)} bytes 200")
            self._answer(200, {"was_inserted": True})
        elif self.path == "/v2/shards":
            Stub.log.append(f"POST {self.path} {len(body)} bytes 501")
            self._answer(501)
        elif self.path == "/v1/shards":
            name = hashlib.sha256(body).hexdigest()
            with open(os.path.join(Stub.out, f"{name}.shard"), "wb") as f:
                f.write(body)
            Stub.log.append(f"POST {self.path} {len(body)} bytes 200")
            self._answer(200, {"result": 1})
        else:
            Stub.log.append(f"POST {self.path} 404")
            self._answer(404)

    def log_message(self, *args):
        pass


def main():
    out = os.path.abspath(sys.argv[1])
    os.makedirs(out, exist_ok=True)
    Stub.out = out
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Stub)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    endpoint = f"http://127.0.0.1:{server.server_address[1]}"

    with tempfile.TemporaryDirectory() as work:
        # The client's shard cache and logs stay in the temporary directory.
        os.environ["HF_HOME"] = os.path.join(work, "hf")
        os.environ["HF_XET_CACHE"] = os.path.join(work, "xet")
        os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
        import hf_xet

        files = {"notes.txt": text_file(), "samples.f32": float_file()}
        paths, sums = [], []
        for name, data in files.items():
            p = os.path.join(work, name)
            with open(p, "wb") as f:
                f.write(data)
            paths.append(p)
            sums.append(hashlib.sha256(data).hexdigest())
            print(f"{name}: {len(data)} bytes, sha256 {sums[-1]}")
        exp = int(time.time()) + 3600
        hf_xet.upload_files(paths, endpoint, ("stub-token", exp), lambda: ("stub-token", exp), None, "model", None, sums)
    server.shutdown()
    print("\n".join(Stub.log))


if __name__ == "__main__":
    main()
