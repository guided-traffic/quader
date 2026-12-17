#!/bin/sh
# Builds the reader's real-tool fixtures (R-CONDA-004) in the Miniforge image of conda 26.9.4, pinned by digest below: one package tree
# written as a .conda and as a .tar.bz2 by conda-package-handling 2.6.0, the library conda packs and unpacks files with, and four
# .tar.bz2 files written by Python's tarfile and bz2 (libbzip2) that conda-package-handling would not write: index.json twice, no
# index.json, info/ after the content, and 4 MiB of zeros before info/. The standard library of Go writes no bzip2. Run it from
# anywhere; it writes the files next to itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=condaforge/miniforge3@sha256:3a0d9b6b5d8b9059aca9b82ee7660b5f558b71fe764b94dea294549e88287bcf
docker run --rm --network none -v "$here:/out" "$image" sh -euc '
	d=$(mktemp -d)
	mkdir -p "$d/info" "$d/share/acme"
	printf "%s\n" "{\"arch\": null, \"build\": \"py_0\", \"build_number\": 0, \"depends\": [\"python >=3.9\"], \"license\": \"MIT\", \"name\": \"acme-hello\", \"noarch\": \"python\", \"platform\": null, \"subdir\": \"noarch\", \"timestamp\": 1765929600000, \"version\": \"1.0.0\"}" > "$d/info/index.json"
	printf "%s\n" "{\"summary\": \"Says hello.\", \"home\": \"https://example.com/acme-hello\", \"license\": \"MIT\"}" > "$d/info/about.json"
	printf "%s\n" "{\"weak\": [\"acme-hello >=1.0.0\"]}" > "$d/info/run_exports.json"
	printf "share/acme/hello.txt\n" > "$d/info/files"
	printf "hello\n" > "$d/share/acme/hello.txt"
	cd /out
	rm -f ./*.conda ./*.tar.bz2
	cph create "$d" acme-hello-1.0.0-py_0.conda --out-folder /out
	cph create "$d" acme-hello-1.0.0-py_0.tar.bz2 --out-folder /out
	python -I - "$d" <<"PY"
import io, sys, tarfile
src = sys.argv[1]
def write(name, entries):
    with tarfile.open(name, "w:bz2", format=tarfile.USTAR_FORMAT) as t:
        for arc, data in entries:
            ti = tarfile.TarInfo(arc)
            ti.size, ti.mtime, ti.mode = len(data), 0, 0o644
            t.addfile(ti, io.BytesIO(data))
index = open(src + "/info/index.json", "rb").read()
hello = b"hello\n"
write("crafted-twice.tar.bz2", [("info/index.json", index), ("info/index.json", index), ("share/acme/hello.txt", hello)])
write("crafted-no-index.tar.bz2", [("info/files", b"share/acme/hello.txt\n"), ("share/acme/hello.txt", hello)])
write("crafted-info-last.tar.bz2", [("share/acme/hello.txt", hello), ("info/index.json", index)])
write("crafted-zeros-first.tar.bz2", [("share/zeros", bytes(4 << 20)), ("info/index.json", index)])
PY
	chown "$(stat -c %u:%g /out)" ./*.conda ./*.tar.bz2
'
