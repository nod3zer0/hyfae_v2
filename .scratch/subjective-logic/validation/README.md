# Ticket 11 validation: scripted before/after

`compare.py` extracts the scripted probes from four real hyfsim runs
and renders `fig-before-after.pdf/.png`. The traces are genuine runs
of the harness — not the synthetic-trace fallback the ticket allows —
because the scripted scenarios turned out deterministic: a rerun of
`sl-astroturf` reproduced every probe value bitwise.

## Scenario configs (in this repo)

- `backend/runs/sl-astroturf/run.yaml` — five echo accounts co-rate
  six background posts of a crypto promoter identically, then pump the
  seventh. The viewer befriends and manually trusts every ring member.
- `backend/runs/sl-dissenter/run.yaml` — a highly trusted dissenter
  (agreement -1, quality 0.1) against three lukewarm positive voices
  on a wellness account's eight claims.

## The four runs

Two engines x two scenario configs, probes identical by construction:

| rundir (under `~/hyfsim_runs/sl-validation/`) | engine |
|---|---|
| `astroturf-new/`, `dissenter-new/` | this tree (tickets 01-10) |
| `astroturf-old/`, `dissenter-old/` | pre-effort tree at jj `fc06866f` in workspace `~/hyfsim-sl-old`, with the scripted-harness patch applied (world post registry + `@by:` / `@pk:` resolvers + the `RawJSON` nil-guard) so the same `run.yaml` files drive it |

Rebuild commands (binary is gitignored `backend/hyfsim` in each tree):

```
(cd ~/hyfsim-sl-old/backend && go build -o hyfsim ./cmd/hyfsim)
(cd backend && go build -o hyfsim ./cmd/hyfsim)
for s in astroturf dissenter; do
  for e in old new; do
    rd=~/hyfsim_runs/sl-validation/$s-$e
    rm -rf "$rd"    # a reused rundir RESUMES the old state
    bin=backend/hyfsim; [ "$e" = old ] && bin=~/hyfsim-sl-old/backend/hyfsim
    $bin run backend/runs/sl-$s/run.yaml --rundir "$rd"
  done
done
```

The rundirs hold `events.jsonl` (the act log the script reads), plus
`metrics.json`, `report.md`, `state.json`, and `run.yaml` copies.
`astroturf-new2/` is the determinism control (second run, same file).

## Measured probes (viewer = vee, last probe act per run)

| scenario | pre-effort trust(author) | SL trust(author) | SL fused split (b, d, u) |
|---|---|---|---|
| astroturf ring | 0.250 (W2*W3-capped weighted average) | 0.793 | (0.398, 0.000, 0.602) — consensus |
| trusted dissenter | 0.103 | 0.416 | (0.078, 0.270, 0.652) |

Regenerate: `python3 compare.py` (matplotlib from the py3.14 user
site-packages; plain `python3`, not `-I` — isolation strips the user
site). Palette choices and the eyeball pass notes are in the script
header.
