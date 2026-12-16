# The docs search's fusion: the measurement

Run on 2026-12-16 for R-AGENT-018 and
[Q-AGENT-22](../../docs/spec/agent.md#q-agent-22--the-search-fuses-the-vector-ranking-with-a-ranking-of-exact-names). It sets
the weights with which the search fuses its rankings, and was run again on a held-out set of exact names. The measurement runs by hand.
With `--check`, the same program is the nightly's check of the index build on amd64
([Q-AGENT-26](../../docs/spec/agent.md#q-agent-26--the-releases-index-build-runs-every-night-on-amd64-with-the-real-model)): the card,
the product's ranking alone, and hit@5 floors per set.

## The result

| Question | Answer |
|---|---|
| The vector ranking alone | MRR 0.740 on all 42 questions: 0.786 on the 30 of AG-1 (the same as AG-1's float32 vectors, so `halfvec` loses nothing), 0.626 on the 12 exact names |
| Full-text search of the whole question | Hurts or does nothing. Joined by AND (`websearch_to_tsquery`, the spec's former plan) it finds 0.17 of the questions, no German one. Fused with the vectors at weight 1 it lowers the 30 to 0.759 |
| A ranking of the exact names in the question | MRR 1.000 on the 12 exact names, 0 elsewhere (a question without a name gives it no list) |
| Decision | **vectors at weight 1, exact names at weight 2, no full-text ranking of the question**: MRR 0.835, hit@1 0.74, hit@3 0.95, hit@5 1.00 on the 42 |
| The held-out set | 12 exact names written after the decision and committed before their first run: MRR 1.000, hit@1 1.00 for the decision; the vectors alone 0.564; the name rule took 11 of 12 |

```mermaid
flowchart LR
  q["question"] --> v["vector ranking<br/>cosine over halfvec, top 50"]
  q --> n["names in the question<br/>flags, keys, codes, headers"]
  n --> p["phrase ranking<br/>phraseto_tsquery per name, OR, ts_rank_cd, top 50"]
  v -- "weight 1" --> f["reciprocal rank fusion<br/>Σ w / (60 + rank)"]
  p -- "weight 2" --> f
  f --> h["hits"]
```

## Method

| Part | How |
|---|---|
| Index | `quader-docs-search index` of the working tree (the real model, darwin/arm64, `GOEXPERIMENT=simd`) into a pgvector container: 85 pages, 1,176 chunks |
| Questions | The 30 of AG-1 ([questions.json](../docs-search-measure/questions.json), 15 German, 15 English), 12 that ask for an exact name ([exact-names.json](exact-names.json), 7 English, 5 German): a configuration key, an error code, an audit event, a metric, a header, an environment variable, a chart value, a flag; and 12 more exact names, held out ([held-out-names.json](held-out-names.json), 7 English, 5 German), whose expected pages are every page that holds the name |
| Score | By page: the rank of the first hit on an expected page; hit@k and the mean reciprocal rank (MRR, 0 when no expected page is in the top 50 chunks) |
| Rankings | **vector** as the product ranks; **lexical AND / OR** the whole question as `websearch_to_tsquery` and its lexemes joined with OR ([main.go](main.go), only here); **names** the product's `NameRank`: the words of `Names` (a flag, a dotted or underscored key, an `X-` header), each as `phraseto_tsquery`, joined with OR |
| Fusion | `docssearch.Fuse`, reciprocal rank with k = 60, each list at its weight; weights tried: lexical 1, 0.5, 0.3, 0.2, 0.1; names 0.5, 1, 2, 4, each with and without lexical OR at 0.1 |

Run it from the repository's root, against an index `quader-docs-search index` wrote:

```sh
GOEXPERIMENT=simd go run -tags NODOWNLOAD ./hack/docs-search-eval \
  --database "host=127.0.0.1 port=5432 user=postgres dbname=quader_docs" --model <directory of the model's files>   # example
```

The nightly's check is `make docs-search-check` (the Containerfile's stage `docs-search-eval` runs it with `--check` and the floors of
`DOCS_SEARCH_MIN_HIT5`: `--min-hit5 semantic=0.93 --min-hit5 exact=0.91 --min-hit5 held-out=0.91`).

## Numbers

MRR by page; hit@1 and hit@5 over all 54 questions. The rows for AG-1's 30 and the first 12 exact names are the same as the first run's.

| Method | MRR AG-1's 30 | MRR exact names (12) | MRR held out (12) | hit@1 all | hit@5 all |
|---|---|---|---|---|---|
| vector | 0.786 | 0.626 | 0.564 | 0.61 | 0.85 |
| lexical AND | 0.167 | 0.167 | 0.250 | 0.19 | 0.19 |
| lexical OR | 0.325 | 0.511 | 0.498 | 0.24 | 0.65 |
| names | 0.000 | 1.000 | 0.917 | 0.43 | 0.43 |
| vector + 1 × lexical AND (an even fusion, the spec's former plan) | 0.759 | 0.705 | 0.639 | 0.63 | 0.89 |
| vector + 0.1 × lexical OR (the best lexical weight) | 0.824 | 0.632 | 0.587 | 0.65 | 0.85 |
| vector + 0.5 × names | 0.786 | 0.788 | 0.706 | 0.69 | 0.91 |
| vector + 1 × names | 0.786 | 0.903 | 0.875 | 0.72 | 1.00 |
| **vector + 2 × names** (chosen) | **0.786** | **0.958** | **1.000** | **0.80** | **1.00** |
| vector + 4 × names | 0.786 | 0.958 | 1.000 | 0.80 | 1.00 |
| vector + 2 × names + 0.1 × lexical OR | 0.824 | 0.958 | 1.000 | 0.83 | 1.00 |

## The decision

- **No full-text ranking of the question.** At every weight it lowers or barely moves the 30 questions. Its best case, OR at 0.1,
  gains 0.038 on them, but from 5 questions up and 3 down (de05 falls from rank 1 to rank 4, de15 from 1 to 2). 30 questions cannot
  tell that from noise, and it would be a third list to keep up.
- **Names at weight 2.** A name that is in the manual is found by its phrase on the page that names it. At weight 2 an exact name
  outranks the vectors' first hit, and weight 4 changes nothing more. A question without a name is ranked by its vector alone, so the
  30 keep the vectors' 0.786.
- **The rule on names it had not seen.** The name rule (a word with a dot or an underscore between letters, a leading `-`, an `X-`
  header) was written after a first run had shown where the first 12 questions failed, so those 12 are no independent test of it. The
  held-out 12 were written afterwards, from pages and keys the tuning had not looked at, and committed before their first run. The rule
  took 11 of them; `Proxy-Authorization`, a header without `X-`, is no name to it, and the vectors ranked its page first. The fusion
  ranked every held-out question's page first. The rule stays as it is.

## What this leaves open

- Not measured: a question that names something the manual does not contain (the names list is then empty, or points at a page that
  only mentions the word). The amd64 numbers come with the nightly's first run.
- The questions are the development agent's, not users'.
