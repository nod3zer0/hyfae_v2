# Hyfae field-study participant guide

This is an unmoderated usability and moderation-comprehension study using the real Nostr network. It is not a test of your beliefs, and there are no mandatory tasks or pass/fail thresholds. Use as much or as little of the app as you like.

## Before you start

1. Open the study build supplied with your invitation and check **Settings → About → Build**. Everyone in one cohort should use the same build stamp.
2. Create an ordinary account if you do not already have one. Keep the recovery phrase private and store it safely. Never share the recovery phrase, private key, private messages, or other sensitive content with the study.
3. Read the sharing information in **Settings → Diagnostics**. Study builds start with telemetry **on by default**. If you do not agree to link your activity with your survey answers through a random install ID, turn sharing off before using the app.
4. You can use the app without telemetry. Turning sharing off drops pending events and prevents further collection; that choice persists across restarts.

The temporary study collector is centralized so the owner can review results. Hyfae's account, content, and relay architecture remains decentralized. Relays and network-service operators can still observe their normal network metadata even though the study collector does not store IP addresses.

## Things you can try

Everything below is optional. There is no required order and no success score.

- **Create and recover an account:** inspect the account gate, account slots, and recovery information without sharing them.
- **Explore feeds and tags:** open Home, Discover, and Subscriptions. Subscribe to any tag that interests you. `#hyfae-study` is an optional common tag participants can use to find one another's public activity.
- **Post if you want to:** write any public content you are comfortable publishing. Use `#hyfae-study` if you want other participants to find it, or use other tags instead. Do not publish private, identifying, harmful, or deliberately false material.
- **Follow people:** compare following a person with subscribing to a tag.
- **Rate a post:** try Agreement and Quality separately. Agreement is your position; Quality is your judgment of the argument and sourcing.
- **Try moderation:** flag or vote on content, inspect the resulting effect, and consider whether it applies for you or for everyone. There is no network-wide verdict.
- **Inspect trust and moderation controls:** open the trust breakdown, hidden-content log, or flagger roster. Adjust a control if you want to see what changes.
- **Open media and settings:** inspect media loading, relay/network diagnostics, storage, or the network map if those interest you.
- **Complete the survey:** open the survey link in Diagnostics. It contains your random install ID and lets you update your answers later through the same link.

## What the collector records

- Random install ID, timestamp, build stamp, and platform tier.
- Screen/action or operation name, result, latency, row count, and bounded engine/render diagnostic text.
- Changed social-graph snapshots: random per-install person aliases, follow relationships, public relay DNS hostnames, trust tags and scores, and relationship/post/reply counts from your device's local view. These snapshots let the researcher watch graph growth and movement during the test. Aliases use a random salt that never leaves your device and cannot be joined across participants. Literal relay IPs and Nostr-identity hostnames are replaced by categories.
- Relay-health snapshots about once a minute: salted relay aliases, connection state, subscriptions, latency, usefulness, last-response and publish-acceptance times, and classified error reasons (for example `timeout` or `read_only`). Raw relay errors are not sent.
- Survey fields: ease and confidence ratings, Agreement-versus-Quality comprehension, viewer-local moderation comprehension, Nostr experience, hardest step, optional comments, and deterministic follow-ups.

The collector does **not** store display names, Nostr pubkeys, note IDs, post/reply or DM bodies, recovery phrases, private keys, arbitrary payloads, participant source IP addresses, or literal relay IP addresses. Unknown event fields are dropped server-side, and graph aliases have a validated format. The reverse proxy is configured without access logging.

If the collector is unreachable, the app keeps working. Pending events are stored on your device across restarts and uploaded with bounded, jittered retries after the collector returns. Diagnostics shows the pending count and next retry time.

You can inspect the same operation names in Diagnostics. Public relays and media/network services have their own logs and privacy policies outside this study's control.

## Analysis and deletion

Results are descriptive: action counts, completion rates, latency and error patterns, survey distributions, and differences between novice and Nostr-experienced participants. They do not estimate what the general population believes or prove that Hyfae changes beliefs.

Linked events and survey answers remain until deleted by the owner or on your request. To request deletion, contact the study owner using the address in your invitation and provide the survey link or install ID. Deletion removes linked records for that ID; only aggregates over other participants remain.
