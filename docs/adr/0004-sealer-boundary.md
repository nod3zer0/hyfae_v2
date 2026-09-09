# Sealer as its own boundary, separate from Signer and Codec

Encryption/gift-wrap (NIP-59/44/104) lives behind a `Sealer` interface that depends on `Signer` (never the reverse) and sits between module-built pure `Note`s and the `Sender`; `Codec` (wire bytes) is a separate, orthogonal concern — seal first, then encode. Encryption is neither a pure builder nor network I/O, and circles' privacy model needs a dedicated seam to live on.
