// Package docssearch is the search over a release's manual (R-AGENT-016 to R-AGENT-018): Split cuts the pages that internal/manual
// loads at their `##` and `###` headings, Build embeds each chunk and writes it with a text search vector into PostgreSQL with
// pgvector, and an Index ranks a query lexically and by its vector, fuses the two rankings (Fuse) and answers the tools search_docs
// and read_page.
//
// The binary cmd/quader-docs-search runs it: its mode index at release time, its mode serve in the docs-search pod. The product's
// binary never links it (internal/archtest, CheckDocsSearchImports), so the model runs in that pod alone (Q-AGENT-5). The embedding
// model is behind Embedder: the release's is internal/docssearch/granite, the tests' a deterministic stub, so no model runs in CI.
package docssearch
