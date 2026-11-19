# Ticket 11 - Frontend page-level post labels (perf H6)

postLabelsProvider per card -> one page-level postLabelsBatch provider;
per-post provider stays for the detail sheet.

Status: implemented - PostLabelsStore (a coalescing Notifier cache) +
postLabelsCardProvider; cards watch the store-backed read and pending ids
flush as ONE postLabelsBatch per frame. The batch item grew the carrier
rows (trusted/untrusted with viewer votes attached) so the prompt row's
vote target resolves from the same read; effectsEnabled rides the batch
response once (page-constant). Sheets keep the full per-post read and
write through via store.put. Backend: PostLabelsBatchItem gained
Trusted/Untrusted; PostLabelsBatchResponse gained EffectsEnabled.
Tests: post_card_moderation_test (6), post_card_moderation_lifecycle_test,
dm/notification providers, card family all green.

