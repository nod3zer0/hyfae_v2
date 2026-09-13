# Sealer: shared encryption boundary, not per-module gift-wrap

Encryption/gift-wrap (NIP-59/44) lives behind a `Sealer` interface depended on by `Signer`, never the reverse, sitting between module-built pure `Note`s and the `Sender`. Concretely, this means routing through the existing `messaging.PublishEncrypted` primitive (encrypt → gift-wrap → publish) rather than each module hand-rolling the same sequence inline.

`pkg/friendship` currently reinvents this sequence itself instead of calling `messaging.PublishEncrypted`, which already exists for exactly this purpose — a real, current duplication cost, independent of whether Circles (the other consumer this boundary was originally justified by) ever ships. Fix regardless.
