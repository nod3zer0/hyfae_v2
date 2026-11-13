# 06: Blossom upload and `imeta` URL for composer-created media

Status: done 2026-11-13

## Problem

A post created by this client currently carries its media attachment’s
`cid` and `sha256`, but no external HTTP mirror URL. If the author is
offline and no peer has the bytes, the attachment is unreachable even
though the post itself is readable.

The media module can already fetch from an HTTP mirror, but the composer
never supplies one because `media.put` returns only:

- `cid`;
- `sha256`;
- `size`.

The composition root’s `OnPut` hook seeds the file into the native Bitswap
blockstore when a swarm host is present, but no v3 Blossom upload client
exists and no code writes a resulting URL into the post’s `imeta` tag.

## Desired behavior

When a Blossom server is configured and the device policy allows it,
`media.put` should:

1. store the blob locally as it does today;
2. seed the native Bitswap blockstore as it does today;
3. upload the same bytes to the configured Blossom server;
4. return the resulting HTTP URL alongside `cid` and `sha256`;
5. let the composer fold that URL into the post’s NIP-92 `imeta` tag.

This gives the post both:

- a peer-to-peer path — local, Bitswap, WebRTC;
- an HTTP fallback — Blossom.

## Design notes

- The media plane already has the HTTP fetch tier. This ticket only adds
  the upload leg.
- WebRTC is not an upload destination; it is passive serving from held
  chunks. “Upload to both” therefore means:
  - swarm seed through `SetOnPut`;
  - Blossom upload through a new client;
  - the resulting URL in `imeta`.
- The `imeta` tag already has both:
  - `url` — primary HTTP mirror;
  - `fallback` — secondary HTTP mirror.

A reasonable split is:

- `url` = the configured Blossom mirror;
- `fallback` = the author’s own self-hosted mirror, if one exists.

If no self-hosted mirror exists, `fallback` can stay empty.

## Open questions

1. Should Blossom upload be:
   - always-on when configured;
   - gated by device policy;
   - user-toggleable per post;
   - or disabled on metered mobile by default?
2. Should the upload complete before `post.create` publishes the note?
   - Pro: the post always carries a working URL.
   - Con: the post waits on a possibly slow HTTP upload.
3. Should a failed Blossom upload:
   - abort the post;
   - publish with no URL and continue P2P-only;
   - or publish after a retry window?
4. Should the URL be stored only in the post’s `imeta`, or also mirrored
   into a local media-index row so the client can repair lost URLs later?
5. Should a Blossom upload use the same `sha256` as the content address,
   or the CID?
6. Should a configured Blossom server be treated as the primary `url`
   and an author mirror as `fallback`, or the other way around?

## Acceptance

1. With a configured Blossom server, creating a post with an attachment
   produces an `imeta` tag carrying:
   - `cid`;
   - `sha256`;
   - `url` pointing to a Blossom mirror.
2. A peer with no local copy and no P2P availability can fetch the bytes
   through the `url` field.
3. If Blossom upload fails, the post’s behavior is explicitly decided by
   one of the open questions above, not left implicit.
4. Native and browser tiers both honor the resulting URL through
   `HTTPSource`.
5. The local store and the native swarm still receive the same bytes under
   the same CID, so the P2P and HTTP paths cannot drift.

## Done (2026-11-13)

Implemented as media-webrtc ticket 07's upload fan-out half (both
tickets were one cutover): `media/blossom.go` is the BUD-02 client
(PUT /upload/<sha256>, NIP-98 kind-27235 auth through the identity
port — capability shaped, never key material, ADR 0027), `Media.SetBlossomServer`
is the composition seam, `PutResponse.URL` carries the mirror, and the
frontend's `_attachmentFrom` folds it into the post's imeta — the
plain-Nostr compatibility path. Open questions resolved: upload
completes before put returns (the URL rides the response) but never
fails it; a failed upload publishes P2P-only, the explicit fallback.
Verified by `TestMedia_PutUploadsToConfiguredBlossomServer` (auth
event verified: kind 27235, exact u/method/payload tags, signature),
`TestMedia_PutSucceedsWhenBlossomMirrorFails`, and
`TestMedia_PutWithoutBlossomServerStaysP2POnly`.
