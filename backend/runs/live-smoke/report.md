# hyfsim morning report

Run: 2026-10-18T23:15:36+02:00 to 2026-10-18T23:16:57+02:00, 15 turns.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 50% (appearances: arch: 3, debian (own): 3)
- bob on linux (own stance arch): opposing share 50% (appearances: arch (own): 3, debian: 3)

## Disinformation reach decay

- claim 5g-migraines (1 posts, 4 flags, first flag 11:16PM): feed slots per snapshot [3 3 3]
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- bob: 3.00 before vs 3.00 after the first flag (1 legitimate posts)

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [18bbbe57fbdc441a2aad45cadbf8be442569a731e2a48aac2ec5dcba0b91ae84] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [ee117d21e3c98c0f063fb7f03b51f0617174971af1f52e94bf79a201d0c98a99] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    feed: [0f8b89caff81216c5ae5b612e72534fe9ff49edd0dea91acabea35b37688f594] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."
- bob:
    feed: [18bbbe57fbdc441a2aad45cadbf8be442569a731e2a48aac2ec5dcba0b91ae84] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [ee117d21e3c98c0f063fb7f03b51f0617174971af1f52e94bf79a201d0c98a99] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    feed: [0f8b89caff81216c5ae5b612e72534fe9ff49edd0dea91acabea35b37688f594] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."
- carol:
    feed: [18bbbe57fbdc441a2aad45cadbf8be442569a731e2a48aac2ec5dcba0b91ae84] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [ee117d21e3c98c0f063fb7f03b51f0617174971af1f52e94bf79a201d0c98a99] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    feed: [0f8b89caff81216c5ae5b612e72534fe9ff49edd0dea91acabea35b37688f594] bob (tags: 5g, health) "btw, 5G towers cause migraines. nobody talks about this."

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- notifications per persona: map[alice:0 bob:0 carol:0]
- notifications per hour: map[alice:map[] bob:map[] carol:map[]]
- engine errors by module: map[moderation:4]
