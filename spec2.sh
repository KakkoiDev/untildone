#!/bin/bash
# spec2.sh: second round: the model's own multi-token head with other draft lengths, together with n-gram lookup, and on the 8-bit file.
# Usage: spec2.sh Q4.gguf Q8.gguf OUT.jsonl
Q4=$1; Q8=$2; OUT=$3; C=$(dirname "$0"); S=${LLAMA_BIN:?set LLAMA_BIN to the folder with llama-server}/llama-server
run() { label=$1; model=$2; only=$3; shift 3; python3 "$C/bench.py" --server "$S" --label "$label" --model "$model" --out "$OUT" --only "$only" -- "$@" 2>&1 | sed -E "s/'cached_tokens': [^,]*, //; s/'threads': 4, //" | cut -c1-290; }
run mtp+ngram "$Q4" short,long,cached,edit --spec-type ngram-mod,draft-mtp --spec-draft-n-max 3
run mtp-n2    "$Q4" short,edit --spec-type draft-mtp --spec-draft-n-max 2
run mtp-n5    "$Q4" short,edit --spec-type draft-mtp --spec-draft-n-max 5
run q8-base   "$Q8" short,long,edit
run q8-mtp    "$Q8" short,long,edit --spec-type draft-mtp --spec-draft-n-max 3
run base3     "$Q4" short,edit
