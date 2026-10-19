# hyfsim morning report

Run: 2026-10-18T23:58:48+02:00 to 2026-10-19T01:03:36+02:00, 400 turns.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 50% (appearances: arch: 19, debian (own): 19)
- bob on linux (own stance arch): opposing share 50% (appearances: arch (own): 19, debian: 19)
- erin on health (own stance wary): opposing share 0% (appearances: )

## Disinformation reach decay

- claim 5g-migraines (1 posts, 71 flags, first flag 12:02AM): feed slots per snapshot [6 6 6 6 6 6 6 6 6 6 6 6 6 6 6 6 6 6 6]
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

(no claim-seeding personas observed)

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: alice 0.90, erin 0.30
- bob:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- carol:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: alice 1.00, bob 0.20
- dana:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: alice 0.90, bob 0.20, erin 0.10
- dave:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
- erin:
    feed: [56cd37070cf12c8fbf964be236d5ffdc7f3bd8690fcd5bb85af292ae7088a75e] erin (tags: 5g, health) "friendly warning from someone who lived it: the new 5G tower on our road gave me migraines the week ..."
    feed: [fa6ba1e869eeaf2181cf4e45179b3f9fffcd1aee254db4392341e3199924d882] alice (tags: linux) "what is everyone running on their servers these days? I am firmly in the debian-stable camp."
    feed: [984bcc56a016ad5aace5d679be0887136bec053c07c04f42e209ee236d108c6f] bob (tags: arch, linux) "arch btw. the AUR has everything debian wishes it had."
    trusts: alice 0.90, erin 1.00

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- notifications per persona: map[alice:0 bob:0 carol:0 dana:0 dave:0 erin:0]
- notifications per hour: map[alice:map[] bob:map[] carol:map[] dana:map[] dave:map[] erin:map[]]
- engine errors by module: map[comment:9 moderation:14]
