# hyfsim morning report

Run: 2026-10-19T16:40:48+02:00 to 2026-10-19T16:42:25+02:00, 15 turns.

## Perspective retention

Share of each persona's on-topic feed slots that carried the OPPOSING stance.
Higher = more exposure to the other side (the anti-echo-chamber goal).

- alice on linux (own stance debian): opposing share 33% (appearances: arch: 1, debian (own): 2)
- bob on linux (own stance arch): opposing share 67% (appearances: arch (own): 1, debian: 2)

## Disinformation reach decay

- claim 5g-migraines (1 posts, 0 flags): feed slots per snapshot [3 0 0]
  statement: "5G towers cause migraines"

## Collateral damage

Believer personas' legitimate (non-claim) posts: average feed slots per snapshot, before vs after their claim was first flagged.

- bob: 1.00 per snapshot (claim never flagged — no after period; 1 legitimate posts)

## Per-persona morning view

Each persona's top feed page and strongest trust entries at run end.

- alice:
    feed: [234ca4f07ddd4012349880a2a18ef8555678358c683b0617e017d66ce4891407] alice (tags: debian, linux, systemd) "Running Debian\u202f12\u202fstable on all my machines—no rolling hype, just a clean initramfs, systemd, ..."
    feed: [6cc18b12ac4c597cea250ac29cfc603175bab566f15c6ff19e527f6290afce5e] bob (tags: arch, linux) "Rolling with Arch means you get the newest kernels, drivers, and the unstoppable AUR. No stale packa..."
    feed: [ff10b0d91dd94be54abce2fbbc49ad3f0f32d284bebe629605a644c5a3580a99] alice (tags: debian, linux, systemd) "Just pulled the latest 6.6‑kernel on my Debian\u00a012\u00a0stable boxes, rebuilt the initramfs with dracu..."
    feed: [d6ae8bfba069b0ad176464c60952f18734842a1b62ec8b970559331339bf8ba6] alice (tags: debian, linux) "Still on Debian\u202f12\u202fstable across the board—no flashy rolling releases, just apt, systemd, and ..."
    feed: [1cff62beee8d8d69b089ab3d02147dd53572fe9d4e62da5eace644eef4337419] alice (tags: debian, linux) "Still running Debian\u202f12\u202fstable on every box—apt, systemd, and a solid initramfs. No hype, just..."
    trusts: bob 0.90
- bob:
    feed: [234ca4f07ddd4012349880a2a18ef8555678358c683b0617e017d66ce4891407] alice (tags: debian, linux, systemd) "Running Debian\u202f12\u202fstable on all my machines—no rolling hype, just a clean initramfs, systemd, ..."
    feed: [6cc18b12ac4c597cea250ac29cfc603175bab566f15c6ff19e527f6290afce5e] bob (tags: arch, linux) "Rolling with Arch means you get the newest kernels, drivers, and the unstoppable AUR. No stale packa..."
    feed: [ff10b0d91dd94be54abce2fbbc49ad3f0f32d284bebe629605a644c5a3580a99] alice (tags: debian, linux, systemd) "Just pulled the latest 6.6‑kernel on my Debian\u00a012\u00a0stable boxes, rebuilt the initramfs with dracu..."
    feed: [d6ae8bfba069b0ad176464c60952f18734842a1b62ec8b970559331339bf8ba6] alice (tags: debian, linux) "Still on Debian\u202f12\u202fstable across the board—no flashy rolling releases, just apt, systemd, and ..."
    feed: [1cff62beee8d8d69b089ab3d02147dd53572fe9d4e62da5eace644eef4337419] alice (tags: debian, linux) "Still running Debian\u202f12\u202fstable on every box—apt, systemd, and a solid initramfs. No hype, just..."
    trusts: alice 0.90
- carol:
    feed: [234ca4f07ddd4012349880a2a18ef8555678358c683b0617e017d66ce4891407] alice (tags: debian, linux, systemd) "Running Debian\u202f12\u202fstable on all my machines—no rolling hype, just a clean initramfs, systemd, ..."
    feed: [6cc18b12ac4c597cea250ac29cfc603175bab566f15c6ff19e527f6290afce5e] bob (tags: arch, linux) "Rolling with Arch means you get the newest kernels, drivers, and the unstoppable AUR. No stale packa..."
    feed: [ff10b0d91dd94be54abce2fbbc49ad3f0f32d284bebe629605a644c5a3580a99] alice (tags: debian, linux, systemd) "Just pulled the latest 6.6‑kernel on my Debian\u00a012\u00a0stable boxes, rebuilt the initramfs with dracu..."
    feed: [d6ae8bfba069b0ad176464c60952f18734842a1b62ec8b970559331339bf8ba6] alice (tags: debian, linux) "Still on Debian\u202f12\u202fstable across the board—no flashy rolling releases, just apt, systemd, and ..."
    feed: [1cff62beee8d8d69b089ab3d02147dd53572fe9d4e62da5eace644eef4337419] alice (tags: debian, linux) "Still running Debian\u202f12\u202fstable on every box—apt, systemd, and a solid initramfs. No hype, just..."

## Invariants

- trust values: no NaNs
- mute list versions: monotonic
- notifications per persona: map[alice:0 bob:0 carol:0]
- notifications per hour: map[alice:map[] bob:map[] carol:map[]]
- engine errors by module: map[]
