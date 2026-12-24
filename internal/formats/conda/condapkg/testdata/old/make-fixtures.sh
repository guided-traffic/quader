#!/bin/sh
# Builds two .conda files as older tools wrote them (R-CONDA-004, Q-CONDA-82) in the Miniforge image of conda 26.9.4, pinned by digest
# below: cph170_0 by conda-package-handling 1.7.0 (level 22, an empty metadata.json) and cph201_0 by 2.0.1 (level 22, no size in the
# frame), each release installed from conda-forge into an environment of its own. The last lines print what each file declares: a window
# of 128 MiB for members of some hundred bytes. Run it from anywhere; it writes the files next to itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=condaforge/miniforge3@sha256:3a0d9b6b5d8b9059aca9b82ee7660b5f558b71fe764b94dea294549e88287bcf
docker run --rm -v "$here:/out" "$image" sh -euc '
	conda create -q -y -p /old170 --override-channels -c conda-forge python=3.8 conda-package-handling=1.7.0 >/dev/null
	conda create -q -y -p /old201 --override-channels -c conda-forge python=3.11 conda-package-handling=2.0.1 conda-package-streaming=0.7.0 zstandard >/dev/null
	rm -f /out/*.conda
	for v in 170 201; do
		b="cph${v}_0"
		d=$(mktemp -d)
		mkdir -p "$d/info" "$d/share/acme-early"
		printf "written by conda-package-handling $v\n" > "$d/share/acme-early/hello.txt"
		sum=$(sha256sum "$d/share/acme-early/hello.txt" | cut -d" " -f1)
		size=$(stat -c %s "$d/share/acme-early/hello.txt")
		printf "%s\n" "{\"build\": \"$b\", \"build_number\": 0, \"depends\": [], \"license\": \"MIT\", \"name\": \"acme-early\", \"noarch\": \"generic\", \"subdir\": \"noarch\", \"timestamp\": 1640995200000, \"version\": \"1.0.0\"}" > "$d/info/index.json"
		printf "%s\n" "{\"summary\": \"Says hello from an older tool.\", \"license\": \"MIT\"}" > "$d/info/about.json"
		printf "%s\n" "{\"paths\": [{\"_path\": \"share/acme-early/hello.txt\", \"path_type\": \"hardlink\", \"sha256\": \"$sum\", \"size_in_bytes\": $size}], \"paths_version\": 1}" > "$d/info/paths.json"
		printf "share/acme-early/hello.txt\n" > "$d/info/files"
		PATH="/old$v/bin:$PATH" "/old$v/bin/cph" create "$d" "acme-early-1.0.0-$b.conda" --out-folder /out
	done
	python -I - <<"PY"
import glob, zipfile
for f in sorted(glob.glob("/out/*.conda")):
    for i in (z := zipfile.ZipFile(f)).infolist():
        b = z.read(i)
        if i.filename == "metadata.json":
            print(f, i.filename, len(b), "bytes", b)
            continue
        single, sized, w = b[4] & 32, b[4] >> 6, b[5]
        print(f, i.filename, len(b), "bytes, window", "of its size" if single else (1 << 10 + (w >> 3)) * (8 + (w & 7)) // 8, "states its size:", bool(single or sized))
PY
	chown "$(stat -c %u:%g /out)" /out/*.conda
'
