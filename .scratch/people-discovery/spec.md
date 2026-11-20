# People discovery from observed network activity

Status: open
Opened: 2026-11-12
Origin: 2026-11-12 prior-art analysis (`.scratch/media-webrtc/research-prior-art.md`,
recommendation 5) and the owner's stated need: "a way to find people."
Grilling session pending — see issue 01.

## Problem

Hyfae has content discovery (who holds events matching a filter) but no
people discovery beyond the social graph a user already has. No NIP
answers "who is interesting in tag X" — NIP-50 finds servers and
text; the follow graph only reaches people already followed. Cold
tags have no visible community.

The differentiating fact: this client already observes who actually
participates in the tags and topics it follows — posts, replies, wiki
edits, and (uniquely) want-list `Have` answers, i.e. observable
cooperation. A "people active in this tag" surface derived from that
observation plus WoT distance ranking is something no generic Nostr
client has, and it is aligned with the trust model (viewer-local,
never a global score).

## Constraints (house rules this must respect)

- Ranking is viewer-local (WoT distance), never published, never a
  global score — same posture as every other derived view (ADR 0039).
- No global firehose subscription to discover candidates; candidates
  come from the convergence set the node already reads.
- Serve-participation as a ranking signal must not become
  trust-from-service gaming — it ranks display order only, never the
  WoT (the `fn:contribution` axis already handles trust credit).

## Tickets

- [01-people-active-in-tag](issues/01-people-active-in-tag.md) —
  done 2026-11-13 (the surface landed; the slug is complete).
