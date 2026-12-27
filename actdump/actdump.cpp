// actdump: run a text through a model and save, for every layer, the vectors that enter its MLP.
//
//   ACTDUMP_OUT=DIR/x llama-actdump -m model.gguf -f text.txt -c 768 -b 768 -ub 768
//
// It writes DIR/x.<layer>.f16 (rows of n_embd half floats, one row per token, in the order of the text) and DIR/x.tokens.i32.
// The input of the MLP is the second operand of the matrix product with blk.<layer>.ffn_gate.weight.
#include "arg.h"
#include "common.h"
#include "log.h"
#include "llama.h"
#include "ggml.h"
#include "ggml-backend.h"

#include <clocale>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <string>
#include <vector>

struct dump_state {
    std::string prefix;
    std::map<int, FILE *> files;
    std::vector<float> buf;
    std::vector<ggml_fp16_t> half;
    size_t rows = 0;
};

static int layer_of(const ggml_tensor * t) {
    if (t->op != GGML_OP_MUL_MAT || t->src[0] == nullptr || t->src[1] == nullptr) { return -1; }
    int il = -1;
    char tail[64] = {0};
    if (sscanf(t->src[0]->name, "blk.%d.%63s", &il, tail) == 2 && strcmp(tail, "ffn_gate.weight") == 0) {
        const char * only = getenv("ACTDUMP_LAYER");      // one layer only
        return (only == nullptr || atoi(only) == il) ? il : -1;
    }
    return -1;
}

static bool dump_cb(struct ggml_tensor * t, bool ask, void * user_data) {
    auto * st = (dump_state *) user_data;
    const int il = layer_of(t);
    if (ask) { return il >= 0; }
    if (il < 0) { return true; }
    const ggml_tensor * x = t->src[1];
    const size_t n = ggml_nelements(x);
    st->buf.resize(n);
    st->half.resize(n);
    if (x->type != GGML_TYPE_F32) { fprintf(stderr, "actdump: layer %d input is not F32\n", il); return false; }
    ggml_backend_tensor_get(x, st->buf.data(), 0, n * sizeof(float));
    ggml_fp32_to_fp16_row(st->buf.data(), st->half.data(), (int64_t) n);
    FILE *& f = st->files[il];
    if (f == nullptr) {
        const std::string name = st->prefix + "." + std::to_string(il) + ".f16";
        f = fopen(name.c_str(), "wb");
        if (f == nullptr) { fprintf(stderr, "actdump: cannot write %s\n", name.c_str()); return false; }
    }
    fwrite(st->half.data(), sizeof(ggml_fp16_t), n, f);
    if (il == 0) { st->rows += x->ne[1]; }
    return true;
}

int main(int argc, char ** argv) {
    std::setlocale(LC_NUMERIC, "C");
    common_params params;
    common_init();
    if (!common_params_parse(argc, argv, params, LLAMA_EXAMPLE_COMMON)) { return 1; }
    dump_state st;
    st.prefix = getenv("ACTDUMP_OUT") ? getenv("ACTDUMP_OUT") : "x";
    llama_backend_init();
    params.cb_eval = dump_cb;
    params.cb_eval_user_data = &st;
    params.warmup = false;
    auto llama_init = common_init_from_params(params);
    auto * model = llama_init->model();
    auto * ctx   = llama_init->context();
    if (model == nullptr || ctx == nullptr) { LOG_ERR("failed to init\n"); return 1; }
    const llama_vocab * vocab = llama_model_get_vocab(model);
    // the text is cut at lines that hold only "<<<>>>": each part is a document of its own, parsed with special tokens
    std::vector<std::string> docs;
    {
        std::string cur;
        size_t pos = 0;
        const std::string & all = params.prompt;
        while (pos <= all.size()) {
            size_t end = all.find('\n', pos);
            if (end == std::string::npos) { end = all.size(); }
            const std::string line = all.substr(pos, end - pos);
            if (line == "<<<>>>") { if (!cur.empty()) { docs.push_back(cur); } cur.clear(); }
            else { cur += line; cur += '\n'; }
            pos = end + 1;
        }
        if (!cur.empty()) { docs.push_back(cur); }
    }
    const int n_ctx = llama_n_ctx(ctx);
    std::vector<llama_token> all_tokens;
    for (const auto & doc : docs) {
        std::vector<llama_token> tokens = common_tokenize(ctx, doc, llama_vocab_get_add_bos(vocab), true);
        if ((int) tokens.size() > n_ctx) { tokens.resize(n_ctx); }
        if (tokens.size() < 8) { continue; }
        llama_memory_clear(llama_get_memory(ctx), true);
        common_batch batch = common_batch_get_one(ctx, tokens);
        // every token is an output: otherwise the last layer is computed for the last token only, and its rows are missing
        if (getenv("ACTDUMP_ALL") != nullptr) { for (auto & tk : batch.tokens) { tk.output = true; } }
        if (llama_process(ctx, LLAMA_PROCESS_TYPE_DECODE, batch.get())) { LOG_ERR("failed to eval\n"); return 1; }
        all_tokens.insert(all_tokens.end(), tokens.begin(), tokens.end());
        fprintf(stderr, "actdump: %zu documents, %zu tokens\r", (size_t) (&doc - &docs[0]) + 1, all_tokens.size());
    }
    fprintf(stderr, "\n");
    for (auto & kv : st.files) { fclose(kv.second); }
    {
        const std::string name = st.prefix + ".tokens.i32";
        FILE * f = fopen(name.c_str(), "wb");
        fwrite(all_tokens.data(), sizeof(llama_token), all_tokens.size(), f);
        fclose(f);
    }
    fprintf(stderr, "actdump: wrote %zu rows per layer for %zu layers (%zu tokens)\n", st.rows, st.files.size(), all_tokens.size());
    llama_backend_free();
    return st.rows == all_tokens.size() ? 0 : 2;
}
