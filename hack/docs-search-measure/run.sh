#!/bin/sh
# AG-1's measurement, run once: downloads the two models (pinned commits, ONNX and tokenizer JSON only, each into its own new empty
# directory), builds the measurement with and without GOEXPERIMENT=simd (CGO_ENABLED=0), starts a throwaway PostgreSQL for the lexical
# search, and runs every step; the numbers are written in README.md. Everything it writes goes under $1, never into the checkout.
#
#   hack/docs-search-measure/run.sh /path/to/scratch
set -eu
W=${1:?usage: run.sh <scratch directory>}
cd "$(dirname "$0")"
manual=$(cd ../../docs/manual && pwd)
mkdir -p "$W/bin" "$W/out"

get() { # repo commit directory file...
  repo=$1 rev=$2 dir=$3; shift 3
  for f in "$@"; do
    mkdir -p "$W/models/$dir/$(dirname "$f")"
    curl -fsSL --retry 3 -o "$W/models/$dir/$f" "https://huggingface.co/$repo/resolve/$rev/$f"
  done
}
if [ ! -d "$W/models" ]; then
  get ibm-granite/granite-embedding-97m-multilingual-r2 d0638e6c9b1f30388df3fd3187951b547c422883 granite \
    onnx/model.onnx tokenizer.json tokenizer_config.json special_tokens_map.json config.json 1_Pooling/config.json LICENSE README.md
  # The external weights are resolved beside the model's directory, so the graph and its data lie at its root.
  get medialab-sciencespo/Qwen3-Embedding-0.6B-ONNX b3cb89df1240e1327c08928a62cac268141eee06 qwen3-st \
    onnx/model.onnx onnx/model.onnx_data tokenizer.json tokenizer_config.json special_tokens_map.json added_tokens.json config.json \
    config_sentence_transformers.json 1_Pooling/config.json README.md
  mv "$W/models/qwen3-st/onnx/model.onnx" "$W/models/qwen3-st/onnx/model.onnx_data" "$W/models/qwen3-st/"
  rmdir "$W/models/qwen3-st/onnx"
fi

CGO_ENABLED=0 go build -o "$W/bin/measure" .
GOEXPERIMENT=simd CGO_ENABLED=0 go build -o "$W/bin/measure-simd" .

for m in granite qwen3; do
  "$W/bin/measure-simd" probe -models "$W/models" -model "$m"
done
for m in granite qwen3; do
  for b in measure measure-simd; do
    uptime
    GOMAXPROCS=1 "$W/bin/$b" latency -models "$W/models" -model "$m"
  done
done
for m in granite qwen3; do
  uptime
  "$W/bin/measure-simd" index -models "$W/models" -model "$m" -manual "$manual" -out "$W/out"
done
uptime
GOMAXPROCS=4 "$W/bin/measure-simd" index -models "$W/models" -model granite -manual "$manual"

port=55441
initdb -D "$W/pg" -U measure --auth=trust -E UTF8 --locale=C >/dev/null
pg_ctl -D "$W/pg" -o "-p $port -k $W -c listen_addresses=''" -l "$W/pg.log" -w start >/dev/null
trap 'pg_ctl -D "$W/pg" -m fast stop >/dev/null' EXIT
"$W/bin/measure-simd" eval -models "$W/models" -manual "$manual" -out "$W/out" -pg "host=$W port=$port user=measure dbname=postgres"
