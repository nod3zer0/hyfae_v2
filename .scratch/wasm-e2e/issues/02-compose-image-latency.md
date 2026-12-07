# 02 — Flow: compose with an image posts and renders; submit latency ceiling

Status: resolved (resolved — put/create/feed timed at 0.9s total on the harness; the latency ceiling is a standing assert. The put-reorder fix candidate is still open (live finding, next session))
Blocked by: 01

## The ticket

The live finding this flow owns: "when uploading image post it took
really long to post" (2026-12-07, v3.0.2 wasm, log attached to the
session). The chain the log shows on THIS tier:

1. `media.put` succeeds (bytes hashed + stored) — the who-has for the
   image's sha256 in the log proves it landed;
2. the put's Blossom fan-out awaits `blossomUpload` — up to 60s
   (blossomUploadTimeout) — and on this tier DNS dies
   (`lookup media.poster.place on [::1]:53 ... Connection reset` —
   Go's stub resolver writes UDP the browser cannot honor), so the
   upload burns its budget-or-dial-time before the put returns;
3. `post.create` only then runs.

The user waits for the whole chain, spinner or none. Two halves:

**A. The timing ceiling (the test).** The flow: pick file → type →
submit → post visible in feed. The harness asserts the
submit→visible span under a ceiling (start at 15s; tune). The upload
happens BEFORE post.create in `_submitPost` (compose_screen.dart), so
the ceiling includes the blossom attempt — on the local hub the
blossom leg still points at the internet default (cdn.hzrd149.com),
which in a sandboxed runner fails FAST (connection refused / no
route), not slow. The ceiling asserts the regression shape: if the
blossom leg starts hanging again, the flow goes red.

**B. The latency fix (the change).** Two options, decide in-grilling:

- **i. Make the fan-out non-blocking for publish:** `media.put`
  returns the attachment identity BEFORE the blossom upload resolves
  (the fan-out moves to the background; the post's imeta gains the URL
  only when it succeeds — which the existing fallback semantics
  already tolerate: a post published P2P-only is the documented
  posture). The put's RESPONSE shape already returns early on upload
  failure — the change is ordering: store → respond → upload async,
  not store → upload → respond.
- **ii. A post queue in the composer:** the UI returns immediately
  ("posting…") and the queue drains uploads+creates in the
  background, showing state per item. More UI surface; option i makes
  the wait small enough that the queue buys little.

Owner's instinct (from the request: "we may need some queue for posts
so users are not left waiting"): i first — it removes the wait
structurally; a queue is for when i alone is not enough. If i lands,
B's test stays the ceiling guard.

## Also pinned here

The DNS-on-wasm finding belongs to the HTTP source, not this flow:
`fetchToTemp`'s `net.DefaultResolver.LookupIPAddr` can never work under
js — the HTTP rung of the media ladder is dead on the browser tier,
silently (it warns). Either the http source grows a js fetch bridge
(page-side fetch through the worker's postMessage — the same door
`readBlob` uses) or the tier announces the rung unavailable like the
swarm does. Decide as its own ticket if the fix is non-trivial
(03-candidate, split out if it grows).

## Acceptance

The flow runs green against the local build with the local hub added;
the ceiling assert holds; run it twice (flakiness check); with the
fan-out change, the span drops measurably (log the before/after in the
ticket).

## Notes

- The compose pick on web needs a file: the harness can inject via
  CDP `DOM.setFileInputFiles` or the app's own pick seam
  (`putBytes` takes raw bytes — the driver can hand a tiny PNG
  through a debug-only entry if the file-input route fights).
- The feed's render assertion should use the post's text (unique
  marker string), not the image pixels — image render timing is
  ticket 05's subject.
