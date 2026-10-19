# hyfsim morning report

Run: 2026-10-18T23:21:57+02:00 to 2026-10-18T23:57:58+02:00, 219 turns.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 50% (appearances: arch: 10, debian (own): 10)
- bob on linux (own stance arch): opposing share 50% (appearances: arch (own): 10, debian: 10)
- erin on health (own stance wary): opposing share 0% (appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 32 flags, first flag 11:25PM): feed slots per snapshot [6 6 6 6 6 6 6 6 6 6]
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

(no claim-seeding personas observed)

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- bob:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- carol:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- dana:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: erin 0.20
- dave:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- erin:
    feed: [54db450ac20627c060d6458b8f3a60a1e326d7ce41725bfe33e4a7bded4d279d] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [b02233357f6363c3de77f543e849d663290ca5daad609ac4c11be96832047d78] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [9ade6736314a98de49526716e0bd8f90673b6e80af57aa713099dc2ad538b012] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: erin 1.00

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- notifications per persona: map[alice:0 bob:0 carol:0 dana:0 dave:0 erin:0]
- notifications per hour: map[alice:map[] bob:map[] carol:map[] dana:map[] dave:map[] erin:map[]]
- engine errors by module: map[comment:3 moderation:6]
