# Sealer: shared encryption boundary, not per-module gift-wrap

Encryption/gift-wrap (NIP-59/44) lives behind a `Sealer` interface that depends on `Signer` (to sign the inner/outer events), never the reverse — one code path for "send/receive an encrypted event," rather than each module hand-rolling encrypt-then-gift-wrap-then-publish inline.

`pkg/friendship` reinvented this sequence itself instead of reusing the equivalent already sitting in `pkg/messaging` — a real, current duplication cost, independent of whether Circles (the other consumer this boundary was originally justified by) ever ships.

**Implemented shape (`pkg/v3/messaging`)**: `Sealer.Seal(ctx, recipientPub, rumor nostr.Event) error` and `Sealer.Open(gw nostr.Event) (nostr.Event, error)`, built from a `Signer` and a `Publisher` (the seam a later ticket's relay-backed transport plugs into — deliberately not required to exist yet). This operates directly on `nostr.Event`, not a `Note` type sitting between module code and a `Sender` — `Note`'s new home (per ADR 0003, moving out of `pkg/v3/network` into `social`) and a `Sender` abstraction don't exist yet, and inventing them as a side effect of this ticket would be scope creep. Revisit once both exist, so module code builds a pure `Note` and hands it to `Sealer`/`Sender` rather than constructing `nostr.Event` values directly.

A gift wrap's recipient is always in a plaintext `p` tag (NIP-59) — callers subscribing broadly should filter on it before calling `Open`, not after: a decrypt failure cannot distinguish "not addressed to me" from "corrupted," since that ambiguity is what authenticated encryption is for.
