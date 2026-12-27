#!/bin/bash
# spec.sh: speculative decoding and prefix reuse on the same model: the output must stay the same, only the speed changes.
# Usage: spec.sh MODEL.gguf DRAFT.gguf OUT.jsonl     (LLAMA_BIN = folder with llama-server)
M=$1; DRAFT=$2; OUT=$3; C=$(dirname "$0"); S=${LLAMA_BIN:?set LLAMA_BIN to the folder with llama-server}/llama-server
run() { label=$1; shift; python3 "$C/bench.py" --server "$S" --label "$label" --model "$M" --out "$OUT" -- "$@" 2>&1 | sed -E "s/'cached_tokens': [^,]*, //; s/'threads': 4, //" | cut -c1-290; }
for what in ${ONLY:-base mtp draft ngram-mod ngram-map base2}; do
  case $what in
    base|base2) run $what ;;
    mtp)        run mtp --spec-type draft-mtp --spec-draft-n-max 3 ;;
    draft)      run draft --spec-type draft-simple --spec-draft-model "$DRAFT" --spec-draft-n-max 8 --spec-draft-p-min 0.75 ;;
    ngram-mod)  run ngram-mod --spec-type ngram-mod ;;
    ngram-map)  run ngram-map --spec-type ngram-map-k ;;
  esac
done
