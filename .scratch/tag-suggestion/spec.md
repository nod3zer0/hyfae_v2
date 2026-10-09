# Tag suggestion via local static embeddings

Spec source: conversation with the user (2026-10-09), building on the
`real_thing/cmd/cluster` prototype and a survey of embedding options.

## Problem

When a user writes a post, the app knows a corpus of ingested posts
with tags. Similar posts' tags are a good prior for what to suggest
on the composer. The user wants simple clustering/KNN-based tag
recommendation, and explicitly does not need the accuracy of a
full transformer — the prototype's BERT quality was overkill.

## Decisions (from the conversation)

1. **Model2Vec / static-embedding approach**, not BERT/ONNX:
   inference is token lookup + frequency weighting + mean pool +
   L2 normalize. No cgo, no ONNX Runtime, pure Go — compiles to
   `GOOS=js` untouched, so native and browser tiers share one code
   path (the twin pattern without a twin).
2. **Multilingual checkpoint for EN+CZ**:
   `cnmoro/multilingual-e5-small-distilled-16m` (16M params, distilled
   from multilingual-e5-small; Czech and English both covered,
   cross-lingual alignment from the e5 family). **64-dim**, not the
   256 the HF listing claims — verified from the checkpoint itself
   (`config.json` `apply_pca: 64`; safetensors header `[250002, 64]`
   F32, the 64MB table decision 4 quantizes). The int8 numbers below
   were computed against the real 64-dim table and stand unchanged.
   `MinishLab/M2V_multilingual_output` (LaBSE-distilled, ~400MB) is
   the recorded quality ceiling if the 16M model disappoints.
3. **Local model, not an API**, for the browser tier: no third-party
   dependency, no key distribution, no privacy inversion (draft text
   leaving the device contradicts the no-central-server pitch).
   An API (Cohere trial / Jina free tier) was evaluated and rejected
   as the default; the Embedder seam keeps it a config flip if the
   local quality disappoints.
4. **Delivery: opt-in ~18MB download, not silent**:
   int8-quantized embedding table (64MB→16MB) + EN+CZ vocab subset
   (17MB→~2MB). One-time, content-hash cached (Cache API/OPFS —
   re-derivable, so the cheap half of the persistence split);
   `navigator.storage.persist` already covers eviction. Honesty
   rule: a one-time prompt (download now / on Wi-Fi / skip),
   suggestions degrade to none until the model lands. Wi-Fi aware
   via `navigator.connection.saveData`/`effectiveType` where
   available.
5. **Suggestion shape: KNN, not centroid clustering.** Embed the
   draft → top-K nearest stored posts → rank their tags (frequency,
   weighted by similarity). The prototype's incremental DBSCAN was
   for the scatter-plot demo; tag recommendation needs no centroids.
6. **Local-only feature**: purely client-side convenience over the
   device's own ingested corpus. No wire protocol, no new kinds, no
   consensus — out of ADR territory.

## Open questions deferred by this ticket

- Threshold/K tuning on real bilingual posts (recorded as the
  verification step, not pre-decided).
- Vocab subsetting tooling (offline conversion step producing the
  served artifact).
- Remote-embedder config flip (only if local quality disappoints).
