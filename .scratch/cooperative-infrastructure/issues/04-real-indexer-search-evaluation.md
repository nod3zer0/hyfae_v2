# 04: Evaluate real indexers, NIP-50 federation and local search reranking

Type: research
Status: open

## Context

See `../spec.md`. Current post search is local FTS5/BM25 with literal AND terms
and URL substring fallback. Explicit network search publishes plaintext wants;
peers answer only from their own caches, after which matching signed events
are fetched and searched locally. This is partial by design, not a global DHT.

YaCy, Mojeek and Marginalia provide real search-engine lessons, while NIP-50,
ants and Search over Trust provide closer Nostr-specific models. The cheapest
way to learn whether coverage or ranking is the main bottleneck is a judged
experiment, not a new storage engine or semantic index.

This is an independent research track and does not depend on the device-family
or role-profile tickets. Its findings should inform the indexer role in 02.

## Experiment

1. **Build a fixed judged query set.** Include single/multi-term queries,
   exact phrases, tags/aliases, authors, npubs, URLs/hosts, dates, multilingual
   text, misspellings, known-item searches, zero-result searches and spam-heavy
   topics. Keep raw query logs local and opt-in.
2. **Measure the current baseline.** Record candidate recall, nDCG@10,
   reciprocal rank for known items, zero-result rate, source coverage, time to
   first usable result, p95 completion and bandwidth.
3. **Query several real NIP-50 indexers.** Select relays using existing
   NIP-11/NIP-66 facts plus behavioral checks. Record which sources receive
   each plaintext query; do not treat a support flag as proof of useful
   coverage or precision.
4. **Compare the same candidate union.** Evaluate current order, external
   source orders and Hyfae WoT reranking over identical verified candidates.
   Deduplicate by event identity and do not reward a result merely because
   several sources returned it.
5. **Separate source shortlisting from final ranking.** A weak candidate pool
   cannot be fixed by a better reranker. Conversely, good candidates hidden by
   poor order do not justify broader crawling.
6. **Decide from evidence.** If NIP-50 improves coverage but reranking adds
   little, prioritize indexer discovery and voluntary indexers. If coverage is
   adequate and reranking helps, prioritize local retrieval and trust-aware
   ordering. If neither helps, inspect query parsing, tokenization and judged
   expectations before expanding infrastructure.

## Design questions informed by the result

- Add NIP-50 relays as explicit, user-visible sources alongside Hyfae wants,
  while verifying signatures, applying local block/mute policy and retaining
  source provenance.
- Compile structured author/tag/site/date/kind/ID filters into structured
  queries rather than sending every modifier through full-text search.
- Consider weighted fields, bounded phrase/exclusion/prefix syntax and match
  explanations while retaining predictable AND behavior by default.
- Use two-stage retrieval: bounded lexical candidates, then local reranking by
  viewer-specific topic WoT/follows/quality evidence and optional recency.
  Keep unknown trust distinct from negative trust and never use Agreement as a
  relevance/truth score.
- Prefer bounded trust boosts or ordering within text-quality tiers over
  unbounded `textScore × trust`. Offer clear relevance/trusted-relevance/recent
  modes if evaluation supports them.
- Fetch and verify candidates before local ranking where possible. Do not mix
  raw BM25 values produced by different remote corpora.
- Keep heavy Vespa/OpenSearch/Solr deployments optional for server indexers;
  do not replace embedded FTS5 on mobile/browser without measured evidence.
- Defer semantic/embedding retrieval until the lexical baseline and judged
  failure cases justify it.

## Explicit non-goals

- No YaCy-style DHT distribution of posting lists or popular-query indexes.
- No automatic global query fan-out or claim of network-wide completeness.
- No remote index writes accepted as signed event truth.
- No web-page crawler hidden inside post search. If full web-document search is
  wanted, evaluate it separately; SIP-01 signed observations are relevant
  prior art but prove crawler provenance, not page accuracy.

## Acceptance evidence

A report containing the judged corpus, exact source set and limits, baseline
and paired comparisons, per-source precision/coverage, candidate-recall versus
rank metrics, latency/bandwidth costs and a documented decision on which of
02's indexer roles or local search changes deserves implementation first.
Negative results are valid and should prevent unnecessary infrastructure.

## Prior art

- NIP-50: https://github.com/nostr-protocol/nips/blob/master/50.md
- ants: https://github.com/nostr-search/ants
- Search over Trust: https://github.com/vitorpamplona/sot
- Vespa event store search/ranking:
  https://github.com/vitorpamplona/vespa-eventstore
- YaCy index distribution:
  https://yacy.net/operation/rwi-index-distribution/
- YaCy requester-owned ranking proposal:
  https://github.com/yacy/yacy_search_server/blob/master/ir/search-ranking-proposal.md
- Marginalia candidate selection versus ranking:
  https://www.marginalia.nu/log/76-search-result-quality-for-multiple-terms
- Mojeek crawler/index architecture:
  https://blog.mojeek.com/2020/12/frequently-asked-questions-about-mojeek-search-engines-technology-stack.html
- Mojeek evaluated semantic addition:
  https://blog.mojeek.com/2024/02/major-algorithm-update.html

## Comments

Filed from the owner's request to investigate learning from real indexers and
YaCy. Research discussion is preserved in `../spec.md`; no implementation was
performed when this ticket was filed.
